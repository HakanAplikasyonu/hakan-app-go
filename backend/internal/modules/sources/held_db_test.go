package sources_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	periodsrepository "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/periods/repository"
	periodsusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/periods/usecase"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/sources"
)

func heldBatch() sources.Batch {
	oct := time.Date(2026, 10, 5, 0, 0, 0, 0, time.UTC)
	nov := time.Date(2026, 11, 5, 0, 0, 0, 0, time.UTC)
	return sources.Batch{
		Expenses: []sources.Expense{
			{SourceID: "E-1", Date: oct, Period: "2026-10", Amount: decimal.RequireFromString("120.00"), TaxAmount: decimal.RequireFromString("20.00"),
				Currency: "TRY", Description: "kırtasiye", VendorName: "Örnek Kırtasiye", Raw: map[string]any{"id": "E-1"}, Hash: "e1-v1"},
			{SourceID: "E-2", Date: nov, Period: "2026-11", Amount: decimal.RequireFromString("60.00"), TaxAmount: decimal.RequireFromString("10.00"),
				Currency: "TRY", Description: "yemek", Raw: map[string]any{"id": "E-2"}, Hash: "e2-v1"},
		},
		ZReports: []sources.ZReport{
			{SourceID: "z:1", Date: oct, Period: "2026-10", ZReportNumber: "0101", OKCSerialNumber: "TEST01",
				Subtotal: decimal.RequireFromString("100.00"), Tax: decimal.RequireFromString("20.00"), Total: decimal.RequireFromString("120.00"),
				Raw: map[string]any{"id": 1}, Hash: "z1-v1"},
		},
		FinancialTransactions: []sources.FinancialTransaction{
			{SourceID: "F-1", Date: oct, Period: "2026-10", TransactionType: "collection", TransactionFlow: "in", Direction: "in",
				PaymentMethodType: "cash", Amount: decimal.RequireFromString("120.00"), AmountTRY: decimal.RequireFromString("120.00"),
				Status: "done", Raw: map[string]any{"id": "F-1"}, Hash: "f1-v1"},
		},
	}
}

func (e writerEnv) writeBatch(t *testing.T, b sources.Batch) sources.Report {
	t.Helper()
	rep, err := sources.Write(context.Background(), e.d.Pool, e.sub.TaxpayerID, writerSourceSystem, b)
	if err != nil {
		t.Fatal(err)
	}
	return rep
}

func (e writerEnv) request(t *testing.T, entityType string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := e.d.Pool.QueryRow(context.Background(), `SELECT uuid FROM change_requests
		WHERE taxpayer_id = $1 AND entity_type = $2 AND status = 'open'`, e.sub.TaxpayerID, entityType).Scan(&id); err != nil {
		t.Fatalf("%s request: %v", entityType, err)
	}
	return id
}

// #1130: expenses, Z reports and financial transactions of a locked period
// from a source sync are not written; each waits in a change request. The
// next sync reuses the requests; a rejected one is not asked again; applying
// writes the record through the module's own write.
func TestWriteLockedPeriodRecordsBecomeChangeRequests(t *testing.T) {
	ctx := context.Background()
	e := setupWriter(t)
	e.lock(t, "2026-10")

	rep := e.writeBatch(t, heldBatch())
	if rep.ExpensesHeld != 1 || rep.ExpensesCreated != 1 || rep.ZReportsHeld != 1 || rep.ZReportsCreated != 0 ||
		rep.FinancialHeld != 1 || rep.FinancialCreated != 0 {
		t.Fatalf("report %+v", rep)
	}
	for table, want := range map[string]int{"expenses": 0, "retail_sales": 0, "source_financial_transactions": 0} {
		if n := e.count(t, `SELECT count(*) FROM `+table+` WHERE taxpayer_id = $1 AND period = '2026-10'`); n != want {
			t.Fatalf("%s in the locked period = %d, want %d", table, n, want)
		}
	}
	if n := e.count(t, `SELECT count(*) FROM expenses WHERE taxpayer_id = $1 AND period = '2026-11'`); n != 1 {
		t.Fatalf("expenses in the open period = %d, want 1", n)
	}
	if n := e.count(t, `SELECT count(*) FROM change_requests WHERE taxpayer_id = $1 AND status = 'open' AND period = '2026-10' AND entity_id IS NULL`); n != 3 {
		t.Fatalf("open change requests = %d, want 3", n)
	}
	if n := e.count(t, `SELECT count(*) FROM data_warnings WHERE taxpayer_id = $1 AND code = 'LOCKED_PERIOD_CHANGE' AND status = 'open'`); n != 1 {
		t.Fatalf("LOCKED_PERIOD_CHANGE warnings = %d, want 1", n)
	}

	// The next sync reads the same records: no new request.
	if rep = e.writeBatch(t, heldBatch()); rep.ExpensesHeld != 1 || rep.ZReportsHeld != 1 || rep.FinancialHeld != 1 || rep.ExpensesUnchanged != 1 {
		t.Fatalf("second report %+v", rep)
	}
	if n := e.count(t, `SELECT count(*) FROM change_requests WHERE taxpayer_id = $1`); n != 3 {
		t.Fatalf("change requests after second sync = %d, want 3", n)
	}

	svc := periodsusecase.New(periodsrepository.New(e.d.Pool).WithAppliers(sources.HeldAppliers()))
	// Rejected Z report: nothing written, later syncs do not ask again.
	if _, err := svc.Reject(ctx, e.sub, e.request(t, periodsrepository.EntityRetailSale), e.user); err != nil {
		t.Fatalf("reject: %v", err)
	}
	// Applied expense and financial transaction: written by the source writer.
	for _, et := range []string{periodsrepository.EntityExpense, periodsrepository.EntityFinancialTransaction} {
		if _, err := svc.Apply(ctx, e.sub, e.request(t, et), e.user); err != nil {
			t.Fatalf("apply %s: %v", et, err)
		}
	}
	if n := e.count(t, `SELECT count(*) FROM expenses WHERE taxpayer_id = $1 AND period = '2026-10' AND source_id = 'E-1' AND content_hash = 'e1-v1' AND raw_payload IS NOT NULL AND raw_payload <> 'null'::jsonb`); n != 1 {
		t.Fatalf("applied expense = %d, want 1", n)
	}
	if n := e.count(t, `SELECT count(*) FROM source_financial_transactions WHERE taxpayer_id = $1 AND period = '2026-10'`); n != 1 {
		t.Fatalf("applied financial transactions = %d, want 1", n)
	}
	if n := e.count(t, `SELECT count(*) FROM retail_sales WHERE taxpayer_id = $1`); n != 0 {
		t.Fatalf("z reports after reject = %d, want 0", n)
	}
	if n := e.count(t, `SELECT count(*) FROM data_warnings WHERE taxpayer_id = $1 AND code = 'LOCKED_PERIOD_CHANGE' AND status = 'open'`); n != 0 {
		t.Fatalf("LOCKED_PERIOD_CHANGE warnings after the decisions = %d, want 0", n)
	}

	rep = e.writeBatch(t, heldBatch())
	if rep.ExpensesHeld != 0 || rep.ExpensesUnchanged != 2 || rep.FinancialUnchanged != 1 || rep.ZReportsHeld != 0 ||
		rep.Excluded[sources.ExcludedLockedRejected] != 1 {
		t.Fatalf("report after the decisions %+v", rep)
	}

	// New content for a written expense of the locked month: an update request.
	b := heldBatch()
	b.Expenses[0].Amount, b.Expenses[0].Hash = decimal.RequireFromString("150.00"), "e1-v2"
	if rep = e.writeBatch(t, b); rep.ExpensesHeld != 1 || rep.ExpensesUpdated != 0 {
		t.Fatalf("report for changed content %+v", rep)
	}
	if n := e.count(t, `SELECT count(*) FROM change_requests WHERE taxpayer_id = $1 AND status = 'open' AND entity_type = 'expense'
		AND entity_id IS NOT NULL AND old_hash = 'e1-v1' AND new_hash = 'e1-v2'`); n != 1 {
		t.Fatalf("update requests = %d, want 1", n)
	}
	if n := e.count(t, `SELECT count(*) FROM expenses WHERE taxpayer_id = $1 AND source_id = 'E-1' AND amount = 120`); n != 1 {
		t.Fatalf("locked expense changed: %d", n)
	}
}

// #1130: a record that moves out of a locked month is held too.
func TestWriteRecordLeavingLockedPeriodIsHeld(t *testing.T) {
	e := setupWriter(t)
	b := heldBatch()
	b.ZReports, b.FinancialTransactions = nil, nil
	if rep := e.writeBatch(t, b); rep.ExpensesCreated != 2 {
		t.Fatalf("report %+v", rep)
	}
	e.lock(t, "2026-10")
	b.Expenses[0].Date, b.Expenses[0].Period, b.Expenses[0].Hash = time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), "2026-11", "e1-moved"
	if rep := e.writeBatch(t, b); rep.ExpensesHeld != 1 || rep.ExpensesUpdated != 0 || rep.ExpensesUnchanged != 1 {
		t.Fatalf("report %+v", rep)
	}
	if n := e.count(t, `SELECT count(*) FROM expenses WHERE taxpayer_id = $1 AND source_id = 'E-1' AND period = '2026-10'`); n != 1 {
		t.Fatalf("expense left the locked month: %d", n)
	}
}
