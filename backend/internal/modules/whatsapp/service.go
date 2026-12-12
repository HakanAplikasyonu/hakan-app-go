package whatsapp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"path"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking/statement"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/doctasks"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/foreigninvoices"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/officedash"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/extract"
	receiptsusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/usecase"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/storage"
)

// Capture targets (the extension's three buttons).
const (
	TargetExpense  = "expense"  // Gider olarak kaydet → receipt capture
	TargetIncome   = "income"   // Z raporu olarak kaydet → receipt capture (Z raporu)
	TargetDocument = "document" // Belge olarak kaydet → document task / attachment
	// TargetForeignInvoice: Yabancı fatura olarak kaydet → draft foreign
	// service invoice (#780 KDV2 A2).
	TargetForeignInvoice = "foreign_invoice"
	// TargetBankStatement: Banka ekstresi olarak kaydet → the office's bank
	// statement import (PDF, Excel, CSV; #780). No capture row is kept: the
	// import itself is the record (undo: DELETE .../bank-statements/{importId}).
	TargetBankStatement = "bank_statement"
)

// MaxFileBytes caps one file (documents; receipts keep their own 10 MB cap).
const MaxFileBytes = doctasks.MaxUploadBytes

var (
	// ErrInvalid: bad input.
	ErrInvalid = errors.New("whatsapp: invalid input")
	// ErrNotFound: no such link / capture in the office.
	ErrNotFound = errors.New("whatsapp: not found")
	// ErrLinkedElsewhere: the chat is linked to a taxpayer the caller cannot see.
	ErrLinkedElsewhere = errors.New("whatsapp: chat is linked to another taxpayer")

	groupRe = regexp.MustCompile(`^[0-9A-Za-z-]{6,64}$`)
	digitRe = regexp.MustCompile(`^[0-9]{6,20}$`)
)

// NormalizeChatKey turns a WhatsApp chat id into the stored key: a contact
// ("905551112233@c.us", "+90 555 111 22 33") → digits, a group
// ("1203...@g.us") → "g:<id>", a hidden-number contact ("...@lid") →
// "l:<id>". ok is false for anything else.
func NormalizeChatKey(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", false
	}
	lower := strings.ToLower(s)
	for _, p := range []struct{ suffix, prefix string }{{"@g.us", "g:"}, {"@lid", "l:"}} {
		if strings.HasSuffix(lower, p.suffix) {
			id := s[:len(s)-len(p.suffix)]
			if !groupRe.MatchString(id) {
				return "", false
			}
			return p.prefix + id, true
		}
	}
	if strings.HasPrefix(s, "g:") || strings.HasPrefix(s, "l:") {
		if !groupRe.MatchString(s[2:]) {
			return "", false
		}
		return s, true
	}
	for _, suffix := range []string{"@c.us", "@s.whatsapp.net"} {
		if strings.HasSuffix(lower, suffix) {
			s = s[:len(s)-len(suffix)]
			break
		}
	}
	digits := strings.Map(func(r rune) rune {
		switch {
		case r >= '0' && r <= '9':
			return r
		case r == '+' || r == ' ' || r == '-' || r == '(' || r == ')':
			return -1
		}
		return 'x'
	}, s)
	if !digitRe.MatchString(digits) {
		return "", false
	}
	return digits, true
}

// ReceiptCapturer is the receipts use case subset. The photo is stored and
// read in the background (#780): the capture answers at once with
// receipt_status "processing", which becomes draft, duplicate or failed.
type ReceiptCapturer interface {
	CaptureKeyedAsync(ctx context.Context, sc engagementctx.Scope, userID int64, fileName string, data []byte, kindHint, clientKey string) (receiptsusecase.View, error)
}

// TaskUploader is the doctasks subset.
type TaskUploader interface {
	OfficeUpload(ctx context.Context, scope engagementctx.Scope, taskID uuid.UUID, userID int64, fileName string, data []byte) (doctasks.UploadResult, error)
	// OpenRequests: the engagement's open document requests (#571).
	OpenRequests(ctx context.Context, scope engagementctx.Scope) ([]doctasks.Task, error)
}

// ForeignIntake is the foreign invoice intake subset (#780 A2).
type ForeignIntake interface {
	Submit(ctx context.Context, sub foreigninvoices.Subject, taxpayerID int64, f foreigninvoices.IntakeInput) (foreigninvoices.IntakeResult, error)
}

// StatementImporter is the bank statement import of the panel (#780):
// Intake imports a trusted statement at once and keeps the rest waiting for
// the office (#1167).
type StatementImporter interface {
	Intake(ctx context.Context, req statement.IntakeRequest) (statement.IntakeResult, error)
}

// StatementError wraps an error of the statement import; the handler answers
// it like the panel's statement upload does.
type StatementError struct{ Err error }

func (e *StatementError) Error() string { return e.Err.Error() }
func (e *StatementError) Unwrap() error { return e.Err }

// ObjectStore is the storage subset.
type ObjectStore interface {
	Upload(ctx context.Context, file storage.File, path string) error
	Download(ctx context.Context, path string) (io.ReadCloser, int64, error)
}

// Service is the extension's data side.
type Service struct {
	q          *db.Queries
	receipts   ReceiptCapturer
	tasks      TaskUploader
	store      ObjectStore
	foreign    ForeignIntake
	stmts      StatementImporter
	arrived    statement.ArrivalCloser
	bankFollow BankFollowUp
	log        *slog.Logger
}

// WithStatements enables the "Banka ekstresi" target. arrived (may be nil)
// closes the statement requests the file answers, as the panel's upload does.
func (s *Service) WithStatements(im StatementImporter, arrived statement.ArrivalCloser) *Service {
	s.stmts, s.arrived = im, arrived
	return s
}

// BankFollowUp runs invoice matching and account suggestions after a
// statement arrives (banking/followup).
type BankFollowUp interface {
	AfterImport(ctx context.Context, scope engagementctx.Scope, periods []string)
}

// WithBankFollowUp matches the imported movements and suggests their
// accounts, as the panel upload does (#780).
func (s *Service) WithBankFollowUp(f BankFollowUp) *Service {
	s.bankFollow = f
	return s
}

// WithForeignInvoices enables the "Yabancı hizmet faturası" target.
func (s *Service) WithForeignInvoices(f ForeignIntake) *Service {
	s.foreign = f
	return s
}

// New builds the service. receipts, tasks and store may be nil (the matching
// targets then fail).
func New(pool database.Pool, receipts ReceiptCapturer, tasks TaskUploader, store ObjectStore, log *slog.Logger) *Service {
	if log == nil {
		log = slog.Default()
	}
	var q *db.Queries
	if pool != nil {
		q = database.QueriesFor(pool)
	}
	return &Service{q: q, receipts: receipts, tasks: tasks, store: store, log: log}
}

// Taxpayer is a taxpayer the chat can be linked to.
type Taxpayer struct {
	EngagementUUID uuid.UUID `json:"engagement_uuid"`
	TaxpayerUUID   uuid.UUID `json:"taxpayer_uuid"`
	Title          string    `json:"title"`
	TaxID          string    `json:"tax_id"`
}

// ChatLink is a remembered chat → taxpayer mapping.
type ChatLink struct {
	UUID      uuid.UUID `json:"uuid"`
	ChatKey   string    `json:"chat_key"`
	Label     string    `json:"label"`
	Taxpayer  Taxpayer  `json:"taxpayer"`
	UpdatedAt time.Time `json:"updated_at"`
}

// ChatLookup answers "which taxpayer is this chat?": the link, or (first
// time) taxpayers with a WhatsApp-enabled phone equal to the chat number
// (taxpayer_phones, #1145).
//
// Ambiguous is true when the number belongs to more than one taxpayer of the
// office (also ones the caller cannot see): the extension must not pick one
// by itself and opens the picker instead.
type ChatLookup struct {
	ChatKey     string     `json:"chat_key"`
	Link        *ChatLink  `json:"link"`
	Suggestions []Taxpayer `json:"suggestions"`
	Ambiguous   bool       `json:"ambiguous"`
}

// ChatPhoneE164 turns a person chat key (digits) into the E.164 number the
// phone list stores: a full international number ("905550000001") gets a
// "+"; a national one ("05550000001", "5550000001") is read as Turkish.
// Group and LID keys have no number.
func ChatPhoneE164(key string) (string, bool) {
	if !digitRe.MatchString(key) || len(key) < 10 {
		return "", false
	}
	if len(key) == 10 || strings.HasPrefix(key, "0") {
		return officedash.NormalizePhoneE164(key)
	}
	return officedash.NormalizePhoneE164("+" + key)
}

// LookupChat finds the link of a chat.
func (s *Service) LookupChat(ctx context.Context, organizationID int64, rawKey string) (ChatLookup, error) {
	key, ok := NormalizeChatKey(rawKey)
	if !ok {
		return ChatLookup{}, fmt.Errorf("%w: chat_key", ErrInvalid)
	}
	out := ChatLookup{ChatKey: key, Suggestions: []Taxpayer{}}
	row, err := s.q.GetWhatsAppChatLink(ctx, db.GetWhatsAppChatLinkParams{OrganizationID: organizationID, ChatKey: key})
	switch {
	case err == nil:
		out.Link = &ChatLink{
			UUID: row.Uuid, ChatKey: row.ChatKey, Label: row.Label, UpdatedAt: row.UpdatedAt.Time,
			Taxpayer: Taxpayer{EngagementUUID: row.EngagementUuid, TaxpayerUUID: row.TaxpayerUuid, Title: row.TaxpayerTitle, TaxID: row.TaxID},
		}
		return out, nil
	case !errors.Is(err, pgx.ErrNoRows):
		return ChatLookup{}, fmt.Errorf("whatsapp: lookup: %w", err)
	}
	number, ok := ChatPhoneE164(key)
	if !ok {
		return out, nil
	}
	sugg, err := s.q.SuggestWhatsAppTaxpayers(ctx, db.SuggestWhatsAppTaxpayersParams{OrganizationID: organizationID, Number: number})
	if err != nil {
		return ChatLookup{}, fmt.Errorf("whatsapp: suggest: %w", err)
	}
	for _, r := range sugg {
		out.Suggestions = append(out.Suggestions, Taxpayer{EngagementUUID: r.EngagementUuid, TaxpayerUUID: r.TaxpayerUuid, Title: r.TaxpayerTitle, TaxID: r.TaxID})
	}
	owners, err := s.q.CountWhatsAppPhoneTaxpayers(ctx, db.CountWhatsAppPhoneTaxpayersParams{OrganizationID: organizationID, Number: number})
	if err != nil {
		return ChatLookup{}, fmt.Errorf("whatsapp: count phone owners: %w", err)
	}
	out.Ambiguous = Ambiguous(len(out.Suggestions), owners)
	return out, nil
}

// Ambiguous reports whether a chat number cannot be matched to one taxpayer
// by itself: more than one taxpayer of the office has it, whether or not the
// caller sees them all (visible = suggestions, owners = office-wide count).
func Ambiguous(visible int, owners int64) bool {
	return visible > 1 || owners > 1
}

// LinkInput is PUT /v1/tenant/whatsapp/chat-links.
type LinkInput struct {
	ChatKey        string    `json:"chat_key"`
	EngagementUUID uuid.UUID `json:"engagement_uuid"`
	Label          string    `json:"label"`
}

// SetLink remembers (or moves) a chat's taxpayer. sc is the engagement the
// caller resolved (RequireEngagement semantics are applied by the handler).
func (s *Service) SetLink(ctx context.Context, sc engagementctx.Scope, userID int64, in LinkInput) (ChatLookup, error) {
	key, ok := NormalizeChatKey(in.ChatKey)
	if !ok {
		return ChatLookup{}, fmt.Errorf("%w: chat_key", ErrInvalid)
	}
	label := cleanLabel(in.Label)
	_, err := s.q.UpsertWhatsAppChatLink(ctx, db.UpsertWhatsAppChatLinkParams{
		OrganizationID: sc.OrganizationID, EngagementID: sc.ID, ChatKey: key, Label: label,
		UserID: pgtype.Int8{Int64: userID, Valid: userID > 0},
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "42501" {
		// The existing link points at an engagement this caller cannot see.
		return ChatLookup{}, ErrLinkedElsewhere
	}
	if err != nil {
		return ChatLookup{}, fmt.Errorf("whatsapp: link: %w", err)
	}
	return s.LookupChat(ctx, sc.OrganizationID, key)
}

// ListLinks returns the office's links, newest first.
func (s *Service) ListLinks(ctx context.Context, organizationID int64, limit, offset int32) ([]ChatLink, int64, error) {
	rows, err := s.q.ListWhatsAppChatLinks(ctx, db.ListWhatsAppChatLinksParams{OrganizationID: organizationID, Lim: limit, Off: offset})
	if err != nil {
		return nil, 0, fmt.Errorf("whatsapp: list links: %w", err)
	}
	out := make([]ChatLink, 0, len(rows))
	var total int64
	for _, r := range rows {
		total = r.Total
		out = append(out, ChatLink{
			UUID: r.Uuid, ChatKey: r.ChatKey, Label: r.Label, UpdatedAt: r.UpdatedAt.Time,
			Taxpayer: Taxpayer{EngagementUUID: r.EngagementUuid, TaxpayerUUID: r.TaxpayerUuid, Title: r.TaxpayerTitle, TaxID: r.TaxID},
		})
	}
	return out, total, nil
}

// DeleteLink forgets a chat's taxpayer.
func (s *Service) DeleteLink(ctx context.Context, organizationID int64, id uuid.UUID) error {
	n, err := s.q.DeleteWhatsAppChatLink(ctx, db.DeleteWhatsAppChatLinkParams{OrganizationID: organizationID, Uuid: id})
	if err != nil {
		return fmt.Errorf("whatsapp: delete link: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// CaptureInput is one clicked file.
type CaptureInput struct {
	Target   string
	ChatKey  string
	FileName string
	Data     []byte
	// TaskUUID (document only): the open document task the file answers.
	TaskUUID *uuid.UUID
	// AutoLink (document without TaskUUID, #571): the caller may answer
	// document tasks, so a document saved without a task is tied to the
	// engagement's open request when there is exactly one.
	AutoLink bool
	// CashBoxUUID (bank_statement only): the taxpayer's bank account, used
	// when the file names no account (like cash_box_uuid of the panel).
	CashBoxUUID *uuid.UUID
}

// Capture is the API view of an extension upload.
type Capture struct {
	UUID          uuid.UUID  `json:"uuid"`
	Target        string     `json:"target"`
	FileName      string     `json:"file_name"`
	ContentType   string     `json:"content_type"`
	SizeBytes     int64      `json:"size_bytes"`
	Taxpayer      Taxpayer   `json:"taxpayer"`
	CreatedByName string     `json:"created_by_name"`
	ReceiptUUID   *uuid.UUID `json:"receipt_uuid"`
	ReceiptStatus *string    `json:"receipt_status"`
	TaskUUID      *uuid.UUID `json:"task_uuid"`
	TaskTitle     *string    `json:"task_title"`
	// HasFile: the file is kept (the document, the receipt's photo or a
	// failed capture's file) and can be downloaded
	// (GET .../whatsapp/captures/{captureUuid}/file).
	HasFile   bool      `json:"has_file"`
	CreatedAt time.Time `json:"created_at"`
	// Status: saved, failed (kept, not processed: ErrorCode says why) or
	// manual (kept, to be entered by hand, e.g. a HEIC receipt photo).
	Status    string  `json:"status"`
	ErrorCode *string `json:"error_code"`
	// ErrorKey names the panel's message (office.whatsapp.error_<key>).
	ErrorKey *string `json:"error_key"`
	Attempts int     `json:"attempts"`
	// NeedsAttention: waits in the office's inbox (a document that answers
	// no task, a failed or a manual capture) until handled.
	NeedsAttention bool       `json:"needs_attention"`
	HandledAt      *time.Time `json:"handled_at"`
	// CanRetry: a failed capture is processed again from the kept file.
	CanRetry bool `json:"can_retry"`
	// CanMove: the capture made nothing that stays with its taxpayer yet, so
	// it can be moved to another taxpayer.
	CanMove bool `json:"can_move"`
	// Replayed: the same file was already saved to the same target.
	Replayed bool `json:"replayed"`
	// AutoLinked: the document was saved without a task and tied to the
	// engagement's only open document request (#571). Only on the answer
	// of the save.
	AutoLinked bool `json:"auto_linked"`
	// OpenRequests: how many open document requests the engagement had when
	// a document was saved without a task; with 2 or more nothing is tied
	// and the office chooses (#571). Only on the answer of the save.
	OpenRequests int `json:"open_requests"`
	// BankStatement: what the statement import did (bank_statement only).
	BankStatement *BankStatementResult `json:"bank_statement"`

	sha string // the file's SHA-256 (not in the API view)
}

// BankStatementResult sums up a statement saved from WhatsApp.
type BankStatementResult struct {
	// Status (#1167): imported, pending (waits on the Banka page,
	// "kontrol bekliyor"; nothing written) or replayed (the same file came
	// before; nothing done).
	Status string `json:"status"`
	// ReviewUUID: the photo / scanned statement's record (pending or
	// imported); null for a text file imported directly.
	ReviewUUID *uuid.UUID `json:"review_uuid"`
	// Reason of a waiting statement: BALANCE_BREAK, NO_BALANCE, ROW_ERRORS
	// or NO_ACCOUNT.
	Reason string `json:"reason"`
	// Waiting: the statement waits for the office (pending, or replayed
	// while it waits).
	Waiting bool `json:"waiting"`
	// Pages: the pages read (photo / scanned statement).
	Pages int `json:"pages"`
	// Message: the short Turkish status ("Ekstre alındı, 3 hareket
	// aktarıldı" / "Ekstre alındı, kontrol bekliyor").
	Message  string    `json:"message"`
	ImportID uuid.UUID `json:"import_id"`
	Format   string    `json:"format"`
	BankID   string    `json:"bank_id"`
	Accounts int       `json:"accounts"`
	Lines    int       `json:"lines"`
	// Inserted: new movements; Merged and Skipped were already there
	// (the same file sent again imports nothing).
	Inserted           int  `json:"inserted"`
	Merged             int  `json:"merged"`
	Skipped            int  `json:"skipped"`
	PossibleDuplicates int  `json:"possible_duplicates"`
	Gaps               bool `json:"gaps"`
	// Held: new movements of a locked period, waiting in change requests
	// for the office (#1130).
	Held int `json:"held"`
}

// Capture saves one file the user clicked in WhatsApp Web. The same file
// sent again to the same target answers the first capture (Replayed); one
// whose processing failed is tried again with the new upload.
//
// No file is lost (#780 audit 55-57): when the processing fails (AI off,
// task closed, unreadable file, …) the file is kept and the capture is
// recorded with status "failed" and an error code; a HEIC photo for gider /
// gelir is kept with status "manual" (entered by hand). Both, and a
// document that answers no task, wait in the office's inbox.
func (s *Service) Capture(ctx context.Context, sc engagementctx.Scope, userID int64, in CaptureInput) (Capture, error) {
	switch in.Target {
	case TargetExpense, TargetIncome, TargetDocument, TargetForeignInvoice, TargetBankStatement:
	default:
		return Capture{}, fmt.Errorf("%w: target must be expense, income, document, foreign_invoice or bank_statement", ErrInvalid)
	}
	if len(in.Data) == 0 || len(in.Data) > MaxFileBytes {
		return Capture{}, fmt.Errorf("%w: file must be 1 byte to %d MB", ErrInvalid, MaxFileBytes>>20)
	}
	if in.CashBoxUUID != nil && in.Target != TargetBankStatement {
		return Capture{}, fmt.Errorf("%w: cash_box_uuid is only for bank statements", ErrInvalid)
	}
	if in.Target == TargetBankStatement {
		return s.captureStatement(ctx, sc, userID, in)
	}
	var chat pgtype.Text
	if strings.TrimSpace(in.ChatKey) != "" {
		key, ok := NormalizeChatKey(in.ChatKey)
		if !ok {
			return Capture{}, fmt.Errorf("%w: chat_key", ErrInvalid)
		}
		chat = pgtype.Text{String: key, Valid: true}
	}
	if in.TaskUUID != nil && in.Target != TargetDocument {
		return Capture{}, fmt.Errorf("%w: task_uuid is only for documents", ErrInvalid)
	}
	f := inspect(in.FileName, in.Data)

	if prev, err := s.q.GetWhatsAppCaptureByFile(ctx, db.GetWhatsAppCaptureByFileParams{
		OrganizationID: sc.OrganizationID, EngagementID: sc.ID, Target: in.Target, Sha256: f.sha,
	}); err == nil {
		if prev.Status == StatusFailed {
			// Sent again after a failure: this click is the retry.
			return s.reprocess(ctx, sc, sc, userID, prev.Uuid, in.Target, f, in.TaskUUID, in.AutoLink)
		}
		v, err := s.get(ctx, sc, prev.Uuid)
		v.Replayed = true
		return v, err
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return Capture{}, fmt.Errorf("whatsapp: find capture: %w", err)
	}

	out, err := s.run(ctx, sc, userID, in.Target, f, in.TaskUUID, in.AutoLink)
	if err != nil {
		return Capture{}, err
	}
	id, err := s.q.InsertWhatsAppCapture(ctx, db.InsertWhatsAppCaptureParams{
		OrganizationID: sc.OrganizationID, EngagementID: sc.ID, TaxpayerID: sc.TaxpayerID, Target: in.Target,
		ChatKey: chat, FileName: f.name, ContentType: f.contentType, SizeBytes: int64(len(f.data)), Sha256: f.sha,
		CreatedBy:      pgtype.Int8{Int64: userID, Valid: userID > 0},
		AttachmentUuid: pgUUID(out.attachment), ReceiptUuid: pgUUID(out.receipt), TaskUuid: pgUUID(out.task),
		Status: out.status, ErrorCode: pgText(out.errCode), ErrorKey: pgText(out.errKey),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		// A concurrent request saved the same file first.
		prev, err := s.q.GetWhatsAppCaptureByFile(ctx, db.GetWhatsAppCaptureByFileParams{
			OrganizationID: sc.OrganizationID, EngagementID: sc.ID, Target: in.Target, Sha256: f.sha,
		})
		if err != nil {
			return Capture{}, fmt.Errorf("whatsapp: capture: %w", err)
		}
		v, err := s.get(ctx, sc, prev.Uuid)
		v.Replayed = true
		return v, err
	}
	if err != nil {
		return Capture{}, fmt.Errorf("whatsapp: capture: %w", err)
	}
	s.log.Info("whatsapp_capture", "organization_id", sc.OrganizationID, "engagement", sc.UUID, "target", in.Target,
		"size", len(f.data), "status", out.status, "error_code", out.errCode, "auto_linked", out.autoLinked)
	v, err := s.get(ctx, sc, id)
	v.AutoLinked, v.OpenRequests = out.autoLinked, out.openRequests
	return v, err
}

// process turns the file into its record: a receipt capture, a document
// task upload or a stored document, a foreign invoice draft. An error means
// nothing usable was made; run records it.
func (s *Service) process(ctx context.Context, sc engagementctx.Scope, userID int64, target string, f file, taskID *uuid.UUID, autoLink bool) (outcome, error) {
	if !f.known {
		return outcome{}, errUnsupportedFile
	}
	out := outcome{status: StatusSaved}
	switch target {
	case TargetExpense, TargetIncome:
		if f.contentType == "image/heic" {
			// No HEIC decoder on the server: the photo is kept and entered
			// by hand (never refused, never dropped).
			att, err := s.storeAttachment(ctx, sc.TaxpayerID, f)
			if err != nil {
				return outcome{}, err
			}
			return outcome{status: StatusManual, errCode: CodeNeedsManualEntry, errKey: "heic_manual", attachment: &att}, nil
		}
		if s.receipts == nil {
			return outcome{}, fmt.Errorf("%w: receipt capture", errNotConfigured)
		}
		hint := ""
		if target == TargetIncome {
			hint = extract.KindZReport
		}
		// A PDF goes through the same read as a photo (receipts accept PDF).
		v, err := s.receipts.CaptureKeyedAsync(ctx, sc, userID, f.name, f.data, hint, "whatsapp:"+target+":"+f.sha)
		if err != nil {
			return outcome{}, err
		}
		out.receipt = &v.UUID
	case TargetDocument:
		if taskID != nil {
			if s.tasks == nil {
				return outcome{}, fmt.Errorf("%w: document tasks", errNotConfigured)
			}
			res, err := s.tasks.OfficeUpload(ctx, sc, *taskID, userID, f.name, f.data)
			if err != nil {
				return outcome{}, err
			}
			out.task, out.attachment = taskID, &res.Upload.AttachmentUUID
			return out, nil
		}
		// No task named (#571): when the engagement waits for exactly one
		// document, this is it. With several open requests nothing is
		// guessed; the document is kept and waits in the inbox.
		if autoLink && s.tasks != nil {
			open, err := s.tasks.OpenRequests(ctx, sc)
			if err != nil {
				return outcome{}, fmt.Errorf("whatsapp: open requests: %w", err)
			}
			out.openRequests = len(open)
			if len(open) == 1 {
				res, err := s.tasks.OfficeUpload(ctx, sc, open[0].UUID, userID, f.name, f.data)
				if err != nil {
					return outcome{}, err
				}
				id := open[0].UUID
				out.task, out.attachment, out.autoLinked = &id, &res.Upload.AttachmentUUID, true
				return out, nil
			}
		}
		att, err := s.storeAttachment(ctx, sc.TaxpayerID, f)
		if err != nil {
			return outcome{}, err
		}
		out.attachment = &att
	case TargetForeignInvoice:
		// The intake keeps the file in the same attachments store and opens
		// a draft the office checks and confirms.
		if s.foreign == nil {
			return outcome{}, fmt.Errorf("%w: foreign invoices", errNotConfigured)
		}
		res, err := s.foreign.Submit(ctx, foreigninvoices.Subject{OrganizationID: sc.OrganizationID, EngagementID: sc.ID}, sc.TaxpayerID,
			foreigninvoices.IntakeInput{Source: foreigninvoices.SourceWhatsApp, FileName: f.name, Data: f.data, UserID: userID})
		if err != nil {
			return outcome{}, err
		}
		out.attachment = res.Item.SourceUUID
	default:
		return outcome{}, fmt.Errorf("%w: target", ErrInvalid)
	}
	return out, nil
}

// captureStatement feeds the file into the panel's statement import: the
// same parsers, the office's saved layouts and the same account matching.
// An unknown layout is refused (STATEMENT_LAYOUT_UNKNOWN); the office then
// imports it from the panel, where the columns are mapped once.
//
// A photo or a scanned PDF (#1167) is read and checked like the panel's
// review step: when every balance adds up and the account is found it is
// imported at once; else nothing is written and it waits on the Banka page
// ("kontrol bekliyor"). Photos of the same chat sent one after the other
// are the pages of one statement, in arrival order.
func (s *Service) captureStatement(ctx context.Context, sc engagementctx.Scope, userID int64, in CaptureInput) (Capture, error) {
	if s.stmts == nil {
		return Capture{}, errors.New("whatsapp: bank statements are not configured")
	}
	if in.TaskUUID != nil {
		return Capture{}, fmt.Errorf("%w: task_uuid is only for documents", ErrInvalid)
	}
	if strings.TrimSpace(in.ChatKey) != "" {
		if _, ok := NormalizeChatKey(in.ChatKey); !ok {
			return Capture{}, fmt.Errorf("%w: chat_key", ErrInvalid)
		}
	}
	chat := ""
	if strings.TrimSpace(in.ChatKey) != "" {
		chat, _ = NormalizeChatKey(in.ChatKey)
	}
	if ct, _, _, ok := sniff(in.Data); ok && ct == "image/heic" {
		// HEIC: the panel converts it in the browser; here it cannot be read.
		return Capture{}, fmt.Errorf("%w: a statement photo must be JPEG, PNG or WebP", ErrInvalid)
	}
	name := cleanName(in.FileName, "")
	req := statement.IntakeRequest{Request: statement.Request{
		TaxpayerID: sc.TaxpayerID, OrganizationID: sc.OrganizationID, EngagementID: sc.ID,
		FileName: name, Data: in.Data,
	}, Source: statement.SourceWhatsApp, ChatKey: chat, UserID: userID}
	if in.CashBoxUUID != nil {
		box, err := s.q.GetCashBoxByUUID(ctx, db.GetCashBoxByUUIDParams{TaxpayerID: sc.TaxpayerID, Uuid: *in.CashBoxUUID})
		if errors.Is(err, pgx.ErrNoRows) {
			return Capture{}, fmt.Errorf("%w: cash box", ErrNotFound)
		}
		if err != nil {
			return Capture{}, fmt.Errorf("whatsapp: cash box: %w", err)
		}
		req.CashBoxID = box.ID
	}
	got, err := s.stmts.Intake(ctx, req)
	if err != nil {
		return Capture{}, &StatementError{Err: err}
	}
	who := Taxpayer{EngagementUUID: sc.UUID, TaxpayerUUID: sc.TaxpayerUUID}
	if s.q != nil {
		if tp, err := s.q.GetTaxpayerByID(ctx, sc.TaxpayerID); err == nil {
			who.Title, who.TaxID = tp.Title, tp.TaxID
		}
	}
	if got.Report == nil {
		// Waiting for the office, or the same file again: nothing written.
		res := reviewResult(got)
		s.log.Info("whatsapp_capture", "organization_id", sc.OrganizationID, "engagement", sc.UUID, "target", in.Target,
			"size", len(in.Data), "status", res.Status, "reason", res.Reason)
		var id uuid.UUID
		if got.Review != nil {
			id = got.Review.UUID
		}
		return Capture{
			UUID: id, Target: TargetBankStatement, FileName: name, ContentType: statementContentType(statement.FormatPhoto),
			SizeBytes: int64(len(in.Data)), Taxpayer: who, CreatedAt: time.Now().UTC(),
			Replayed: got.Status == statement.IntakeReplayed, BankStatement: res,
		}, nil
	}
	rep := *got.Report
	if s.arrived != nil {
		// Best effort, as in the panel: the import is kept either way.
		_ = database.BestEffort(ctx, "whatsapp_statement_close_requests", func(ctx context.Context) error {
			_, err := s.arrived.CloseArrived(ctx, sc)
			return err
		})
	}
	if s.bankFollow != nil {
		s.bankFollow.AfterImport(ctx, sc, statement.ImportPeriods(rep))
	}
	res := statementResult(rep)
	if got.Review != nil {
		id := got.Review.UUID
		res.ReviewUUID = &id
	}
	if res.replayed() {
		// Every movement was already there: the same statement again.
		res.Status = statement.IntakeReplayed
	}
	res.Message = statementMessage(res)
	s.log.Info("whatsapp_capture", "organization_id", sc.OrganizationID, "engagement", sc.UUID, "target", in.Target,
		"size", len(in.Data), "format", rep.Format, "inserted", res.Inserted)
	return Capture{
		UUID: rep.ImportID, Target: TargetBankStatement, FileName: name, ContentType: statementContentType(rep.Format),
		SizeBytes: int64(len(in.Data)), Taxpayer: who, CreatedAt: time.Now().UTC(),
		Replayed:      res.replayed(),
		BankStatement: res,
	}, nil
}

// statementResult sums the import report up over its account blocks.
func statementResult(rep statement.Report) *BankStatementResult {
	res := &BankStatementResult{Status: statement.IntakeImported, ImportID: rep.ImportID, Format: rep.Format, BankID: rep.BankID, Accounts: len(rep.Accounts)}
	for _, a := range rep.Accounts {
		res.Lines += a.Lines
		res.Inserted += a.Inserted
		res.Merged += a.Merged
		res.Skipped += a.Skipped
		res.PossibleDuplicates += a.PossibleDuplicates
		res.Held += a.Held
		res.Gaps = res.Gaps || len(a.Gaps) > 0
		if res.BankID == "" {
			res.BankID = a.BankID
		}
	}
	return res
}

// reviewResult: a statement that waits for the office, or the same file
// sent again (its first outcome).
func reviewResult(got statement.IntakeResult) *BankStatementResult {
	res := &BankStatementResult{Status: got.Status, Format: statement.FormatPhoto}
	if r := got.Review; r != nil {
		id := r.UUID
		res.ReviewUUID, res.Reason, res.Lines, res.Pages = &id, r.Reason, r.Lines, r.Pages
		if r.ImportID != nil {
			res.ImportID = *r.ImportID
		}
		// Sent again while it waits: still waiting.
		res.Waiting = r.Status == statement.ReviewPending
	}
	res.Message = statementMessage(res)
	return res
}

// statementMessage is the short Turkish status the extension shows (and
// the office may pass on to the sender).
func statementMessage(r *BankStatementResult) string {
	switch {
	case r.Status == statement.IntakePending || r.Waiting:
		return "Ekstre alındı, kontrol bekliyor"
	case r.Status == statement.IntakeReplayed:
		return "Ekstre daha önce alındı"
	}
	return fmt.Sprintf("Ekstre alındı, %d hareket aktarıldı", r.Inserted)
}

// replayed: every movement of the file was already there (sent again).
func (r *BankStatementResult) replayed() bool {
	return r.Inserted == 0 && r.Lines > 0 && r.Skipped+r.Merged >= r.Lines
}

func statementContentType(format string) string {
	switch format {
	case "pdf":
		return "application/pdf"
	case "excel":
		return "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	case "csv":
		return "text/csv"
	case statement.FormatPhoto:
		return "image/jpeg"
	}
	return "text/plain"
}

// ErrAlreadyLinked: the capture answers a task already, or is not a
// document kept here.
var ErrAlreadyLinked = errors.New("whatsapp: capture cannot be linked to a task")

// LinkTask ties a document that was saved without a task (or whose upload
// to a task failed) to an open document request afterwards (#571): the
// stored file becomes an upload of the task (the task is "submitted", the
// office sees the file on the request) and the capture names the task.
func (s *Service) LinkTask(ctx context.Context, sc engagementctx.Scope, userID int64, captureID, taskID uuid.UUID) (Capture, error) {
	if s.tasks == nil {
		return Capture{}, errors.New("whatsapp: document tasks are not configured")
	}
	cur, err := s.get(ctx, sc, captureID)
	if err != nil {
		return Capture{}, err
	}
	if cur.Target != TargetDocument || cur.TaskUUID != nil || !cur.HasFile {
		return Capture{}, ErrAlreadyLinked
	}
	data, err := s.readFile(ctx, sc, captureID)
	if err != nil {
		return Capture{}, err
	}
	// The task must be open (or submitted): OfficeUpload refuses a closed
	// one and a task of another engagement.
	if _, err := s.tasks.OfficeUpload(ctx, sc, taskID, userID, cur.FileName, data); err != nil {
		return Capture{}, err
	}
	n, err := s.q.LinkWhatsAppCaptureTask(ctx, db.LinkWhatsAppCaptureTaskParams{
		OrganizationID: sc.OrganizationID, EngagementID: sc.ID, Uuid: captureID, TaskUuid: taskID,
	})
	if err != nil {
		return Capture{}, fmt.Errorf("whatsapp: link task: %w", err)
	}
	if n == 0 {
		return Capture{}, ErrAlreadyLinked
	}
	return s.get(ctx, sc, captureID)
}

// storeAttachment keeps a file: content-addressed like the document task
// uploads (attachments/{taxpayer}/{sha}{ext}).
func (s *Service) storeAttachment(ctx context.Context, taxpayerID int64, f file) (uuid.UUID, error) {
	if s.store == nil {
		return uuid.Nil, fmt.Errorf("%w: storage", errNotConfigured)
	}
	key := fmt.Sprintf("attachments/%d/%s%s", taxpayerID, f.sha, f.ext)
	if err := s.store.Upload(ctx, storage.File{Body: bytes.NewReader(f.data), Size: int64(len(f.data)), Filename: f.name, ContentType: f.contentType}, key); err != nil {
		return uuid.Nil, fmt.Errorf("whatsapp: store file: %w", err)
	}
	att, err := s.q.UpsertAttachment(ctx, db.UpsertAttachmentParams{
		TaxpayerID: taxpayerID, Kind: f.kind, StorageKey: key, Sha256: f.sha, SizeBytes: int64(len(f.data)),
		ContentType: pgtype.Text{String: f.contentType, Valid: true},
		FileName:    pgtype.Text{String: f.name, Valid: true},
	})
	if err != nil {
		return uuid.Nil, fmt.Errorf("whatsapp: attachment: %w", err)
	}
	return att.Uuid, nil
}

func (s *Service) get(ctx context.Context, sc engagementctx.Scope, id uuid.UUID) (Capture, error) {
	r, err := s.q.GetWhatsAppCapture(ctx, db.GetWhatsAppCaptureParams{OrganizationID: sc.OrganizationID, EngagementID: sc.ID, Uuid: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return Capture{}, ErrNotFound
	}
	if err != nil {
		return Capture{}, fmt.Errorf("whatsapp: get capture: %w", err)
	}
	c := captureView(db.ListWhatsAppCapturesRow{
		Uuid: r.Uuid, Target: r.Target, FileName: r.FileName, ContentType: r.ContentType, SizeBytes: r.SizeBytes,
		CreatedAt: r.CreatedAt, Status: r.Status, ErrorCode: r.ErrorCode, ErrorKey: r.ErrorKey, Attempts: r.Attempts,
		HandledAt: r.HandledAt, EngagementUuid: r.EngagementUuid, TaxpayerUuid: r.TaxpayerUuid, TaxpayerTitle: r.TaxpayerTitle,
		CreatedByName: r.CreatedByName, ReceiptUuid: r.ReceiptUuid, ReceiptStatus: r.ReceiptStatus,
		TaskUuid: r.TaskUuid, TaskTitle: r.TaskTitle, HasFile: r.HasFile,
	})
	c.sha = r.Sha256
	return c, nil
}

// Filter narrows the capture list.
type Filter struct {
	Engagement *uuid.UUID
	Target     string
	// Status: saved, failed, manual, or attention (waits in the inbox).
	Status string
	// From / To: the day of the save (Europe/Istanbul), both inclusive.
	From, To *time.Time
	Limit    int32
	Offset   int32
}

// ListCaptures returns the office's extension uploads, newest first.
func (s *Service) ListCaptures(ctx context.Context, organizationID int64, f Filter) ([]Capture, int64, error) {
	switch f.Target {
	case "", TargetExpense, TargetIncome, TargetDocument, TargetForeignInvoice:
	default:
		return nil, 0, fmt.Errorf("%w: target", ErrInvalid)
	}
	switch f.Status {
	case "", StatusSaved, StatusFailed, StatusManual, StatusAttention:
	default:
		return nil, 0, fmt.Errorf("%w: status must be saved, failed, manual or attention", ErrInvalid)
	}
	if f.From != nil && f.To != nil && f.To.Before(*f.From) {
		return nil, 0, fmt.Errorf("%w: to is before from", ErrInvalid)
	}
	p := db.ListWhatsAppCapturesParams{OrganizationID: organizationID, Lim: f.Limit, Off: f.Offset,
		EngagementUuid: pgUUID(f.Engagement), Target: pgText(f.Target), Status: pgText(f.Status),
		DateFrom: pgDate(f.From), DateTo: pgDate(f.To)}
	rows, err := s.q.ListWhatsAppCaptures(ctx, p)
	if err != nil {
		return nil, 0, fmt.Errorf("whatsapp: list captures: %w", err)
	}
	out := make([]Capture, 0, len(rows))
	var total int64
	for _, r := range rows {
		total = r.Total
		out = append(out, captureView(r))
	}
	return out, total, nil
}

// File is a stored document to stream back.
type File struct {
	Body        io.ReadCloser
	Size        int64
	ContentType string
	Name        string
}

// CaptureFile opens the kept file of a capture.
func (s *Service) CaptureFile(ctx context.Context, sc engagementctx.Scope, id uuid.UUID) (File, error) {
	r, err := s.q.GetWhatsAppCaptureFile(ctx, db.GetWhatsAppCaptureFileParams{OrganizationID: sc.OrganizationID, EngagementID: sc.ID, Uuid: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return File{}, ErrNotFound
	}
	if err != nil {
		return File{}, fmt.Errorf("whatsapp: capture file: %w", err)
	}
	if s.store == nil {
		return File{}, errors.New("whatsapp: storage is not configured")
	}
	rc, size, err := s.store.Download(ctx, r.StorageKey)
	if err != nil {
		return File{}, fmt.Errorf("whatsapp: download: %w", err)
	}
	f := File{Body: rc, Size: size, ContentType: "application/octet-stream", Name: "belge"}
	if r.ContentType.Valid && r.ContentType.String != "" {
		f.ContentType = r.ContentType.String
	}
	if r.FileName.Valid && r.FileName.String != "" {
		f.Name = r.FileName.String
	}
	return f, nil
}

// readFile reads the kept file of a capture into memory.
func (s *Service) readFile(ctx context.Context, sc engagementctx.Scope, id uuid.UUID) ([]byte, error) {
	f, err := s.CaptureFile(ctx, sc, id)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(f.Body, MaxFileBytes+1))
	if err != nil {
		return nil, fmt.Errorf("whatsapp: read stored file: %w", err)
	}
	return data, nil
}

func captureView(r db.ListWhatsAppCapturesRow) Capture {
	c := Capture{
		UUID: r.Uuid, Target: r.Target, FileName: r.FileName, ContentType: r.ContentType, SizeBytes: r.SizeBytes,
		Taxpayer:      Taxpayer{EngagementUUID: r.EngagementUuid, TaxpayerUUID: r.TaxpayerUuid, Title: r.TaxpayerTitle},
		CreatedByName: r.CreatedByName, CreatedAt: r.CreatedAt.Time,
		HasFile: r.HasFile, Status: r.Status, Attempts: int(r.Attempts),
		ErrorCode: textPtr(r.ErrorCode), ErrorKey: textPtr(r.ErrorKey),
	}
	if c.Status == "" {
		c.Status = StatusSaved
	}
	if r.HandledAt.Valid {
		t := r.HandledAt.Time
		c.HandledAt = &t
	}
	if r.ReceiptUuid.Valid {
		id := uuid.UUID(r.ReceiptUuid.Bytes)
		c.ReceiptUUID = &id
	}
	c.ReceiptStatus = textPtr(r.ReceiptStatus)
	if r.TaskUuid.Valid {
		id := uuid.UUID(r.TaskUuid.Bytes)
		c.TaskUUID = &id
	}
	c.TaskTitle = textPtr(r.TaskTitle)
	c.NeedsAttention = NeedsAttention(c.Status, c.Target, c.TaskUUID != nil, c.HandledAt != nil)
	c.CanRetry = c.Status == StatusFailed && c.HasFile
	c.CanMove = Movable(c)
	return c
}

// NeedsAttention is the inbox rule (whatsapp_file items): not handled yet,
// and failed, manual, or a document that answers no task.
func NeedsAttention(status, target string, hasTask, handled bool) bool {
	if handled {
		return false
	}
	return status == StatusFailed || status == StatusManual || (target == TargetDocument && !hasTask)
}

// Movable reports whether a capture can go to another taxpayer: its file is
// kept and nothing it made stays with the old taxpayer (no task upload, no
// foreign invoice draft, no receipt still in play).
func Movable(c Capture) bool {
	if !c.HasFile || c.TaskUUID != nil {
		return false
	}
	if c.Status != StatusSaved {
		return true
	}
	switch c.Target {
	case TargetDocument:
		return true
	case TargetExpense, TargetIncome:
		if c.ReceiptUUID == nil || c.ReceiptStatus == nil {
			return false
		}
		switch *c.ReceiptStatus {
		case "failed", "rejected", "duplicate":
			return true
		}
	}
	return false
}

// file is an upload, sniffed.
type file struct {
	name, contentType, kind, ext, sha string
	data                              []byte
	// known: a photo (JPEG, PNG, WebP, HEIC) or a PDF. Anything else is
	// kept as a failed capture (UNSUPPORTED_FILE), never dropped.
	known bool
}

func inspect(name string, data []byte) file {
	sum := sha256.Sum256(data)
	f := file{data: data, sha: hex.EncodeToString(sum[:])}
	f.contentType, f.kind, f.ext, f.known = sniff(data)
	if !f.known {
		f.contentType, f.kind = "application/octet-stream", "source_file"
	}
	f.name = cleanName(name, f.ext)
	return f
}

// sniff accepts what WhatsApp sends as a photo or a document.
func sniff(data []byte) (contentType, kind, ext string, ok bool) {
	if len(data) >= 12 && string(data[4:8]) == "ftyp" {
		switch string(data[8:12]) {
		case "heic", "heix", "hevc", "heim", "heis", "mif1", "msf1":
			return "image/heic", "image", ".heic", true
		}
	}
	switch ct := http.DetectContentType(data); ct {
	case "application/pdf":
		return ct, "pdf", ".pdf", true
	case "image/jpeg":
		return ct, "image", ".jpg", true
	case "image/png":
		return ct, "image", ".png", true
	case "image/webp":
		return ct, "image", ".webp", true
	}
	return "", "", "", false
}

func cleanName(name, ext string) string {
	name = path.Base(strings.ReplaceAll(strings.TrimSpace(name), `\`, "/"))
	name = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, name)
	if name == "" || name == "." || name == "/" {
		name = "whatsapp"
	}
	if r := []rune(name); len(r) > 120 {
		name = string(r[:120])
	}
	if !strings.HasSuffix(strings.ToLower(name), ext) {
		name += ext
	}
	return name
}

func cleanLabel(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, strings.TrimSpace(s))
	if r := []rune(s); len(r) > 120 {
		s = string(r[:120])
	}
	return s
}
