// Package periodlock connects bank movement ingest to period locks (#1130):
// banking cannot import the periods module (periods → doctasks → banking),
// so this package implements banking.LockGuard with periods/repository.Guard
// and registers the applier of held movements.
package periodlock

import (
	"context"
	"encoding/json"
	"math/big"

	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking"
	periodsrepository "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/periods/repository"
)

// ApplierBankTransaction writes a held bank movement when the office applies
// its change request.
const ApplierBankTransaction = "banking.bank_transaction"

// HeldAppliers are the writes of held bank movements.
func HeldAppliers() map[string]periodsrepository.RecordApplier {
	return map[string]periodsrepository.RecordApplier{
		ApplierBankTransaction: func(ctx context.Context, tx pgx.Tx, cr db.ChangeRequest, content json.RawMessage) (bool, error) {
			return banking.ApplyHeldMovement(ctx, tx, cr.TaxpayerID, content)
		},
	}
}

// Guard is banking.LockGuard over the periods module.
type Guard struct{}

// New builds the guard.
func New() Guard { return Guard{} }

var _ banking.LockGuard = Guard{}

// Locked implements banking.LockGuard.
func (Guard) Locked(ctx context.Context, tx pgx.Tx, taxpayerID int64, period string) (bool, error) {
	if period == "" {
		return false, nil
	}
	lock, err := periodsrepository.NewGuard().Check(ctx, tx, taxpayerID, period)
	return lock != nil, err
}

// Write implements banking.LockGuard with Guard.WriteRecord.
func (Guard) Write(ctx context.Context, tx pgx.Tx, m banking.HeldMovement, recurring bool, write func(tx pgx.Tx) (bool, error)) (banking.HoldOutcome, error) {
	g := periodsrepository.NewGuard()
	if recurring {
		g = periodsrepository.NewRecurringGuard()
	}
	out, err := g.WriteRecord(ctx, tx, Change(m), write)
	if err != nil {
		return banking.HoldOutcome{}, err
	}
	return banking.HoldOutcome{Written: out.Written, Held: out.Held, ChangeRequestUUID: out.ChangeRequestUUID, Period: out.Period}, nil
}

// Change is the guarded write of a new bank movement: a create request on
// the movement's month, identified by its channel key.
func Change(m banking.HeldMovement) periodsrepository.RecordChange {
	p := m.Params
	amount := numText(p)
	fields := map[string]periodsrepository.FieldDelta{
		"transaction_date": {New: p.TransactionDate.Time.Format("2006-01-02")},
		"debit_credit":     {New: p.DebitCredit},
		"amount":           {New: amount},
		"description":      {New: p.Description},
	}
	if p.BalanceAfter.Valid {
		fields["balance_after"] = periodsrepository.FieldDelta{New: decimalText(p.BalanceAfter.Int, p.BalanceAfter.Exp)}
	}
	if p.CounterpartyName.Valid {
		fields["counterparty_name"] = periodsrepository.FieldDelta{New: p.CounterpartyName.String}
	}
	return periodsrepository.RecordChange{
		TaxpayerID: p.TaxpayerID, EntityType: periodsrepository.EntityBankTransaction, Periods: []string{p.Period},
		Applier: ApplierBankTransaction, Content: m, Hash: m.Hash(),
		Diff: periodsrepository.Diff{
			Source: periodsrepository.DiffSource{System: p.SourceSystem, CaptureMethod: p.CaptureMethod},
			Fields: fields,
			Summary: periodsrepository.DiffSummary{InvoiceNumber: p.ReceiptNumber.String,
				Counterparty: p.CounterpartyName.String, PayableAmount: amount, Currency: p.Currency},
		},
	}
}

func numText(p db.InsertBankTransactionParams) string {
	if !p.Amount.Valid {
		return ""
	}
	return decimalText(p.Amount.Int, p.Amount.Exp)
}

func decimalText(i *big.Int, exp int32) string {
	if i == nil {
		return ""
	}
	return decimal.NewFromBigInt(i, exp).String()
}
