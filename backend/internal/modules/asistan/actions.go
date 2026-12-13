package asistan

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	aitools "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/ai/tools"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/copilot"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/doctasks"
	receipts "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/usecase"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rbac"
)

func listParams(v Viewer, n int32) db.ListAsistanMessagesParams {
	return db.ListAsistanMessagesParams{OrganizationID: v.orgID(), UserID: v.UserID, AfterID: 0, Lim: n}
}

func setActionMessage(v Viewer, id, msg int64) db.SetAsistanActionMessageParams {
	return db.SetAsistanActionMessageParams{OrganizationID: v.orgID(), UserID: v.UserID, ID: id, MessageID: pgInt8(msg)}
}

// codeParams are the params of a code_expenses action.
type codeParams struct {
	Expenses    []uuid.UUID `json:"expense_uuids"`
	AccountCode string      `json:"account_code"`
	Period      string      `json:"period"`
	Title       string      `json:"taxpayer_title"`
	What        string      `json:"what"`
}

// requestParams are the params of a request_documents action.
type requestParams struct {
	Period string                      `json:"period"`
	Items  []doctasks.MissingItemInput `json:"items"`
	Titles []string                    `json:"titles"`
	Title  string                      `json:"taxpayer_title"`
}

var accountCodeRe = regexp.MustCompile(`^[0-9]{3}(\.[0-9A-Za-z]+)*$`)

// proposeCode records a confirm card for coding the matching expenses.
func (t *turn) proposeCode(ctx context.Context, in json.RawMessage) (aitools.Result, error) {
	a := parse(in)
	a.AccountCode = strings.TrimSpace(a.AccountCode)
	if !accountCodeRe.MatchString(a.AccountCode) {
		t.say("Hesap kodunu anlayamadım; örneğin 770.01 yazın.")
		return aitools.ErrorResult("account_code must look like 770.01"), nil
	}
	ref, err := t.engagement(ctx, a.Taxpayer)
	if err != nil {
		return asked(err)
	}
	period := t.periodArg(a.Period)
	if a.Status == "" {
		a.Status = "pending"
	}
	t.status("Eşleşen fişler bulunuyor…")
	items, _, err := t.expenses(ctx, ref, period, a)
	if errors.Is(err, ErrForbidden) {
		t.say("Bu mükellefe erişiminiz yok.")
		return aitools.ErrorResult("no access"), nil
	}
	if err != nil {
		return aitools.Result{}, err
	}
	var todo []receipts.ExpenseView
	for _, e := range items {
		if e.AccountCode != nil && *e.AccountCode == a.AccountCode && !e.Suggested {
			continue
		}
		todo = append(todo, e)
	}
	what := "masraf fişi"
	if l, ok := receiptTypeLabels[a.ReceiptType]; ok {
		what = l
	}
	if len(todo) == 0 {
		t.say("%s'nın %s döneminde %s hesabına alınacak %s yok.", shortTitle(ref.TaxpayerTitle), MonthLabel(period), a.AccountCode, what)
		return aitools.JSONResult(map[string]any{"count": 0}), nil
	}
	if len(todo) > maxCodeItems {
		todo = todo[:maxCodeItems]
	}
	p := codeParams{AccountCode: a.AccountCode, Period: period, Title: ref.TaxpayerTitle, What: what}
	for _, e := range todo {
		p.Expenses = append(p.Expenses, e.UUID)
	}
	view, err := t.s.newAction(ctx, t, ActionCodeExpenses, ref, p)
	if err != nil {
		return aitools.Result{}, err
	}
	for i, e := range todo {
		if i == 5 {
			view.Items = append(view.Items, ListItem{Title: fmt.Sprintf("ve %d fiş daha", len(todo)-5)})
			break
		}
		view.Items = append(view.Items, expenseItem(e))
	}
	t.card(Card{Type: CardAction, Title: view.Title, Action: &view})
	t.say("%d %s %s hesabına kodlanmak için onayınızı bekliyor.", len(todo), what, a.AccountCode)
	return aitools.JSONResult(map[string]any{"proposed": len(todo), "account_code": a.AccountCode,
		"note": "Onay kartı kullanıcıya gösterildi; onaylamadan hiçbir şey değişmez."}), nil
}

// proposeRequest records a confirm card for asking the taxpayer for the
// missing documents that are not requested yet.
func (t *turn) proposeRequest(ctx context.Context, in json.RawMessage) (aitools.Result, error) {
	a := parse(in)
	ref, err := t.engagement(ctx, a.Taxpayer)
	if err != nil {
		return asked(err)
	}
	period := t.periodArg(a.Period)
	sc, err := t.s.scope(ctx, t.v, ref.UUID)
	if err != nil {
		t.say("Bu mükellefe erişiminiz yok.")
		return aitools.ErrorResult("no access"), nil
	}
	t.status("Eksik belgeler hazırlanıyor…")
	mv, err := t.s.d.Missing.Missing(ctx, sc, period)
	if err != nil {
		return aitools.Result{}, err
	}
	p := requestParams{Period: period, Title: ref.TaxpayerTitle}
	for _, it := range mv.Items {
		if it.Requested {
			continue
		}
		p.Items = append(p.Items, doctasks.MissingItemInput{Kind: it.Kind, Name: it.Name})
		p.Titles = append(p.Titles, it.Title)
	}
	if len(p.Items) == 0 {
		t.say("%s için %s döneminde istenmemiş eksik belge yok.", shortTitle(ref.TaxpayerTitle), MonthLabel(period))
		return aitools.JSONResult(map[string]any{"count": 0}), nil
	}
	view, err := t.s.newAction(ctx, t, ActionRequestDocuments, ref, p)
	if err != nil {
		return aitools.Result{}, err
	}
	t.card(Card{Type: CardAction, Title: view.Title, Action: &view})
	t.say("%s'dan %d belge istemek için onayınızı bekliyorum.", shortTitle(ref.TaxpayerTitle), len(p.Items))
	return aitools.JSONResult(map[string]any{"proposed": p.Titles,
		"note": "Onay kartı kullanıcıya gösterildi; onaylamadan hiçbir şey gönderilmez."}), nil
}

func (s *Service) newAction(ctx context.Context, t *turn, kind string, ref copilot.EngagementRef, params any) (ActionView, error) {
	raw, err := json.Marshal(params)
	if err != nil {
		return ActionView{}, err
	}
	row, err := s.q.InsertAsistanAction(ctx, db.InsertAsistanActionParams{
		OrganizationID: t.v.orgID(), UserID: t.v.UserID, Kind: kind, EngagementID: ref.ID, Params: raw})
	if err != nil {
		return ActionView{}, err
	}
	t.actions = append(t.actions, row.ID)
	return actionView(row.Uuid, kind, ActionPending, ref.UUID, raw, ""), nil
}

// actionView describes an action from its params.
func actionView(id uuid.UUID, kind, status string, eng uuid.UUID, raw []byte, result string) ActionView {
	v := ActionView{UUID: id, Kind: kind, Status: status, EngagementUUID: eng, Result: result, Items: []ListItem{}}
	switch kind {
	case ActionCodeExpenses:
		var p codeParams
		_ = json.Unmarshal(raw, &p)
		v.Count, v.Period, v.TaxpayerTitle = len(p.Expenses), p.Period, p.Title
		v.Title = fmt.Sprintf("%d %s → %s", len(p.Expenses), p.What, p.AccountCode)
		v.Summary = fmt.Sprintf("%s · %s: seçilen fişlerin hesap kodu %s olur. Onaylı yevmiye ya da Luca'ya gitmiş fiş değişmez.",
			shortTitle(p.Title), MonthLabel(p.Period), p.AccountCode)
		v.ConfirmLabel = "Kodla"
		v.Link = &Link{Screen: ScreenExpenses, EngagementUUID: &eng, Period: p.Period, Label: "Masraflarda aç"}
	case ActionRequestDocuments:
		var p requestParams
		_ = json.Unmarshal(raw, &p)
		v.Count, v.Period, v.TaxpayerTitle = len(p.Items), p.Period, p.Title
		v.Title = fmt.Sprintf("%s'dan %d belge iste", shortTitle(p.Title), len(p.Items))
		v.Summary = "Mükellef uygulamasında belge talebi açılır; SMS ya da e-posta gönderilmez."
		for _, title := range p.Titles {
			v.Items = append(v.Items, ListItem{Title: title})
		}
		v.ConfirmLabel = "İste"
		v.Link = &Link{Screen: ScreenDocuments, EngagementUUID: &eng, Period: p.Period, Label: "Belgelerde aç"}
	}
	return v
}

// Decide confirms or cancels a pending action. Confirming runs the existing
// service with the user's permissions; the card in the chat is updated.
func (s *Service) Decide(ctx context.Context, v Viewer, id uuid.UUID, confirm bool) (ActionView, error) {
	row, err := s.q.GetAsistanActionForUpdate(ctx, db.GetAsistanActionForUpdateParams{OrganizationID: v.orgID(), UserID: v.UserID, Uuid: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return ActionView{}, ErrNotFound
	}
	if err != nil {
		return ActionView{}, err
	}
	if row.Status != ActionPending {
		return ActionView{}, ErrState
	}
	status, result := ActionCancelled, "Vazgeçildi."
	out := map[string]any{}
	if confirm {
		status, result, out, err = s.run(ctx, v, row)
		if err != nil {
			return ActionView{}, err
		}
	}
	raw, _ := json.Marshal(map[string]any{"text": result, "detail": out})
	if _, err := s.q.DecideAsistanAction(ctx, db.DecideAsistanActionParams{OrganizationID: v.orgID(), UserID: v.UserID, ID: row.ID,
		Status: status, Result: raw}); err != nil {
		return ActionView{}, err
	}
	view := actionView(row.Uuid, row.Kind, status, row.EngagementUuid, row.Params, result)
	if row.MessageID.Valid {
		s.updateActionCard(ctx, v, row.MessageID.Int64, view)
	}
	return view, nil
}

// run executes a confirmed action. A refused permission or a lost access
// is an error (403); a failure of single items is reported in the result.
func (s *Service) run(ctx context.Context, v Viewer, row db.GetAsistanActionForUpdateRow) (string, string, map[string]any, error) {
	sc, err := s.scope(ctx, v, row.EngagementUuid)
	if err != nil {
		return "", "", nil, err
	}
	switch row.Kind {
	case ActionCodeExpenses:
		if !v.has(rbac.PermTenantReceiptsWrite) || s.d.Receipts == nil {
			return "", "", nil, ErrForbidden
		}
		var p codeParams
		if err := json.Unmarshal(row.Params, &p); err != nil {
			return "", "", nil, err
		}
		code := p.AccountCode
		ok, failed := 0, 0
		var firstErr string
		for _, id := range p.Expenses {
			if _, err := s.d.Receipts.SetExpensePosting(ctx, sc, id, v.UserID, receipts.PostingInput{AccountCode: &code}); err != nil {
				failed++
				if firstErr == "" {
					firstErr = expenseError(err)
				}
				continue
			}
			ok++
		}
		text := fmt.Sprintf("%d fiş %s hesabına kodlandı.", ok, code)
		if failed > 0 {
			text += fmt.Sprintf(" %d fiş değişmedi: %s", failed, firstErr)
		}
		status := ActionDone
		if ok == 0 {
			status = ActionFailed
		}
		return status, text, map[string]any{"coded": ok, "failed": failed}, nil
	case ActionRequestDocuments:
		if !v.has(rbac.PermTenantDocTasksWrite) || s.d.Missing == nil {
			return "", "", nil, ErrForbidden
		}
		var p requestParams
		if err := json.Unmarshal(row.Params, &p); err != nil {
			return "", "", nil, err
		}
		res, err := s.d.Missing.RequestMissing(ctx, sc, v.UserID, doctasks.MissingRequestInput{Period: p.Period, Items: p.Items})
		if err != nil {
			return ActionFailed, "Belge talebi açılamadı.", map[string]any{}, nil
		}
		text := fmt.Sprintf("%d belge istendi.", len(res.Created))
		if len(res.Existing) > 0 {
			text += fmt.Sprintf(" %d tanesi zaten istenmişti.", len(res.Existing))
		}
		return ActionDone, text, map[string]any{"created": len(res.Created), "existing": len(res.Existing)}, nil
	}
	return "", "", nil, fmt.Errorf("%w: unknown action", ErrInvalid)
}

func expenseError(err error) string {
	var locked *receipts.PeriodLockedError
	switch {
	case errors.As(err, &locked):
		return "dönem kilitli."
	case errors.Is(err, receipts.ErrState):
		return "fiş onaylı yevmiyede ya da Luca'ya gitmiş."
	case errors.Is(err, receipts.ErrInvalid):
		return "hesap kodu hesap planında yok ya da geçersiz."
	}
	return "kaydedilemedi."
}

// updateActionCard rewrites the action card inside its message.
func (s *Service) updateActionCard(ctx context.Context, v Viewer, msgID int64, view ActionView) {
	rows, err := s.q.ListAsistanMessages(ctx, db.ListAsistanMessagesParams{OrganizationID: v.orgID(), UserID: v.UserID, AfterID: msgID - 1, Lim: 1})
	if err != nil || len(rows) == 0 || rows[0].ID != msgID {
		return
	}
	var p payload
	if json.Unmarshal(rows[0].Payload, &p) != nil {
		return
	}
	for i := range p.Cards {
		if p.Cards[i].Action != nil && p.Cards[i].Action.UUID == view.UUID {
			items := p.Cards[i].Action.Items
			nv := view
			if len(items) > 0 {
				nv.Items = items
			}
			p.Cards[i].Action = &nv
		}
	}
	raw, err := json.Marshal(p)
	if err != nil {
		return
	}
	if _, err := s.q.UpdateAsistanMessagePayload(ctx, db.UpdateAsistanMessagePayloadParams{OrganizationID: v.orgID(), UserID: v.UserID, ID: msgID, Payload: raw}); err != nil {
		s.log.WarnContext(ctx, "asistan_action_card_update_failed", "error", err)
	}
}

// CloseBatch writes the drop's summary line ("12 dosya: 5 masraf, …") as an
// assistant message once every file of the batch is routed.
func (s *Service) CloseBatch(ctx context.Context, v Viewer, batch string) (Message, error) {
	batch = strings.TrimSpace(batch)
	if batch == "" || len([]rune(batch)) > 64 {
		return Message{}, fmt.Errorf("%w: batch", ErrInvalid)
	}
	rows, err := s.q.ListAsistanMessages(ctx, listParams(v, historyLimit))
	if err != nil {
		return Message{}, err
	}
	var cards []FileCard
	for _, r := range rows {
		if r.BatchKey.Valid && r.BatchKey.String == batch && r.Role == RoleFile {
			if m := messageView(r); m.File != nil {
				cards = append(cards, *m.File)
			}
		}
	}
	if len(cards) == 0 {
		return Message{}, ErrNotFound
	}
	text := BatchSummary(cards)
	var sugg []string
	for _, c := range cards {
		if c.State == FileNeedsMatch {
			sugg = append(sugg, "Bekleyen dosyaları göster")
			break
		}
	}
	row, err := s.insert(ctx, v, RoleAssistant, text, payload{Suggestions: sugg, Planner: PlannerRules}, batch, 0)
	if err != nil {
		return Message{}, err
	}
	return messageView(row), nil
}
