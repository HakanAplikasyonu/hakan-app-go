package copilot

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/ai/provider"
	aitools "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/ai/tools"
	aiusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/ai/usecase"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/journals"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/orgctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rbac"
)

// fakeAccounts is an account plan and a recorder of proposals (no
// database). A nil plan means no plan is loaded.
type fakeAccounts struct {
	plan     []journals.PlanAccount
	proposed []journals.AccountChangeInput
	err      error
}

func (f *fakeAccounts) CheckAccountTarget(_ context.Context, _ engagementctx.Scope, code string) ([]string, error) {
	if f.plan == nil {
		return []string{journals.WarnPlanMissing}, nil
	}
	for _, a := range f.plan {
		if a.Code == code {
			if !a.Leaf {
				return nil, journals.ErrAccountIsParent
			}
			return []string{}, nil
		}
	}
	return nil, journals.ErrAccountNotInPlan
}

func (f *fakeAccounts) SearchAccountPlan(_ context.Context, _ engagementctx.Scope, q string, leafOnly bool, limit int32) ([]journals.PlanAccount, error) {
	out := []journals.PlanAccount{}
	q = Fold(q)
	for _, a := range f.plan {
		if (strings.HasPrefix(a.Code, q) || strings.Contains(Fold(a.Name), q)) && (!leafOnly || a.Leaf) && len(out) < int(limit) {
			out = append(out, a)
		}
	}
	return out, nil
}

func (f *fakeAccounts) ProposeAccountChange(_ context.Context, _ engagementctx.Scope, _ int64, in journals.AccountChangeInput) (journals.AccountChange, error) {
	if f.err != nil {
		return journals.AccountChange{}, f.err
	}
	f.proposed = append(f.proposed, in)
	return journals.AccountChange{UUID: uuid.New(), Period: in.Period, TargetAccount: in.TargetAccount, LineCount: 3, Status: journals.AccountChangeProposed}, nil
}

// An invented plan (no real client's accounts).
var testPlan = []journals.PlanAccount{
	{Code: "760", Name: "PAZARLAMA GİDERLERİ"},
	{Code: "760.01", Name: "KIRTASİYE GİDERLERİ", Leaf: true},
	{Code: "770", Name: "GENEL YÖNETİM GİDERLERİ"},
	{Code: "770.01", Name: "AKARYAKIT", Leaf: true},
	{Code: "770.02", Name: "KIRTASİYE", Leaf: true},
	{Code: "770.03", Name: "TEMSİL", Leaf: true},
}

var testNow = time.Date(2026, 11, 17, 10, 0, 0, 0, istanbul)

func testRefs() []EngagementRef {
	return []EngagementRef{
		{ID: 1, UUID: uuid.New(), TaxpayerTitle: "Atlas Gıda Sanayi A.Ş.", TaxpayerTaxID: "VKN-1"},
		{ID: 2, UUID: uuid.New(), TaxpayerTitle: "Atlas Yapı Ltd. Şti.", TaxpayerTaxID: "VKN-2"},
		{ID: 3, UUID: uuid.New(), TaxpayerTitle: "Deniz Lojistik Ltd. Şti.", TaxpayerTaxID: "VKN-3"},
	}
}

func TestResolvePeriod(t *testing.T) {
	env := changeEnv{Now: testNow, DefaultPeriod: "2026-10"}
	for _, c := range []struct{ phrase, sentence, want string }{
		{"2026-09", "", "2026-09"},
		{"ekim", "", "2026-10"},
		{"Eylül'ün", "", "2026-09"},
		{"aralık", "", "2025-12"}, // in November: last December
		{"mart 2025", "", "2025-03"},
		{"geçen ay", "", "2026-10"},
		{"bu ay", "", "2026-11"},
		{"", "ağustos masraf fişlerinde 770'leri 770.02'ye al", "2026-08"},
		{"", "770'leri 770.02'ye al", "2026-10"}, // the period on screen
		{"belirsiz", "", "2026-10"},
	} {
		env.Sentence = c.sentence
		if got := resolvePeriod(c.phrase, env); got != c.want {
			t.Errorf("resolvePeriod(%q, %q) = %q, want %q", c.phrase, c.sentence, got, c.want)
		}
	}
	// Without a period on screen: the month being closed.
	if got := resolvePeriod("", changeEnv{Now: testNow}); got != "2026-10" {
		t.Fatalf("default: %q", got)
	}
}

func TestResolveTaxpayer(t *testing.T) {
	refs := testRefs()
	env := changeEnv{Refs: refs}
	if e, q := resolveTaxpayer("Deniz", env); q != nil || e.ID != 3 {
		t.Fatalf("by name: %+v %+v", e, q)
	}
	if e, q := resolveTaxpayer("VKN-2", env); q != nil || e.ID != 2 {
		t.Fatalf("by tax id: %+v %+v", e, q)
	}
	// Two fit "Atlas": asked back with both, never guessed.
	_, q := resolveTaxpayer("Atlas", env)
	if q == nil || q.Reason != AskTaxpayerAmbiguous || len(q.Options) != 2 {
		t.Fatalf("ambiguous: %+v", q)
	}
	if e, q := resolveTaxpayer("atlas gıda", env); q != nil || e.ID != 1 {
		t.Fatalf("two words: %+v %+v", e, q)
	}
	if _, q := resolveTaxpayer("Yok Böyle", env); q == nil || q.Reason != AskTaxpayerNotFound {
		t.Fatalf("not found: %+v", q)
	}
	// No name: the sentence; nothing there → asked.
	env.Sentence = "bu mükellefin ekim fişlerinde 770'leri 770.02'ye al"
	if _, q := resolveTaxpayer("", env); q == nil || q.Reason != AskTaxpayer {
		t.Fatalf("none named: %+v", q)
	}
	env.Sentence = "Deniz'in ekim fişlerinde 770'leri 770.02'ye al"
	if e, q := resolveTaxpayer("", env); q != nil || e.ID != 3 {
		t.Fatalf("from sentence: %+v %+v", e, q)
	}
	// The panel of one taxpayer: that one.
	if e, q := resolveTaxpayer("Atlas", changeEnv{Refs: refs[2:]}); q != nil || e.ID != 3 {
		t.Fatalf("panel: %+v %+v", e, q)
	}
}

func TestCodeTokens(t *testing.T) {
	taxID := strings.Repeat("9", 10) // a tax id is not an account code
	got := codeTokens("2026-10 döneminde " + taxID + " VKN'li mükellefin 770 ile başlayan 15.10.2026 satırlarını 760.01'e, 770.xx'e değil")
	if want := []string{"770", "760.01"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("tokens: %v", got)
	}
}

func TestResolveTarget(t *testing.T) {
	ctx := context.Background()
	plan := &fakeAccounts{plan: testPlan}
	sc := engagementctx.Scope{}
	run := func(sentence string, a accountChangeArgs) (string, *Question) {
		t.Helper()
		code, _, q, err := resolveTarget(ctx, plan, sc, a, codeTokens(sentence))
		if err != nil {
			t.Fatal(err)
		}
		return code, q
	}
	if code, q := run("770'leri 760.01'e al", accountChangeArgs{TargetAccount: "760.01"}); q != nil || code != "760.01" {
		t.Fatalf("code: %q %+v", code, q)
	}
	// A code the sentence does not write does not count; no name → asked.
	if _, q := run("770'leri kırtasiyeye al", accountChangeArgs{TargetAccount: "760.01"}); q == nil || q.Reason != AskTarget {
		t.Fatalf("invented code: %+v", q)
	}
	// "kırtasiye" fits two leaf accounts: both offered, none picked.
	_, q := run("770'leri kırtasiyeye al", accountChangeArgs{TargetAccount: "760.01", TargetName: "kırtasiye"})
	if q == nil || q.Reason != AskTargetAmbiguous || !reflect.DeepEqual(q.Options, []string{"760.01 KIRTASİYE GİDERLERİ", "770.02 KIRTASİYE"}) {
		t.Fatalf("ambiguous name: %+v", q)
	}
	if code, q := run("770'leri temsile al", accountChangeArgs{TargetName: "temsil"}); q != nil || code != "770.03" {
		t.Fatalf("one name: %q %+v", code, q)
	}
	if _, q := run("770'leri reklama al", accountChangeArgs{TargetName: "reklam"}); q == nil || q.Reason != AskTargetNotFound {
		t.Fatalf("no name: %+v", q)
	}
	// Not in the plan: close accounts by name.
	_, q = run("770'leri 760.09'a al", accountChangeArgs{TargetAccount: "760.09", TargetName: "kırtasiye"})
	if q == nil || q.Reason != AskTargetNotInPlan || len(q.Options) != 2 {
		t.Fatalf("not in plan: %+v", q)
	}
	// A group account: its sub accounts.
	_, q = run("satırları 770'e al", accountChangeArgs{TargetAccount: "770"})
	if q == nil || q.Reason != AskTargetParent || len(q.Options) != 3 {
		t.Fatalf("parent: %+v", q)
	}
	// No plan loaded: the code stands with a warning.
	code, warnings, q, err := resolveTarget(ctx, &fakeAccounts{}, sc, accountChangeArgs{TargetAccount: "760.01"}, []string{"760.01"})
	if err != nil || q != nil || code != "760.01" || !reflect.DeepEqual(warnings, []string{journals.WarnPlanMissing}) {
		t.Fatalf("no plan: %q %v %+v %v", code, warnings, q, err)
	}
	if _, q := run("bunları düzelt", accountChangeArgs{}); q == nil || q.Reason != AskTarget {
		t.Fatalf("no target: %+v", q)
	}
}

func TestResolvePrefix(t *testing.T) {
	ctx := context.Background()
	plan := &fakeAccounts{plan: testPlan}
	run := func(sentence string, a accountChangeArgs) (string, *Question) {
		t.Helper()
		p, q, err := resolvePrefix(ctx, plan, engagementctx.Scope{}, a, sentence, "760.01", codeTokens(sentence))
		if err != nil {
			t.Fatal(err)
		}
		return p, q
	}
	s := "ekim masraf fişlerinde 770 ile başlayan kırtasiye satırlarını 760.01'e al"
	if p, q := run(s, accountChangeArgs{AccountPrefix: "770", TargetAccount: "760.01"}); q != nil || p != "770" {
		t.Fatalf("given: %q %+v", p, q)
	}
	// Narrower than the sentence's code: kept.
	if p, q := run(s, accountChangeArgs{AccountPrefix: "770.02"}); q != nil || p != "770.02" {
		t.Fatalf("narrower: %q %+v", p, q)
	}
	// Missing or invented by the model: the code the sentence writes.
	if p, q := run(s, accountChangeArgs{}); q != nil || p != "770" {
		t.Fatalf("derived: %q %+v", p, q)
	}
	if p, q := run(s, accountChangeArgs{AccountPrefix: "7"}); q != nil || p != "770" {
		t.Fatalf("broader: %q %+v", p, q)
	}
	// No current code in the sentence: asked, even when the model gave one.
	none := "ekim kırtasiye satırlarını 760.01'e al"
	for _, a := range []accountChangeArgs{{}, {AccountPrefix: "770"}, {CurrentAccountName: "akaryakıt"}} {
		if p, q := run(none, a); q == nil || q.Reason != AskPrefix || p != "" {
			t.Fatalf("missing %+v: %q %+v", a, p, q)
		}
	}
	// Two current codes: asked with both.
	if _, q := run("770 ve 780 satırlarını 760.01'e al", accountChangeArgs{}); q == nil || q.Reason != AskPrefixAmbiguous || len(q.Options) != 2 {
		t.Fatalf("two codes: %+v", q)
	}
	// The sentence names the current account by name: found in the plan.
	if p, q := run("akaryakıt hesabındaki satırları 760.01'e al", accountChangeArgs{CurrentAccountName: "akaryakıt"}); q != nil || p != "770.01" {
		t.Fatalf("by name: %q %+v", p, q)
	}
	if _, q := run("kırtasiye hesabındaki satırları 760.01'e al", accountChangeArgs{CurrentAccountName: "kırtasiye"}); q == nil || q.Reason != AskPrefixAmbiguous {
		t.Fatalf("by name, two: %+v", q)
	}
}

// The tool records a proposal with the sentence and the arguments, asks
// instead of proposing when the prefix is missing, and handles one
// request per run.
func TestProposeAccountChangeTool(t *testing.T) {
	ctx := context.Background()
	refs := testRefs()
	ac := &fakeAccounts{plan: testPlan}
	sentence := "Deniz'in ekim masraf fişlerinde 770 ile başlayan kırtasiye satırlarını 760.01'e al"
	tool := &proposeAccountChangeTool{ac: ac, env: changeEnv{OrganizationID: 7, Sentence: sentence, Refs: refs, Now: testNow, DefaultPeriod: "2026-10"}, state: &accountChangeState{}}
	args, _ := json.Marshal(map[string]any{"taxpayer": "Deniz", "period": "ekim", "kind": "expense", "account_prefix": "770", "text": "kırtasiye", "target_account": "760.01"})
	res, err := tool.Run(ctx, aitools.Env{UserID: 5}, args)
	if err != nil || res.IsError {
		t.Fatalf("run: %+v %v", res, err)
	}
	if len(ac.proposed) != 1 {
		t.Fatalf("proposed: %+v", ac.proposed)
	}
	in := ac.proposed[0]
	if in.Period != "2026-10" || in.Kind != "expense" || in.AccountPrefix != "770" || in.Text != "kırtasiye" || in.TargetAccount != "760.01" {
		t.Fatalf("input: %+v", in)
	}
	if in.Request == nil || in.Request.Sentence != sentence || in.Request.Tool != ToolProposeAccountChange || string(in.Request.Args) != string(args) {
		t.Fatalf("request: %+v", in.Request)
	}
	out := tool.state.get()
	if out == nil || out.Change == nil || out.EngagementUUID != refs[2].UUID {
		t.Fatalf("outcome: %+v", out)
	}
	notes := accountChangeNotes(out)
	if len(notes) != 1 || notes[0].Code != NoteAccountChange || notes[0].ChangeUUID == nil || notes[0].Count != 3 || notes[0].Period != "2026-10" {
		t.Fatalf("notes: %+v", notes)
	}
	// A second call in the same run does nothing.
	if res, _ := tool.Run(ctx, aitools.Env{UserID: 5}, args); !res.IsError || len(ac.proposed) != 1 {
		t.Fatalf("second: %+v", res)
	}

	// No current code in the sentence: a question, no proposal.
	ac.proposed = nil
	tool = &proposeAccountChangeTool{ac: ac, env: changeEnv{OrganizationID: 7, Sentence: "Deniz'in kırtasiye satırlarını 760.01'e al", Refs: refs, Now: testNow}, state: &accountChangeState{}}
	args, _ = json.Marshal(map[string]any{"taxpayer": "Deniz", "account_prefix": "770", "target_account": "760.01"})
	res, err = tool.Run(ctx, aitools.Env{UserID: 5}, args)
	if err != nil || !strings.Contains(res.Content, AskPrefix) || len(ac.proposed) != 0 {
		t.Fatalf("missing prefix: %+v %v %+v", res, err, ac.proposed)
	}
	notes = accountChangeNotes(tool.state.get())
	if len(notes) != 1 || notes[0].Code != NoteAccountChangeQuestion || notes[0].Question != AskPrefix {
		t.Fatalf("question notes: %+v", notes)
	}

	// Ambiguous taxpayer: a question with both candidates.
	tool = &proposeAccountChangeTool{ac: ac, env: changeEnv{OrganizationID: 7, Sentence: "Atlas 770'leri 760.01'e al", Refs: refs, Now: testNow}, state: &accountChangeState{}}
	args, _ = json.Marshal(map[string]any{"taxpayer": "Atlas", "account_prefix": "770", "target_account": "760.01"})
	if _, err := tool.Run(ctx, aitools.Env{}, args); err != nil {
		t.Fatal(err)
	}
	if o := tool.state.get(); o == nil || o.Question == nil || o.Question.Reason != AskTaxpayerAmbiguous || len(o.Question.Options) != 2 || len(ac.proposed) != 0 {
		t.Fatalf("ambiguous: %+v", o)
	}

	// No matching line: asked to widen the filter.
	ac.err = journals.ErrNoMatchingLines
	tool = &proposeAccountChangeTool{ac: ac, env: changeEnv{OrganizationID: 7, Sentence: "Deniz 770'leri 760.01'e al", Refs: refs, Now: testNow}, state: &accountChangeState{}}
	args, _ = json.Marshal(map[string]any{"taxpayer": "Deniz", "account_prefix": "770", "target_account": "760.01"})
	if _, err := tool.Run(ctx, aitools.Env{}, args); err != nil {
		t.Fatal(err)
	}
	if o := tool.state.get(); o == nil || o.Question == nil || o.Question.Reason != AskNoLines {
		t.Fatalf("no lines: %+v", o)
	}
}

// The AI planner offers the account change tools only with the journal
// permissions, and a proposal is the answer of a run even without
// propose_plan. The model is the scripted fake provider.
func TestAIPlannerAccountChange(t *testing.T) {
	refs := testRefs()
	sentence := "Deniz'in ekim masraf fişlerinde 770 ile başlayan kırtasiye satırlarını 760.01'e al"
	newPlanner := func(fake *provider.Fake, ac AccountChanger, perms ...string) *AIPlanner {
		ai := aiusecase.New(&aiusecase.Backend{Provider: fake, Model: "test-model"}, nil, nil, aiusecase.Options{})
		pl := NewAIPlanner(ai, ac).(*AIPlanner)
		pl.Scope = func(context.Context) (orgctx.Scope, bool) {
			return orgctx.Scope{ID: 7, Permissions: perms}, true
		}
		return pl
	}
	in := PlanInput{Viewer: Viewer{OrganizationID: 7, UserID: 5}, Command: sentence, Now: testNow, Engagements: refs}

	ac := &fakeAccounts{plan: testPlan}
	fake := &provider.Fake{Responses: []provider.Response{
		provider.FakeToolCall("t1", ToolProposeAccountChange, map[string]any{
			"taxpayer": "Deniz", "period": "ekim", "kind": "expense", "account_prefix": "770", "text": "kırtasiye", "target_account": "760.01",
		}),
		provider.FakeText("Öneri hazır."),
	}}
	d, err := newPlanner(fake, ac, rbac.PermTenantEngagementsRead, rbac.PermTenantJournalsRead, rbac.PermTenantJournalsWrite).Plan(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	if len(ac.proposed) != 1 || len(d.Steps) != 0 || len(d.Notes) != 1 || d.Notes[0].Code != NoteAccountChange {
		t.Fatalf("draft: %+v proposed: %d", d, len(ac.proposed))
	}
	names := map[string]bool{}
	for _, tl := range fake.Requests[0].Tools {
		names[tl.Name] = true
	}
	if !names[ToolProposeAccountChange] || !names[ToolLookupAccountPlan] {
		t.Fatalf("tools offered: %v", names)
	}

	// Without journal write the tool is not offered, and a call is refused.
	ac = &fakeAccounts{plan: testPlan}
	fake = &provider.Fake{Responses: []provider.Response{
		provider.FakeToolCall("t1", ToolProposeAccountChange, map[string]any{"taxpayer": "Deniz", "account_prefix": "770", "target_account": "760.01"}),
		provider.FakeText("Yapamıyorum."),
	}}
	if _, err := newPlanner(fake, ac, rbac.PermTenantEngagementsRead, rbac.PermTenantJournalsRead).Plan(context.Background(), in); err != ErrNoProposal {
		t.Fatalf("no permission: %v", err)
	}
	for _, tl := range fake.Requests[0].Tools {
		if tl.Name == ToolProposeAccountChange {
			t.Fatal("propose_account_change offered without journals.write")
		}
	}
	if len(ac.proposed) != 0 {
		t.Fatalf("proposed without permission: %+v", ac.proposed)
	}

	// The panel of one taxpayer: a run without a proposal or a question is
	// not an answer.
	fake = &provider.Fake{Responses: []provider.Response{provider.FakeText("Anlamadım.")}}
	in.Engagements, in.AccountChangeOnly = refs[2:], true
	if _, err := newPlanner(fake, ac, rbac.PermTenantJournalsWrite).Plan(context.Background(), in); err != errNoAccountChange {
		t.Fatalf("panel: %v", err)
	}
}
