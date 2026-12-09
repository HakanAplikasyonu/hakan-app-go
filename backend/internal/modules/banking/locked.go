package banking

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
)

// ErrPeriodLocked: an office action would change bank movements of a locked
// period (#1130). Wrapped in *PeriodLockedError, which names the period.
var ErrPeriodLocked = errors.New("banking: the period is locked")

// PeriodLockedError names the locked period an office action was refused for.
type PeriodLockedError struct{ Period string }

func (e *PeriodLockedError) Error() string { return "banking: the period " + e.Period + " is locked" }

// Unwrap makes errors.Is(err, ErrPeriodLocked) hold.
func (e *PeriodLockedError) Unwrap() error { return ErrPeriodLocked }

// HeldMovement is a new bank movement of a locked period as its change
// request keeps it (#1130): the normalized insert and its source row. The
// raw bank row stays sealed (#168) in both. The source row carries no
// import id: the movement is written by the office's decision, not by the
// upload, so undoing the upload does not take it back (the open request
// stays for the office to decide).
type HeldMovement struct {
	Params db.InsertBankTransactionParams       `json:"params"`
	Source db.InsertBankTransactionSourceParams `json:"source"`
}

// Hash identifies the movement for the change request: the same movement
// arriving again through the same channel (same cash box, source system and
// source key, the key ingest's duplicate rule 1 uses) reuses the open
// request.
func (m HeldMovement) Hash() string {
	sum := sha256.Sum256([]byte("bank_transaction|" + strconv.FormatInt(m.Params.CashBoxID, 10) + "|" +
		m.Params.SourceSystem + "|" + m.Params.SourceID))
	return hex.EncodeToString(sum[:])
}

// HoldOutcome is what the lock guard did with a new movement.
type HoldOutcome struct {
	// Written: the period is open; the movement was written as usual.
	Written bool
	// Held: the period is locked; nothing was written and the movement waits
	// in ChangeRequestUUID. A zero uuid (recurring channel) means the office
	// already rejected the same movement.
	Held              bool
	ChangeRequestUUID uuid.UUID
	Period            string
}

// LockGuard keeps bank movements out of locked periods (02 §3.4, #1130). The
// periods module implements it (banking/periodlock); banking cannot import
// it. A nil guard writes as before (tests, demo data).
type LockGuard interface {
	// Locked reports whether the taxpayer's period is locked. It takes the
	// period's shared write lock for the rest of tx.
	Locked(ctx context.Context, tx pgx.Tx, taxpayerID int64, period string) (bool, error)
	// Write runs write in tx when m's period is open; when it is locked it
	// opens (or reuses) a change request with m instead and raises
	// LOCKED_PERIOD_CHANGE. recurring: the channel re-reads the same
	// movements by itself (bank API sync); content the office rejected is
	// not asked again.
	Write(ctx context.Context, tx pgx.Tx, m HeldMovement, recurring bool, write func(tx pgx.Tx) (bool, error)) (HoldOutcome, error)
}

// WithLockGuard makes every ingest channel respect locked periods (#1130).
func (s *Service) WithLockGuard(g LockGuard) *Service { s.guard = g; return s }

// countHeld tallies one held movement.
func (r *IngestResult) countHeld(out HoldOutcome) {
	if out.ChangeRequestUUID == uuid.Nil {
		r.LockedRejected++
		return
	}
	r.Held++
	for _, p := range r.HeldPeriods {
		if p == out.Period {
			return
		}
	}
	r.HeldPeriods = append(r.HeldPeriods, out.Period)
	sort.Strings(r.HeldPeriods)
}

// ApplyHeldMovement writes a held movement when the office applies its
// change request: the same duplicate rules as ingest, without the lock (the
// office decided). written is false when the same channel already brought
// the movement meanwhile. The movement is classified by the next
// classification run (it is left unclassified here: the classifier works
// outside the decision's transaction).
func ApplyHeldMovement(ctx context.Context, tx pgx.Tx, taxpayerID int64, content json.RawMessage) (written bool, err error) {
	var m HeldMovement
	if err := json.Unmarshal(content, &m); err != nil {
		return false, fmt.Errorf("held bank movement: %w", err)
	}
	if m.Params.TaxpayerID != taxpayerID || m.Source.TaxpayerID != taxpayerID || m.Source.CashBoxID != m.Params.CashBoxID {
		return false, errors.New("held bank movement: content belongs to another taxpayer")
	}
	if _, err := db.New(tx).GetCashBox(ctx, db.GetCashBoxParams{TaxpayerID: taxpayerID, ID: m.Params.CashBoxID}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, fmt.Errorf("held bank movement: %w", ErrNotFound)
		}
		return false, err
	}
	var res IngestResult
	if err := (&Service{}).place(ctx, tx, m, false, &res); err != nil {
		return false, err
	}
	return res.Inserted+res.Merged > 0, nil
}

// insertMovement writes a movement and its source row.
func insertMovement(ctx context.Context, q *db.Queries, p db.InsertBankTransactionParams, source db.InsertBankTransactionSourceParams) (int64, error) {
	row, err := q.InsertBankTransaction(ctx, p)
	if err != nil {
		return 0, err
	}
	source.BankTransactionID = row.ID
	if err := q.InsertBankTransactionSource(ctx, source); err != nil {
		return 0, err
	}
	return row.ID, nil
}
