package whatsapp

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/doctasks"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/foreigninvoices"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/extract"
	receiptsusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/usecase"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/dbtx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
)

// Capture statuses (#780 audit 55-57): no file the office clicked is lost.
const (
	// StatusSaved: processed (receipt capture, task upload, stored
	// document, foreign invoice draft).
	StatusSaved = "saved"
	// StatusFailed: the processing failed; the file is kept, the office
	// retries it or moves it to another taxpayer.
	StatusFailed = "failed"
	// StatusManual: kept but not read (a HEIC receipt photo): entered by
	// hand.
	StatusManual = "manual"
	// StatusAttention is a list filter: the captures waiting in the inbox.
	StatusAttention = "attention"
)

// Error codes of a failed or manual capture (error_code). The panel shows
// office.whatsapp.error_<error_key>.
const (
	CodeNeedsManualEntry = "NEEDS_MANUAL_ENTRY"
	CodeUnsupportedFile  = "UNSUPPORTED_FILE"
	CodeProcessingFailed = "PROCESSING_FAILED"
)

var (
	// ErrNotRetryable: only a failed capture with its file is tried again.
	ErrNotRetryable = errors.New("whatsapp: capture cannot be retried")
	// ErrNotMovable: the capture made a record that stays with its taxpayer
	// (a task upload, a foreign invoice draft, a receipt still in play).
	ErrNotMovable = errors.New("whatsapp: capture cannot be moved")
	// ErrExistsThere: the other taxpayer already has the same file saved to
	// the same target.
	ErrExistsThere = errors.New("whatsapp: the file is already saved for that taxpayer")
	// ErrNotPending: the capture does not wait for the office.
	ErrNotPending = errors.New("whatsapp: capture does not wait in the inbox")

	errNotConfigured   = errors.New("whatsapp: not configured")
	errUnsupportedFile = errors.New("whatsapp: file is not a photo or a PDF")
)

// outcome is what processing a file made.
type outcome struct {
	status                    string
	errCode, errKey           string
	receipt, task, attachment *uuid.UUID
	autoLinked                bool
	openRequests              int
}

// classify names a processing error for the office: the API error code and
// the panel's message key. The raw error is only logged.
func classify(err error) (code, key string) {
	switch {
	case errors.Is(err, errUnsupportedFile):
		return CodeUnsupportedFile, "unsupported_file"
	case errors.Is(err, extract.ErrAIUnavailable):
		return "AI_UNAVAILABLE", "ai_unavailable"
	case errors.Is(err, receiptsusecase.ErrPeriodLocked):
		return "PERIOD_LOCKED", "period_locked"
	case errors.Is(err, receiptsusecase.ErrInvalid):
		return "VALIDATION_ERROR", "invalid_file"
	case errors.Is(err, doctasks.ErrClosed):
		return "TASK_CLOSED", "task_closed"
	case errors.Is(err, doctasks.ErrNotFound):
		return "TASK_NOT_FOUND", "task_not_found"
	case errors.Is(err, doctasks.ErrEmpty), errors.Is(err, doctasks.ErrTooLarge), errors.Is(err, doctasks.ErrUnsupported):
		return CodeUnsupportedFile, "unsupported_file"
	case errors.Is(err, foreigninvoices.ErrDisabled):
		return "FOREIGN_INVOICES_OFF", "foreign_invoices_off"
	case errors.Is(err, foreigninvoices.ErrInvalid), errors.Is(err, foreigninvoices.ErrUnsupported):
		return "VALIDATION_ERROR", "invalid_file"
	case errors.Is(err, errNotConfigured):
		return "SERVICE_UNAVAILABLE", "unavailable"
	case errors.Is(err, context.DeadlineExceeded):
		return "TIMEOUT", "timeout"
	}
	return CodeProcessingFailed, "processing_failed"
}

// run processes the file in a savepoint. When the processing fails its
// writes are rolled back, the file is kept as an attachment of the
// taxpayer and the outcome is "failed" with the error's code: the capture
// is still recorded and waits in the inbox. Only when even keeping the file
// fails is the error returned (the request fails, the file stays in
// WhatsApp).
func (s *Service) run(ctx context.Context, sc engagementctx.Scope, userID int64, target string, f file, taskID *uuid.UUID, autoLink bool) (outcome, error) {
	var out outcome
	err := savepoint(ctx, func(ctx context.Context) error {
		var err error
		out, err = s.process(ctx, sc, userID, target, f, taskID, autoLink)
		return err
	})
	if err == nil {
		return out, nil
	}
	code, key := classify(err)
	s.log.WarnContext(ctx, "whatsapp_capture_failed", "organization_id", sc.OrganizationID, "engagement", sc.UUID,
		"target", target, "error_code", code, "error", err)
	att, serr := s.storeAttachment(ctx, sc.TaxpayerID, f)
	if serr != nil {
		return outcome{}, err
	}
	return outcome{status: StatusFailed, errCode: code, errKey: key, attachment: &att}, nil
}

// savepoint runs fn in a savepoint of the request's transaction: a failure
// rolls back only fn's writes. Without a transaction fn just runs.
func savepoint(ctx context.Context, fn func(context.Context) error) error {
	tx, ok := dbtx.Tx(ctx)
	if !ok {
		return fn(ctx)
	}
	sp, err := tx.Begin(ctx)
	if err != nil {
		return fmt.Errorf("whatsapp: savepoint: %w", err)
	}
	if err := fn(dbtx.WithTx(ctx, sp)); err != nil {
		if rbErr := sp.Rollback(ctx); rbErr != nil {
			return fmt.Errorf("%w (rollback to savepoint: %v)", err, rbErr)
		}
		return err
	}
	return sp.Commit(ctx)
}

// reprocess processes a capture's file again for the taxpayer of to and
// rewrites its outcome; from is the capture's engagement today (the same
// for a retry, another one for a move).
func (s *Service) reprocess(ctx context.Context, from, to engagementctx.Scope, userID int64, id uuid.UUID, target string, f file, taskID *uuid.UUID, autoLink bool) (Capture, error) {
	out, err := s.run(ctx, to, userID, target, f, taskID, autoLink)
	if err != nil {
		return Capture{}, err
	}
	n, err := s.q.ApplyWhatsAppCaptureOutcome(ctx, db.ApplyWhatsAppCaptureOutcomeParams{
		OrganizationID: to.OrganizationID, CurrentEngagementID: from.ID, Uuid: id,
		EngagementID: to.ID, TaxpayerID: to.TaxpayerID,
		AttachmentUuid: pgUUID(out.attachment), ReceiptUuid: pgUUID(out.receipt), TaskUuid: pgUUID(out.task),
		Status: out.status, ErrorCode: pgText(out.errCode), ErrorKey: pgText(out.errKey),
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return Capture{}, ErrExistsThere
	}
	if err != nil {
		return Capture{}, fmt.Errorf("whatsapp: apply outcome: %w", err)
	}
	if n == 0 {
		return Capture{}, ErrNotFound
	}
	s.log.InfoContext(ctx, "whatsapp_capture_reprocessed", "organization_id", to.OrganizationID, "capture", id,
		"moved", from.ID != to.ID, "target", target, "status", out.status, "error_code", out.errCode)
	v, err := s.get(ctx, to, id)
	v.AutoLinked, v.OpenRequests = out.autoLinked, out.openRequests
	return v, err
}

// Retry processes a failed capture again from its kept file ("Yeniden
// dene"). A document is tried without a task (the engagement's only open
// request when autoLink). The answer may be failed again.
func (s *Service) Retry(ctx context.Context, sc engagementctx.Scope, userID int64, id uuid.UUID, autoLink bool) (Capture, error) {
	cur, err := s.get(ctx, sc, id)
	if err != nil {
		return Capture{}, err
	}
	if !cur.CanRetry {
		return Capture{}, ErrNotRetryable
	}
	data, err := s.readFile(ctx, sc, id)
	if err != nil {
		return Capture{}, err
	}
	return s.reprocess(ctx, sc, sc, userID, id, cur.Target, inspect(cur.FileName, data), nil, autoLink)
}

// Move sends a capture to another taxpayer ("Başka mükellefe taşı"): the
// kept file is processed for the taxpayer of to as if it had been saved
// there, and the capture (same uuid) now belongs to it. Both engagements
// are resolved and checked by the caller.
func (s *Service) Move(ctx context.Context, from, to engagementctx.Scope, userID int64, id uuid.UUID, autoLink bool) (Capture, error) {
	if from.OrganizationID != to.OrganizationID {
		return Capture{}, ErrNotFound
	}
	if from.ID == to.ID {
		return Capture{}, fmt.Errorf("%w: the capture already belongs to this taxpayer", ErrInvalid)
	}
	cur, err := s.get(ctx, from, id)
	if err != nil {
		return Capture{}, err
	}
	if !cur.CanMove {
		return Capture{}, ErrNotMovable
	}
	if _, err := s.q.GetWhatsAppCaptureByFile(ctx, db.GetWhatsAppCaptureByFileParams{
		OrganizationID: to.OrganizationID, EngagementID: to.ID, Target: cur.Target, Sha256: cur.sha,
	}); err == nil {
		return Capture{}, ErrExistsThere
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return Capture{}, fmt.Errorf("whatsapp: find capture: %w", err)
	}
	data, err := s.readFile(ctx, from, id)
	if err != nil {
		return Capture{}, err
	}
	return s.reprocess(ctx, from, to, userID, id, cur.Target, inspect(cur.FileName, data), nil, autoLink)
}

// CaptureEngagement answers which engagement a capture belongs to today
// (for the office-wide move route). Rows of engagements the caller cannot
// see are not found.
func (s *Service) CaptureEngagement(ctx context.Context, organizationID int64, id uuid.UUID) (uuid.UUID, error) {
	eng, err := s.q.GetWhatsAppCaptureEngagement(ctx, db.GetWhatsAppCaptureEngagementParams{OrganizationID: organizationID, Uuid: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, ErrNotFound
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("whatsapp: capture engagement: %w", err)
	}
	return eng, nil
}

// MarkHandled takes a capture out of the inbox ("İşlendi"): the office
// filed the document or entered it by hand.
func (s *Service) MarkHandled(ctx context.Context, sc engagementctx.Scope, userID int64, id uuid.UUID) (Capture, error) {
	cur, err := s.get(ctx, sc, id)
	if err != nil {
		return Capture{}, err
	}
	if !cur.NeedsAttention {
		return Capture{}, ErrNotPending
	}
	n, err := s.q.MarkWhatsAppCaptureHandled(ctx, db.MarkWhatsAppCaptureHandledParams{
		OrganizationID: sc.OrganizationID, EngagementID: sc.ID, Uuid: id,
		UserID: pgtype.Int8{Int64: userID, Valid: userID > 0},
	})
	if err != nil {
		return Capture{}, fmt.Errorf("whatsapp: mark handled: %w", err)
	}
	if n == 0 {
		return Capture{}, ErrNotPending
	}
	return s.get(ctx, sc, id)
}

func pgUUID(id *uuid.UUID) pgtype.UUID {
	if id == nil || *id == uuid.Nil {
		return pgtype.UUID{}
	}
	return pgtype.UUID{Bytes: *id, Valid: true}
}

func pgText(s string) pgtype.Text {
	return pgtype.Text{String: s, Valid: s != ""}
}

func pgDate(t *time.Time) pgtype.Date {
	if t == nil {
		return pgtype.Date{}
	}
	return pgtype.Date{Time: *t, Valid: true}
}

func textPtr(t pgtype.Text) *string {
	if !t.Valid {
		return nil
	}
	v := t.String
	return &v
}
