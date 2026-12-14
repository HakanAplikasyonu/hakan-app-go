package asistan

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/agents/documents"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/ai/provider"
	aiusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/ai/usecase"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/copilot"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/doctasks"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/doctasks/missingdocs"
	receipts "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/usecase"
	vat "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/vatforecast/usecase"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/orgctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rbac"
)

// The assistant's turns with fake services (no database, no network): the
// rules without an AI key, the tools under the scripted fake provider, and
// the confirm cards that guard every write.

const org = int64(7)

var testNow = time.Date(2026, 11, 14, 10, 0, 0, 0, time.UTC)

// ---- fakes ----

type memQ struct {
	msgs    []db.AsistanMessage
	actions []db.AsistanAction
}

func (m *memQ) InsertAsistanMessage(_ context.Context, a db.InsertAsistanMessageParams) (db.AsistanMessage, error) {
	r := db.AsistanMessage{ID: int64(len(m.msgs) + 1), Uuid: uuid.New(), OrganizationID: a.OrganizationID, UserID: a.UserID,
		Role: a.Role, Text: a.Text, Payload: a.Payload, BatchKey: a.BatchKey, AgentDocumentID: a.AgentDocumentID,
		CreatedAt: pgtype.Timestamptz{Time: testNow, Valid: true}}
	m.msgs = append(m.msgs, r)
	return r, nil
}

func (m *memQ) ListAsistanMessages(_ context.Context, a db.ListAsistanMessagesParams) ([]db.AsistanMessage, error) {
	var out []db.AsistanMessage
	for _, r := range m.msgs {
		if r.UserID == a.UserID && r.OrganizationID == a.OrganizationID && !r.ArchivedAt.Valid && r.ID > a.AfterID {
			out = append(out, r)
		}
	}
	if len(out) > int(a.Lim) {
		out = out[len(out)-int(a.Lim):]
	}
	return out, nil
}

func (m *memQ) find(user int64, match func(db.AsistanMessage) bool) (db.AsistanMessage, error) {
	for _, r := range m.msgs {
		if r.UserID == user && match(r) {
			return r, nil
		}
	}
	return db.AsistanMessage{}, pgx.ErrNoRows
}

func (m *memQ) GetAsistanMessage(_ context.Context, a db.GetAsistanMessageParams) (db.AsistanMessage, error) {
	return m.find(a.UserID, func(r db.AsistanMessage) bool { return r.Uuid == a.Uuid })
}

func (m *memQ) GetAsistanMessageByID(_ context.Context, a db.GetAsistanMessageByIDParams) (db.AsistanMessage, error) {
	return m.find(a.UserID, func(r db.AsistanMessage) bool { return r.ID == a.ID })
}

func (m *memQ) UpdateAsistanMessagePayload(_ context.Context, a db.UpdateAsistanMessagePayloadParams) (db.AsistanMessage, error) {
	for i := range m.msgs {
		if m.msgs[i].ID == a.ID && m.msgs[i].UserID == a.UserID {
			m.msgs[i].Payload = a.Payload
			return m.msgs[i], nil
		}
	}
	return db.AsistanMessage{}, pgx.ErrNoRows
}

func (m *memQ) ArchiveAsistanMessages(_ context.Context, a db.ArchiveAsistanMessagesParams) (int64, error) {
	n := int64(0)
	for i := range m.msgs {
		if m.msgs[i].UserID == a.UserID && !m.msgs[i].ArchivedAt.Valid {
			m.msgs[i].ArchivedAt = pgtype.Timestamptz{Time: testNow, Valid: true}
			n++
		}
	}
	return n, nil
}

func (m *memQ) InsertAsistanAction(_ context.Context, a db.InsertAsistanActionParams) (db.AsistanAction, error) {
	r := db.AsistanAction{ID: int64(len(m.actions) + 1), Uuid: uuid.New(), OrganizationID: a.OrganizationID, UserID: a.UserID,
		Kind: a.Kind, EngagementID: a.EngagementID, Params: a.Params, Status: ActionPending}
	m.actions = append(m.actions, r)
	return r, nil
}

func (m *memQ) SetAsistanActionMessage(_ context.Context, a db.SetAsistanActionMessageParams) error {
	for i := range m.actions {
		if m.actions[i].ID == a.ID {
			m.actions[i].MessageID = a.MessageID
		}
	}
	return nil
}

func (m *memQ) GetAsistanActionForUpdate(_ context.Context, a db.GetAsistanActionForUpdateParams) (db.GetAsistanActionForUpdateRow, error) {
	for _, r := range m.actions {
		if r.Uuid == a.Uuid && r.UserID == a.UserID {
			return db.GetAsistanActionForUpdateRow{ID: r.ID, Uuid: r.Uuid, OrganizationID: r.OrganizationID, UserID: r.UserID,
				MessageID: r.MessageID, Kind: r.Kind, EngagementID: r.EngagementID, Params: r.Params, Status: r.Status,
				EngagementUuid: engByID[r.EngagementID]}, nil
		}
	}
	return db.GetAsistanActionForUpdateRow{}, pgx.ErrNoRows
}

func (m *memQ) DecideAsistanAction(_ context.Context, a db.DecideAsistanActionParams) (db.AsistanAction, error) {
	for i := range m.actions {
		if m.actions[i].ID == a.ID {
			m.actions[i].Status, m.actions[i].Result = a.Status, a.Result
			return m.actions[i], nil
		}
	}
	return db.AsistanAction{}, pgx.ErrNoRows
}

var (
	atlasEng = uuid.MustParse("00000000-0000-4000-8000-00000000a7a5")
	selinEng = uuid.MustParse("00000000-0000-4000-8000-0000000005e1")
	engByID  = map[int64]uuid.UUID{1: atlasEng, 2: selinEng}
	refs     = []copilot.EngagementRef{
		{ID: 1, UUID: atlasEng, TaxpayerID: 10, TaxpayerTitle: "Atlas Gıda Ticaret A.Ş.", TaxpayerTaxID: "9000000017"},
		{ID: 2, UUID: selinEng, TaxpayerID: 20, TaxpayerTitle: "Selin Kırtasiye", TaxpayerTaxID: "10000000146"},
	}
)

type fakeWorkflow struct{}

func (fakeWorkflow) Engagements(context.Context, copilot.Viewer, string) ([]copilot.EngagementRef, error) {
	return refs, nil
}

func (fakeWorkflow) Status(_ context.Context, _ int64, rs []copilot.EngagementRef, period string) (map[uuid.UUID]copilot.Row, error) {
	next := copilot.StepBank
	out := map[uuid.UUID]copilot.Row{}
	for _, r := range rs {
		out[r.UUID] = copilot.Row{EngagementUUID: r.UUID, Period: period, NextStep: &next, DoneSteps: 1, ActiveSteps: 8,
			Steps: []copilot.Step{{Key: copilot.StepDocuments, Status: copilot.StatusDone}, {Key: copilot.StepBank, Status: copilot.StatusTodo, Count: 3}}}
	}
	return out, nil
}

func sp(s string) *string { return &s }

func amount(s string) *decimal.Decimal { d := decimal.RequireFromString(s); return &d }

type fakeReceipts struct {
	posted []uuid.UUID
	code   string
	period string
}

var fuel1, fuel2, food = uuid.New(), uuid.New(), uuid.New()

func (f *fakeReceipts) Expenses(_ context.Context, sc engagementctx.Scope, flt receipts.ExpenseFilter) (receipts.ExpensePage, error) {
	f.period = flt.Period
	if sc.ID != 1 {
		return receipts.ExpensePage{}, nil
	}
	all := []receipts.ExpenseView{
		{UUID: fuel1, ReceiptType: "fuel_receipt", VendorName: sp("Akaryakıt İstasyonu"), Amount: amount("1500"), ApprovalStatus: "pending", Date: sp("2026-10-03")},
		{UUID: fuel2, ReceiptType: "fuel_receipt", VendorName: sp("Akaryakıt İstasyonu"), Amount: amount("900.50"), ApprovalStatus: "pending", Date: sp("2026-10-17")},
		{UUID: food, ReceiptType: "okc_receipt", VendorName: sp("Lokanta"), Amount: amount("320"), ApprovalStatus: "approved"},
	}
	var out []receipts.ExpenseView
	for _, e := range all {
		if flt.Status == "" || e.ApprovalStatus == flt.Status {
			out = append(out, e)
		}
	}
	return receipts.ExpensePage{Items: out, Total: int64(len(out))}, nil
}

func (f *fakeReceipts) RetailSales(context.Context, engagementctx.Scope, receipts.RetailFilter) (receipts.RetailPage, error) {
	return receipts.RetailPage{Total: 4, Pending: 1, Amount: decimal.RequireFromString("12400")}, nil
}

func (f *fakeReceipts) SetExpensePosting(_ context.Context, _ engagementctx.Scope, id uuid.UUID, _ int64, in receipts.PostingInput) (receipts.ExpenseView, error) {
	f.posted = append(f.posted, id)
	f.code = *in.AccountCode
	return receipts.ExpenseView{UUID: id}, nil
}

type fakeMissing struct {
	requested []doctasks.MissingRequestInput
}

func (f *fakeMissing) Missing(context.Context, engagementctx.Scope, string) (doctasks.MissingView, error) {
	return doctasks.MissingView{Items: []missingdocs.Item{
		{Kind: "statement", Name: "Ziraat", Title: "Ziraat ekstresi"}, {Kind: "z_report", Title: "Z raporları", Requested: true},
	}}, nil
}

func (f *fakeMissing) RequestMissing(_ context.Context, _ engagementctx.Scope, _ int64, in doctasks.MissingRequestInput) (doctasks.MissingRequestResult, error) {
	f.requested = append(f.requested, in)
	return doctasks.MissingRequestResult{Created: make([]doctasks.Task, len(in.Items))}, nil
}

type fakeVAT struct{}

func (fakeVAT) Forecast(context.Context, vat.Subject, string) (vat.Forecast, error) {
	return vat.Forecast{Calendar: vat.Calendar{DueDate: "2026-11-28", DaysLeft: 14}}, nil
}

type fakeResolver struct{}

func (fakeResolver) ResolveEngagement(_ context.Context, o int64, id uuid.UUID, _ int64) (engagementctx.Access, error) {
	for _, r := range refs {
		if r.UUID == id {
			return engagementctx.Access{ID: r.ID, UUID: id, OrganizationID: o, TaxpayerID: r.TaxpayerID, Status: engagementctx.StatusActive, Assigned: true}, nil
		}
	}
	return engagementctx.Access{}, pgx.ErrNoRows
}

type fixture struct {
	svc  *Service
	q    *memQ
	rec  *fakeReceipts
	miss *fakeMissing
}

func newFixture(ai AI) fixture {
	f := fixture{q: &memQ{}, rec: &fakeReceipts{}, miss: &fakeMissing{}}
	f.svc = New(f.q, Deps{Workflow: fakeWorkflow{}, Receipts: f.rec, Missing: f.miss, VAT: fakeVAT{}, AI: ai, Engagements: fakeResolver{}}).
		WithClock(func() time.Time { return testNow })
	return f
}

func viewerWith(perms ...string) Viewer {
	return Viewer{Scope: orgctx.Scope{ID: org, Permissions: perms}, UserID: 5}
}

var office = viewerWith(rbac.PermTenantEngagementsRead, rbac.PermTenantReceiptsRead, rbac.PermTenantReceiptsWrite,
	rbac.PermTenantDocTasksRead, rbac.PermTenantDocTasksWrite, rbac.PermTenantVATRead)

func fakeAI(responses ...provider.Response) (*provider.Fake, AI) {
	fake := &provider.Fake{Responses: responses}
	return fake, aiusecase.New(&aiusecase.Backend{Provider: fake, Model: "test-model"}, nil, nil, aiusecase.Options{})
}

func cardOf(m Message, typ string) *Card {
	for i := range m.Cards {
		if m.Cards[i].Type == typ {
			return &m.Cards[i]
		}
	}
	return nil
}

// ---- rules (no AI key) ----

func TestRulesCountPendingExpenses(t *testing.T) {
	f := newFixture(nil)
	out, err := f.svc.Ask(context.Background(), office, AskInput{Text: "Atlas'ın ekim ayında onaysız kaç masraf var?"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	r := out.Reply
	if r.Planner != PlannerRules || !strings.Contains(r.Text, "2 onay bekleyen masraf") || f.rec.period != "2026-10" {
		t.Fatalf("reply %q planner %s period %s", r.Text, r.Planner, f.rec.period)
	}
	c := cardOf(r, CardList)
	if c == nil || len(c.Items) != 2 || c.Link == nil || c.Link.Screen != ScreenExpenses || *c.Link.EngagementUUID != atlasEng {
		t.Fatalf("card %+v", c)
	}
}

func TestRulesAskWhichTaxpayer(t *testing.T) {
	f := newFixture(nil)
	out, err := f.svc.Ask(context.Background(), office, AskInput{Text: "Onay bekleyen masraflar"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	c := cardOf(out.Reply, CardChoices)
	if c == nil || len(c.Options) != 2 || !strings.HasPrefix(c.Options[0].Send, "Atlas Gıda Ticaret A.Ş.: ") {
		t.Fatalf("choices %+v (%q)", c, out.Reply.Text)
	}
	// The chat opened on a taxpayer answers for it without asking.
	eng := atlasEng
	out, err = f.svc.Ask(context.Background(), office, AskInput{Text: "Onay bekleyen masraflar", EngagementUUID: &eng}, nil)
	if err != nil || cardOf(out.Reply, CardChoices) != nil || cardOf(out.Reply, CardList) == nil {
		t.Fatalf("context reply %+v %v", out.Reply, err)
	}
}

func TestRulesProposeConfirmCodesFuel(t *testing.T) {
	f := newFixture(nil)
	eng := atlasEng
	out, err := f.svc.Ask(context.Background(), office, AskInput{Text: "Ekim'deki tüm akaryakıt fişlerini 770.01'e kodla", EngagementUUID: &eng}, nil)
	if err != nil {
		t.Fatal(err)
	}
	c := cardOf(out.Reply, CardAction)
	if c == nil || c.Action.Status != ActionPending || c.Action.Count != 2 || c.Action.Kind != ActionCodeExpenses {
		t.Fatalf("action card %+v (%q)", c, out.Reply.Text)
	}
	if len(f.rec.posted) != 0 {
		t.Fatal("nothing may be written before the confirm")
	}
	// A user without receipt write cannot confirm it (and it is their own action only).
	other := viewerWith(rbac.PermTenantEngagementsRead, rbac.PermTenantReceiptsWrite)
	other.UserID = 6
	if _, err := f.svc.Decide(context.Background(), other, c.Action.UUID, true); !errors.Is(err, ErrNotFound) {
		t.Fatalf("other user: %v", err)
	}
	reader := office
	reader.Scope.Permissions = []string{rbac.PermTenantEngagementsRead, rbac.PermTenantReceiptsRead}
	if _, err := f.svc.Decide(context.Background(), reader, c.Action.UUID, true); !errors.Is(err, ErrForbidden) || len(f.rec.posted) != 0 {
		t.Fatalf("without receipts.write: %v posted %d", err, len(f.rec.posted))
	}
	view, err := f.svc.Decide(context.Background(), office, c.Action.UUID, true)
	if err != nil {
		t.Fatal(err)
	}
	if view.Status != ActionDone || len(f.rec.posted) != 2 || f.rec.code != "770.01" || !strings.Contains(view.Result, "2 fiş 770.01") {
		t.Fatalf("decided %+v posted %v", view, f.rec.posted)
	}
	if _, err := f.svc.Decide(context.Background(), office, c.Action.UUID, true); !errors.Is(err, ErrState) {
		t.Fatalf("second confirm: %v", err)
	}
	// The card in the stored answer shows the outcome.
	conv, _ := f.svc.Conversation(context.Background(), office, nil, 0)
	last := conv.Items[len(conv.Items)-1]
	if a := cardOf(last, CardAction); a == nil || a.Action.Status != ActionDone {
		t.Fatalf("stored card %+v", a)
	}
}

func TestRulesRequestDocumentsAndCancel(t *testing.T) {
	f := newFixture(nil)
	out, err := f.svc.Ask(context.Background(), office, AskInput{Text: "Atlas'tan eksik belgeleri iste"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	c := cardOf(out.Reply, CardAction)
	// Only the item not requested yet is proposed.
	if c == nil || c.Action.Kind != ActionRequestDocuments || c.Action.Count != 1 || c.Action.Items[0].Title != "Ziraat ekstresi" {
		t.Fatalf("card %+v (%q)", c, out.Reply.Text)
	}
	view, err := f.svc.Decide(context.Background(), office, c.Action.UUID, false)
	if err != nil || view.Status != ActionCancelled || len(f.miss.requested) != 0 {
		t.Fatalf("cancel %+v %v", view, err)
	}
}

func TestRulesOtherQuestions(t *testing.T) {
	f := newFixture(nil)
	for q, want := range map[string]string{
		"Atlas kasım KDV durumu ne?":   "KDV",
		"Atlas ekim Z raporları":       "4 Z raporu",
		"Atlas eksik belgeleri":        "2 eksik belge",
		"Eksik belgeleri listele":      "eksik belge",
		"Atlas ay sonu durumu":         "sıradaki iş: Banka",
		"merhaba":                      "Merhaba",
		"bugün hava nasıl olacak acep": "anlayamadım",
	} {
		out, err := f.svc.Ask(context.Background(), office, AskInput{Text: q}, nil)
		if err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		if !strings.Contains(out.Reply.Text+cardTitles(out.Reply), want) {
			t.Errorf("%s: %q", q, out.Reply.Text)
		}
	}
}

func TestThisMonthMeansTheChatMonth(t *testing.T) {
	f := newFixture(nil)
	eng := atlasEng
	out, err := f.svc.Ask(context.Background(), office, AskInput{Text: "Bu ayın onaysız masrafları", EngagementUUID: &eng, Period: "2025-03"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if f.rec.period != "2025-03" {
		t.Fatalf("period %s, reply %q", f.rec.period, out.Reply.Text)
	}
}

func cardTitles(m Message) string {
	var b strings.Builder
	for _, c := range m.Cards {
		b.WriteString(" " + c.Title)
	}
	return b.String()
}

func TestAskStreamsEvents(t *testing.T) {
	f := newFixture(nil)
	var events []string
	_, err := f.svc.Ask(context.Background(), office, AskInput{Text: "Atlas ekim masrafları"}, func(ev string, _ any) { events = append(events, ev) })
	if err != nil {
		t.Fatal(err)
	}
	if len(events) < 3 || events[0] != "user" || events[len(events)-1] != "delta" {
		t.Fatalf("events %v", events)
	}
}

// ---- AI tools (scripted fake provider) ----

func TestAIToolAnswers(t *testing.T) {
	fake, ai := fakeAI(
		provider.FakeToolCall("t1", ToolExpenses, map[string]any{"taxpayer": "Atlas", "period": "2026-10", "status": "pending"}),
		provider.FakeText("Atlas'ın Ekim 2026'da 2 onay bekleyen masrafı var."),
	)
	f := newFixture(ai)
	out, err := f.svc.Ask(context.Background(), office, AskInput{Text: "Atlas'ın ekim ayında onaysız kaç masraf var?"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if out.Reply.Planner != PlannerAI || !strings.Contains(out.Reply.Text, "2 onay bekleyen") || cardOf(out.Reply, CardList) == nil {
		t.Fatalf("reply %+v", out.Reply)
	}
	// The brand rule and the tool list.
	req := fake.Requests[0]
	if !strings.Contains(req.System[0].Text, "Easytrade değilsin") {
		t.Fatal("the system prompt must carry the brand rule")
	}
	names := map[string]bool{}
	for _, tl := range req.Tools {
		names[tl.Name] = true
	}
	for _, want := range []string{ToolFindTaxpayer, ToolMonth, ToolExpenses, ToolZReports, ToolVAT, ToolMissing, ToolUploads, ToolProposeCode, ToolProposeRequest} {
		if !names[want] {
			t.Errorf("tool %s not offered (%v)", want, names)
		}
	}
}

func TestAIProposalNeedsPermissionAndConfirm(t *testing.T) {
	// Without receipts.write the proposal tool is not offered.
	fake, ai := fakeAI(provider.FakeText("Yetkiniz yok."))
	f := newFixture(ai)
	reader := viewerWith(rbac.PermTenantEngagementsRead, rbac.PermTenantReceiptsRead)
	if _, err := f.svc.Ask(context.Background(), reader, AskInput{Text: "akaryakıtları 770.01'e kodla"}, nil); err != nil {
		t.Fatal(err)
	}
	for _, tl := range fake.Requests[0].Tools {
		if tl.Name == ToolProposeCode || tl.Name == ToolProposeRequest || tl.Name == ToolVAT {
			t.Fatalf("%s offered without its permission", tl.Name)
		}
	}

	// With it, the tool only records a pending card.
	_, ai = fakeAI(
		provider.FakeToolCall("t1", ToolProposeCode, map[string]any{"taxpayer": "9000000017", "period": "2026-10", "account_code": "770.01", "receipt_type": "fuel_receipt"}),
		provider.FakeText("2 akaryakıt fişini 770.01'e kodlamak için onayınıza sundum."),
	)
	f = newFixture(ai)
	out, err := f.svc.Ask(context.Background(), office, AskInput{Text: "Ekim'deki akaryakıt fişlerini 770.01'e kodla"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if c := cardOf(out.Reply, CardAction); c == nil || c.Action.Count != 2 || len(f.rec.posted) != 0 {
		t.Fatalf("reply %+v posted %d", out.Reply, len(f.rec.posted))
	}
}

func TestAIFailureFallsBackToRules(t *testing.T) {
	fake := &provider.Fake{Err: errors.New("provider down")}
	f := newFixture(aiusecase.New(&aiusecase.Backend{Provider: fake, Model: "test-model"}, nil, nil, aiusecase.Options{}))
	out, err := f.svc.Ask(context.Background(), office, AskInput{Text: "Atlas ekim masrafları"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if out.Reply.Planner != PlannerRules || cardOf(out.Reply, CardList) == nil {
		t.Fatalf("reply %+v", out.Reply)
	}
}

// ---- files, cards and the summary ----

type fakeDocs struct {
	resolved []documents.ResolveInput
}

func (f *fakeDocs) ChatUpload(_ context.Context, _ documents.Actor, in documents.ChatInput) ([]documents.Document, error) {
	p := "2026-10"
	switch in.FileName {
	case "z.jpg":
		return []documents.Document{{UUID: uuid.New(), FileName: in.FileName, Kind: documents.KindReceipt, Status: documents.StatusImported,
			EngagementUUID: &atlasEng, TaxpayerTitle: "Atlas Gıda Ticaret A.Ş.", Period: &p,
			Detail: &documents.Detail{ReceiptKind: "z_report", ReceiptStatus: "draft"}}}, nil
	case "ekstre.sta":
		return []documents.Document{{UUID: uuid.New(), FileName: in.FileName, Kind: documents.KindBankStatement, Status: documents.StatusImported,
			EngagementUUID: &atlasEng, TaxpayerTitle: "Atlas Gıda Ticaret A.Ş.", Period: &p,
			Detail: &documents.Detail{BankStatus: "imported", BankLines: 48, BankInserted: 48}}}, nil
	}
	return []documents.Document{{UUID: uuid.New(), FileName: in.FileName, Kind: documents.KindUnknown, Status: documents.StatusNeedsMatch}}, nil
}

func (f *fakeDocs) Resolve(_ context.Context, _ documents.Actor, id uuid.UUID, in documents.ResolveInput) (documents.Document, error) {
	f.resolved = append(f.resolved, in)
	p := "2026-10"
	return documents.Document{UUID: id, FileName: "not.pdf", Kind: in.Kind, Status: documents.StatusImported, EngagementUUID: &in.EngagementUUID,
		TaxpayerTitle: "Atlas Gıda Ticaret A.Ş.", Period: &p, Detail: &documents.Detail{ReceiptKind: in.ReceiptKind}}, nil
}

func (f *fakeDocs) Get(context.Context, int64, uuid.UUID) (documents.Document, error) {
	return documents.Document{}, documents.ErrNotFound
}

func TestUploadCardsQuestionAndSummary(t *testing.T) {
	f := newFixture(nil)
	docs := &fakeDocs{}
	f.svc.d.Docs = docs
	ctx := context.Background()
	var cards []FileCard
	for _, name := range []string{"z.jpg", "ekstre.sta", "not.pdf"} {
		out, err := f.svc.Upload(ctx, office, UploadInput{FileName: name, Data: []byte("x"), Batch: "b1"})
		if err != nil {
			t.Fatal(err)
		}
		cards = append(cards, out.Items...)
	}
	if cards[0].Title != "Z raporu · Atlas Gıda · Ekim 2026" || cards[0].Link == nil || cards[0].Link.Screen != ScreenMonth || cards[0].Link.Label != "Ay ekranında aç" {
		t.Fatalf("z card %+v", cards[0])
	}
	if cards[1].Count != 48 || cards[1].Note != "48 hareket aktarıldı." {
		t.Fatalf("bank card %+v", cards[1])
	}
	q := cards[2].Question
	if q == nil || q.Code != AskKind || len(q.Options) == 0 {
		t.Fatalf("unknown card %+v", cards[2])
	}
	// Kind first, then the taxpayer, then it is routed.
	next, err := f.svc.Resolve(ctx, office, cards[2].Message, ResolveInput{Kind: "expense_receipt"})
	if err != nil || next.Question == nil || next.Question.Code != AskTaxpayer || len(next.Question.Options) != 2 || len(docs.resolved) != 0 {
		t.Fatalf("after kind %+v %v", next, err)
	}
	eng := atlasEng
	done, err := f.svc.Resolve(ctx, office, cards[2].Message, ResolveInput{EngagementUUID: &eng})
	if err != nil || done.State != FileImported || len(docs.resolved) != 1 || docs.resolved[0].ReceiptKind != "expense_receipt" || docs.resolved[0].Kind != documents.KindReceipt {
		t.Fatalf("resolved %+v %v %+v", done, err, docs.resolved)
	}

	msg, err := f.svc.CloseBatch(ctx, office, "b1")
	if err != nil {
		t.Fatal(err)
	}
	if msg.Text != "3 dosya: 1 masraf, 1 Z raporu, 1 banka ekstresi (48 hareket)" {
		t.Fatalf("summary %q", msg.Text)
	}
}

func TestBatchSummaryWording(t *testing.T) {
	cards := []FileCard{
		{Category: CatExpense, State: FileImported}, {Category: CatExpense, State: FileImported},
		{Category: CatZReport, State: FileImported},
		{Category: CatBank, State: FileImported, Detail: &documents.Detail{BankInserted: 48}},
		{Category: CatEInvoice, State: FileImported}, {Category: CatEInvoice, State: FileImported},
		{Category: CatUnknown, State: FileNeedsMatch},
		{Category: CatExpense, State: FileDuplicate},
	}
	got := BatchSummary(cards)
	want := "8 dosya: 2 masraf, 1 Z raporu, 1 banka ekstresi (48 hareket), 2 e-Fatura, 1 tanınmadı, 1 zaten yüklü"
	if got != want {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
}

func TestAlreadyThereShowsDuplicate(t *testing.T) {
	inv := documents.Document{Kind: documents.KindEInvoice, Status: FileImported, FileName: "f.xml",
		Detail: &documents.Detail{InvoiceTotal: 1, InvoiceDuplicate: 1}}
	if c := fileCard(inv, "b"); c.State != FileDuplicate || !strings.Contains(c.Note, "zaten yüklenmiş") {
		t.Fatalf("e-invoice seen before: %+v", c)
	}
	inv.Detail = &documents.Detail{InvoiceTotal: 2, InvoiceAdded: 1, InvoiceDuplicate: 1}
	if c := fileCard(inv, "b"); c.State != FileImported {
		t.Fatalf("one new invoice is an import: %+v", c)
	}
	bank := documents.Document{Kind: documents.KindBankStatement, Status: FileImported,
		Detail: &documents.Detail{BankLines: 3}}
	if c := fileCard(bank, "b"); c.State != FileDuplicate {
		t.Fatalf("every line known: %+v", c)
	}
	bank.Detail = &documents.Detail{BankLines: 3, BankInserted: 3}
	if c := fileCard(bank, "b"); c.State != FileImported {
		t.Fatalf("new lines: %+v", c)
	}
}

func TestHelpers(t *testing.T) {
	for in, want := range map[string]string{
		"Ekim'deki tüm akaryakıt fişlerini 770.01'e kodla": "770.01",
		"2026 ekim fişlerini 760 hesabına al":              "760",
		"ekim ayı":                                         "",
	} {
		if got := accountInText(in); got != want {
			t.Errorf("accountInText(%q) = %q, want %q", in, got, want)
		}
	}
	if got := tl(decimal.RequireFromString("12400.5")); got != "12.400,50 TL" {
		t.Errorf("tl = %q", got)
	}
	if got := shortTitle("Atlas Gıda Ticaret A.Ş."); got != "Atlas Gıda" {
		t.Errorf("shortTitle = %q", got)
	}
	if k, r, ok := splitKind("fuel_receipt"); !ok || k != documents.KindReceipt || r != "fuel_receipt" {
		t.Errorf("splitKind = %q %q %v", k, r, ok)
	}
	if _, _, ok := splitKind("luca_write"); ok {
		t.Error("an unknown kind must be refused")
	}
	raw, _ := json.Marshal(Message{Cards: []Card{}})
	if !strings.Contains(string(raw), `"cards":[]`) {
		t.Errorf("message json %s", raw)
	}
}
