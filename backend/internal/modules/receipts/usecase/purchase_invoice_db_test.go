package usecase

import (
	"context"
	"testing"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/extract"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/engine"
	warnrepo "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/repository"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/testdb"
)

// #780 madde 11: mükellefin PDF alış faturası masraf taslağı olur;
// masraf receipt_type = purchase_invoice, ek PDF olarak saklanır. Model
// faturayı fiş sansa da yükleyenin seçimi geçer.
func TestPurchaseInvoicePDFAgainstPostgres(t *testing.T) {
	ctx := context.Background()
	pool := testdb.Open(t).Pool
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	var org, tp, eng, user int64
	tag := time.Now().Format("150405.000000")
	must(pool.QueryRow(ctx, `INSERT INTO organizations (slug, name) VALUES ($1, 'R') RETURNING id`, "pi-"+tag).Scan(&org))
	must(pool.QueryRow(ctx, `INSERT INTO taxpayers (kind, tax_id, title) VALUES ('legal', '4730074556', 'T') RETURNING id`).Scan(&tp))
	must(pool.QueryRow(ctx, `INSERT INTO engagements (organization_id, taxpayer_id) VALUES ($1, $2) RETURNING id`, org, tp).Scan(&eng))
	must(pool.QueryRow(ctx, `INSERT INTO users (email, password_hash, name, surname) VALUES ($1, 'x', 'A', 'B') RETURNING id`, tag+"@example.test").Scan(&user))

	answer := `{"kind":"expense_receipt","kind_confidence":0.7,"fields":{"date":{"value":"12.11.2026","confidence":0.95},"vendor_name":{"value":"Örnek Kırtasiye","confidence":0.9},"receipt_number":{"value":"ABC2026000000123","confidence":0.9},"total_amount":{"value":"1200,00","confidence":0.95},"tax_amount":{"value":"200,00","confidence":0.95},"tax_rate":{"value":"20","confidence":0.9}}}`
	q := db.New(pool)
	svc := New(pool, nopStore{}, &fakeReader{answer: answer}, nil, engine.New(warnrepo.NewWarnings(q), warnrepo.NewConfig(q)), nil)
	sc := engagementctx.Scope{ID: eng, OrganizationID: org, TaxpayerID: tp}
	pdf := []byte("%PDF-1.4\n% uydurma fatura " + tag + "\n")

	v, err := svc.Capture(ctx, sc, user, "fatura.pdf", pdf, extract.KindPurchaseInvoice)
	must(err)
	if v.Draft == nil || v.MediaType != extract.MediaPDF {
		t.Fatalf("view %+v", v)
	}
	var receiptType, attKind, kind string
	must(pool.QueryRow(ctx, `SELECT e.receipt_type, a.kind, c.kind FROM expenses e
		JOIN receipt_captures c ON c.taxpayer_id = e.taxpayer_id AND c.uuid = $2
		JOIN attachments a ON a.id = c.attachment_id
		WHERE e.uuid = $1`, v.Draft.UUID, v.UUID).Scan(&receiptType, &attKind, &kind))
	if receiptType != "purchase_invoice" || attKind != "pdf" || kind != extract.KindPurchaseInvoice {
		t.Fatalf("receipt_type %s attachment %s kind %s", receiptType, attKind, kind)
	}

	// A PDF goes on its own, never as a part of a Z report.
	if _, err := svc.CaptureParts(ctx, sc, user, []Part{{FileName: "a.pdf", Data: pdf}, {FileName: "b.png", Data: png("pi-" + tag)}}, "", ""); err == nil {
		t.Fatal("PDF accepted as a part")
	}
}

// Mobil denetim (#1167): mükellef "Akaryakıt" seçip çeker, model düz fiş
// okur; masraf yine akaryakıt fişi olur (receipt_type = fuel_receipt) ve
// ofisin ayında masraf olarak görünür.
func TestFuelHintWinsOverPlainReceiptAgainstPostgres(t *testing.T) {
	ctx := context.Background()
	pool := testdb.Open(t).Pool
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	var org, tp, eng, user int64
	tag := time.Now().Format("150405.000000")
	must(pool.QueryRow(ctx, `INSERT INTO organizations (slug, name) VALUES ($1, 'R') RETURNING id`, "fuel-"+tag).Scan(&org))
	must(pool.QueryRow(ctx, `INSERT INTO taxpayers (kind, tax_id, title) VALUES ('legal', '4730074556', 'T') RETURNING id`).Scan(&tp))
	must(pool.QueryRow(ctx, `INSERT INTO engagements (organization_id, taxpayer_id) VALUES ($1, $2) RETURNING id`, org, tp).Scan(&eng))
	must(pool.QueryRow(ctx, `INSERT INTO users (email, password_hash, name, surname) VALUES ($1, 'x', 'A', 'B') RETURNING id`, tag+"@example.test").Scan(&user))

	answer := `{"kind":"expense_receipt","kind_confidence":0.6,"fields":{"date":{"value":"12.11.2026","confidence":0.95},"vendor_name":{"value":"Örnek Petrol","confidence":0.9},"total_amount":{"value":"1200,00","confidence":0.95},"tax_amount":{"value":"200,00","confidence":0.95},"tax_rate":{"value":"20","confidence":0.9}}}`
	q := db.New(pool)
	svc := New(pool, nopStore{}, &fakeReader{answer: answer}, nil, engine.New(warnrepo.NewWarnings(q), warnrepo.NewConfig(q)), nil)
	sc := engagementctx.Scope{ID: eng, OrganizationID: org, TaxpayerID: tp}

	v, err := svc.Capture(ctx, sc, user, "fis.png", png("fuel-"+tag), extract.KindFuel)
	must(err)
	if v.Draft == nil || v.Draft.Type != "expense" {
		t.Fatalf("view %+v", v)
	}
	var receiptType, period string
	must(pool.QueryRow(ctx, `SELECT receipt_type, period FROM expenses WHERE uuid = $1`, v.Draft.UUID).Scan(&receiptType, &period))
	if receiptType != "fuel_receipt" || period != "2026-11" {
		t.Fatalf("receipt_type %s period %s", receiptType, period)
	}
}
