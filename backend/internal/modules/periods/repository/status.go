package repository

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	invoicerepo "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/repository"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/periods/usecase"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/engine"
)

// StatusChange is Payload.Status: the integrator's new status of an invoice
// (status_normalized: draft, active, cancelled; 30 §8).
type StatusChange struct {
	Status       string `json:"status_normalized"`
	SourceSystem string `json:"source_system,omitempty"`
}

// statusHash identifies a status change of one invoice: the same status
// arriving again reuses the open request (or, recurring, stays rejected).
func statusHash(status string) string {
	sum := sha256.Sum256([]byte("status_normalized:" + status))
	return hex.EncodeToString(sum[:])
}

// HoldStatus keeps a locked period unchanged when an integrator reports a
// new status for an invoice (#1130): the status of an invoice whose period
// is locked is not written; a change request carries it (LOCKED_PERIOD_CHANGE
// tells the office) and held is true. A status the office already rejected
// opens nothing (recurring guard) and is still held. held false: the period
// is open (or the status is already the invoice's); the caller writes it.
func (g Guard) HoldStatus(ctx context.Context, tx pgx.Tx, taxpayerID, invoiceID int64, status, sourceSystem string) (held bool, err error) {
	q := db.New(tx)
	inv, err := q.GetInvoiceByID(ctx, db.GetInvoiceByIDParams{TaxpayerID: taxpayerID, ID: invoiceID})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("periods: status invoice: %w", err)
	}
	if inv.StatusNormalized == status || inv.Period == "" {
		return false, nil
	}
	lock, err := g.Check(ctx, tx, taxpayerID, inv.Period)
	if err != nil || lock == nil {
		return false, err
	}
	if _, err := openStatusRequest(ctx, tx, *lock, inv, StatusChange{Status: status, SourceSystem: sourceSystem}, g.recurring); err != nil {
		return false, err
	}
	return true, nil
}

func openStatusRequest(ctx context.Context, tx pgx.Tx, lock ActiveLock, inv db.Invoice, c StatusChange, skipRejected bool) (uuid.UUID, error) {
	q := db.New(tx)
	id := inv.ID
	hash := pgtype.Text{String: statusHash(c.Status), Valid: true}
	if found, err := q.FindOpenChangeRequestByHash(ctx, db.FindOpenChangeRequestByHashParams{
		OrganizationID: lock.OrganizationID, EngagementID: lock.EngagementID, EntityType: EntityInvoice,
		EntityID: optInt8(&id), Period: lock.Period, NewHash: hash,
	}); err == nil {
		return found.Uuid, nil
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, fmt.Errorf("periods: find status change request: %w", err)
	}
	if skipRejected {
		if _, err := q.FindRejectedChangeRequestByHash(ctx, db.FindRejectedChangeRequestByHashParams{
			OrganizationID: lock.OrganizationID, EngagementID: lock.EngagementID, EntityType: EntityInvoice,
			EntityID: optInt8(&id), Period: lock.Period, NewHash: hash,
		}); err == nil {
			return uuid.Nil, nil
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, fmt.Errorf("periods: find rejected status change request: %w", err)
		}
	}
	payload, err := json.Marshal(Payload{Status: &c})
	if err != nil {
		return uuid.Nil, fmt.Errorf("periods: payload: %w", err)
	}
	source := c.SourceSystem
	if source == "" {
		source = inv.SourceSystem
	}
	diff, err := json.Marshal(Diff{
		Kind: KindUpdate, Source: DiffSource{System: source, CaptureMethod: "api"},
		Fields: map[string]FieldDelta{"status_normalized": {Old: inv.StatusNormalized, New: c.Status}},
		Summary: DiffSummary{InvoiceNumber: inv.InvoiceNumber, Direction: inv.Direction, Counterparty: inv.CustomerName.String,
			PayableAmount: invoicerepo.Dec(inv.PayableAmount).String(), Currency: inv.Currency},
	})
	if err != nil {
		return uuid.Nil, fmt.Errorf("periods: diff: %w", err)
	}
	cr, err := q.InsertChangeRequest(ctx, db.InsertChangeRequestParams{
		OrganizationID: lock.OrganizationID, EngagementID: lock.EngagementID, TaxpayerID: lock.TaxpayerID,
		Period: lock.Period, EntityType: EntityInvoice, EntityID: optInt8(&id),
		OldHash: inv.ContentHash, NewHash: hash, Diff: diff, NewPayload: payload,
	})
	if err != nil {
		return uuid.Nil, fmt.Errorf("periods: insert status change request: %w", err)
	}
	subject := engine.Subject{OrganizationID: lock.OrganizationID, EngagementID: lock.EngagementID, TaxpayerID: lock.TaxpayerID}
	if err := refreshWarning(ctx, q, subject, EntityInvoice, &id, lock.Period, cr.Uuid); err != nil {
		return uuid.Nil, err
	}
	return cr.Uuid, nil
}

// applyStatus writes the integrator status the office applied.
func applyStatus(ctx context.Context, q *db.Queries, cr db.ChangeRequest, c StatusChange, target string) error {
	if target != "" {
		return fmt.Errorf("%w: a status change is applied to its own period", usecase.ErrInvalid)
	}
	if !cr.EntityID.Valid {
		return fmt.Errorf("%w: status change without invoice", usecase.ErrInvalidPayload)
	}
	switch c.Status {
	case "draft", "active", "cancelled":
	default:
		return fmt.Errorf("%w: status %q", usecase.ErrInvalidPayload, c.Status)
	}
	if _, err := q.GetInvoiceByID(ctx, db.GetInvoiceByIDParams{TaxpayerID: cr.TaxpayerID, ID: cr.EntityID.Int64}); errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("%w: invoice is gone", usecase.ErrNotApplicable)
	} else if err != nil {
		return fmt.Errorf("apply status: %w", err)
	}
	if _, err := q.SetInvoiceStatusNormalized(ctx, db.SetInvoiceStatusNormalizedParams{
		TaxpayerID: cr.TaxpayerID, ID: cr.EntityID.Int64, StatusNormalized: c.Status,
	}); err != nil {
		return fmt.Errorf("apply status: %w", err)
	}
	return nil
}
