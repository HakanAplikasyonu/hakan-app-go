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
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/periods/usecase"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/catalog"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/engine"
)

// change_requests.entity_type of the records other than invoices that the
// automatic paths (source connections, Excel import) hold when their period
// is locked (#1130). The names are the warning catalog's entity types.
const (
	EntityExpense              = catalog.EntityExpense
	EntityRetailSale           = catalog.EntityRetailSale
	EntityFinancialTransaction = catalog.EntityFinancialTransaction
	// EntityBankTransaction: a bank movement from a statement file, the
	// Excel import or the bank API (#1130).
	EntityBankTransaction = catalog.EntityBankTransaction
)

// HeldEntityTypes are the entity types a change request can have.
var HeldEntityTypes = []string{EntityInvoice, EntityExpense, EntityRetailSale, EntityFinancialTransaction, EntityBankTransaction}

// RecordApplier writes the held content of a record when the office applies
// its change request: the owning module's own write, inside the decision's
// transaction and without the guard (the lock stays). written false means
// the content no longer changes anything (the same record arrived meanwhile);
// the request then cannot be applied.
type RecordApplier func(ctx context.Context, tx pgx.Tx, cr db.ChangeRequest, content json.RawMessage) (written bool, err error)

// RecordPayload is change_requests.new_payload of a non-invoice record:
// Applier names the module function that writes Content (Postgres.WithAppliers).
type RecordPayload struct {
	Applier string          `json:"applier"`
	Content json.RawMessage `json:"content"`
}

// RecordChange is a record write the guard checks (#1130).
type RecordChange struct {
	TaxpayerID int64
	EntityType string
	// EntityID is the existing record the content rewrites; nil for a new one.
	EntityID *int64
	OldHash  string
	// Periods are the record's months: the new one and, for an existing
	// record, its current one. Empty values are ignored.
	Periods []string
	// Applier and Content are what applying the request runs.
	Applier string
	Content any
	// Hash identifies the content: the same content arriving again reuses
	// the open request. Empty: the hash of Content.
	Hash string
	// Diff is what the office reads on the request.
	Diff Diff
}

// RecordResult says what WriteRecord did.
type RecordResult struct {
	// Written: the content was written (created or changed).
	Written bool
	// Held: a period is locked and the content changes something; nothing
	// was written and the content waits in ChangeRequestUUID. With a
	// recurring guard a zero uuid means the office already rejected it.
	Held              bool
	ChangeRequestUUID uuid.UUID
	Period            string
}

// WriteRecord keeps locked periods unchanged on a non-invoice write path
// (02 §3.4, #1130). When none of c.Periods is locked, write runs in tx as
// usual. When one is, write runs in a savepoint that is always rolled back,
// only to learn whether the content changes anything under the module's own
// duplicate rules: an unchanged record stays as it is (no request), a change
// opens (or reuses) a change request with the content and raises
// LOCKED_PERIOD_CHANGE. write reports whether it created or changed a record.
func (g Guard) WriteRecord(ctx context.Context, tx pgx.Tx, c RecordChange, write func(tx pgx.Tx) (bool, error)) (RecordResult, error) {
	var lock *ActiveLock
	seen := map[string]bool{}
	for _, p := range c.Periods {
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		l, err := g.Check(ctx, tx, c.TaxpayerID, p)
		if err != nil {
			return RecordResult{}, err
		}
		if l != nil {
			lock = l
			break
		}
	}
	if lock == nil {
		written, err := write(tx)
		return RecordResult{Written: written}, err
	}
	sp, err := tx.Begin(ctx)
	if err != nil {
		return RecordResult{}, fmt.Errorf("periods: savepoint: %w", err)
	}
	changed, err := write(sp)
	if rbErr := sp.Rollback(ctx); err == nil && rbErr != nil {
		err = fmt.Errorf("periods: rollback savepoint: %w", rbErr)
	}
	if err != nil || !changed {
		return RecordResult{}, err
	}
	id, err := g.openRecordRequest(ctx, tx, *lock, c)
	if err != nil {
		return RecordResult{}, err
	}
	return RecordResult{Held: true, ChangeRequestUUID: id, Period: lock.Period}, nil
}

func (g Guard) openRecordRequest(ctx context.Context, tx pgx.Tx, lock ActiveLock, c RecordChange) (uuid.UUID, error) {
	q := db.New(tx)
	content, err := json.Marshal(c.Content)
	if err != nil {
		return uuid.Nil, fmt.Errorf("periods: record content: %w", err)
	}
	payload, err := json.Marshal(RecordPayload{Applier: c.Applier, Content: content})
	if err != nil {
		return uuid.Nil, fmt.Errorf("periods: payload: %w", err)
	}
	newHash := c.Hash
	if newHash == "" {
		sum := sha256.Sum256(content)
		newHash = hex.EncodeToString(sum[:])
	}
	hash := pgtype.Text{String: newHash, Valid: true}
	if found, err := q.FindOpenChangeRequestByHash(ctx, db.FindOpenChangeRequestByHashParams{
		OrganizationID: lock.OrganizationID, EngagementID: lock.EngagementID, EntityType: c.EntityType,
		EntityID: optInt8(c.EntityID), Period: lock.Period, NewHash: hash,
	}); err == nil {
		return found.Uuid, nil
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, fmt.Errorf("periods: find change request: %w", err)
	}
	if g.recurring {
		if _, err := q.FindRejectedChangeRequestByHash(ctx, db.FindRejectedChangeRequestByHashParams{
			OrganizationID: lock.OrganizationID, EngagementID: lock.EngagementID, EntityType: c.EntityType,
			EntityID: optInt8(c.EntityID), Period: lock.Period, NewHash: hash,
		}); err == nil {
			return uuid.Nil, nil
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, fmt.Errorf("periods: find rejected change request: %w", err)
		}
	}
	d := c.Diff
	if d.Kind == "" {
		d.Kind = KindCreate
		if c.EntityID != nil {
			d.Kind = KindUpdate
		}
	}
	if d.Fields == nil {
		d.Fields = map[string]FieldDelta{}
	}
	diff, err := json.Marshal(d)
	if err != nil {
		return uuid.Nil, fmt.Errorf("periods: diff: %w", err)
	}
	cr, err := q.InsertChangeRequest(ctx, db.InsertChangeRequestParams{
		OrganizationID: lock.OrganizationID, EngagementID: lock.EngagementID, TaxpayerID: lock.TaxpayerID,
		Period: lock.Period, EntityType: c.EntityType, EntityID: optInt8(c.EntityID),
		OldHash: text(c.OldHash), NewHash: hash, Diff: diff, NewPayload: payload,
	})
	if err != nil {
		return uuid.Nil, fmt.Errorf("periods: insert change request: %w", err)
	}
	subject := engine.Subject{OrganizationID: lock.OrganizationID, EngagementID: lock.EngagementID, TaxpayerID: lock.TaxpayerID}
	if err := refreshWarning(ctx, q, subject, c.EntityType, c.EntityID, lock.Period, cr.Uuid); err != nil {
		return uuid.Nil, err
	}
	return cr.Uuid, nil
}

// WithAppliers registers the module writes of held records by applier name.
func (p *Postgres) WithAppliers(appliers map[string]RecordApplier) *Postgres {
	if p.appliers == nil {
		p.appliers = map[string]RecordApplier{}
	}
	for k, v := range appliers {
		p.appliers[k] = v
	}
	return p
}

// applyRecord writes a held non-invoice record through its module.
func (p *Postgres) applyRecord(ctx context.Context, tx pgx.Tx, cr db.ChangeRequest, target string) error {
	if target != "" {
		return fmt.Errorf("%w: a %s request is applied to its own period", usecase.ErrInvalid, cr.EntityType)
	}
	var pl RecordPayload
	if err := json.Unmarshal(cr.NewPayload, &pl); err != nil || pl.Applier == "" {
		return fmt.Errorf("%w: %s payload", usecase.ErrInvalidPayload, cr.EntityType)
	}
	apply, ok := p.appliers[pl.Applier]
	if !ok {
		return fmt.Errorf("%w: no writer for %s", usecase.ErrNotApplicable, pl.Applier)
	}
	written, err := apply(ctx, tx, cr, pl.Content)
	if err != nil {
		return fmt.Errorf("apply %s: %w", cr.EntityType, err)
	}
	if !written {
		return fmt.Errorf("%w: the %s is already as requested", usecase.ErrNotApplicable, cr.EntityType)
	}
	return nil
}
