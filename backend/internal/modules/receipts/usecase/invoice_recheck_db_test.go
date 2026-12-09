package usecase

import (
	"context"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/model"
	invoicerepo "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/repository"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/ublmap"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/extract"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/invoicecheck"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/engine"
	warnrepo "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/repository"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/testdb"
)

type recheckFixture struct {
	ctx    context.Context
	svc    *Service
	reader *fakeReader
	sc     engagementctx.Scope
	user   int64
	taxID  string
	must   func(error)
}

// newRecheckFixture: an office, a taxpayer (random fake tax ID) and the
// receipt service against Postgres.
func newRecheckFixture(t *testing.T, prefix string) (recheckFixture, *testdb.DB) {
	t.Helper()
	ctx := context.Background()
	d := testdb.Open(t)
	pool := d.Pool
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	var org, tp, eng, user int64
	var taxID string
	tag := time.Now().Format("150405.000000")
	must(pool.QueryRow(ctx, `INSERT INTO organizations (slug, name) VALUES ($1, 'R') RETURNING id`, prefix+"-"+tag).Scan(&org))
	must(pool.QueryRow(ctx, `INSERT INTO taxpayers (kind, tax_id, title) VALUES ('legal', '1'||lpad((floor(random() * 900000000))::bigint::text, 9, '0'), 'Deniz Gıda Ltd. Şti.') RETURNING id, tax_id`).Scan(&tp, &taxID))
	must(pool.QueryRow(ctx, `INSERT INTO engagements (organization_id, taxpayer_id) VALUES ($1, $2) RETURNING id`, org, tp).Scan(&eng))
	must(pool.QueryRow(ctx, `INSERT INTO users (email, password_hash, name, surname) VALUES ($1, 'x', 'A', 'B') RETURNING id`, tag+"@example.test").Scan(&user))
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM organizations WHERE id = $1`, org)
		for _, tbl := range []string{"expenses", "invoices", "taxpayer_vehicles", "attachments"} {
			_, _ = pool.Exec(ctx, `DELETE FROM `+tbl+` WHERE taxpayer_id = $1`, tp)
		}
		_, _ = pool.Exec(ctx, `DELETE FROM taxpayers WHERE id = $1`, tp)
		_, _ = pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, user)
	})
	q := db.New(pool)
	reader := &fakeReader{}
	svc := New(pool, nopStore{}, reader, &recReviewer{}, engine.New(warnrepo.NewWarnings(q), warnrepo.NewConfig(q)), nil)
	return recheckFixture{
		ctx: ctx, svc: svc, reader: reader, user: user, taxID: taxID, must: must,
		sc: engagementctx.Scope{ID: eng, OrganizationID: org, TaxpayerID: tp},
	}, d
}

// Masraf olarak yüklenen e-Fatura, entegratörden (ya da UBL ile) sonradan
// gelince de yakalanır: fatura kaydedilirken onaylanmamış masrafa
// RECEIPT_ALREADY_IN_INVOICES yazılır. e-Arşiv ve onaylanmış masraf
// uyarılmaz; aynı fatura ikinci kez gelince uyarı çoğalmaz. Uydurma VKN'ler.
func TestInvoiceArrivingAfterReceiptRaisesAlreadyInInvoices(t *testing.T) {
	f, d := newRecheckFixture(t, "rr")
	ctx, svc, sc, must := f.ctx, f.svc, f.sc, f.must
	pool := d.Pool

	// The UBL invoice that arrives later: seller TCKN 12345678901 (the
	// fixture's customer, read here as the seller of an incoming invoice),
	// number GIB2026000000001, ETTN 6a2c1d2e-….
	raw, err := os.ReadFile("../../invoices/ublmap/testdata/temelfatura-satis.xml")
	must(err)
	mapped, err := ublmap.MapXML(raw, ublmap.Options{OwnTaxID: "1288331521"})
	must(err)
	inv := mapped.Invoice
	inv.Direction = model.DirectionIncoming
	seller := inv.Counterparty.TaxNumber
	if seller == "" {
		seller = inv.Counterparty.IdentityNumber
	}

	day := time.Now().AddDate(0, 0, -1).Format("02.01.2006")
	capture := func(name, fields string) View {
		t.Helper()
		f.reader.answer = `{"kind":"purchase_invoice","fields":{"date":{"value":"` + day + `","confidence":0.95},"buyer_tax_number":{"value":"` + f.taxID + `","confidence":0.95},` + fields + `}}`
		v, err := svc.Capture(ctx, sc, f.user, name+".png", png("rr"+name), "")
		must(err)
		if v.Draft == nil || slices.Contains(v.Checks, CodeAlreadyInInvoices) {
			t.Fatalf("%s before the invoice: %+v", name, v)
		}
		return v
	}
	// By seller + number (number read in lower case).
	byNumber := capture("a", `"vendor_tax_number":{"value":"`+seller+`","confidence":0.95},"receipt_number":{"value":"gib2026000000001","confidence":0.95},"total_amount":{"value":"120,00","confidence":0.95},"document_kind":{"value":"e_fatura","confidence":0.9}`)
	// By ETTN (upper case), no number.
	byETTN := capture("b", `"vendor_tax_number":{"value":"`+seller+`","confidence":0.95},"total_amount":{"value":"121,00","confidence":0.95},"document_kind":{"value":"e_fatura","confidence":0.9},"ettn":{"value":"`+"6A2C1D2E-3F40-4B51-8C62-7D8E9FA0B1C2"+`","confidence":0.9}`)
	// e-Arşiv with the same seller + number: not from the integrator.
	arsiv := capture("c", `"vendor_tax_number":{"value":"`+seller+`","confidence":0.95},"receipt_number":{"value":"GIB2026000000001","confidence":0.95},"total_amount":{"value":"122,00","confidence":0.95},"document_kind":{"value":"e_arsiv","confidence":0.9}`)
	// Already approved: booked, nothing to warn about.
	approved := capture("d", `"vendor_tax_number":{"value":"`+seller+`","confidence":0.95},"receipt_number":{"value":"GIB2026000000001","confidence":0.95},"total_amount":{"value":"123,00","confidence":0.95},"document_kind":{"value":"e_fatura","confidence":0.9}`)
	_, err = pool.Exec(ctx, `UPDATE expenses SET approval_status = 'approved', approved_at = now() WHERE taxpayer_id = $1 AND uuid = $2`, sc.TaxpayerID, approved.Draft.UUID)
	must(err)

	save := func() invoicerepo.SaveResult {
		t.Helper()
		tx, err := pool.Begin(ctx)
		must(err)
		defer func() { _ = tx.Rollback(ctx) }()
		r, err := invoicerepo.SaveInvoice(ctx, tx, sc.TaxpayerID, inv, 0)
		must(err)
		must(tx.Commit(ctx))
		return r
	}
	saved := save()
	if saved.Outcome != invoicerepo.OutcomeCreated {
		t.Fatalf("invoice %+v", saved)
	}

	checks := func(v View) []string {
		t.Helper()
		e, err := svc.Expense(ctx, sc, v.Draft.UUID)
		must(err)
		return e.Checks
	}
	for name, v := range map[string]View{"by number": byNumber, "by ettn": byETTN} {
		if !slices.Contains(checks(v), CodeAlreadyInInvoices) {
			t.Fatalf("%s: %v", name, checks(v))
		}
	}
	for name, v := range map[string]View{"e-arşiv": arsiv, "approved": approved} {
		if slices.Contains(checks(v), CodeAlreadyInInvoices) {
			t.Fatalf("%s flagged: %v", name, checks(v))
		}
	}
	var number, producer string
	must(pool.QueryRow(ctx, `SELECT w.params->>'invoice_number', w.producer FROM data_warnings w JOIN expenses e ON e.id = w.entity_id
		WHERE w.engagement_id = $1 AND w.entity_type = 'expense' AND w.code = $2 AND e.uuid = $3`,
		sc.ID, CodeAlreadyInInvoices, byNumber.Draft.UUID).Scan(&number, &producer))
	if number != "GIB2026000000001" || producer != InvoicedProducer {
		t.Fatalf("warning %s %s", number, producer)
	}

	// The same invoice checked again: one warning per expense, not two.
	tx, err := pool.Begin(ctx)
	must(err)
	if n := invoicecheck.Recheck(ctx, tx, sc.TaxpayerID, saved.InvoiceID); n != 2 {
		t.Fatalf("recheck flagged %d", n)
	}
	must(tx.Commit(ctx))
	var open int
	must(pool.QueryRow(ctx, `SELECT count(*) FROM data_warnings WHERE engagement_id = $1 AND code = $2`, sc.ID, CodeAlreadyInInvoices).Scan(&open))
	if open != 2 {
		t.Fatalf("warnings = %d", open)
	}

	// An expense uploaded after the invoice is caught at upload (and the
	// invoice save no longer matters to it).
	f.reader.answer = `{"kind":"purchase_invoice","fields":{"date":{"value":"` + day + `","confidence":0.95},"buyer_tax_number":{"value":"` + f.taxID + `","confidence":0.95},"vendor_tax_number":{"value":"` + seller + `","confidence":0.95},"receipt_number":{"value":"GIB2026000000001","confidence":0.95},"total_amount":{"value":"124,00","confidence":0.95},"document_kind":{"value":"e_fatura","confidence":0.9}}}`
	late, err := svc.Capture(ctx, sc, f.user, "e.png", png("rre"), "")
	must(err)
	if !slices.Equal(late.Checks, []string{CodeAlreadyInInvoices}) {
		t.Fatalf("upload after the invoice %+v", late)
	}
}

// Ofis plakayı düzeltince plaka kontrolü yeniden çalışır: araçlarda olan
// plakaya düzeltilince PLATE_NOT_REGISTERED kapanır, olmayana düzeltilince
// yeniden açılır, plaka silinince yakıt fişinde PLATE_UNREADABLE olur.
func TestRecheckPlateAfterCorrection(t *testing.T) {
	f, d := newRecheckFixture(t, "rp")
	ctx, svc, sc, must := f.ctx, f.svc, f.sc, f.must
	pool := d.Pool
	q := db.New(pool)

	f.reader.answer = `{"kind":"fuel_receipt","fields":{"date":{"value":"14.10.2026","confidence":0.95},"vendor_tax_number":{"value":"9000000017","confidence":0.95},"total_amount":{"value":"800,00","confidence":0.95},"vehicle_plate":{"value":"06 XY 42","confidence":0.95}}}`
	v, err := svc.Capture(ctx, sc, f.user, "a.png", png("rpa"), extract.KindFuel)
	must(err)
	if v.PlateCheck != "not_registered" {
		t.Fatalf("capture %+v", v)
	}
	e, err := q.GetExpenseByUUID(ctx, db.GetExpenseByUUIDParams{TaxpayerID: sc.TaxpayerID, Uuid: v.Draft.UUID})
	must(err)
	good, ok := extract.Normalize(extract.FieldPlate, "34 AB 1234")
	if !ok {
		t.Fatal("plate")
	}
	_, err = pool.Exec(ctx, `INSERT INTO taxpayer_vehicles (taxpayer_id, plate) VALUES ($1, $2)`, sc.TaxpayerID, good)
	must(err)

	sub := engine.Subject{OrganizationID: sc.OrganizationID, EngagementID: sc.ID, TaxpayerID: sc.TaxpayerID}
	correct := func(plate string, want string, wantChecks []string) {
		t.Helper()
		_, err := q.UpdateExpenseField(ctx, db.UpdateExpenseFieldParams{Field: extract.FieldPlate, TextValue: pgtype.Text{String: plate, Valid: plate != ""}, TaxpayerID: sc.TaxpayerID, ID: e.ID})
		must(err)
		status, err := RecheckPlate(ctx, q, sub, e.ID)
		must(err)
		x, err := svc.Expense(ctx, sc, v.Draft.UUID)
		must(err)
		got := slices.DeleteFunc(slices.Clone(x.Checks), func(c string) bool { return c != CodePlateNotRegistered && c != CodePlateUnreadable })
		if status != want || !slices.Equal(got, wantChecks) {
			t.Fatalf("%q: %s %v", plate, status, x.Checks)
		}
	}
	correct(good, "registered", []string{})
	correct("06 ZZ 99", "not_registered", []string{CodePlateNotRegistered})
	correct("", "unreadable", []string{CodePlateUnreadable})
}
