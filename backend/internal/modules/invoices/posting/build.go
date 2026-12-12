// Package posting turns an invoice into its accounting entry (#669, Oğuz's
// decision 20.11: the app books the invoices and sends them to Luca with the
// other entries).
//
//	Alış: satır hesabı (153 / 150 / 7xx) B net, 191 B KDV, 320 cari A toplam.
//	Satış: 120 cari B toplam, satır hesabı (600 / 601 / 602) A net, 391 A KDV.
//
// It is pure: the use case loads the invoice, its lines' approved account
// codes, the cari, the plan and the taxpayer's invoice tax accounts.
//
// Faturalar (#1167, Faz 2):
//
//	Döviz: tutarlar faturanın (ya da girilen gerçekleşme) kuruyla TL'ye
//	  çevrilir; satır açıklamasında döviz tutarı ve kur; 10 kuruşa kadar
//	  çevrim farkı matrah satırına.
//	Tevkifat, alış: 153 / 7xx B matrah, 191 B tam KDV, 360 A tevkif edilen
//	  KDV, 320 A net (matrah + KDV − tevkifat).
//	Tevkifat, satış: 120 B matrah + (KDV − tevkifat), 600 A matrah, 391 A
//	  (KDV − tevkifat).
//	İstisna / ihraç kayıtlı / ihracat: KDV satırı yok; ihracat (IHRACAT
//	  profili, 301 / 302) satışı 600 yerine 601'e.
//	İade, gelen (müşterinin iadesi): 610 B, 191 B KDV, 120 A.
//	İade, giden (satıcıya iade): 320 B, 153 / 7xx A, 191 A KDV.
//	ÖTV / ÖİV ve diğer özel vergiler: mükellefin seçtiği hesaba (ya da
//	  satırın kendi hesabına); hesap seçilmemişse "hesap seçilmeli".
//
// e-Müstahsil makbuzu (document class mustahsil, mustahsil.go): 153 / 7xx
// B brüt, 360 A stopaj, 361 / 360 A diğer kesintiler, 320 (ya da 100 /
// 102) A net.
//
// What it still cannot book (stopaj on an invoice, özel matrah, SGK) is
// refused with a reason: never a silently wrong entry.
package posting

import (
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/accountingexport"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/accountrules/engine"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/model"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/ublunit"
)

// SourceKind is journal_draft_lines.source_kind of invoice lines; the
// source id is the invoice's internal id (reconciliation reads this link).
const SourceKind = "invoice"

// vatTypeCode is the UBL tax type code of KDV.
const vatTypeCode = "0015"

// Reasons an invoice is not booked (Refusal.Code); the screen shows them.
const (
	ReasonNotActive = "NOT_ACTIVE"
	ReasonExcluded  = "EXCLUDED" // beyan dışı bırakıldı (#546)
	// ReasonForeignCurrency: a foreign currency invoice without an exchange
	// rate (Detail: the currency); the rate is entered on the invoice.
	ReasonForeignCurrency = "FOREIGN_CURRENCY"
	// ReasonReturn, ReasonExemption: no longer refused (#1167); kept for
	// drafts and screens that still name them.
	ReasonReturn = "RETURN_INVOICE"
	// ReasonWithholding: the lines' KDV withholding does not add up to the
	// invoice's, or a return invoice carries withholding.
	ReasonWithholding = "WITHHOLDING"
	ReasonExemption   = "EXEMPTION"
	// ReasonSpecialTax: a tax Build cannot book (gelir / kurumlar vergisi
	// stopajı; Detail "stopaj").
	ReasonSpecialTax = "SPECIAL_TAX"
	// ReasonSpecialTaxAccount: "hesap seçilmeli": the taxpayer has no account
	// for a special tax (ÖTV, ÖİV …) of this direction yet (Detail: the UBL
	// tax type code). Once chosen it is remembered (TaxAccounts.Special).
	ReasonSpecialTaxAccount = "SPECIAL_TAX_ACCOUNT_MISSING"
	ReasonUnsupportedType   = "UNSUPPORTED_TYPE"
	ReasonNoItems           = "NO_ITEMS"
	ReasonTotalsMismatch    = "TOTALS_MISMATCH"
	ReasonItemAccount       = "ITEM_ACCOUNT_MISSING"
	// ReasonRounding: the foreign currency conversion left a kuruş
	// difference above the office's tolerance (#1167, kuruş farkı eşiği;
	// Detail: the difference, e.g. "0.37").
	ReasonRounding = "ROUNDING_DIFFERENCE"
	// ReasonBlacklisted: the counterparty is on the office's black list
	// (#1167); the period's bulk booking leaves the invoice out, booking it
	// alone still works. Detail: the VKN / TCKN.
	ReasonBlacklisted = "BLACKLISTED_PARTY"
)

// Refusal says why an invoice is not turned into an entry.
type Refusal struct {
	Code   string
	LineNo int // ITEM_ACCOUNT_MISSING
	Detail string
}

func (r *Refusal) Error() string {
	if r.LineNo > 0 {
		return fmt.Sprintf("posting: %s (line %d)", r.Code, r.LineNo)
	}
	if r.Detail != "" {
		return fmt.Sprintf("posting: %s (%s)", r.Code, r.Detail)
	}
	return "posting: " + r.Code
}

func refuse(code, detail string) *Refusal { return &Refusal{Code: code, Detail: detail} }

// Tax is one tax subtotal of a line (model.TaxBreakdown, amounts parsed).
type Tax struct {
	Kind          string // tax | withholding
	TypeCode      string
	Amount        decimal.Decimal
	ExemptionCode string
	// Name is the tax scheme's name on the document (a makbuz deduction's
	// description: "BORSA TESCİL ÜCRETİ").
	Name string
}

// Item is one invoice line with its approved account codes.
type Item struct {
	LineNo int
	Name   string
	// Description is the line's own note (UBL Note / Description); the
	// passenger car check reads a plate from it.
	Description string
	Net         decimal.Decimal // KDV hariç, iskonto sonrası
	VAT         decimal.Decimal
	Rate        *decimal.Decimal
	// Quantity, Unit (UN/ECE code, C62 …) and UnitPrice of the line: the
	// "kalem kalem" layout writes them (#1160).
	Quantity   decimal.Decimal
	Unit       string
	UnitPrice  decimal.Decimal
	Account    string // approved (account_assignments); "" = not decided
	VATAccount string // approved vat_account_code; "" = 191 / 391 by rate
	Taxes      []Tax
	// Withholding, excise, communications and income tax amounts on the line.
	Withholding, Excise, Communications, IncomeTax decimal.Decimal
	ExemptionCode                                  string
	// WithholdingCode (6xx) and WithholdingRate (percent: 9/10 → 90) of
	// the line's KDV withholding.
	WithholdingCode string
	WithholdingRate decimal.Decimal
	// kkeg: a passenger car's KKEG share split off an item (splitCar); the
	// note written after the line's description.
	kkeg string
}

// Invoice is the header.
type Invoice struct {
	ID          int64
	Number      string
	Direction   string // model.DirectionIncoming | model.DirectionOutgoing
	Type        string
	Profile     string // model.Profile*; "" = paper / unknown
	Currency    string
	Status      string // status_normalized
	Excluded    bool   // left out of the returns (#546)
	IssueDate   time.Time
	Counterpart string
	// DocumentClass is invoices.document_class: invoice, smm, mustahsil …
	DocumentClass string
	// Net is the amount paid (payable_amount): a makbuz's net to the
	// producer after the deductions.
	Net decimal.Decimal
	// VATDeductionPeriod: the month a purchase's KDV is deducted in
	// (#640); "" = the document month.
	VATDeductionPeriod string
	TaxExclusive       decimal.Decimal
	Tax                decimal.Decimal
	// Payable is the tax inclusive amount (KDV and the special taxes, before
	// the KDV withholding).
	Payable decimal.Decimal
	// Header withholding, excise, communications and income tax amounts.
	Withholding, Excise, Communications, IncomeTax decimal.Decimal
	GlobalExemptionCode                            string
	// ExchangeRate: TL per unit of Currency (UBL PricingExchangeRate or the
	// rate entered in the office); zero = unknown.
	ExchangeRate decimal.Decimal
	// RealizationDate / RealizationRate: the export's gerçekleşme (intaç)
	// date and rate (#1167); the entry is dated and converted with them.
	RealizationDate *time.Time
	RealizationRate decimal.Decimal
}

// Input is everything Build needs.
type Input struct {
	Invoice Invoice
	Items   []Item
	// Cari is the counterparty's account (120.x / 320.x), already resolved;
	// "" falls back to the main account (the draft check asks for a sub
	// account when a plan is loaded).
	Cari string
	Plan []engine.PlanAccount
	// Mode is the taxpayer's invoice line layout (#1160); "" = vat_rate.
	Mode accountingexport.InvoiceLineMode
	// Accounts are the taxpayer's invoice tax accounts (#1167).
	Accounts TaxAccounts
	// Car is the passenger car decision (#1167, binek otomobil KKEG);
	// the zero value splits nothing.
	Car Car
	// Tolerance is the office's kuruş difference tolerance (#1167); nil =
	// DefaultTolerance.
	Tolerance *decimal.Decimal
}

// Line is one journal line.
type Line struct {
	Account     string
	Description string
	Debit       decimal.Decimal
	Credit      decimal.Decimal
	// Quantity (Luca: Miktar) of a base line: 1 per VAT rate group, the
	// item's quantity in the item layout; nil on KDV and cari lines.
	Quantity *decimal.Decimal
	// Rate is the KDV rate of a base or KDV line (nil: unknown).
	Rate *decimal.Decimal
	// VAT marks a KDV line.
	VAT bool
	// Currency, ExchangeRate and ForeignAmount: the line in the invoice's
	// currency (foreign currency invoices only).
	Currency      string
	ExchangeRate  *decimal.Decimal
	ForeignAmount *decimal.Decimal
}

// Entry is a balanced journal draft.
type Entry struct {
	Date         time.Time
	Description  string
	DocumentType string
	DocumentNo   string
	DocumentDate time.Time
	SourceID     string
	Lines        []Line
	// Group is the invoice's kind and currency group (#1167).
	Group Group
}

// Balanced reports whether debits equal credits.
func (e Entry) Balanced() bool {
	var d, c decimal.Decimal
	for _, l := range e.Lines {
		d, c = d.Add(l.Debit), c.Add(l.Credit)
	}
	return d.Equal(c) && d.IsPositive()
}

// DefaultTolerance is the most a foreign currency entry's conversion may
// miss by when the office set no kuruş farkı eşiği (#1167); the difference
// goes to the biggest matrah line.
var DefaultTolerance = decimal.RequireFromString("0.10")

func (in Input) tolerance() decimal.Decimal {
	if in.Tolerance != nil {
		return *in.Tolerance
	}
	return DefaultTolerance
}

// special is one special tax of a line and the account it is booked to.
type special struct {
	line          int // index in the items
	account, code string
	amount        decimal.Decimal
}

// Build makes the entry or says why it cannot.
func Build(in Input) (Entry, error) {
	inv := in.Invoice
	purchase := inv.Direction == string(model.DirectionIncoming)
	if !purchase && inv.Direction != string(model.DirectionOutgoing) {
		return Entry{}, refuse(ReasonUnsupportedType, inv.Direction)
	}
	if IsMustahsil(inv) {
		return buildMustahsil(in)
	}
	if err := supported(in); err != nil {
		return Entry{}, err
	}
	k := KindOf(inv, in.Items)
	fx, err := rateOf(inv)
	if err != nil {
		return Entry{}, err
	}
	m := MainsOf(inv)

	// Items with their final accounts.
	items := make([]Item, len(in.Items))
	copy(items, in.Items)
	var specials []special
	var net, vat, wh, sp decimal.Decimal
	for i := range items {
		it := &items[i]
		if strings.TrimSpace(it.Account) == "" {
			return Entry{}, &Refusal{Code: ReasonItemAccount, LineNo: it.LineNo}
		}
		acc, rf := itemAccount(inv, k, *it, in)
		if rf != nil {
			return Entry{}, rf
		}
		it.Account = acc
		if k.Return && !under(it.VATAccount, m.VAT) {
			it.VATAccount = ""
		}
		net, vat, wh = net.Add(it.Net), vat.Add(it.VAT), wh.Add(it.Withholding)
		for _, t := range SpecialTaxes(*it) {
			sp = sp.Add(t.Amount)
			specials = append(specials, special{line: i, code: t.TypeCode, amount: t.Amount})
		}
	}
	gross := net.Add(vat).Add(sp)
	if !net.Round(2).Equal(inv.TaxExclusive.Round(2)) || !vat.Round(2).Equal(inv.Tax.Round(2)) ||
		!gross.Round(2).Equal(inv.Payable.Round(2)) {
		return Entry{}, refuse(ReasonTotalsMismatch, fmt.Sprintf("satırlar %s + %s + %s, fatura %s + %s = %s",
			net.StringFixed(2), vat.StringFixed(2), sp.StringFixed(2),
			inv.TaxExclusive.StringFixed(2), inv.Tax.StringFixed(2), inv.Payable.StringFixed(2)))
	}
	if !wh.Round(2).Equal(inv.Withholding.Round(2)) {
		return Entry{}, refuse(ReasonWithholding, fmt.Sprintf("satır tevkifatı %s, fatura %s", wh.StringFixed(2), inv.Withholding.StringFixed(2)))
	}
	// Special taxes: the remembered account, else "hesap seçilmeli"; one
	// booked "to the item" joins the item's matrah.
	for i := range specials {
		acc := in.Accounts.Special[SpecialKey(inv.Direction, specials[i].code)]
		if acc == "" {
			return Entry{}, refuse(ReasonSpecialTaxAccount, specials[i].code)
		}
		specials[i].account = acc
		if acc == SpecialToItem {
			items[specials[i].line].Net = items[specials[i].line].Net.Add(specials[i].amount)
		}
	}

	// Binek otomobil KKEG (#1167): a purchase's passenger car cost is split
	// like an expense receipt's; the KDV moved with it is booked as cost.
	if purchase && !k.Return && in.Car.Applies() {
		items = splitCar(items, in.Car)
		vat = decimal.Zero
		for _, it := range items {
			vat = vat.Add(it.VAT)
		}
	}

	cari := strings.TrimSpace(in.Cari)
	if cari == "" {
		cari = m.Cari
	}
	docDate := inv.IssueDate
	docType := "invoice_sales"
	if purchase {
		docType = "invoice_purchase"
	}
	desc := strings.TrimSpace(fmt.Sprintf("%s %s (%s) %s", kindText(purchase, k.Return), inv.Number, docDate.Format("02.01.2006"), inv.Counterpart))

	// Each side's lines add up to the invoice's rounded amounts (a penny
	// of rounding goes to the side's biggest line), so the fiş balances in
	// either layout.
	var base decimal.Decimal
	vatItems := make([]Item, len(items))
	for i, it := range items {
		base = base.Add(it.Net)
		vatItems[i] = it
		if !purchase {
			// Satış: the withheld KDV is paid by the buyer, not collected.
			vatItems[i].VAT = it.VAT.Sub(it.Withholding)
		}
	}
	vatBooked := vat
	if !purchase {
		vatBooked = vat.Sub(wh)
	}
	baseT := base.Round(2)
	vatT := base.Add(vatBooked).Round(2).Sub(baseT)
	vtext := vatText(m.VAT == "191")
	if k.Return {
		vtext += " (iade)"
	}
	if !purchase && k.Withholding {
		vtext += " (tevkifat sonrası)"
	}
	bases := fitTotal(baseLines(in.Mode, desc, items), baseT)
	vats := fitTotal(vatLines(m.VAT, vtext, inv.Number, vatItems, in.Plan), vatT)
	spGroups, spT := specialLines(specials, inv.Number)
	var whGroups []group
	whT := wh.Round(2)
	if purchase && k.Withholding {
		whGroups = fitTotal(withholdingLines(withholdingAccount(in), inv.Number, items), whT)
	}
	cariT := baseT.Add(vatT).Add(spT)
	if purchase {
		cariT = cariT.Sub(whT)
	}
	cariG := []group{{Line: Line{Account: cari, Description: desc}, Amount: cariT}}

	if k.Foreign {
		if err := convert(fx, in.tolerance(), inv.Currency, purchase, bases, [][]group{vats, spGroups, whGroups, cariG}); err != nil {
			return Entry{}, err
		}
	}

	side := func(l Line, amount decimal.Decimal, debit bool) Line {
		if debit {
			l.Debit = amount
		} else {
			l.Credit = amount
		}
		return l
	}
	var lines []Line
	if !purchase {
		lines = append(lines, side(cariG[0].Line, cariG[0].Amount, true))
	}
	for _, gs := range [][]group{bases, spGroups, vats} {
		for _, g := range gs {
			lines = append(lines, side(g.Line, g.Amount, purchase))
		}
	}
	if purchase {
		for _, g := range whGroups {
			lines = append(lines, side(g.Line, g.Amount, false))
		}
		lines = append(lines, side(cariG[0].Line, cariG[0].Amount, false))
	}
	e := Entry{
		Date: EntryDate(inv), Description: desc, DocumentType: docType, DocumentNo: inv.Number,
		DocumentDate: docDate, SourceID: fmt.Sprint(inv.ID), Lines: round(lines), Group: GroupOf(inv, in.Items),
	}
	if !e.Balanced() {
		return Entry{}, refuse(ReasonTotalsMismatch, "borç ve alacak tutmuyor")
	}
	return e, nil
}

// specialLines are the special tax lines booked to their own account: one
// per account and tax type, in item order; the second value is their
// rounded total.
func specialLines(specials []special, number string) ([]group, decimal.Decimal) {
	var out []group
	var total decimal.Decimal
	idx := map[string]int{}
	for _, s := range specials {
		if s.account == SpecialToItem {
			continue
		}
		total = total.Add(s.amount)
		key := s.account + "|" + s.code
		if i, ok := idx[key]; ok {
			out[i].Amount = out[i].Amount.Add(s.amount)
			continue
		}
		idx[key] = len(out)
		out = append(out, group{Line: Line{Account: s.account, Description: SpecialTaxName(s.code) + " " + number}, Amount: s.amount})
	}
	total = total.Round(2)
	return fitTotal(out, total), total
}

// convert turns the groups from the invoice's currency into TL: every line
// at the rate, rounded to kuruş, with the currency amount and the rate in
// its description; the conversion's rounding goes to the biggest matrah
// line, refused (ROUNDING_DIFFERENCE) when it is more than tol. others are the KDV,
// special tax, withholding and cari groups.
func convert(fx, tol decimal.Decimal, currency string, purchase bool, bases []group, others [][]group) error {
	conv := func(g *group) {
		fa, r := g.Amount, fx
		g.Line.Currency, g.Line.ExchangeRate, g.Line.ForeignAmount = currency, &r, &fa
		g.Line.Description = strings.TrimSpace(g.Line.Description + " " + fxText(fa, currency, fx))
		g.Amount = fa.Mul(fx).Round(2)
	}
	var sum decimal.Decimal
	for i := range bases {
		conv(&bases[i])
		sum = sum.Add(bases[i].Amount)
	}
	totals := make([]decimal.Decimal, len(others))
	for j, gs := range others {
		for i := range gs {
			conv(&gs[i])
			totals[j] = totals[j].Add(gs[i].Amount)
		}
	}
	vatT, spT, whT, cariT := totals[0], totals[1], totals[2], totals[3]
	target := cariT.Sub(vatT).Sub(spT)
	if purchase {
		target = target.Add(whT)
	}
	diff := target.Sub(sum)
	big := -1
	for i := range bases {
		if big < 0 || bases[i].Amount.Abs().GreaterThan(bases[big].Amount.Abs()) {
			big = i
		}
	}
	if big < 0 && !diff.IsZero() {
		return refuse(ReasonTotalsMismatch, "kur çevrim farkı "+diff.StringFixed(2))
	}
	if diff.Abs().GreaterThan(tol) {
		return refuse(ReasonRounding, diff.StringFixed(2))
	}
	if big >= 0 {
		bases[big].Amount = bases[big].Amount.Add(diff)
	}
	return nil
}

// fxText is a foreign currency line's note: "[1250,00 EUR x 35,1234]".
func fxText(amount decimal.Decimal, currency string, fx decimal.Decimal) string {
	return "[" + trNumber(amount, true) + " " + currency + " x " + trNumber(fx, false) + "]"
}

// rateOf is the TL rate the invoice is booked at: 1 for TL; the
// realization rate when entered, else the invoice's rate; a foreign
// currency invoice without one is refused.
func rateOf(inv Invoice) (decimal.Decimal, error) {
	if !foreign(inv.Currency) {
		return decimal.NewFromInt(1), nil
	}
	if inv.RealizationRate.IsPositive() {
		return inv.RealizationRate, nil
	}
	if inv.ExchangeRate.IsPositive() {
		return inv.ExchangeRate, nil
	}
	return decimal.Zero, refuse(ReasonForeignCurrency, inv.Currency)
}

func foreign(currency string) bool { return currency != "" && currency != "TRY" }

// withholdingLines are the purchase's KDV withholding lines (360): one per
// withholding code and rate, in item order.
func withholdingLines(account, number string, items []Item) []group {
	var out []group
	idx := map[string]int{}
	for _, it := range items {
		if it.Withholding.IsZero() {
			continue
		}
		k := it.WithholdingCode + "|" + it.WithholdingRate.String()
		if i, ok := idx[k]; ok {
			out[i].Amount = out[i].Amount.Add(it.Withholding)
			continue
		}
		idx[k] = len(out)
		out = append(out, group{Line: Line{Account: account, Description: WithholdingText(it.WithholdingCode, it.WithholdingRate) + " " + number}, Amount: it.Withholding})
	}
	return out
}

// WithholdingText is "KDV tevkifatı 9/10 (603)".
func WithholdingText(code string, rate decimal.Decimal) string {
	parts := []string{"KDV tevkifatı"}
	if rate.IsPositive() {
		if tenths := rate.Div(decimal.NewFromInt(10)); tenths.IsInteger() {
			parts = append(parts, tenths.String()+"/10")
		} else {
			parts = append(parts, "%"+trNumber(rate, false))
		}
	}
	if code != "" {
		parts = append(parts, "("+code+")")
	}
	return strings.Join(parts, " ")
}

func kindText(purchase, ret bool) string {
	switch {
	case ret && purchase:
		return "Satıştan iade faturası"
	case ret:
		return "Alıştan iade faturası"
	case purchase:
		return "Alış faturası"
	default:
		return "Satış faturası"
	}
}

// EntryDate is the entry's date: the export's realization (intaç) date
// when entered (#1167); else the document date; a purchase whose KDV
// was moved to a later month (#640) is booked on the first day of that
// month, so it falls in the declared month and before the month-end KDV
// offset entry (191 → 391), which offices date on the last day.
func EntryDate(inv Invoice) time.Time {
	if inv.RealizationDate != nil && !inv.RealizationDate.IsZero() {
		return *inv.RealizationDate
	}
	if inv.Direction == string(model.DirectionIncoming) && inv.VATDeductionPeriod != "" {
		if t, err := time.Parse("2006-01", inv.VATDeductionPeriod); err == nil {
			return t
		}
	}
	return inv.IssueDate
}

// supported refuses what Build cannot book correctly.
func supported(in Input) error {
	inv := in.Invoice
	if inv.Excluded {
		return refuse(ReasonExcluded, "")
	}
	if inv.Status != "active" {
		return refuse(ReasonNotActive, inv.Status)
	}
	switch inv.Type {
	case model.TypeSatis, model.TypeAlis, model.TypeIade, model.TypeTevkifat, model.TypeIstisna, model.TypeIhracKayitli:
	default:
		return refuse(ReasonUnsupportedType, inv.Type)
	}
	if len(in.Items) == 0 {
		return refuse(ReasonNoItems, "")
	}
	if !inv.IncomeTax.IsZero() {
		return refuse(ReasonSpecialTax, "stopaj")
	}
	ret := inv.Type == model.TypeIade
	if ret && !inv.Withholding.IsZero() {
		return refuse(ReasonWithholding, "iade")
	}
	for _, it := range in.Items {
		if !it.IncomeTax.IsZero() {
			return refuse(ReasonSpecialTax, "stopaj")
		}
		if ret && !it.Withholding.IsZero() {
			return refuse(ReasonWithholding, "iade")
		}
		for _, t := range it.Taxes {
			if t.Kind == "tax" && stopaj(t.TypeCode) && !t.Amount.IsZero() {
				return refuse(ReasonSpecialTax, "stopaj")
			}
		}
	}
	return nil
}

// VATAccount is the KDV account Build books a line's VAT to (purchase:
// 191, sale: 391): the approved account, else the plan's rate sub-account,
// else the main account.
func VATAccount(purchase bool, it Item, plan []engine.PlanAccount) string {
	main := "391"
	if purchase {
		main = "191"
	}
	return vatAccount(main, it, plan)
}

// vatAccount: the approved KDV account of the line, else the plan's 191 /
// 391 sub-account for the rate, else the main account.
func vatAccount(main string, it Item, plan []engine.PlanAccount) string {
	if it.VATAccount != "" {
		return it.VATAccount
	}
	if it.Rate != nil {
		if a, ok := engine.VATSubAccount(main, *it.Rate, plan); ok {
			return a.Code
		}
	}
	return leaf(main, plan)
}

// leaf: the plan's only leaf under main when there is exactly one, else
// main (the draft check asks for a sub account).
func leaf(main string, plan []engine.PlanAccount) string {
	var found []string
	for _, a := range plan {
		if a.IsLeaf && strings.HasPrefix(a.Code, main+".") {
			found = append(found, a.Code)
		}
	}
	if len(found) == 1 {
		return found[0]
	}
	return main
}

// group is one line of a side before rounding: the line (account,
// description, quantity, rate) and its amount.
type group struct {
	Line   Line
	Amount decimal.Decimal
}

// rateKey groups lines by rate: "20", "10"; "-" when the rate is unknown.
func rateKey(r *decimal.Decimal) string {
	if r == nil {
		return "-"
	}
	return r.Round(2).String()
}

// RateLabel is "KDV %20" ("" when the rate is unknown).
func RateLabel(r *decimal.Decimal) string {
	if r == nil {
		return ""
	}
	return "KDV %" + r.Round(2).String()
}

// baseLines are the base (matrah) lines of the invoice (#1160):
//
//   - vat_rate (default): one line per item account and VAT rate, in item
//     order, quantity 1, "(KDV %20)" after the description;
//   - item: one line per item with the item's quantity; the item name,
//     quantity, unit and unit price are the description.
//
// Either way the amounts are the items' KDV-exclusive amounts after their
// discounts, so the lines add up to the invoice's TaxExclusiveAmount.
func baseLines(mode accountingexport.InvoiceLineMode, desc string, items []Item) []group {
	var out []group
	if mode.OrDefault() == accountingexport.InvoiceLinesByItem {
		for _, it := range items {
			if it.kkeg != "" {
				out = append(out, group{Line: Line{Account: it.Account, Description: itemText(desc, it) + " (" + it.kkeg + ")"}, Amount: it.Net})
				continue
			}
			l := Line{Account: it.Account, Description: itemText(desc, it), Rate: it.Rate}
			if it.Quantity.IsPositive() {
				q := it.Quantity
				l.Quantity = &q
			}
			out = append(out, group{Line: l, Amount: it.Net})
		}
		return out
	}
	idx := map[string]int{}
	for _, it := range items {
		k := it.Account + "|" + rateKey(it.Rate)
		if it.kkeg != "" {
			// One KKEG line per KKEG account, without a rate (receipts).
			k = it.Account + "|kkeg"
		}
		if i, ok := idx[k]; ok {
			out[i].Amount = out[i].Amount.Add(it.Net)
			continue
		}
		idx[k] = len(out)
		if it.kkeg != "" {
			q := decimal.NewFromInt(1)
			out = append(out, group{Line: Line{Account: it.Account, Description: desc + " (" + it.kkeg + ")", Quantity: &q}, Amount: it.Net})
			continue
		}
		d := desc
		if lb := RateLabel(it.Rate); lb != "" {
			d += " (" + lb + ")"
		}
		q := decimal.NewFromInt(1)
		out = append(out, group{Line: Line{Account: it.Account, Description: d, Quantity: &q, Rate: it.Rate}, Amount: it.Net})
	}
	return out
}

// vatLines are the KDV lines: one per KDV account and rate, in item order
// (Luca wants every rate on its own row), the same in both layouts.
func vatLines(main, text, number string, items []Item, plan []engine.PlanAccount) []group {
	var out []group
	idx := map[string]int{}
	for _, it := range items {
		if it.VAT.IsZero() {
			continue
		}
		acc := vatAccount(main, it, plan)
		k := acc + "|" + rateKey(it.Rate)
		if i, ok := idx[k]; ok {
			out[i].Amount = out[i].Amount.Add(it.VAT)
			continue
		}
		idx[k] = len(out)
		d := strings.Join(strings.Fields(text+" "+strings.TrimPrefix(RateLabel(it.Rate), "KDV ")+" "+number), " ")
		out = append(out, group{Line: Line{Account: acc, Description: d, Rate: it.Rate, VAT: true}, Amount: it.VAT})
	}
	return out
}

// fitTotal rounds the amounts to kuruş and gives the rounding difference to
// the biggest line, so the side adds up to target exactly.
func fitTotal(gs []group, target decimal.Decimal) []group {
	var sum decimal.Decimal
	big := -1
	for i := range gs {
		gs[i].Amount = gs[i].Amount.Round(2)
		sum = sum.Add(gs[i].Amount)
		if big < 0 || gs[i].Amount.Abs().GreaterThan(gs[big].Amount.Abs()) {
			big = i
		}
	}
	if diff := target.Sub(sum); big >= 0 && !diff.IsZero() {
		gs[big].Amount = gs[big].Amount.Add(diff)
	}
	return gs
}

// itemText is an item line's description: "Masa Lambası 2 adet x 150,00"
// (the name, then quantity, unit and unit price when known); the invoice
// description when the item has no name.
func itemText(desc string, it Item) string {
	name := strings.TrimSpace(it.Name)
	if name == "" {
		name = desc
	}
	if !it.Quantity.IsPositive() {
		return name
	}
	parts := []string{name, trNumber(it.Quantity, false)}
	if u := ublunit.Name(it.Unit); u != "" {
		parts = append(parts, u)
	}
	if it.UnitPrice.IsPositive() {
		parts = append(parts, "x", trNumber(it.UnitPrice, true))
	}
	return strings.Join(parts, " ")
}

// trNumber writes a number the Turkish way: decimal comma; money always
// with two decimals ("150,00"), a quantity with the decimals it has.
func trNumber(v decimal.Decimal, money bool) string {
	s := v.String()
	if money {
		s = v.StringFixed(2)
	}
	return strings.Replace(s, ".", ",", 1)
}

func vatText(purchase bool) string {
	if purchase {
		return "İndirilecek KDV"
	}
	return "Hesaplanan KDV"
}

func round(in []Line) []Line {
	out := in[:0]
	for _, l := range in {
		l.Debit, l.Credit = l.Debit.Round(2), l.Credit.Round(2)
		if l.Debit.IsZero() && l.Credit.IsZero() {
			continue
		}
		out = append(out, l)
	}
	return out
}
