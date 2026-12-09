package usecase

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/extract"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/engine"
	warnrepo "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/repository"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/rules"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/testdb"
)

// Fatura olarak yüklenen fiş (muhasebecinin talebi): belge türü masrafta
// görünür; başka VKN'ye kesilmiş e-Arşiv uyarılır, alıcısız fatura uyarılır,
// entegratörden zaten gelen e-Fatura ikinci kez işlenmesin diye uyarılır,
// kapanmış döneme sonradan gelen belge OUT_OF_PERIOD olur. Uydurma VKN'ler.
func TestReceiptInvoiceChecksAgainstPostgres(t *testing.T) {
	ctx := context.Background()
	pool := testdb.Open(t).Pool
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	var org, tp, eng, user int64
	var taxID string
	tag := time.Now().Format("150405.000000")
	must(pool.QueryRow(ctx, `INSERT INTO organizations (slug, name) VALUES ($1, 'R') RETURNING id`, "ri-"+tag).Scan(&org))
	must(pool.QueryRow(ctx, `INSERT INTO taxpayers (kind, tax_id, title) VALUES ('legal', '1'||lpad((floor(random() * 900000000))::bigint::text, 9, '0'), 'Deniz Gıda Ltd. Şti.') RETURNING id, tax_id`).Scan(&tp, &taxID))
	must(pool.QueryRow(ctx, `INSERT INTO engagements (organization_id, taxpayer_id) VALUES ($1, $2) RETURNING id`, org, tp).Scan(&eng))
	must(pool.QueryRow(ctx, `INSERT INTO users (email, password_hash, name, surname) VALUES ($1, 'x', 'A', 'B') RETURNING id`, tag+"@example.test").Scan(&user))
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM organizations WHERE id = $1`, org)
		for _, tbl := range []string{"expenses", "invoices", "attachments"} {
			_, _ = pool.Exec(ctx, `DELETE FROM `+tbl+` WHERE taxpayer_id = $1`, tp)
		}
		_, _ = pool.Exec(ctx, `DELETE FROM taxpayers WHERE id = $1`, tp)
		_, _ = pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, user)
	})
	q := db.New(pool)
	reader := &fakeReader{}
	svc := New(pool, nopStore{}, reader, &recReviewer{}, engine.New(warnrepo.NewWarnings(q), warnrepo.NewConfig(q)), nil)
	sc := engagementctx.Scope{ID: eng, OrganizationID: org, TaxpayerID: tp}
	now := time.Now().In(officeZone)
	day := now.AddDate(0, 0, -1).Format("02.01.2006")
	kindOf := func(uuidV View) string {
		t.Helper()
		e, err := svc.Expense(ctx, sc, uuidV.Draft.UUID)
		must(err)
		if e.DocumentKind == nil {
			return ""
		}
		return *e.DocumentKind
	}

	// Market e-Arşiv faturası başka bir VKN'ye: masraf, e-Arşiv etiketli, uyarılı.
	reader.answer = `{"kind":"purchase_invoice","fields":{"date":{"value":"` + day + `","confidence":0.95},"vendor_tax_number":{"value":"9000000017","confidence":0.95},"receipt_number":{"value":"MRK2026000000001","confidence":0.95},"total_amount":{"value":"120,00","confidence":0.95},"buyer_tax_number":{"value":"0000000001","confidence":0.9},"document_kind":{"value":"e_arsiv","confidence":0.9}}}`
	v, err := svc.Capture(ctx, sc, user, "a.png", png("ia"), "")
	must(err)
	if !slices.Equal(v.Checks, []string{CodeBuyerMismatch}) || kindOf(v) != extract.DocKindEArsiv {
		t.Fatalf("e-arşiv %+v", v)
	}

	// Alıcısı olmayan fatura.
	reader.answer = `{"kind":"purchase_invoice","fields":{"date":{"value":"` + day + `","confidence":0.95},"vendor_tax_number":{"value":"9000000017","confidence":0.95},"receipt_number":{"value":"KGT0001","confidence":0.95},"total_amount":{"value":"60,00","confidence":0.95}}}`
	v, err = svc.Capture(ctx, sc, user, "b.png", png("ib"), "")
	must(err)
	if !slices.Equal(v.Checks, []string{CodeNoBuyer}) || kindOf(v) != extract.DocKindInvoice {
		t.Fatalf("no buyer %+v", v)
	}

	// Alıcısız sıradan ÖKC fişi: uyarı yok, tür "receipt".
	reader.answer = `{"kind":"expense_receipt","fields":{"date":{"value":"` + day + `","confidence":0.95},"vendor_tax_number":{"value":"9000000017","confidence":0.95},"total_amount":{"value":"30,00","confidence":0.95}}}`
	v, err = svc.Capture(ctx, sc, user, "c.png", png("ic"), "")
	must(err)
	if len(v.Checks) != 0 || kindOf(v) != extract.DocKindReceipt {
		t.Fatalf("receipt %+v", v)
	}

	// Entegratörden gelmiş e-Fatura masraf olarak da yüklenir: aynı satıcı + numara.
	_, err = pool.Exec(ctx, `INSERT INTO invoices (taxpayer_id, source_system, source_id, capture_method, invoice_number, direction, type,
			issue_date, period, currency, customer_tax_number, customer_name, tax_exclusive_amount, tax_amount, tax_inclusive_amount,
			payable_amount, tax_summary_source, ettn, profile)
		VALUES ($1, 'test', 'EF1', 'manual', 'ABC2026000000042', 'incoming', 'SATIS', now()::date, to_char(now(), 'YYYY-MM'), 'TRY',
			'9000000017', 'Örnek Satıcı', 100, 20, 120, 120, 'header_estimate', 'f47ac10b-58cc-4372-a567-0e02b2c3d479', 'TICARIFATURA')`, tp)
	must(err)
	reader.answer = `{"kind":"purchase_invoice","fields":{"date":{"value":"` + day + `","confidence":0.95},"vendor_tax_number":{"value":"9000000017","confidence":0.95},"receipt_number":{"value":"abc2026000000042","confidence":0.95},"total_amount":{"value":"120,00","confidence":0.95},"buyer_tax_number":{"value":"` + taxID + `","confidence":0.95},"document_kind":{"value":"e-Fatura","confidence":0.9}}}`
	v, err = svc.Capture(ctx, sc, user, "d.png", png("id"), "")
	must(err)
	if !slices.Equal(v.Checks, []string{CodeAlreadyInInvoices}) || kindOf(v) != extract.DocKindEFatura {
		t.Fatalf("already invoiced %+v", v)
	}
	// Aynı ETTN, farklı okunan numara: yine bulunur.
	reader.answer = `{"kind":"purchase_invoice","fields":{"date":{"value":"` + day + `","confidence":0.95},"vendor_tax_number":{"value":"9000000017","confidence":0.95},"total_amount":{"value":"121,00","confidence":0.95},"buyer_tax_number":{"value":"` + taxID + `","confidence":0.95},"document_kind":{"value":"e_fatura","confidence":0.9},"ettn":{"value":"F47AC10B-58CC-4372-A567-0E02B2C3D479","confidence":0.9}}}`
	v, err = svc.Capture(ctx, sc, user, "e.png", png("ie"), "")
	must(err)
	if !slices.Equal(v.Checks, []string{CodeAlreadyInInvoices}) {
		t.Fatalf("already invoiced by ettn %+v", v)
	}
	e, err := svc.Expense(ctx, sc, v.Draft.UUID)
	must(err)
	if !slices.Equal(e.Checks, []string{CodeAlreadyInInvoices}) {
		t.Fatalf("badge %v", e.Checks)
	}

	// Kilitli geçen aya ait fiş sonradan gelir: OUT_OF_PERIOD (bu aya yazılır).
	past := now.AddDate(0, -2, 0)
	_, err = pool.Exec(ctx, `INSERT INTO period_locks (organization_id, engagement_id, taxpayer_id, period, locked_at) VALUES ($1, $2, $3, $4, now() - interval '1 hour')`,
		org, eng, tp, past.Format("2006-01"))
	must(err)
	reader.answer = `{"kind":"expense_receipt","fields":{"date":{"value":"` + past.Format("02.01.2006") + `","confidence":0.95},"vendor_tax_number":{"value":"9000000017","confidence":0.95},"total_amount":{"value":"45,00","confidence":0.95}}}`
	v, err = svc.Capture(ctx, sc, user, "f.png", png("if"), "")
	must(err)
	if !slices.Equal(v.Checks, []string{rules.CodeOutOfPeriod}) {
		t.Fatalf("late %+v", v)
	}
	var period, variant string
	must(pool.QueryRow(ctx, `SELECT period, params->>'variant' FROM data_warnings WHERE engagement_id = $1 AND entity_type = 'expense' AND code = 'OUT_OF_PERIOD'`, eng).Scan(&period, &variant))
	if period != now.Format("2006-01") || variant != "expense_lock" {
		t.Fatalf("late warning %s %s", period, variant)
	}
}
