package matching

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/testdb"
)

// #1167: a statement without VKN, IBAN or name column. The paying firm's
// name in the description brings its invoices whatever their amount (a
// partial payment); another firm's invoice of the same amount is not
// listed; an invoice the source system marks paid in cash is not open.
func TestCandidatesByNameAndSettlement(t *testing.T) {
	d := testdb.Open(t)
	ctx := context.Background()
	q := db.New(d.Pool)
	tp := d.Taxpayer(t, "legal", "9000000017")
	org := d.Organization(t)
	eng := d.Engagement(t, org, tp)
	box, err := q.InsertCashBox(ctx, db.InsertCashBoxParams{TaxpayerID: tp, Type: "bank_account", Currency: "TRY",
		Iban: pgtype.Text{String: ownIBAN, Valid: true}})
	if err != nil {
		t.Fatal(err)
	}
	inv := func(number, vkn, name, payable string, day, due int) int64 {
		var id int64
		if err := d.Pool.QueryRow(ctx, `
			INSERT INTO invoices (taxpayer_id, source_system, source_id, capture_method, invoice_number, direction, type,
			                      issue_date, payment_due_date, period, currency, customer_tax_number, customer_name, payable_amount, tax_summary_source)
			VALUES ($1, 'manual_upload', $2::text, 'ubl_upload', $2::text, 'outgoing', 'SATIS', make_date(2026, 10, $5),
			        make_date(2026, 10, $6), '2026-10', 'TRY', $3, $4, $7::numeric, 'items')
			RETURNING id`, tp, number, vkn, name, day, due, payable).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	inv("DYM2026000000001", "9100000021", "Deneme Yapı Malzemeleri İnşaat Ltd. Şti.", "12000", 1, 20)
	inv("BSK2026000000001", "9200000035", "Başka Gıda A.Ş.", "5000", 18, 18)
	cash := inv("DYM2026000000002", "9100000021", "Deneme Yapı Malzemeleri İnşaat Ltd. Şti.", "3000", 2, 20)
	if _, err := d.Pool.Exec(ctx, `
		INSERT INTO source_financial_transactions (taxpayer_id, source_system, source_id, transaction_date, period, direction,
		                                           payment_method_type, amount, amount_try, invoice_id)
		VALUES ($1, 'easytrade', 'kasa-1', make_date(2026, 10, 3), '2026-10', 'in', 'cash', 3000, 3000, $2)`, tp, cash); err != nil {
		t.Fatal(err)
	}
	bank := banking.NewService(d.Pool, nil)
	if _, err := bank.Ingest(ctx, tp, box.ID, nil, []banking.Transaction{{SourceSystem: "bank_file", SourceID: "n1",
		CaptureMethod: banking.CaptureExcel, BookedAt: on(20), TransactionDate: on(20), Direction: banking.DirIn, Amount: "5000",
		Currency: "TRY", Description: "FAST GELEN DENEME YAPI MALZ EKIM ODEMESI"}}); err != nil {
		t.Fatal(err)
	}
	var id uuid.UUID
	if err := d.Pool.QueryRow(ctx, `SELECT uuid FROM bank_transactions WHERE taxpayer_id = $1 AND source_id = 'n1'`, tp).Scan(&id); err != nil {
		t.Fatal(err)
	}
	svc := NewService(d.Pool, nil, nil, Options{FeeTolerance: d25})
	v, err := svc.Transaction(ctx, Subject{OrganizationID: org, EngagementID: eng, TaxpayerID: tp}, id)
	if err != nil {
		t.Fatal(err)
	}
	if !v.Matchable || len(v.Candidates) != 1 {
		t.Fatalf("candidates %+v", v.Candidates)
	}
	c := v.Candidates[0]
	if c.InvoiceNumber != "DYM2026000000001" || c.OpenAmount != "12000.00" || c.DueDate == nil || *c.DueDate != "2026-10-20" {
		t.Fatalf("candidate %+v", c)
	}
	if _, ok := c.Parts["name"]; !ok {
		t.Fatalf("parts %v", c.Parts)
	}
	// The same-amount invoice of another firm stays reachable by search.
	found, err := svc.Search(ctx, Subject{OrganizationID: org, EngagementID: eng, TaxpayerID: tp}, id, "Başka")
	if err != nil || len(found) != 1 || found[0].InvoiceNumber != "BSK2026000000001" {
		t.Fatalf("search %+v %v", found, err)
	}
}
