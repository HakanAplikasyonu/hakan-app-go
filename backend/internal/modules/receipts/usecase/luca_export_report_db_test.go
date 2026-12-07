package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	ae "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/accountingexport"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/engine"
	warnrepo "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/repository"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/testdb"
)

// Masrafın Luca dosyası neden boş kaldığını söyler (uydurma veriler): plan
// denetiminin reddettiği masraf hesabıyla, daha önce aktarılan masraf
// tarihiyle raporlanır; kuru çalıştırma aynı sayıları verir ve hiçbir şey
// kaydetmez.
func TestExpenseLucaReportAndDryRunAgainstPostgres(t *testing.T) {
	ctx := context.Background()
	d := testdb.Open(t)
	pool := d.Pool
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	org := d.Organization(t)
	d.LucaOtherDocType(t, org)
	user := d.User(t)
	tp := d.Taxpayer(t, "legal", "4730074556")
	eng := d.Engagement(t, org, tp)
	var imp int64
	must(pool.QueryRow(ctx, `INSERT INTO account_plan_imports (organization_id, engagement_id, source_format, source_kind, sha256)
		VALUES ($1, $2, 'xlsx', 'trial_balance', repeat('b', 64)) RETURNING id`, org, eng).Scan(&imp))
	_, err := pool.Exec(ctx, `INSERT INTO account_plan_accounts (organization_id, engagement_id, import_id, code, name, main_code, level, is_leaf) VALUES
		($1, $2, $3, '770.01', 'GENEL GİDERLER', '770', 2, true),
		($1, $2, $3, '191.01', 'İNDİRİLECEK KDV %20', '191', 2, true),
		($1, $2, $3, '100.01', 'MERKEZ KASA', '100', 2, true)`, org, eng, imp)
	must(err)
	sc := engagementctx.Scope{ID: eng, OrganizationID: org, TaxpayerID: tp}
	q := db.New(pool)
	svc := New(pool, nopStore{}, &fakeReader{answer: fuel}, nil, engine.New(warnrepo.NewWarnings(q), warnrepo.NewConfig(q)), nil)

	_, err = svc.CreateManualExpense(ctx, sc, user, ManualExpenseInput{Date: "2026-10-12", VendorName: "Örnek Kırtasiye", ReceiptNumber: "ORN-1",
		VatLines: []VatLine{{Rate: dd("20"), Base: dd("500"), Tax: dd("100")}}})
	must(err)
	recorded := func() int {
		t.Helper()
		var n int
		must(pool.QueryRow(ctx, `SELECT COUNT(*) FROM expense_export_documents WHERE engagement_id = $1`, eng).Scan(&n))
		return n
	}

	// Plan denetimi masrafın ilk hesabını grup hesabı sayarsa masraf
	// dosyaya girmez; "belge yok" hatası nedeni rapor satırıyla taşır.
	refuse := true
	svc.WithLucaPlanGate(func(_ context.Context, _ engagementctx.Scope, _ string, entries []ae.Entry, _ bool) ([]ae.Issue, error) {
		if !refuse {
			return nil, nil
		}
		var out []ae.Issue
		for _, e := range entries {
			out = append(out, ae.Issue{Code: planNotInPlan, Severity: ae.SeverityWarning, EntryNo: e.No, Line: 1,
				Params: map[string]any{"account": e.Lines[0].Account, "reason": ae.PlanReasonGroupAccount}})
		}
		return out, nil
	}).WithLucaPlanKnown(func(context.Context, engagementctx.Scope, string) (bool, error) { return refuse, nil })
	f, err := svc.ExportExpensesLuca(ctx, sc, user, LucaExportInput{Period: "2026-10", DryRun: true})
	if !errors.Is(err, ErrNothingToExport) || f.Exported != 0 || f.NotInPlan != 1 {
		t.Fatalf("refused expense: %v %+v", err, f)
	}
	if len(f.Report.Skipped) != 1 || f.Report.Skipped[0].Reason != ae.IssueAccountIsGroup || f.Report.Skipped[0].Account == "" ||
		f.Report.Skipped[0].DocumentNo != "ORN-1" || f.Report.Skipped[0].Date != "2026-10-12" {
		t.Fatalf("refused expense report: %+v", f.Report)
	}

	// Plan yüklü değil: denetim bir şey bulmaz, rapor "plan bilinmiyor" der.
	refuse = false
	dry, err := svc.ExportExpensesLuca(ctx, sc, user, LucaExportInput{Period: "2026-10", DryRun: true})
	must(err)
	if dry.Exported != 1 || len(dry.Data) != 0 || !dry.Report.PlanUnknown || recorded() != 0 {
		t.Fatalf("dry run %+v, recorded %d", dry, recorded())
	}
	// Gerçek çıktı kuru çalıştırmanın saydığını yazar.
	f, err = svc.ExportExpensesLuca(ctx, sc, user, LucaExportInput{Period: "2026-10"})
	must(err)
	if f.Exported != dry.Exported || len(f.Data) == 0 || recorded() != 1 {
		t.Fatalf("export %+v, recorded %d", f, recorded())
	}
	// İkinci kez: masraf "daha önce aktarıldı" satırında, tarihiyle.
	f, err = svc.ExportExpensesLuca(ctx, sc, user, LucaExportInput{Period: "2026-10", DryRun: true})
	if !errors.Is(err, ErrNothingToExport) || len(f.Report.AlreadyExported) != 1 || f.AlreadyExported != 1 {
		t.Fatalf("second run: %v %+v", err, f.Report)
	}
	at, perr := time.Parse(time.RFC3339, f.Report.AlreadyExported[0].ExportedAt)
	if perr != nil || time.Since(at) > time.Hour || f.Report.AlreadyExported[0].Reason != ae.IssueDocumentAlreadyExported {
		t.Fatalf("already exported row: %+v", f.Report.AlreadyExported[0])
	}
}
