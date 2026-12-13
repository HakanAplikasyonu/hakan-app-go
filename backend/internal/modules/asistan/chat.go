package asistan

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/ai/provider"
	aitools "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/ai/tools"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/ai/usecase"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/copilot"
)

// Emit sends a stream event (SSE): status, delta, message. Nil: no stream.
type Emit func(event string, data any)

// AskInput is a typed message.
type AskInput struct {
	Text string `json:"text"`
	// EngagementUUID / Period: where the chat was opened (the default
	// taxpayer and month of the question).
	EngagementUUID *uuid.UUID `json:"engagement_uuid"`
	Period         string     `json:"period"`
}

// AskResult is the stored question and the answer.
type AskResult struct {
	User  Message `json:"user"`
	Reply Message `json:"reply"`
}

func starterSuggestions() []string {
	return []string{
		"Bu ay onay bekleyen kaç masraf var?",
		"Eksik belgeleri listele",
		"KDV durumu ne?",
		"Ay sonu kapanışında neredeyiz?",
	}
}

// turn is one question being answered.
type turn struct {
	s      *Service
	v      Viewer
	text   string
	ctxEng *uuid.UUID
	period string
	// explicitPeriod: the sentence names a month.
	explicitPeriod bool
	refs           []copilot.EngagementRef
	refsLoaded     bool
	cards          []Card
	says           []string
	suggestions    []string
	actions        []int64
	emit           Emit
	// asked: a choices card was added (the answer is a question).
	asked bool
}

func (t *turn) say(format string, a ...any) { t.says = append(t.says, fmt.Sprintf(format, a...)) }

func (t *turn) card(c Card) { t.cards = append(t.cards, c) }

func (t *turn) status(text string) {
	if t.emit != nil {
		t.emit("status", map[string]string{"text": text})
	}
}

// Ask answers a typed message: the AI provider with tools when configured
// (falling back to the rules if it fails), else the keyword rules.
func (s *Service) Ask(ctx context.Context, v Viewer, in AskInput, emit Emit) (AskResult, error) {
	text := strings.TrimSpace(in.Text)
	if text == "" || len([]rune(text)) > MaxTextLen {
		return AskResult{}, fmt.Errorf("%w: text must be 1 to %d characters", ErrInvalid, MaxTextLen)
	}
	in.Period = strings.TrimSpace(in.Period)
	if in.Period != "" && !copilot.ValidPeriod(in.Period) {
		return AskResult{}, fmt.Errorf("%w: period must be YYYY-MM", ErrInvalid)
	}
	history, err := s.q.ListAsistanMessages(ctx, listParams(v, aiHistoryTurns))
	if err != nil {
		return AskResult{}, err
	}
	urow, err := s.insert(ctx, v, RoleUser, text, payload{}, "", 0)
	if err != nil {
		return AskResult{}, err
	}
	user := messageView(urow)
	if emit != nil {
		emit("user", user)
	}
	t := &turn{s: s, v: v, text: text, ctxEng: in.EngagementUUID, emit: emit}
	t.period = copilot.ParsePeriod(text, s.now())
	if in.Period != "" && relativeThisMonth(text) && t.period == copilot.ParsePeriod("bu ay", s.now()) {
		// "Bu ay" on a page of another month means that page's month.
		t.period = ""
	}
	t.explicitPeriod = t.period != ""
	if t.period == "" {
		t.period = in.Period
	}
	if t.period == "" {
		t.period = copilot.DefaultPeriod(s.now())
	}
	planner := PlannerRules
	answer := ""
	if s.AIEnabled() {
		t.status("Düşünüyorum…")
		a, err := s.askAI(ctx, t, history)
		if err == nil {
			planner, answer = PlannerAI, a
		} else {
			s.log.WarnContext(ctx, "asistan_ai_failed", "error", err)
			t.cards, t.says, t.suggestions, t.asked = nil, nil, nil, false
		}
	}
	if planner == PlannerRules {
		if err := s.askRules(ctx, t); err != nil {
			return AskResult{}, err
		}
		answer = strings.Join(t.says, " ")
	}
	if strings.TrimSpace(answer) == "" {
		answer = strings.Join(t.says, " ")
	}
	if strings.TrimSpace(answer) == "" {
		answer = "Bunu yanıtlayamadım. Aşağıdakilerden birini deneyebilirsiniz."
		t.suggestions = starterSuggestions()
	}
	if t.suggestions == nil {
		t.suggestions = []string{}
	}
	if emit != nil {
		for _, chunk := range chunks(answer) {
			emit("delta", map[string]string{"text": chunk})
		}
	}
	row, err := s.insert(ctx, v, RoleAssistant, answer, payload{Cards: t.cards, Suggestions: t.suggestions, Planner: planner}, "", 0)
	if err != nil {
		return AskResult{}, err
	}
	for _, id := range t.actions {
		if err := s.q.SetAsistanActionMessage(ctx, setActionMessage(v, id, row.ID)); err != nil {
			return AskResult{}, err
		}
	}
	reply := messageView(row)
	return AskResult{User: user, Reply: reply}, nil
}

// chunks splits an answer into a few words per stream event.
func chunks(s string) []string {
	ws := strings.SplitAfter(s, " ")
	var out []string
	for i := 0; i < len(ws); i += 3 {
		out = append(out, strings.Join(ws[i:min(i+3, len(ws))], ""))
	}
	return out
}

// ---- AI ----

const systemPrompt = `Sen HAKAN Asistan'sın: mali müşavir ofisinin içindeki yardımcı. Ofis kullanıcısına Türkçe, kısa ve net cevap verirsin.

Kurallar:
- Ürünün adı HAKAN. Easytrade değilsin ve Easytrade adına konuşmazsın; Easytrade'den yalnız bir veri kaynağı / entegrasyon olarak, tarafsız biçimde söz edebilirsin, hata metinlerinde onu suçlamazsın.
- Veriyi yalnız araçlardan okursun; tahmin etmezsin, uydurmazsın. Bilmiyorsan söylersin.
- Hiçbir şeyi kendin yazmazsın. Bir değişiklik (hesap kodu atama, mükelleften belge isteme) için yalnız propose_ ile başlayan aracı çağırırsın; araç bir onay kartı gösterir, iş ancak kullanıcı onaylayınca yapılır. "Yaptım" demezsin, "onayınıza sundum" dersin.
- Luca'ya yazmaz, GİB'e göndermez, dışarıya e-posta / SMS / WhatsApp göndermezsin.
- Araç bir soru dönerse (hangi mükellef, hangi ay) kullanıcıya tek kısa soru sorarsın; ekranda seçenek düğmeleri zaten çıkar.
- Tutarları TL ile, ayları "Ekim 2026" biçiminde yazarsın. Cevap en çok üç kısa cümle; ayrıntı kartlarda görünür.`

func (s *Service) askAI(ctx context.Context, t *turn, history []db.AsistanMessage) (string, error) {
	var msgs []provider.Message
	for _, h := range history {
		switch h.Role {
		case RoleUser:
			msgs = append(msgs, provider.Message{Role: provider.RoleUser, Content: []provider.Block{provider.TextBlock(h.Text)}})
		case RoleAssistant:
			msgs = append(msgs, provider.Message{Role: provider.RoleAssistant, Content: []provider.Block{provider.TextBlock(h.Text)}})
		}
	}
	// The provider wants alternating turns starting with the user.
	msgs = alternate(msgs)
	msgs = append(msgs, provider.Message{Role: provider.RoleUser, Content: []provider.Block{provider.TextBlock(t.text)}})
	ctxLine := fmt.Sprintf("Bugün: %s. Varsayılan dönem: %s (%s).", s.now().Format("02.01.2006"), t.period, MonthLabel(t.period))
	if ref, ok := t.contextRef(ctx); ok {
		ctxLine += " Sohbet bu mükellefin ekranından açıldı (taxpayer boş bırakılırsa o kullanılır): " + ref.TaxpayerTitle + "."
	}
	call := usecase.Call{
		OrganizationID: t.v.orgID(), UserID: &t.v.UserID, Purpose: "asistan_chat",
		System:   []provider.SystemBlock{{Text: systemPrompt, Cache: true}, {Text: ctxLine}},
		Messages: msgs, MaxTokens: 1500,
	}
	res, err := s.d.AI.RunTools(ctx, call, t.registry(), aitools.Env{Scope: t.v.Scope, UserID: t.v.UserID}, aiMaxSteps)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(res.Message.Text()), nil
}

func alternate(in []provider.Message) []provider.Message {
	var out []provider.Message
	for _, m := range in {
		if len(out) == 0 && m.Role != provider.RoleUser {
			continue
		}
		if len(out) > 0 && out[len(out)-1].Role == m.Role {
			out[len(out)-1] = m
			continue
		}
		out = append(out, m)
	}
	if len(out) > 0 && out[len(out)-1].Role == provider.RoleUser {
		out = out[:len(out)-1]
	}
	return out
}

// ---- rules ----

func has(f string, subs ...string) bool {
	for _, s := range subs {
		if strings.Contains(f, s) {
			return true
		}
	}
	return false
}

// askRules answers with keyword rules (no AI key, or the AI failed).
func (s *Service) askRules(ctx context.Context, t *turn) error {
	f := " " + copilot.Fold(t.text) + " "
	name := t.nameInSentence(ctx)
	fuel := has(f, "akaryakit", "yakit", "benzin", "motorin", "mazot")
	code := accountInText(t.text)
	in := map[string]any{"taxpayer": name, "period": t.period}
	run := func(tool string) error {
		raw, _ := json.Marshal(in)
		for _, tl := range t.tools() {
			if tl.Spec().Name != tool {
				continue
			}
			if !aitools.Allowed(tl.Spec(), t.v.Scope) {
				t.say("Bunun için yetkiniz yok.")
				return nil
			}
			_, err := tl.Run(ctx, aitools.Env{Scope: t.v.Scope, UserID: t.v.UserID}, raw)
			return err
		}
		t.say("Bu araç şu an kullanılamıyor.")
		return nil
	}
	switch {
	case code != "" && has(f, "kodla", "hesab", "koduna", " al", "isle", " ata"):
		in["account_code"] = code
		if fuel {
			in["receipt_type"] = "fuel_receipt"
		}
		if has(f, "onayli") {
			in["status"] = "approved"
		}
		return run(ToolProposeCode)
	case has(f, " iste", "talep et", "istensin") && has(f, "belge", "evrak", "eksik", "ekstre", "fis", "fatura"):
		return run(ToolProposeRequest)
	case has(f, "eksik"):
		return run(ToolMissing)
	case has(f, "kdv"):
		return run(ToolVAT)
	case has(f, " z raporu", " z rapor", " z raporlari", "zrapor"):
		if has(f, "onaysiz", "bekleyen", "onay bekl", "onaylanmamis") {
			in["status"] = "pending"
		}
		return run(ToolZReports)
	case has(f, "masraf", " fis", "akaryakit", "gider"):
		if has(f, "onaysiz", "bekleyen", "onay bekl", "onaylanmamis") {
			in["status"] = "pending"
		}
		if fuel {
			in["receipt_type"] = "fuel_receipt"
		}
		return run(ToolExpenses)
	case has(f, "yukle", "dosya", "gelen belge"):
		return run(ToolUploads)
	case has(f, "durum", "ozet", "kapanis", "nerede", "sirada", "ne var") || name != "":
		return run(ToolMonth)
	case has(f, "merhaba", "selam", "yardim", "neler yap"):
		t.say("Merhaba! Mükelleften gelen dosyaları buraya bırakın; Z raporunu, fişi, ekstreyi ve e-Faturayı yerine ben koyarım. Sorularınızı da yanıtlarım.")
		t.suggestions = starterSuggestions()
		return nil
	}
	t.say("Bunu tam anlayamadım. Masraf, Z raporu, KDV, eksik belge ya da ay durumu hakkında sorabilir, dosya bırakabilirsiniz.")
	t.suggestions = starterSuggestions()
	return nil
}

// nameInSentence is the taxpayer the sentence names ("" when none, or the
// question card when several fit equally).
func (t *turn) nameInSentence(ctx context.Context) string {
	refs := t.allRefs(ctx)
	if len(refs) == 0 {
		return ""
	}
	for _, r := range refs {
		if r.TaxpayerTaxID != "" && strings.Contains(t.text, r.TaxpayerTaxID) {
			return r.TaxpayerTaxID
		}
	}
	found := copilot.MatchEngagements(t.text, refs)
	if len(found) == 1 {
		return found[0].TaxpayerTitle
	}
	if len(found) > 1 && len(found) <= 8 {
		t.askTaxpayer(found)
		return "?"
	}
	return ""
}

func (t *turn) allRefs(ctx context.Context) []copilot.EngagementRef {
	if t.refsLoaded || t.s.d.Workflow == nil {
		return t.refs
	}
	t.refsLoaded = true
	refs, err := t.s.d.Workflow.Engagements(ctx, t.v.copilot(), "")
	if err != nil {
		t.s.log.WarnContext(ctx, "asistan_engagements_failed", "error", err)
		return nil
	}
	t.refs = refs
	return refs
}

func (t *turn) contextRef(ctx context.Context) (copilot.EngagementRef, bool) {
	if t.ctxEng == nil {
		return copilot.EngagementRef{}, false
	}
	for _, r := range t.allRefs(ctx) {
		if r.UUID == *t.ctxEng {
			return r, true
		}
	}
	return copilot.EngagementRef{}, false
}

// askTaxpayer adds the "Hangi mükellef?" buttons: each sends the question
// again with the taxpayer's name in front.
func (t *turn) askTaxpayer(cands []copilot.EngagementRef) {
	if t.asked {
		return
	}
	t.asked = true
	c := Card{Type: CardChoices, Title: "Hangi mükellef?"}
	for i, r := range cands {
		if i == 8 {
			break
		}
		c.Options = append(c.Options, ChoiceOption{Label: r.TaxpayerTitle, Send: r.TaxpayerTitle + ": " + t.text})
	}
	t.card(c)
	t.say("Hangi mükellefi soruyorsunuz?")
}

// errAsked: the tool asked the user instead of answering.
var errAsked = errors.New("asistan: asked the user")

// engagement resolves a tool's taxpayer argument: a VKN / TCKN or a title,
// else the chat's taxpayer, else the only one. Several or none: asked.
func (t *turn) engagement(ctx context.Context, name string) (copilot.EngagementRef, error) {
	name = strings.TrimSpace(name)
	refs := t.allRefs(ctx)
	if name == "?" {
		return copilot.EngagementRef{}, errAsked
	}
	if name == "" {
		if r, ok := t.contextRef(ctx); ok {
			return r, nil
		}
		if len(refs) == 1 {
			return refs[0], nil
		}
		t.askTaxpayer(firstN(refs, 6))
		return copilot.EngagementRef{}, errAsked
	}
	for _, r := range refs {
		if r.TaxpayerTaxID != "" && r.TaxpayerTaxID == name {
			return r, nil
		}
	}
	found := copilot.MatchEngagements(name, refs)
	if len(found) == 0 {
		want := strings.Fields(copilot.Fold(name))
		for _, r := range refs {
			title := copilot.Fold(r.TaxpayerTitle)
			ok := len(want) > 0
			for _, w := range want {
				ok = ok && strings.Contains(title, w)
			}
			if ok {
				found = append(found, r)
			}
		}
	}
	switch len(found) {
	case 1:
		return found[0], nil
	case 0:
		t.say("“%s” adında bir mükellefiniz bulamadım.", name)
		return copilot.EngagementRef{}, errAsked
	}
	t.askTaxpayer(found)
	return copilot.EngagementRef{}, errAsked
}

func firstN(refs []copilot.EngagementRef, n int) []copilot.EngagementRef {
	if len(refs) > n {
		return refs[:n]
	}
	return refs
}

// periodArg: the tool's month, else the turn's.
func (t *turn) periodArg(p string) string {
	p = strings.TrimSpace(p)
	if copilot.ValidPeriod(p) && (!t.explicitPeriod || p == t.period) {
		return p
	}
	return t.period
}

func pgInt8(id int64) pgtype.Int8 { return pgtype.Int8{Int64: id, Valid: id > 0} }

// relativeThisMonth reports a sentence that says "bu ay" (this month, bu
// ayın …): with a chat month set, that month stands for it.
func relativeThisMonth(text string) bool {
	return strings.Contains(" "+copilot.Fold(text)+" ", " bu ay")
}
