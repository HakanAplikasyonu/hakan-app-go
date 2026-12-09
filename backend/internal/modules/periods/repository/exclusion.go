package repository

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	invoicerepo "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/repository"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/periods/usecase"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/engine"
)

// Change request kinds of an invoice left out of, or taken back into, the
// tax returns (#546) while its month is locked.
const (
	KindExclude = "exclude"
	KindInclude = "include"
)

// Reasons an invoice is left out of the returns (chk_invoices_exclusion).
const (
	ExclusionDuplicate     = "duplicate"
	ExclusionCancelled     = "cancelled_rejected_returned"
	ExclusionNotTaxpayer   = "not_this_taxpayer"
	ExclusionDeliveryError = "delivery_error"
	ExclusionOther         = "other"
)

const maxExclusionNote = 400

// Why an exclusion is refused.
var (
	ErrExclusionInvalid   = errors.New("periods: exclusion is not valid")
	ErrExclusionOriginal  = errors.New("periods: the original invoice cannot be used")
	ErrExclusionUnchanged = errors.New("periods: the invoice is already in that state")
	ErrInvoicePosted      = errors.New("periods: the invoice has a journal draft")
)

// exclusionWarningNote is the resolution note of the warnings an exclusion
// closes.
const exclusionWarningNote = "Fatura beyan dışı bırakıldı."

// Exclusion is one decision about an invoice and the returns.
type Exclusion struct {
	// Excluded false takes the invoice back into the returns; the other
	// fields are then empty.
	Excluded bool   `json:"excluded"`
	Reason   string `json:"reason,omitempty"`
	Note     string `json:"note,omitempty"`
	// DuplicateOf is the invoice that stays in the returns (duplicate only).
	DuplicateOf *uuid.UUID `json:"duplicate_of,omitempty"`
}

// Validate checks the decision without the database.
func (e Exclusion) Validate() error {
	if !e.Excluded {
		if e.Reason != "" || e.Note != "" || e.DuplicateOf != nil {
			return ErrExclusionInvalid
		}
		return nil
	}
	if utf8.RuneCountInString(e.Note) > maxExclusionNote || (e.Reason == ExclusionDuplicate) != (e.DuplicateOf != nil) {
		return ErrExclusionInvalid
	}
	switch e.Reason {
	case ExclusionDuplicate, ExclusionCancelled, ExclusionNotTaxpayer, ExclusionDeliveryError:
		return nil
	case ExclusionOther:
		if e.Note != "" {
			return nil
		}
	}
	return ErrExclusionInvalid
}

// ExclusionResult says whether the decision was written or held.
type ExclusionResult struct {
	// HeldPeriod is the locked month; the decision then waits as a change
	// request. Empty when it was written.
	HeldPeriod        string
	ChangeRequestUUID uuid.UUID
}

// SetInvoiceExclusion leaves the invoice out of the returns or takes it
// back, with its warnings, in one transaction. When the document month or
// the KDV deduction month is locked nothing is written: the decision
// becomes a change request, like new source content does.
func (p *Postgres) SetInvoiceExclusion(ctx context.Context, s usecase.Subject, inv db.Invoice, e Exclusion, userID int64) (ExclusionResult, error) {
	var out ExclusionResult
	if err := e.Validate(); err != nil {
		return out, err
	}
	err := p.inTx(ctx, func(tx pgx.Tx, q *db.Queries) error {
		original, err := checkExclusion(ctx, q, s, inv, e)
		if err != nil {
			return err
		}
		months := []string{inv.Period}
		if v := inv.VatDeductionPeriod; v.Valid && v.String != "" && v.String != inv.Period {
			months = append(months, v.String)
		}
		for _, m := range months {
			lock, err := Guard{}.Check(ctx, tx, s.TaxpayerID, m)
			if err != nil {
				return err
			}
			if lock != nil {
				out.HeldPeriod = lock.Period
				out.ChangeRequestUUID, err = openExclusionRequest(ctx, q, *lock, inv, e)
				return err
			}
		}
		return writeExclusion(ctx, q, s, inv.ID, e, original, userID)
	})
	return out, err
}

// checkExclusion refuses a decision that changes nothing, an invoice already
// booked in this office and a duplicate whose original is not in the returns
// itself (both would drop out).
func checkExclusion(ctx context.Context, q *db.Queries, s usecase.Subject, inv db.Invoice, e Exclusion) (pgtype.Int8, error) {
	if inv.ExcludedAt.Valid == e.Excluded {
		return pgtype.Int8{}, ErrExclusionUnchanged
	}
	if !e.Excluded {
		return pgtype.Int8{}, nil
	}
	_, err := q.GetInvoiceJournalLink(ctx, db.GetInvoiceJournalLinkParams{
		OrganizationID: s.OrganizationID, EngagementID: s.EngagementID, InvoiceID: inv.ID,
	})
	if err == nil {
		return pgtype.Int8{}, ErrInvoicePosted
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return pgtype.Int8{}, fmt.Errorf("periods: journal link: %w", err)
	}
	if e.DuplicateOf == nil {
		return pgtype.Int8{}, nil
	}
	o, err := q.GetEngagementInvoice(ctx, db.GetEngagementInvoiceParams{TaxpayerID: s.TaxpayerID, Uuid: *e.DuplicateOf, EngagementID: s.EngagementID})
	if errors.Is(err, pgx.ErrNoRows) {
		return pgtype.Int8{}, ErrExclusionOriginal
	}
	if err != nil {
		return pgtype.Int8{}, fmt.Errorf("periods: original invoice: %w", err)
	}
	if o.ID == inv.ID || o.ExcludedAt.Valid || o.StatusNormalized == "cancelled" || o.Direction != inv.Direction {
		return pgtype.Int8{}, ErrExclusionOriginal
	}
	return pgtype.Int8{Int64: o.ID, Valid: true}, nil
}

func writeExclusion(ctx context.Context, q *db.Queries, s usecase.Subject, invoiceID int64, e Exclusion, original pgtype.Int8, userID int64) error {
	var n int64
	var err error
	if e.Excluded {
		n, err = q.ExcludeInvoice(ctx, db.ExcludeInvoiceParams{
			ExcludedBy: optUser(userID), Reason: e.Reason, Note: text(e.Note), DuplicateOf: original,
			TaxpayerID: s.TaxpayerID, ID: invoiceID,
		})
		if err == nil && n > 0 {
			_, err = q.CloseInvoiceWarningsForExclusion(ctx, db.CloseInvoiceWarningsForExclusionParams{
				Note: exclusionWarningNote, TaxpayerID: s.TaxpayerID, InvoiceID: invoiceID,
				OrganizationID: s.OrganizationID, EngagementID: s.EngagementID,
			})
		}
	} else {
		// Reopening needs excluded_at, so it comes before clearing it.
		if _, err = q.ReopenInvoiceWarningsAfterExclusion(ctx, db.ReopenInvoiceWarningsAfterExclusionParams{
			TaxpayerID: s.TaxpayerID, InvoiceID: invoiceID, OrganizationID: s.OrganizationID, EngagementID: s.EngagementID,
		}); err == nil {
			n, err = q.IncludeInvoice(ctx, db.IncludeInvoiceParams{TaxpayerID: s.TaxpayerID, ID: invoiceID})
		}
	}
	if err != nil {
		return fmt.Errorf("periods: write exclusion: %w", err)
	}
	if n == 0 {
		return ErrExclusionUnchanged
	}
	return nil
}

func openExclusionRequest(ctx context.Context, q *db.Queries, lock ActiveLock, inv db.Invoice, e Exclusion) (uuid.UUID, error) {
	payload, err := json.Marshal(Payload{Exclusion: &e})
	if err != nil {
		return uuid.Nil, fmt.Errorf("periods: payload: %w", err)
	}
	sum := sha256.Sum256(payload)
	hash := pgtype.Text{String: hex.EncodeToString(sum[:]), Valid: true}
	id := pgtype.Int8{Int64: inv.ID, Valid: true}
	found, err := q.FindOpenChangeRequestByHash(ctx, db.FindOpenChangeRequestByHashParams{
		OrganizationID: lock.OrganizationID, EngagementID: lock.EngagementID, EntityType: EntityInvoice,
		EntityID: id, Period: lock.Period, NewHash: hash,
	})
	if err == nil {
		return found.Uuid, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, fmt.Errorf("periods: find change request: %w", err)
	}
	kind := KindInclude
	fields := map[string]FieldDelta{"excluded": {Old: !e.Excluded, New: e.Excluded}}
	if e.Excluded {
		kind = KindExclude
		fields["exclusion_reason"] = FieldDelta{New: e.Reason}
		if e.Note != "" {
			fields["exclusion_note"] = FieldDelta{New: e.Note}
		}
	}
	diff, err := json.Marshal(Diff{
		Kind: kind, Source: DiffSource{System: "office", CaptureMethod: "manual"}, Fields: fields,
		Summary: DiffSummary{
			InvoiceNumber: inv.InvoiceNumber, Direction: inv.Direction, Counterparty: inv.CustomerName.String,
			PayableAmount: invoicerepo.Dec(inv.PayableAmount).String(), Currency: inv.Currency,
		},
	})
	if err != nil {
		return uuid.Nil, fmt.Errorf("periods: diff: %w", err)
	}
	cr, err := q.InsertChangeRequest(ctx, db.InsertChangeRequestParams{
		OrganizationID: lock.OrganizationID, EngagementID: lock.EngagementID, TaxpayerID: lock.TaxpayerID,
		Period: lock.Period, EntityType: EntityInvoice, EntityID: id, OldHash: inv.ContentHash, NewHash: hash,
		Diff: diff, NewPayload: payload,
	})
	if err != nil {
		return uuid.Nil, fmt.Errorf("periods: insert change request: %w", err)
	}
	subject := engine.Subject{OrganizationID: lock.OrganizationID, EngagementID: lock.EngagementID, TaxpayerID: lock.TaxpayerID}
	return cr.Uuid, refreshWarning(ctx, q, subject, EntityInvoice, &inv.ID, lock.Period, cr.Uuid)
}

// applyExclusion writes a held decision; the lock stays. What was valid when
// it was asked may not be any more.
func applyExclusion(ctx context.Context, q *db.Queries, cr db.ChangeRequest, e Exclusion, userID int64) error {
	inv, err := q.GetInvoiceByID(ctx, db.GetInvoiceByIDParams{TaxpayerID: cr.TaxpayerID, ID: cr.EntityID.Int64})
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("%w: invoice is gone", usecase.ErrNotApplicable)
	}
	if err != nil {
		return fmt.Errorf("apply exclusion: %w", err)
	}
	s := usecase.Subject{OrganizationID: cr.OrganizationID, EngagementID: cr.EngagementID, TaxpayerID: cr.TaxpayerID}
	original, err := checkExclusion(ctx, q, s, inv, e)
	if err == nil {
		err = writeExclusion(ctx, q, s, inv.ID, e, original, userID)
	}
	if errors.Is(err, ErrExclusionUnchanged) || errors.Is(err, ErrExclusionOriginal) || errors.Is(err, ErrInvoicePosted) {
		return fmt.Errorf("%w: %v", usecase.ErrNotApplicable, err)
	}
	return err
}
