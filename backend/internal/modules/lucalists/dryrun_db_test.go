package lucalists

import (
	"context"
	"errors"
	"testing"

	ae "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/accountingexport"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/testdb"
)

// Banka listesi uydurma veriyle: karşı hesabı grup hesabı olan hareket
// dosyaya girmez ve hesabıyla raporlanır; kuru çalıştırma aynı raporu verir
// ama hiçbir şey kaydetmez (ardından gelen gerçek çıktı belgeyi yine alır);
// plan yüklü değilse rapor bunu söyler; ikinci çıktıda belge "daha önce
// aktarıldı" satırında tarihiyle görünür.
func TestBankListPlanCheckAndDryRun(t *testing.T) {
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
	tp := d.Taxpayer(t, "legal", "1288331521")
	eng := d.Engagement(t, org, tp)
	sc := engagementctx.Scope{ID: eng, OrganizationID: org, TaxpayerID: tp}

	var box int64
	must(pool.QueryRow(ctx, `INSERT INTO cash_boxes (taxpayer_id, name, currency) VALUES ($1, 'Örnek Banka TL', 'TRY') RETURNING id`, tp).Scan(&box))
	_, err := pool.Exec(ctx, `INSERT INTO bank_ledger_accounts (organization_id, engagement_id, taxpayer_id, cash_box_id, account_code)
		VALUES ($1, $2, $3, $4, '102.01')`, org, eng, tp, box)
	must(err)
	move := func(src, desc, account string) {
		t.Helper()
		var id int64
		must(pool.QueryRow(ctx, `
			INSERT INTO bank_transactions (taxpayer_id, cash_box_id, source_system, source_id, capture_method,
				booked_at, transaction_date, debit_credit, amount, currency, description, period)
			VALUES ($1, $2, 'bank_test', $3, 'api', '2026-10-05', '2026-10-05', 'B', 50, 'TRY', $4, '2026-10')
			RETURNING id`, tp, box, src, desc).Scan(&id))
		_, err := pool.Exec(ctx, `INSERT INTO bank_transaction_postings (organization_id, engagement_id, taxpayer_id, bank_transaction_id,
			account_code, account_name, status, confidence, source, reason, approved_at) VALUES ($1, $2, $3, $4, $5, 'Örnek hesap', 'approved', 1, 'manual', '', now())`,
			org, eng, tp, id, account)
		must(err)
	}
	move("b-1", "Havale masrafı", "780")
	move("b-2", "Kira ödemesi", "770.01")

	// The plan gate's answer for a plan where 780 has sub-accounts.
	gate := func(_ context.Context, _ engagementctx.Scope, _ string, entries []ae.Entry, _ bool) ([]ae.Issue, error) {
		var out []ae.Issue
		for _, e := range entries {
			for i, l := range e.Lines {
				if l.Account == "780" {
					out = append(out, ae.Issue{Code: SkipNotInPlan, Severity: ae.SeverityBlocker, EntryNo: e.No, Line: i + 1,
						Params: map[string]any{"account": "780", "reason": ae.PlanReasonGroupAccount}})
				}
			}
		}
		return out, nil
	}
	known := true
	svc := New(pool).WithPlanGate(gate).WithPlanKnown(func(context.Context, engagementctx.Scope, string) (bool, error) { return known, nil })
	recorded := func() int {
		t.Helper()
		var n int
		must(pool.QueryRow(ctx, `SELECT COUNT(*) FROM expense_export_documents WHERE engagement_id = $1`, eng).Scan(&n))
		return n
	}

	dry, err := svc.Export(ctx, sc, user, BankTransactions, Input{Period: "2026-10", DryRun: true})
	must(err)
	if dry.Report.Exported != 1 || len(dry.Data) != 0 || dry.Report.PlanUnknown || recorded() != 0 {
		t.Fatalf("dry run = %+v, recorded %d", dry.Report, recorded())
	}
	if len(dry.Report.Skipped) != 1 || dry.Report.Skipped[0].Reason != SkipGroupAccount || dry.Report.Skipped[0].Account != "780" ||
		dry.Report.Skipped[0].DocumentNo == "" {
		t.Fatalf("dry run skipped = %+v", dry.Report.Skipped)
	}

	// No plan loaded: the gate finds nothing, the report says "unknown".
	known = false
	blind, err := New(pool).WithPlanGate(func(context.Context, engagementctx.Scope, string, []ae.Entry, bool) ([]ae.Issue, error) {
		return nil, nil
	}).
		WithPlanKnown(func(context.Context, engagementctx.Scope, string) (bool, error) { return known, nil }).
		Export(ctx, sc, user, BankTransactions, Input{Period: "2026-10", DryRun: true})
	must(err)
	if !blind.Report.PlanUnknown || blind.Report.Exported != 2 || len(blind.Report.Skipped) != 0 {
		t.Fatalf("without a plan = %+v", blind.Report)
	}
	known = true

	// The real export writes what the dry run counted.
	res, err := svc.Export(ctx, sc, user, BankTransactions, Input{Period: "2026-10"})
	must(err)
	if res.Report.Exported != dry.Report.Exported || len(res.Report.Skipped) != 1 || len(res.Data) == 0 || recorded() != 1 {
		t.Fatalf("export = %+v, recorded %d", res.Report, recorded())
	}

	// Second run: nothing goes; the report names both documents and why.
	again, err := svc.Export(ctx, sc, user, BankTransactions, Input{Period: "2026-10", DryRun: true})
	if !errors.Is(err, ErrNothingToExport) {
		t.Fatalf("second run = %v", err)
	}
	if len(again.Report.AlreadyExported) != 1 || again.Report.AlreadyExported[0].ExportedAt == "" || len(again.Report.Skipped) != 1 {
		t.Fatalf("second run report = %+v", again.Report)
	}
}
