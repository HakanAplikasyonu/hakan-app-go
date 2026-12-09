package doctasks

import (
	"context"
	"testing"
	"time"
)

// TestAutoRequestMonthly (#780 ay başı otomatik belge talebi): a taxpayer
// with Z reports in August, receipts and a paper purchase invoice in
// September and nothing in October. On 2 November, with the Z report and
// purchase invoice settings on, October's Z reports and purchase invoices are
// requested once; the expense setting is off so receipts are not. Running
// again, cancelling a request, a document that already arrived and day 6 open
// nothing new.
func TestAutoRequestMonthly(t *testing.T) {
	w := setupWorld(t)
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := w.d.Pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO retail_sales (taxpayer_id, source_system, source_id, capture_method, sale_date, period, total_amount)
		VALUES ($1, 'test', 'z-auto-1', 'manual', '2026-08-10', '2026-08', 100)`, w.taxpayerID)
	exec(`INSERT INTO expenses (taxpayer_id, source_system, source_id, capture_method, period, receipt_type)
		VALUES ($1, 'test', 'x-auto-1', 'manual', '2026-09', 'okc_receipt'),
		       ($1, 'test', 'x-auto-2', 'manual', '2026-09', 'purchase_invoice')`, w.taxpayerID)
	settings := func(js string) {
		t.Helper()
		exec(`UPDATE organizations SET settings = COALESCE(settings, '{}'::jsonb) || $2::jsonb WHERE id = $1`, w.scope.OrganizationID, js)
	}
	count := func(title string) int {
		t.Helper()
		var c int
		if err := w.d.Pool.QueryRow(ctx, `SELECT count(*) FROM document_tasks
			WHERE engagement_id = $1 AND kind = 'document_request' AND period = '2026-10' AND title = $2`, w.scope.ID, title).Scan(&c); err != nil {
			t.Fatal(err)
		}
		return c
	}
	const (
		zTitle        = "Ekim 2026 Z raporları"
		expensesTitle = "Ekim 2026 masraf fişleri"
		purchaseTitle = "Ekim 2026 alış faturaları"
	)

	// Settings off (default): nothing.
	if n, err := w.svc.AutoRequestMonthly(ctx); err != nil || n != 0 {
		t.Fatalf("off: %d %v", n, err)
	}

	settings(`{"z_reports_auto_request": true, "purchase_invoices_auto_request": true}`)
	users, err := w.svc.q.ListDocumentTaskRecipients(ctx, w.taxpayerID)
	if err != nil {
		t.Fatal(err)
	}
	before := w.notif.count(TemplateRequested)
	if n, err := w.svc.AutoRequestMonthly(ctx); err != nil || n != 2 {
		t.Fatalf("on: %d %v", n, err)
	}
	// Two requests, one message to each of the taxpayer's users.
	if got := w.notif.count(TemplateRequested) - before; got != len(users) {
		t.Fatalf("requested notifications = %d, want %d (one per user)", got, len(users))
	}
	if count(zTitle) != 1 || count(purchaseTitle) != 1 || count(expensesTitle) != 0 {
		t.Fatalf("requests: z %d, purchase %d, expenses %d", count(zTitle), count(purchaseTitle), count(expensesTitle))
	}
	var note string
	if err := w.d.Pool.QueryRow(ctx, `SELECT note FROM document_tasks WHERE engagement_id = $1 AND title = $2`, w.scope.ID, zTitle).Scan(&note); err != nil || note == "" {
		t.Fatalf("note: %q %v", note, err)
	}

	// The same day again: nothing new.
	if n, err := w.svc.AutoRequestMonthly(ctx); err != nil || n != 0 || count(zTitle) != 1 {
		t.Fatalf("repeat: %d %v", n, err)
	}
	// The office cancelled the Z report request: it is not opened again.
	exec(`UPDATE document_tasks SET status = 'cancelled', cancelled_at = NOW()
		WHERE engagement_id = $1 AND title = $2`, w.scope.ID, zTitle)
	if n, err := w.svc.AutoRequestMonthly(ctx); err != nil || n != 0 || count(zTitle) != 1 {
		t.Fatalf("after cancel: %d %v", n, err)
	}

	// Expenses on, but October's receipt already arrived: not requested.
	exec(`INSERT INTO expenses (taxpayer_id, source_system, source_id, capture_method, period, receipt_type)
		VALUES ($1, 'test', 'x-auto-3', 'manual', '2026-10', 'fuel_receipt')`, w.taxpayerID)
	settings(`{"expenses_auto_request": true}`)
	if n, err := w.svc.AutoRequestMonthly(ctx); err != nil || n != 0 || count(expensesTitle) != 0 {
		t.Fatalf("arrived: %d %v", n, err)
	}

	// Without the arrived receipt but with a receipt photo waiting to be
	// read since 1 October: still not requested.
	exec(`DELETE FROM expenses WHERE taxpayer_id = $1 AND source_id = 'x-auto-3'`, w.taxpayerID)
	var att int64
	if err := w.d.Pool.QueryRow(ctx, `INSERT INTO attachments (taxpayer_id, kind, storage_key, sha256, size_bytes, content_type)
		VALUES ($1, 'image', 'auto-receipt-key', repeat('b', 64), 8, 'image/jpeg') RETURNING id`, w.taxpayerID).Scan(&att); err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO receipt_captures (organization_id, engagement_id, taxpayer_id, attachment_id, media_type, kind, status)
		VALUES ($1, $2, $3, $4, 'image/jpeg', 'expense_receipt', 'processing')`, w.scope.OrganizationID, w.scope.ID, w.taxpayerID, att)
	if n, err := w.svc.AutoRequestMonthly(ctx); err != nil || n != 0 || count(expensesTitle) != 0 {
		t.Fatalf("waiting upload: %d %v", n, err)
	}

	// With the upload gone, day 6 does nothing; day 3 asks.
	exec(`DELETE FROM receipt_captures WHERE engagement_id = $1 AND attachment_id = $2`, w.scope.ID, att)
	*w.clock = time.Date(2026, 11, 6, 9, 0, 0, 0, time.UTC)
	if n, err := w.svc.AutoRequestMonthly(ctx); err != nil || n != 0 || count(expensesTitle) != 0 {
		t.Fatalf("day 6: %d %v", n, err)
	}
	*w.clock = time.Date(2026, 11, 3, 9, 0, 0, 0, time.UTC)
	if n, err := w.svc.AutoRequestMonthly(ctx); err != nil || n != 1 || count(expensesTitle) != 1 {
		t.Fatalf("day 3: %d %v", n, err)
	}
}
