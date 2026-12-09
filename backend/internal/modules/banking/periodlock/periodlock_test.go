package periodlock

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking"
	periodsrepository "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/periods/repository"
)

func num(s string) pgtype.Numeric {
	var n pgtype.Numeric
	_ = n.Scan(s)
	return n
}

// #1130: a held bank movement is a create request of entity type
// bank_transaction on its own month, identified by its channel key, with the
// banking applier.
func TestChangeOfHeldMovement(t *testing.T) {
	m := banking.HeldMovement{Params: db.InsertBankTransactionParams{
		TaxpayerID: 9, CashBoxID: 2, SourceSystem: "bank_file", SourceID: "R1", CaptureMethod: banking.CaptureMT940,
		TransactionDate: pgtype.Date{Time: time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC), Valid: true},
		DebitCredit:     "A", Amount: num("250.75"), Currency: "TRY", Description: "FAST GELEN",
		BalanceAfter:     num("1250.75"),
		CounterpartyName: pgtype.Text{String: "Örnek Gıda", Valid: true}, Period: "2026-09",
	}}
	c := Change(m)
	if c.TaxpayerID != 9 || c.EntityType != periodsrepository.EntityBankTransaction || c.EntityID != nil ||
		len(c.Periods) != 1 || c.Periods[0] != "2026-09" || c.Applier != ApplierBankTransaction || c.Hash != m.Hash() {
		t.Fatalf("change: %+v", c)
	}
	f := c.Diff.Fields
	if f["amount"].New != "250.75" || f["balance_after"].New != "1250.75" || f["transaction_date"].New != "2026-09-30" ||
		f["debit_credit"].New != "A" || f["counterparty_name"].New != "Örnek Gıda" {
		t.Fatalf("diff fields: %+v", f)
	}
	if c.Diff.Source.System != "bank_file" || c.Diff.Summary.PayableAmount != "250.75" || c.Diff.Summary.Currency != "TRY" {
		t.Fatalf("diff: %+v", c.Diff)
	}
	if _, err := json.Marshal(c.Content); err != nil {
		t.Fatal(err)
	}
	if _, ok := HeldAppliers()[ApplierBankTransaction]; !ok {
		t.Fatal("applier not registered")
	}
}

func TestBankTransactionIsAHeldEntityType(t *testing.T) {
	for _, e := range periodsrepository.HeldEntityTypes {
		if e == periodsrepository.EntityBankTransaction {
			return
		}
	}
	t.Fatal("bank_transaction requests are not counted on the period warning")
}
