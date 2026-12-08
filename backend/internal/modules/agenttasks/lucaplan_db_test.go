package agenttasks

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	ae "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/accountingexport"
)

func heldForAccounts(t Task) int {
	n := 0
	if t.ServerReport == nil {
		return 0
	}
	for _, r := range t.ServerReport.Skipped {
		if r.Reason == ReasonAccountStepPending {
			n++
		}
	}
	return n
}

// Hesap adımı (#1080): Luca'nın hesap planını okuyabilen yardımcı görevi
// alınca dosyalar bekler. Yardımcı planı gönderir (plan_only), sunucu
// Luca'da olmayan hesapları söyler; yardımcı açıp planı yeniden okuyunca
// dosya kurulur ve HAKAN'ın plan kopyasındaki yanlış "grup hesabı" işareti
// Luca'nın dediğine göre düzelir.
func TestAccountStepOpensMissingAccounts(t *testing.T) {
	e := setup(t)
	e.enable(t)
	e.importedBefore(t)
	ctx := context.Background()
	var imp int64
	if err := e.d.Pool.QueryRow(ctx, `INSERT INTO account_plan_imports (organization_id, engagement_id, source_format, source_kind, sha256)
		VALUES ($1, $2, 'xlsx', 'account_plan', repeat('f', 64)) RETURNING id`, e.sc.OrganizationID, e.eng.ID).Scan(&imp); err != nil {
		t.Fatal(err)
	}
	// 102.01 was marked a group account by the old learning; Luca says Alt.
	if _, err := e.d.Pool.Exec(ctx, `INSERT INTO account_plan_accounts (organization_id, engagement_id, import_id, code, name, main_code, level, is_leaf) VALUES
		($1, $2, $3, '102.01', 'ORNEK BANKA', '102', 2, false)`, e.sc.OrganizationID, e.eng.ID, imp); err != nil {
		t.Fatal(err)
	}
	e.lists.needs = []ae.ChartNeed{{Code: "780.01", Name: "ORNEK MASRAF", For: "780"}}

	run, err := e.svc.startExport(ctx, e.sc, ExportInput{EngagementUUIDs: []uuid.UUID{e.engID}, Period: "2026-10", Kinds: []string{FileBank}})
	if err != nil || len(run.Items) != 1 {
		t.Fatalf("run %+v %v", run.Items, err)
	}
	id := run.Items[0].UUID
	ag := e.agent(t, "machine-p-accountstep")
	task, err := e.svc.ClaimWith(ctx, e.sc, id, ag, ClaimOptions{CariStep: true, PlanStep: true})
	if err != nil || task.Status != StatusClaimed || len(task.Files) != 0 || heldForAccounts(task) != 1 || !task.AccountStepPending {
		t.Fatalf("claim %+v %v", task, err)
	}
	if e.lists.calls != 0 {
		t.Fatalf("a file was built at claim: %d", e.lists.calls)
	}

	if _, err := e.svc.CariStep(ctx, e.sc, id, CariStepInput{AgentUUID: ag, PlanOnly: true}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("plan_only without a plan = %v", err)
	}
	plan := &PlanReport{
		Classes: []PlanClass{{Class: "1", Complete: true}, {Class: "7", Complete: true}},
		Accounts: []ae.ChartAccount{
			{Code: "102", Name: "BANKALAR"}, {Code: "102.01", Name: "ORNEK BANKA", Leaf: true},
			{Code: "780", Name: "FINANSMAN GIDERLERI"},
		},
	}
	task, err = e.svc.CariStep(ctx, e.sc, id, CariStepInput{AgentUUID: ag, Plan: plan, PlanOnly: true})
	if err != nil || len(task.Files) != 0 || heldForAccounts(task) != 1 {
		t.Fatalf("plan step %+v %v", task, err)
	}
	if len(task.Accounts) != 1 || task.Accounts[0].Code != "780.01" || task.Accounts[0].For != "780" || task.Accounts[0].Status != AccountPending {
		t.Fatalf("accounts to open %+v", task.Accounts)
	}
	if e.lists.calls != 0 || e.lists.charts == 0 {
		t.Fatalf("plan step built a file or ran without the chart: %d %d", e.lists.calls, e.lists.charts)
	}
	var leaf bool
	if err := e.d.Pool.QueryRow(ctx, `SELECT is_leaf FROM account_plan_accounts WHERE engagement_id = $1 AND code = '102.01'`, e.eng.ID).Scan(&leaf); err != nil || !leaf {
		t.Fatalf("old group mark not corrected: %v %v", leaf, err)
	}

	// The helper opened the account and read the chart again.
	plan.Accounts = append(plan.Accounts, ae.ChartAccount{Code: "780.01", Name: "ORNEK MASRAF", Leaf: true})
	task, err = e.svc.CariStep(ctx, e.sc, id, CariStepInput{AgentUUID: ag, Plan: plan,
		Accounts: []AccountResult{{Code: "780.01", Status: AccountOpened}}})
	if err != nil || task.Status != StatusClaimed || len(task.Files) != 1 || task.Files[0].Kind != FileBank || heldForAccounts(task) != 0 || task.AccountStepPending {
		t.Fatalf("final step %+v %v", task, err)
	}
	if len(task.Accounts) != 1 || task.Accounts[0].Status != AccountOpened {
		t.Fatalf("accounts %+v", task.Accounts)
	}
	var n int
	if err := e.d.Pool.QueryRow(ctx, `SELECT count(*) FROM luca_chart_accounts WHERE engagement_id = $1`, e.eng.ID).Scan(&n); err != nil || n != 4 {
		t.Fatalf("stored chart rows = %d %v", n, err)
	}
	// Reported again (a retried request): the file is built once.
	task, err = e.svc.CariStep(ctx, e.sc, id, CariStepInput{AgentUUID: ag, Plan: plan,
		Accounts: []AccountResult{{Code: "780.01", Status: AccountOpened}}})
	if err != nil || len(task.Files) != 1 || e.lists.calls != 1 {
		t.Fatalf("second final step %+v %v (builds %d)", task, err, e.lists.calls)
	}
}

// Yardımcı planı okuyamadıysa (ya da hesap açılamadıysa) görev takılmaz:
// son bildirimle dosyalar bugünkü gibi kurulur; açılamayan hesap "failed"
// olarak görünür.
func TestAccountStepWithoutChartBuildsAsBefore(t *testing.T) {
	e := setup(t)
	e.enable(t)
	e.importedBefore(t)
	ctx := context.Background()
	run, err := e.svc.startExport(ctx, e.sc, ExportInput{EngagementUUIDs: []uuid.UUID{e.engID}, Period: "2026-10", Kinds: []string{FileBank}})
	if err != nil || len(run.Items) != 1 {
		t.Fatalf("run %+v %v", run.Items, err)
	}
	id := run.Items[0].UUID
	ag := e.agent(t, "machine-p-nochart")
	if task, err := e.svc.ClaimWith(ctx, e.sc, id, ag, ClaimOptions{CariStep: true, PlanStep: true}); err != nil || len(task.Files) != 0 {
		t.Fatalf("claim %+v %v", task, err)
	}
	task, err := e.svc.CariStep(ctx, e.sc, id, CariStepInput{AgentUUID: ag})
	if err != nil || len(task.Files) != 1 || heldForAccounts(task) != 0 || len(task.Accounts) != 0 || e.lists.charts != 0 {
		t.Fatalf("step without a chart %+v %v", task, err)
	}

	// A helper that does not know the step gets its file at claim.
	run, err = e.svc.startExport(ctx, e.sc, ExportInput{EngagementUUIDs: []uuid.UUID{e.engID}, Period: "2026-11", Kinds: []string{FileBank}})
	if err != nil || len(run.Items) != 1 {
		t.Fatalf("run %+v %v", run.Items, err)
	}
	old, err := e.svc.ClaimWith(ctx, e.sc, run.Items[0].UUID, e.agent(t, "machine-p-old"), ClaimOptions{CariStep: true})
	if err != nil || len(old.Files) != 1 || heldForAccounts(old) != 0 {
		t.Fatalf("claim without the account step %+v %v", old, err)
	}
}
