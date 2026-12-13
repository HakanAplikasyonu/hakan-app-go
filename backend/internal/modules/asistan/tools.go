package asistan

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/shopspring/decimal"

	aitools "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/ai/tools"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/copilot"
	receipts "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/usecase"
	vat "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/vatforecast/usecase"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rbac"
)

// Tool names (the AI's tool list; the rules call the same tools).
const (
	ToolFindTaxpayer   = "find_taxpayer"
	ToolMonth          = "month_status"
	ToolExpenses       = "list_expenses"
	ToolZReports       = "list_z_reports"
	ToolVAT            = "vat_status"
	ToolMissing        = "missing_documents"
	ToolUploads        = "recent_uploads"
	ToolProposeCode    = "propose_code_expenses"
	ToolProposeRequest = "propose_document_request"
)

// fnTool adapts a function to aitools.Tool.
type fnTool struct {
	spec aitools.Spec
	fn   func(ctx context.Context, in json.RawMessage) (aitools.Result, error)
}

func (f fnTool) Spec() aitools.Spec { return f.spec }
func (f fnTool) Run(ctx context.Context, _ aitools.Env, in json.RawMessage) (aitools.Result, error) {
	return f.fn(ctx, in)
}

func obj(props map[string]any, required ...string) map[string]any {
	out := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
	if len(required) > 0 {
		out["required"] = required
	}
	return out
}

func str(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }

func enum(desc string, vals ...string) map[string]any {
	return map[string]any{"type": "string", "description": desc, "enum": vals}
}

var (
	taxpayerProp = str("Mükellefin unvanı ya da VKN/TCKN'si; boş: sohbetin açıldığı mükellef.")
	periodProp   = str("Ay, YYYY-MM; boş: varsayılan dönem.")
)

// tools are the turn's tools, bound to it (cards and sentences go to the
// turn). Read tools answer at once; propose_ tools only record a confirm
// card.
func (t *turn) tools() []aitools.Tool {
	var out []aitools.Tool
	d := t.s.d
	if d.Workflow != nil {
		out = append(out,
			fnTool{aitools.Spec{Name: ToolFindTaxpayer, Kind: aitools.KindRead,
				Description: "Kullanıcının erişebildiği mükellefleri unvan ya da VKN parçasıyla arar.",
				InputSchema: obj(map[string]any{"query": str("Unvan ya da VKN parçası.")}, "query"),
				Permissions: []string{rbac.PermTenantEngagementsRead}}, t.findTaxpayer},
			fnTool{aitools.Spec{Name: ToolMonth, Kind: aitools.KindRead,
				Description: "Bir mükellefin ay sonu kapanış durumu: belgeler, banka, fişler, Luca aktarımı, KDV bildirimi, rapor adımları ve sıradaki iş.",
				InputSchema: obj(map[string]any{"taxpayer": taxpayerProp, "period": periodProp}),
				Permissions: []string{rbac.PermTenantEngagementsRead}}, t.monthStatus},
		)
	}
	if d.Receipts != nil {
		out = append(out,
			fnTool{aitools.Spec{Name: ToolExpenses, Kind: aitools.KindRead,
				Description: "Bir mükellefin bir aydaki masraf fişlerini sayar ve listeler (durum ve fiş türüyle süzülebilir).",
				InputSchema: obj(map[string]any{"taxpayer": taxpayerProp, "period": periodProp,
					"status":       enum("pending: onay bekleyen, approved: onaylı, rejected: reddedilen; boş: hepsi.", "pending", "approved", "rejected", ""),
					"receipt_type": enum("fuel_receipt: akaryakıt; boş: hepsi.", "fuel_receipt", "okc_receipt", "expense_voucher", "purchase_invoice", "")}),
				Permissions: []string{rbac.PermTenantReceiptsRead}}, t.listExpenses},
			fnTool{aitools.Spec{Name: ToolZReports, Kind: aitools.KindRead,
				Description: "Bir mükellefin bir aydaki Z raporlarını sayar (toplam satış, nakit / kart).",
				InputSchema: obj(map[string]any{"taxpayer": taxpayerProp, "period": periodProp,
					"status": enum("pending: onay bekleyen; boş: hepsi.", "pending", "approved", "rejected", "")}),
				Permissions: []string{rbac.PermTenantReceiptsRead}}, t.listZReports},
			fnTool{aitools.Spec{Name: ToolProposeCode, Kind: aitools.KindRead,
				Description: "Masraf fişlerine hesap kodu atamayı ÖNERİR: eşleşen fişleri bulur ve onay kartı gösterir; kullanıcı onaylamadan hiçbir şey değişmez.",
				InputSchema: obj(map[string]any{"taxpayer": taxpayerProp, "period": periodProp,
					"account_code": str("Hedef hesap kodu, ör. 770.01."),
					"receipt_type": enum("fuel_receipt: yalnız akaryakıt fişleri; boş: hepsi.", "fuel_receipt", "okc_receipt", "expense_voucher", "purchase_invoice", ""),
					"status":       enum("pending (varsayılan) ya da approved.", "pending", "approved", ""),
					"vendor":       str("Satıcı adında geçen kelime (isteğe bağlı).")}, "account_code"),
				Permissions: []string{rbac.PermTenantReceiptsWrite}}, t.proposeCode},
		)
	}
	if d.VAT != nil {
		out = append(out, fnTool{aitools.Spec{Name: ToolVAT, Kind: aitools.KindRead,
			Description: "Bir mükellefin bir aydaki KDV tahmini: hesaplanan, indirilecek, devreden, ödenecek ve beyan son günü.",
			InputSchema: obj(map[string]any{"taxpayer": taxpayerProp, "period": periodProp}),
			Permissions: []string{rbac.PermTenantVATRead}}, t.vatStatus})
	}
	if d.Missing != nil {
		out = append(out,
			fnTool{aitools.Spec{Name: ToolMissing, Kind: aitools.KindRead,
				Description: "Eksik belgeler (ekstre, Z raporu, masraf, alış faturası): bir mükellef için ya da mükellef boşsa ve sohbet bir mükellefte açılmadıysa tüm ofis için.",
				InputSchema: obj(map[string]any{"taxpayer": taxpayerProp, "period": periodProp}),
				Permissions: []string{rbac.PermTenantDocTasksRead}}, t.missing},
			fnTool{aitools.Spec{Name: ToolProposeRequest, Kind: aitools.KindRead,
				Description: "Mükelleften eksik belgeleri istemeyi ÖNERİR: onay kartı gösterir; onaylanınca mükellef uygulamasında belge talebi açılır (SMS / e-posta gönderilmez).",
				InputSchema: obj(map[string]any{"taxpayer": taxpayerProp, "period": periodProp}),
				Permissions: []string{rbac.PermTenantDocTasksWrite}}, t.proposeRequest},
		)
	}
	out = append(out, fnTool{aitools.Spec{Name: ToolUploads, Kind: aitools.KindRead,
		Description: "Sohbete bırakılan son dosyalar: nereye kaydedildi, hangileri cevap bekliyor.",
		InputSchema: obj(map[string]any{}), Permissions: []string{rbac.PermTenantEngagementsRead}}, t.recentUploads})
	return out
}

func (t *turn) registry() *aitools.Registry {
	return aitools.NewRegistry(t.tools()...)
}

type toolArgs struct {
	Query       string `json:"query"`
	Taxpayer    string `json:"taxpayer"`
	Period      string `json:"period"`
	Status      string `json:"status"`
	ReceiptType string `json:"receipt_type"`
	AccountCode string `json:"account_code"`
	Vendor      string `json:"vendor"`
}

func parse(in json.RawMessage) toolArgs {
	var a toolArgs
	_ = json.Unmarshal(in, &a)
	return a
}

// asked is the tool result when the user has to answer first.
func asked(err error) (aitools.Result, error) {
	if errors.Is(err, errAsked) {
		return aitools.ErrorResult("Kullanıcıya hangi mükellefi kastettiği soruldu; seçenekler ekranda. Kısa bir soruyla bekle."), nil
	}
	return aitools.Result{}, err
}

func monthLink(r copilot.EngagementRef, period, screen, label string) *Link {
	id := r.UUID
	return &Link{Screen: screen, EngagementUUID: &id, Period: period, Label: label}
}

// ---- read tools ----

func (t *turn) findTaxpayer(ctx context.Context, in json.RawMessage) (aitools.Result, error) {
	t.status("Mükellefler aranıyor…")
	a := parse(in)
	q := strings.TrimSpace(a.Query)
	var found []copilot.EngagementRef
	for _, r := range t.allRefs(ctx) {
		if q == "" || strings.Contains(r.TaxpayerTaxID, q) || strings.Contains(copilot.Fold(r.TaxpayerTitle), copilot.Fold(q)) {
			found = append(found, r)
		}
	}
	c := Card{Type: CardList, Title: "Mükellefler"}
	type row struct {
		Title string `json:"title"`
	}
	var rows []row
	for i, r := range found {
		if i == 8 {
			c.More = len(found) - 8
			break
		}
		c.Items = append(c.Items, ListItem{Title: r.TaxpayerTitle, Link: monthLink(r, t.period, ScreenMonth, "Ay ekranı")})
		rows = append(rows, row{Title: r.TaxpayerTitle})
	}
	if len(found) > 0 {
		t.card(c)
	}
	t.say("%d mükellef bulundu.", len(found))
	return aitools.JSONResult(map[string]any{"count": len(found), "taxpayers": rows}), nil
}

var stepLabels = map[string]string{
	copilot.StepDocuments: "Belgeler", copilot.StepBank: "Banka", copilot.StepReview: "İnceleme",
	copilot.StepJournals: "Fişler", copilot.StepTransfer: "Luca'ya aktarım", copilot.StepLucaImport: "Luca'dan alınanlar",
	copilot.StepVAT: "KDV bildirimi", copilot.StepReport: "Rapor",
}

var statusLabels = map[string]struct{ label, tone string }{
	copilot.StatusDone: {"Tamam", "good"}, copilot.StatusTodo: {"Yapılacak", "warn"},
	copilot.StatusWaiting: {"Bekliyor", "neutral"}, copilot.StatusBlocked: {"Sorunlu", "bad"}, copilot.StatusNA: {"Yok", "neutral"},
}

func (t *turn) monthStatus(ctx context.Context, in json.RawMessage) (aitools.Result, error) {
	a := parse(in)
	ref, err := t.engagement(ctx, a.Taxpayer)
	if err != nil {
		return asked(err)
	}
	period := t.periodArg(a.Period)
	t.status("Ay durumu okunuyor…")
	rows, err := t.s.d.Workflow.Status(ctx, t.v.orgID(), []copilot.EngagementRef{ref}, period)
	if err != nil {
		return aitools.Result{}, err
	}
	row := rows[ref.UUID]
	c := Card{Type: CardStats, Title: shortTitle(ref.TaxpayerTitle) + " · " + MonthLabel(period),
		Link: monthLink(ref, period, ScreenMonth, "Ay ekranında aç")}
	type step struct {
		Step   string `json:"step"`
		Status string `json:"status"`
		Count  int64  `json:"count"`
	}
	var steps []step
	for _, st := range row.Steps {
		sl := statusLabels[st.Status]
		val := sl.label
		if st.Count > 0 && st.Status != copilot.StatusDone {
			val = fmt.Sprintf("%s (%d)", sl.label, st.Count)
		}
		c.Stats = append(c.Stats, StatItem{Label: stepLabels[st.Key], Value: val, Tone: sl.tone})
		steps = append(steps, step{Step: stepLabels[st.Key], Status: sl.label, Count: st.Count})
	}
	t.card(c)
	next := "dönem kapanmış görünüyor"
	if row.NextStep != nil {
		next = "sıradaki iş: " + stepLabels[*row.NextStep]
	}
	t.say("%s · %s: %d/%d adım tamam, %s.", shortTitle(ref.TaxpayerTitle), MonthLabel(period), row.DoneSteps, row.ActiveSteps, next)
	t.suggestions = []string{"Eksik belgeleri listele", "Onay bekleyen masraflar", "KDV durumu ne?"}
	return aitools.JSONResult(map[string]any{"taxpayer": ref.TaxpayerTitle, "period": period, "done": row.DoneSteps,
		"active": row.ActiveSteps, "steps": steps}), nil
}

var receiptTypeLabels = map[string]string{
	"fuel_receipt": "akaryakıt fişi", "okc_receipt": "ÖKC fişi", "expense_voucher": "gider pusulası",
	"purchase_invoice": "alış faturası", "smm": "serbest meslek makbuzu",
}

// expenses lists every expense of the filter (up to 500), filtered by
// receipt type and vendor.
func (t *turn) expenses(ctx context.Context, ref copilot.EngagementRef, period string, a toolArgs) ([]receipts.ExpenseView, receipts.ExpensePage, error) {
	sc, err := t.s.scope(ctx, t.v, ref.UUID)
	if err != nil {
		return nil, receipts.ExpensePage{}, err
	}
	status := a.Status
	page, err := t.s.d.Receipts.Expenses(ctx, sc, receipts.ExpenseFilter{Period: period, Status: status, Limit: 500})
	if err != nil {
		return nil, receipts.ExpensePage{}, err
	}
	var out []receipts.ExpenseView
	vendor := copilot.Fold(strings.TrimSpace(a.Vendor))
	for _, e := range page.Items {
		if a.ReceiptType != "" && e.ReceiptType != a.ReceiptType {
			continue
		}
		if vendor != "" && (e.VendorName == nil || !strings.Contains(copilot.Fold(*e.VendorName), vendor)) {
			continue
		}
		out = append(out, e)
	}
	return out, page, nil
}

func expenseItem(e receipts.ExpenseView) ListItem {
	title := "Masraf"
	if e.VendorName != nil && *e.VendorName != "" {
		title = *e.VendorName
	}
	sub := []string{}
	if e.Date != nil {
		sub = append(sub, trDate(*e.Date))
	}
	if l, ok := receiptTypeLabels[e.ReceiptType]; ok {
		sub = append(sub, l)
	}
	if e.AccountCode != nil {
		sub = append(sub, *e.AccountCode)
	}
	val := ""
	if e.Amount != nil {
		val = tl(*e.Amount)
	}
	return ListItem{Title: title, Subtitle: strings.Join(sub, " · "), Value: val}
}

func (t *turn) listExpenses(ctx context.Context, in json.RawMessage) (aitools.Result, error) {
	a := parse(in)
	ref, err := t.engagement(ctx, a.Taxpayer)
	if err != nil {
		return asked(err)
	}
	period := t.periodArg(a.Period)
	t.status("Masraflar sayılıyor…")
	items, _, err := t.expenses(ctx, ref, period, a)
	if errors.Is(err, ErrForbidden) {
		t.say("Bu mükellefe erişiminiz yok.")
		return aitools.ErrorResult("no access"), nil
	}
	if err != nil {
		return aitools.Result{}, err
	}
	total, pending := decimal.Zero, 0
	for _, e := range items {
		if e.Amount != nil {
			total = total.Add(*e.Amount)
		}
		if e.ApprovalStatus == "pending" {
			pending++
		}
	}
	what := "masraf"
	if l, ok := receiptTypeLabels[a.ReceiptType]; ok {
		what = l
	}
	qual := ""
	switch a.Status {
	case "pending":
		qual = "onay bekleyen "
	case "approved":
		qual = "onaylı "
	case "rejected":
		qual = "reddedilen "
	}
	c := Card{Type: CardList, Title: fmt.Sprintf("%s · %s", shortTitle(ref.TaxpayerTitle), MonthLabel(period)),
		Stats: []StatItem{{Label: "Adet", Value: fmt.Sprint(len(items)), Tone: "neutral"}, {Label: "Toplam", Value: tl(total), Tone: "neutral"},
			{Label: "Onay bekleyen", Value: fmt.Sprint(pending), Tone: tone(pending > 0)}},
		Link: monthLink(ref, period, ScreenExpenses, "Masraflarda aç")}
	for i, e := range items {
		if i == 5 {
			c.More = len(items) - 5
			break
		}
		c.Items = append(c.Items, expenseItem(e))
	}
	t.card(c)
	if len(items) == 0 {
		t.say("%s'nın %s döneminde %s%s yok.", shortTitle(ref.TaxpayerTitle), MonthLabel(period), qual, what)
	} else {
		t.say("%s'nın %s döneminde %d %s%s var (toplam %s).", shortTitle(ref.TaxpayerTitle), MonthLabel(period), len(items), qual, what, tl(total))
	}
	if a.ReceiptType == "fuel_receipt" && len(items) > 0 {
		t.suggestions = []string{fmt.Sprintf("%s akaryakıt fişlerini 770.01'e kodla", MonthLabel(period))}
	}
	return aitools.JSONResult(map[string]any{"taxpayer": ref.TaxpayerTitle, "period": period, "count": len(items),
		"total_try": total.StringFixed(2), "pending": pending}), nil
}

func (t *turn) listZReports(ctx context.Context, in json.RawMessage) (aitools.Result, error) {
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
	t.status("Z raporları okunuyor…")
	page, err := t.s.d.Receipts.RetailSales(ctx, sc, receipts.RetailFilter{Period: period, Status: a.Status, Limit: 1})
	if err != nil {
		return aitools.Result{}, err
	}
	t.card(Card{Type: CardStats, Title: "Z raporları · " + shortTitle(ref.TaxpayerTitle) + " · " + MonthLabel(period),
		Stats: []StatItem{{Label: "Adet", Value: fmt.Sprint(page.Total), Tone: "neutral"},
			{Label: "Onay bekleyen", Value: fmt.Sprint(page.Pending), Tone: tone(page.Pending > 0)},
			{Label: "Toplam satış", Value: tl(page.Amount), Tone: "neutral"},
			{Label: "Nakit / kart", Value: tl(page.Cash) + " / " + tl(page.Card), Tone: "neutral"}},
		Link: monthLink(ref, period, ScreenZReports, "Z raporlarında aç")})
	t.say("%s'nın %s döneminde %d Z raporu var, %d tanesi onay bekliyor.", shortTitle(ref.TaxpayerTitle), MonthLabel(period), page.Total, page.Pending)
	return aitools.JSONResult(map[string]any{"count": page.Total, "pending": page.Pending, "total_try": page.Amount.StringFixed(2)}), nil
}

func (t *turn) vatStatus(ctx context.Context, in json.RawMessage) (aitools.Result, error) {
	a := parse(in)
	ref, err := t.engagement(ctx, a.Taxpayer)
	if err != nil {
		return asked(err)
	}
	period := t.periodArg(a.Period)
	if _, err := t.s.scope(ctx, t.v, ref.UUID); err != nil {
		t.say("Bu mükellefe erişiminiz yok.")
		return aitools.ErrorResult("no access"), nil
	}
	t.status("KDV hesaplanıyor…")
	f, err := t.s.d.VAT.Forecast(ctx, vat.Subject{OrganizationID: t.v.orgID(), EngagementID: ref.ID, EngagementUUID: ref.UUID,
		TaxpayerID: ref.TaxpayerID, TaxpayerUUID: ref.TaxpayerUUID}, period)
	if err != nil {
		return aitools.Result{}, err
	}
	tot := f.Totals
	payable := tot.Payable.Dec()
	carry := decimal.Zero
	if tot.Net.Dec().IsNegative() {
		carry = tot.Net.Dec().Neg()
	}
	due := ""
	if f.Calendar.DueDate != "" {
		due = trDate(f.Calendar.DueDate)
	}
	c := Card{Type: CardStats, Title: "KDV · " + shortTitle(ref.TaxpayerTitle) + " · " + MonthLabel(period),
		Stats: []StatItem{{Label: "Hesaplanan", Value: tl(tot.OutputVAT.Dec()), Tone: "neutral"},
			{Label: "İndirilecek", Value: tl(tot.InputVAT.Dec()), Tone: "neutral"},
			{Label: "Önceki devir", Value: tl(tot.CarriedIn.Dec()), Tone: "neutral"},
			{Label: "Ödenecek", Value: tl(payable), Tone: tone(payable.IsPositive())},
			{Label: "Sonraki aya devir", Value: tl(carry), Tone: "neutral"}},
		Link: monthLink(ref, period, ScreenReport, "Raporda aç")}
	if due != "" {
		c.Stats = append(c.Stats, StatItem{Label: "Beyan son günü", Value: fmt.Sprintf("%s (%d gün)", due, f.Calendar.DaysLeft), Tone: tone(f.Calendar.DaysLeft <= 3)})
	}
	t.card(c)
	if payable.IsPositive() {
		t.say("%s için %s KDV tahmini: %s ödenecek.", shortTitle(ref.TaxpayerTitle), MonthLabel(period), tl(payable))
	} else {
		t.say("%s için %s döneminde ödenecek KDV görünmüyor; %s sonraki aya devrediyor.", shortTitle(ref.TaxpayerTitle), MonthLabel(period), tl(carry))
	}
	return aitools.JSONResult(map[string]any{"period": period, "output_vat": tot.OutputVAT.Dec().StringFixed(2),
		"input_vat": tot.InputVAT.Dec().StringFixed(2), "carried_in": tot.CarriedIn.Dec().StringFixed(2),
		"payable": payable.StringFixed(2), "due_date": f.Calendar.DueDate, "days_left": f.Calendar.DaysLeft}), nil
}

// maxOfficeMissing bounds the office-wide missing list.
const maxOfficeMissing = 30

func (t *turn) missing(ctx context.Context, in json.RawMessage) (aitools.Result, error) {
	a := parse(in)
	period := t.periodArg(a.Period)
	if strings.TrimSpace(a.Taxpayer) == "" && t.ctxEng == nil {
		return t.officeMissing(ctx, period)
	}
	ref, err := t.engagement(ctx, a.Taxpayer)
	if err != nil {
		return asked(err)
	}
	sc, err := t.s.scope(ctx, t.v, ref.UUID)
	if err != nil {
		t.say("Bu mükellefe erişiminiz yok.")
		return aitools.ErrorResult("no access"), nil
	}
	t.status("Eksik belgeler aranıyor…")
	mv, err := t.s.d.Missing.Missing(ctx, sc, period)
	if err != nil {
		return aitools.Result{}, err
	}
	c := Card{Type: CardList, Title: "Eksik belgeler · " + shortTitle(ref.TaxpayerTitle) + " · " + MonthLabel(period),
		Link: monthLink(ref, period, ScreenDocuments, "Belgelerde aç")}
	var titles []string
	open := 0
	for _, it := range mv.Items {
		sub := "İstenmedi"
		if it.Requested {
			sub = "İstendi, bekleniyor"
		} else {
			open++
		}
		c.Items = append(c.Items, ListItem{Title: it.Title, Subtitle: sub})
		titles = append(titles, it.Title)
	}
	if len(mv.Items) == 0 {
		t.say("%s için %s döneminde eksik belge görünmüyor.", shortTitle(ref.TaxpayerTitle), MonthLabel(period))
	} else {
		t.card(c)
		t.say("%s için %s döneminde %d eksik belge var.", shortTitle(ref.TaxpayerTitle), MonthLabel(period), len(mv.Items))
		if open > 0 {
			t.suggestions = []string{"Bu belgeleri mükelleften iste"}
		}
	}
	return aitools.JSONResult(map[string]any{"taxpayer": ref.TaxpayerTitle, "period": period, "missing": titles, "not_requested": open}), nil
}

func (t *turn) officeMissing(ctx context.Context, period string) (aitools.Result, error) {
	t.status("Tüm mükellefler taranıyor…")
	c := Card{Type: CardList, Title: "Eksik belgeler · " + MonthLabel(period)}
	type row struct {
		Taxpayer string `json:"taxpayer"`
		Missing  int    `json:"missing"`
	}
	var rows []row
	totalDocs := 0
	for i, ref := range t.allRefs(ctx) {
		if i == maxOfficeMissing {
			break
		}
		sc, err := t.s.scope(ctx, t.v, ref.UUID)
		if err != nil {
			continue
		}
		mv, err := t.s.d.Missing.Missing(ctx, sc, period)
		if err != nil || len(mv.Items) == 0 {
			continue
		}
		totalDocs += len(mv.Items)
		names := make([]string, 0, len(mv.Items))
		for _, it := range mv.Items {
			names = append(names, it.Title)
		}
		c.Items = append(c.Items, ListItem{Title: ref.TaxpayerTitle, Subtitle: strings.Join(names, ", "),
			Value: fmt.Sprintf("%d", len(mv.Items)), Link: monthLink(ref, period, ScreenDocuments, "Belgelerde aç")})
		rows = append(rows, row{Taxpayer: ref.TaxpayerTitle, Missing: len(mv.Items)})
	}
	if len(rows) == 0 {
		t.say("%s döneminde eksik belgesi olan mükellef görünmüyor.", MonthLabel(period))
	} else {
		t.card(c)
		t.say("%s döneminde %d mükellefte toplam %d eksik belge var.", MonthLabel(period), len(rows), totalDocs)
	}
	return aitools.JSONResult(map[string]any{"period": period, "taxpayers": rows}), nil
}

func (t *turn) recentUploads(ctx context.Context, _ json.RawMessage) (aitools.Result, error) {
	rows, err := t.s.q.ListAsistanMessages(ctx, listParams(t.v, 60))
	if err != nil {
		return aitools.Result{}, err
	}
	c := Card{Type: CardList, Title: "Son bırakılan dosyalar"}
	type row struct {
		File  string `json:"file"`
		Title string `json:"title"`
		State string `json:"state"`
	}
	var out []row
	waiting := 0
	for i := len(rows) - 1; i >= 0; i-- {
		m := messageView(rows[i])
		if m.File == nil {
			continue
		}
		f := m.File
		if f.State == FileNeedsMatch || f.State == FileFailed {
			waiting++
		}
		if len(c.Items) < 8 {
			c.Items = append(c.Items, ListItem{Title: f.FileName, Subtitle: f.Title + " · " + f.Note, Link: f.Link})
		}
		out = append(out, row{File: f.FileName, Title: f.Title, State: f.State})
	}
	if len(out) == 0 {
		t.say("Bu sohbete henüz dosya bırakılmadı. Fiş fotoğraflarını, ekstreleri ve e-faturaları buraya sürükleyebilirsiniz.")
		return aitools.JSONResult(map[string]any{"files": []row{}}), nil
	}
	t.card(c)
	if waiting > 0 {
		t.say("Son %d dosyadan %d tanesi sizin cevabınızı bekliyor.", len(out), waiting)
	} else {
		t.say("Son %d dosyanın hepsi yerine kaydedildi.", len(out))
	}
	return aitools.JSONResult(map[string]any{"files": out, "waiting": waiting}), nil
}

// ---- helpers ----

var accountRe = regexp.MustCompile(`(?:^|[^0-9.])([1-7][0-9]{2}(?:\.[0-9A-Za-z]+)*)(?:$|[^0-9])`)

// accountInText finds an account code in a sentence ("770.01'e kodla").
func accountInText(s string) string {
	for _, m := range accountRe.FindAllStringSubmatch(s, -1) {
		code := m[1]
		if len(code) == 3 && (strings.HasPrefix(code, "20") || strings.HasPrefix(code, "19")) {
			continue // a year
		}
		return code
	}
	return ""
}

func tone(bad bool) string {
	if bad {
		return "warn"
	}
	return "good"
}

// tl formats an amount the Turkish way: 12.400,00 TL.
func tl(d decimal.Decimal) string {
	s := d.Abs().StringFixed(2)
	intPart, frac := s[:len(s)-3], s[len(s)-2:]
	var b strings.Builder
	for i, r := range intPart {
		if i > 0 && (len(intPart)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(r)
	}
	sign := ""
	if d.IsNegative() {
		sign = "-"
	}
	return sign + b.String() + "," + frac + " TL"
}

// trDate turns 2026-10-14 into 14.10.2026.
func trDate(d string) string {
	if len(d) >= 10 && d[4] == '-' {
		return d[8:10] + "." + d[5:7] + "." + d[:4]
	}
	return d
}
