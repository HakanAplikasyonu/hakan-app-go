package database_test

import (
	"context"
	"testing"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/testdb"
)

// An expense flagged "already in invoices" (RECEIPT_ALREADY_IN_INVOICES)
// is no longer a second booking once that invoice is excluded: the warning
// closes with the invoice's own warnings and opens again when the invoice
// is taken back. A warning pointing at another invoice stays open.
func TestExcludingInvoiceClosesReceiptDuplicateWarning(t *testing.T) {
	d := testdb.Open(t)
	ctx := context.Background()
	org := d.Organization(t)
	tp := d.Taxpayer(t, "legal", "9100000013")
	eng := d.Engagement(t, org, tp)
	q := db.New(d.Pool)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := d.Pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	var invoiceID int64
	var invoiceUUID string
	if err := d.Pool.QueryRow(ctx, `
		INSERT INTO invoices (taxpayer_id, source_system, source_id, capture_method, invoice_number, direction, type, document_class,
			issue_date, period, currency, tax_summary_source, customer_name, customer_tax_number,
			tax_exclusive_amount, tax_amount, payable_amount, status_normalized)
		VALUES ($1, 'test', 'RWX1', 'manual', 'RWX1', 'incoming', 'SATIS', 'invoice', '2026-03-10', '2026-03', 'TRY', 'items',
			'Örnek Satıcı', '9000000017', 1000, 200, 1200, 'active') RETURNING id, uuid::text`, tp).Scan(&invoiceID, &invoiceUUID); err != nil {
		t.Fatal(err)
	}
	warn := func(expense int64, invoice string) {
		t.Helper()
		exec(`INSERT INTO data_warnings (organization_id, engagement_id, taxpayer_id, period, entity_type, entity_id, code, severity, params, producer)
			VALUES ($1, $2, $3, '2026-03', 'expense', $4, 'RECEIPT_ALREADY_IN_INVOICES', 'warning',
				jsonb_build_object('invoice_uuid', $5::text), 'control:receipt_invoiced')`, org, eng, tp, expense, invoice)
	}
	warn(101, invoiceUUID)
	warn(102, "00000000-0000-4000-8000-000000000001")
	status := func(expense int64) string {
		t.Helper()
		var s string
		if err := d.Pool.QueryRow(ctx, `SELECT status FROM data_warnings WHERE engagement_id = $1 AND entity_type = 'expense' AND entity_id = $2`,
			eng, expense).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}

	if n, err := q.ExcludeInvoice(ctx, db.ExcludeInvoiceParams{Reason: "duplicate", TaxpayerID: tp, ID: invoiceID}); err != nil || n != 1 {
		t.Fatalf("exclude: %d %v", n, err)
	}
	if _, err := q.CloseInvoiceWarningsForExclusion(ctx, db.CloseInvoiceWarningsForExclusionParams{
		Note: "beyan dışı", TaxpayerID: tp, InvoiceID: invoiceID, OrganizationID: org, EngagementID: eng,
	}); err != nil {
		t.Fatal(err)
	}
	if status(101) != "resolved" || status(102) != "open" {
		t.Fatalf("after exclusion: %s %s", status(101), status(102))
	}

	if _, err := q.ReopenInvoiceWarningsAfterExclusion(ctx, db.ReopenInvoiceWarningsAfterExclusionParams{
		TaxpayerID: tp, InvoiceID: invoiceID, OrganizationID: org, EngagementID: eng,
	}); err != nil {
		t.Fatal(err)
	}
	if status(101) != "open" || status(102) != "open" {
		t.Fatalf("after taking back: %s %s", status(101), status(102))
	}
}
