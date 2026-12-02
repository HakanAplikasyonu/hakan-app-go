package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	ae "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/accountingexport"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/journals"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/engine"
	warnrepo "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/repository"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/testdb"
)

// Masraf çift aktarım koruması (#780): ilk Luca dosyası masrafı işaretler,
// ikincisi onu dışarıda bırakır, "yeniden dahil et" yeniden alır.
func TestExpenseLucaDoubleExportAgainstPostgres(t *testing.T) {
	ctx := context.Background()
	d := testdb.Open(t)
	pool := d.Pool
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	var org, user int64
	tag := time.Now().Format("150405.000000")
	must(pool.QueryRow(ctx, `INSERT INTO organizations (slug, name) VALUES ($1, 'R') RETURNING id`, "lx-"+tag).Scan(&org))
	d.LucaOtherDocType(t, org)
	must(pool.QueryRow(ctx, `INSERT INTO users (email, password_hash, name, surname) VALUES ($1, 'x', 'A', 'B') RETURNING id`, tag+"@example.test").Scan(&user))
	// One taxpayer of the office with its own account plan.
	taxpayer := func(taxID string) engagementctx.Scope {
		t.Helper()
		var tp, eng, imp int64
		must(pool.QueryRow(ctx, `INSERT INTO taxpayers (kind, tax_id, title) VALUES ('legal', $1, 'T') RETURNING id`, taxID).Scan(&tp))
		must(pool.QueryRow(ctx, `INSERT INTO engagements (organization_id, taxpayer_id) VALUES ($1, $2) RETURNING id`, org, tp).Scan(&eng))
		must(pool.QueryRow(ctx, `INSERT INTO account_plan_imports (organization_id, engagement_id, source_format, source_kind, sha256)
			VALUES ($1, $2, 'xlsx', 'trial_balance', repeat('b', 64)) RETURNING id`, org, eng).Scan(&imp))
		_, err := pool.Exec(ctx, `INSERT INTO account_plan_accounts (organization_id, engagement_id, import_id, code, name, main_code, level, is_leaf) VALUES
			($1, $2, $3, '770.01', 'GENEL GİDERLER', '770', 2, true),
			($1, $2, $3, '191.01', 'İNDİRİLECEK KDV %20', '191', 2, true),
			($1, $2, $3, '191.02', 'İNDİRİLECEK KDV %10', '191', 2, true),
			($1, $2, $3, '100.01', 'MERKEZ KASA', '100', 2, true)`, org, eng, imp)
		must(err)
		return engagementctx.Scope{ID: eng, OrganizationID: org, TaxpayerID: tp}
	}
	q := db.New(pool)
	svc := New(pool, nopStore{}, &fakeReader{answer: fuel}, nil, engine.New(warnrepo.NewWarnings(q), warnrepo.NewConfig(q)), nil)
	sc := taxpayer("4730074556")
	eng := sc.ID

	first, err := svc.CreateManualExpense(ctx, sc, user, ManualExpenseInput{Date: "2026-10-12", VendorName: "Örnek Kırtasiye",
		VatLines: []VatLine{{Rate: dd("20"), Base: dd("500"), Tax: dd("100")}, {Rate: dd("10"), Base: dd("200"), Tax: dd("20")}}})
	must(err)

	f, err := svc.ExportExpensesLuca(ctx, sc, user, LucaExportInput{Period: "2026-10"})
	must(err)
	if f.Exported != 1 || f.AlreadyExported != 0 || len(f.Data) == 0 {
		t.Fatalf("first export %+v", f)
	}
	v, err := svc.Expense(ctx, sc, first.UUID)
	must(err)
	if v.ExportedAt == nil || v.ExportedFile == nil || *v.ExportedFile != "masraf_luca_fis_2026-10.xlsx" {
		t.Fatalf("mark %+v %+v", v.ExportedAt, v.ExportedFile)
	}

	// İkinci çıktı: daha önce aktarılan dışarıda, yalnız yeni masraf girer.
	a := dd("250")
	second, err := svc.CreateManualExpense(ctx, sc, user, ManualExpenseInput{Date: "2026-10-13", Amount: &a})
	must(err)
	f, err = svc.ExportExpensesLuca(ctx, sc, user, LucaExportInput{Period: "2026-10"})
	must(err)
	if f.Exported != 1 || f.AlreadyExported != 1 {
		t.Fatalf("second export %+v", f)
	}
	// Aynı dönem bir kez daha: hepsi aktarıldı. Hata "boş dönem" değil,
	// ne zaman aktarıldığını söyleyen "daha önce aktarıldı".
	_, err = svc.ExportExpensesLuca(ctx, sc, user, LucaExportInput{Period: "2026-10"})
	var done *ae.AlreadyExportedError
	if !errors.Is(err, ErrNothingToExport) || !errors.As(err, &done) || done.Count != 2 ||
		done.At.IsZero() || time.Since(done.At) > time.Hour {
		t.Fatalf("third export: %v %+v", err, done)
	}
	// Yeniden dahil et: tek masraf (confirm) ya da hepsi.
	f, err = svc.ExportExpensesLuca(ctx, sc, user, LucaExportInput{Period: "2026-10", ConfirmDocuments: []string{journals.ExpenseDocumentKey(first.UUID)}})
	must(err)
	if f.Exported != 1 || f.AlreadyExported != 1 {
		t.Fatalf("confirm one %+v", f)
	}
	f, err = svc.ExportExpensesLuca(ctx, sc, user, LucaExportInput{Period: "2026-10", IncludeExported: true})
	must(err)
	if f.Exported != 2 || f.AlreadyExported != 0 {
		t.Fatalf("include all %+v", f)
	}
	var confirmed int
	must(pool.QueryRow(ctx, `SELECT count(*) FROM expense_export_documents WHERE engagement_id = $1 AND expense_uuid = $2
		AND confirmed_codes = ARRAY['DOCUMENT_ALREADY_EXPORTED']`, eng, second.UUID).Scan(&confirmed))
	if confirmed != 1 {
		t.Fatalf("re-included rows of the second expense: %d", confirmed)
	}

	// Farklı mükellefte art arda (#780): ilk mükellefin aktarımı ikinciyi
	// etkilemez; ikincinin de kendi ikinci indirmesi "daha önce aktarıldı".
	other := taxpayer("4730074557")
	b := dd("80")
	_, err = svc.CreateManualExpense(ctx, other, user, ManualExpenseInput{Date: "2026-10-20", Amount: &b})
	must(err)
	f, err = svc.ExportExpensesLuca(ctx, other, user, LucaExportInput{Period: "2026-10"})
	must(err)
	if f.Exported != 1 || f.AlreadyExported != 0 {
		t.Fatalf("other taxpayer first export %+v", f)
	}
	for _, s := range []engagementctx.Scope{other, sc} {
		_, err = svc.ExportExpensesLuca(ctx, s, user, LucaExportInput{Period: "2026-10"})
		if !errors.As(err, &done) {
			t.Fatalf("engagement %d again: %v", s.ID, err)
		}
	}
	// A month with no expense at all stays a plain "nothing to export".
	_, err = svc.ExportExpensesLuca(ctx, other, user, LucaExportInput{Period: "2026-11"})
	if !errors.Is(err, ErrNothingToExport) || errors.As(err, &done) {
		t.Fatalf("empty month: %v", err)
	}
}
