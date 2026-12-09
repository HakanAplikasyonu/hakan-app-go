package copilot

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/ai/provider"
	aiusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/ai/usecase"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/journals"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/orgctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rbac"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rls"
)

// TestAccountChangeToolDB (#1154): a sentence in the command bar becomes an
// account change proposal through the scripted model: the proposal is
// recorded with the sentence and the tool's arguments, the lines do not
// change. On the panel, a sentence without the current code is asked back
// and records nothing; another taxpayer's panel is not reached.
func TestAccountChangeToolDB(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	jsvc := journals.New(f.d.Pool, nil)
	scope := engagementctx.Scope{ID: f.eng1, UUID: f.eng1UUID, OrganizationID: f.org, TaxpayerID: f.tp1}
	// An invented account plan.
	if err := rls.System(ctx, f.d.Pool, "copilot test: account plan", func(ctx context.Context, tx pgx.Tx) error {
		var imp int64
		if err := tx.QueryRow(ctx, `INSERT INTO account_plan_imports (organization_id, engagement_id, source_format, source_kind, sha256)
			VALUES ($1, $2, 'xlsx', 'account_plan', repeat('c', 64)) RETURNING id`, f.org, f.eng1).Scan(&imp); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO account_plan_accounts (organization_id, engagement_id, import_id, code, name, main_code, level, is_leaf)
			VALUES ($1, $2, $3, '770', 'GENEL YÖNETİM GİDERLERİ', '770', 1, false),
			       ($1, $2, $3, '770.01', 'GİDER A', '770', 2, true),
			       ($1, $2, $3, '770.02', 'KIRTASİYE', '770', 2, true),
			       ($1, $2, $3, '100', 'KASA', '100', 1, true)`, f.org, f.eng1, imp)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	day := time.Date(2026, 10, 20, 0, 0, 0, 0, time.UTC)
	ten := decimal.NewFromInt(10)
	var drafts []journals.Draft
	for _, desc := range []string{"kırtasiye", "akaryakıt"} {
		d, err := jsvc.CreateDraft(ctx, scope, f.user, journals.DraftInput{Date: day, Description: desc, DocumentType: "fuel_receipt",
			Lines: []journals.LineInput{{Account: "770.01", Debit: ten}, {Account: "100", Credit: ten}}})
		if err != nil {
			t.Fatal(err)
		}
		drafts = append(drafts, d)
	}

	fake := &provider.Fake{}
	ai := aiusecase.New(&aiusecase.Backend{Provider: fake, Model: "test-model"}, nil, nil, aiusecase.Options{})
	plans := NewPlans(f.svc, NewAIPlanner(ai, jsvc), nil)
	perms := orgctx.Scope{ID: f.org, Permissions: []string{rbac.PermTenantEngagementsRead, rbac.PermTenantJournalsRead, rbac.PermTenantJournalsWrite}}
	v := Viewer{OrganizationID: f.org, UserID: f.user, Has: allPerms}

	sentence := "Atlas'ın ekim masraf fişlerinde 770 ile başlayan kırtasiye satırlarını 770.02'ye al"
	fake.Responses = []provider.Response{
		provider.FakeToolCall("t1", ToolLookupAccountPlan, map[string]any{"taxpayer": "Atlas", "query": "kırtasiye"}),
		provider.FakeToolCall("t2", ToolProposeAccountChange, map[string]any{
			"taxpayer": "Atlas", "period": "ekim", "kind": "expense", "account_prefix": "770", "text": "kırtasiye", "target_account": "770.02",
		}),
		provider.FakeToolCall("t3", "propose_plan", map[string]any{"steps": []any{}, "message": "Öneri hazır, onayınızı bekliyor."}),
		provider.FakeText("Tamam."),
	}
	f.scoped(t, f.user, false, func(ctx context.Context) {
		pl, err := plans.Create(orgctx.WithScope(ctx, perms), v, sentence, "")
		if err != nil {
			t.Fatal(err)
		}
		var change *Note
		for i, n := range pl.Notes {
			if n.Code == NoteAccountChange {
				change = &pl.Notes[i]
			}
		}
		if change == nil || change.ChangeUUID == nil || change.EngagementUUID == nil || *change.EngagementUUID != f.eng1UUID ||
			change.Period != "2026-10" || change.Count != 1 || change.Target != "770.02" || len(pl.Steps) != 0 || pl.Command != sentence {
			t.Fatalf("plan: %+v", pl)
		}
		got, err := jsvc.AccountChangeDetail(ctx, scope, *change.ChangeUUID)
		if err != nil {
			t.Fatal(err)
		}
		if got.Status != journals.AccountChangeProposed || got.LineCount != 1 || got.Lines[0].Before != "770.01" ||
			got.Filter.AccountPrefix != "770" || got.Filter.Kind != journals.PreviewExpense {
			t.Fatalf("change: %+v", got)
		}
		// Who asked what: the sentence and the tool's arguments.
		if got.Request == nil || got.Request.Source != journals.RequestSourceCopilot || got.Request.Sentence != sentence ||
			got.Request.Tool != ToolProposeAccountChange {
			t.Fatalf("request: %+v", got.Request)
		}
		var args map[string]string
		if err := json.Unmarshal(got.Request.Args, &args); err != nil || args["account_prefix"] != "770" || args["target_account"] != "770.02" {
			t.Fatalf("request args: %s %v", got.Request.Args, err)
		}
	})
	// Nothing was applied: the lines keep their codes.
	for _, d := range drafts {
		got, err := jsvc.GetDraft(ctx, scope, d.UUID)
		if err != nil {
			t.Fatal(err)
		}
		if got.Items[0].Account != "770.01" {
			t.Fatalf("line changed: %+v", got.Items[0])
		}
	}

	// The panel: no current code in the sentence → asked, nothing recorded.
	fake.Responses = []provider.Response{
		provider.FakeToolCall("t1", ToolProposeAccountChange, map[string]any{"account_prefix": "770", "target_account": "770.02"}),
		provider.FakeToolCall("t2", "propose_plan", map[string]any{"steps": []any{}, "message": "Hangi hesap kodundaki satırlar?"}),
		provider.FakeText("Tamam."),
	}
	f.scoped(t, f.user, false, func(ctx context.Context) {
		pl, err := plans.CreateAccountChange(orgctx.WithScope(ctx, perms), v, "kırtasiye satırlarını 770.02'ye al", "2026-10", f.eng1UUID)
		if err != nil {
			t.Fatal(err)
		}
		var q *Note
		for i, n := range pl.Notes {
			if n.Code == NoteAccountChangeQuestion {
				q = &pl.Notes[i]
			}
		}
		if q == nil || q.Question != AskPrefix || q.ChangeUUID != nil {
			t.Fatalf("question: %+v", pl.Notes)
		}
		items, err := jsvc.AccountChanges(ctx, scope, "")
		if err != nil || len(items) != 1 {
			t.Fatalf("proposals: %d %v", len(items), err)
		}
		// The other taxpayer is not assigned to the user.
		var eng2UUID uuid.UUID
		if err := f.d.Pool.QueryRow(context.Background(), `SELECT uuid FROM engagements WHERE id = $1`, f.eng2).Scan(&eng2UUID); err != nil {
			t.Fatal(err)
		}
		if _, err := plans.CreateAccountChange(orgctx.WithScope(ctx, perms), v, "770'leri 770.02'ye al", "", eng2UUID); err != ErrNotFound {
			t.Fatalf("other engagement: %v", err)
		}
	})
	// Without journal write the panel refuses before asking the model.
	f.scoped(t, f.user, false, func(ctx context.Context) {
		ro := Viewer{OrganizationID: f.org, UserID: f.user, Has: func(p string) bool { return p != rbac.PermTenantJournalsWrite }}
		if _, err := plans.CreateAccountChange(orgctx.WithScope(ctx, perms), ro, "770'leri 770.02'ye al", "", f.eng1UUID); err != ErrForbidden {
			t.Fatalf("read only: %v", err)
		}
	})
}
