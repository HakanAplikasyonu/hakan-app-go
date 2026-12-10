// Package posting turns an invoice into its accounting entry (#669, Oğuz's
// decision 20.11: the app books the invoices and sends them to Luca with the
// other entries).
//
//	Alış: satır hesabı (153 / 150 / 7xx) B net, 191 B KDV, 320 cari A toplam.
//	Satış: 120 cari B toplam, satır hesabı (600 / 601 / 602) A net, 391 A KDV.
//
// It is pure: the use case loads the invoice, its lines' approved account
// codes, the cari and the plan. Invoices it cannot book correctly yet
// (foreign currency, return, withholding, exemption, special taxes) are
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
	ReasonNotActive       = "NOT_ACTIVE"
	ReasonExcluded        = "EXCLUDED" // beyan dışı bırakıldı (#546)
	ReasonForeignCurrency = "FOREIGN_CURRENCY"
	ReasonReturn          = "RETURN_INVOICE"
	ReasonWithholding     = "WITHHOLDING"
	ReasonExemption       = "EXEMPTION"
	ReasonSpecialTax      = "SPECIAL_TAX"
	ReasonUnsupportedType = "UNSUPPORTED_TYPE"
	ReasonNoItems         = "NO_ITEMS"
	ReasonTotalsMismatch  = "TOTALS_MISMATCH"
	ReasonItemAccount     = "ITEM_ACCOUNT_MISSING"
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
}

// Item is one invoice line with its approved account codes.
type Item struct {
	LineNo int
	Name   string
	Net    decimal.Decimal // KDV hariç, iskonto sonrası
	VAT    decimal.Decimal
	Rate   *decimal.Decimal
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
}

// Invoice is the header.
type Invoice struct {
	ID          int64
	Number      string
	Direction   string // model.DirectionIncoming | model.DirectionOutgoing
	Type        string
	Currency    string
	Status      string // status_normalized
	Excluded    bool   // left out of the returns (#546)
	IssueDate   time.Time
	Counterpart string
	// VATDeductionPeriod: the month a purchase's KDV is deducted in
	// (#640); "" = the document month.
	VATDeductionPeriod string
	TaxExclusive       decimal.Decimal
	Tax                decimal.Decimal
	Payable            decimal.Decimal
	// Header withholding, excise, communications and income tax amounts.
	Withholding, Excise, Communications, IncomeTax decimal.Decimal
	GlobalExemptionCode                            string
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
}

// Balanced reports whether debits equal credits.
func (e Entry) Balanced() bool {
	var d, c decimal.Decimal
	for _, l := range e.Lines {
		d, c = d.Add(l.Debit), c.Add(l.Credit)
	}
	return d.Equal(c) && d.IsPositive()
}

// Build makes the entry or says why it cannot.
func Build(in Input) (Entry, error) {
	inv := in.Invoice
	purchase := inv.Direction == string(model.DirectionIncoming)
	if !purchase && inv.Direction != string(model.DirectionOutgoing) {
		return Entry{}, refuse(ReasonUnsupportedType, inv.Direction)
	}
	if err := supported(in); err != nil {
		return Entry{}, err
	}

	vatMain := "391"
	if purchase {
		vatMain = "191"
	}
	var net, vat decimal.Decimal
	for _, it := range in.Items {
		if strings.TrimSpace(it.Account) == "" {
			return Entry{}, &Refusal{Code: ReasonItemAccount, LineNo: it.LineNo}
		}
		net, vat = net.Add(it.Net), vat.Add(it.VAT)
	}
	total := net.Add(vat)
	if !net.Round(2).Equal(inv.TaxExclusive.Round(2)) || !vat.Round(2).Equal(inv.Tax.Round(2)) ||
		!total.Round(2).Equal(inv.Payable.Round(2)) {
		return Entry{}, refuse(ReasonTotalsMismatch, fmt.Sprintf("satırlar %s + %s, fatura %s + %s = %s",
			net.StringFixed(2), vat.StringFixed(2), inv.TaxExclusive.StringFixed(2), inv.Tax.StringFixed(2), inv.Payable.StringFixed(2)))
	}

	cari := strings.TrimSpace(in.Cari)
	if cari == "" {
		cari = "320"
		if !purchase {
			cari = "120"
		}
	}
	docDate := inv.IssueDate
	kind, docType := "Satış faturası", "invoice_sales"
	if purchase {
		kind, docType = "Alış faturası", "invoice_purchase"
	}
	desc := strings.TrimSpace(fmt.Sprintf("%s %s (%s) %s", kind, inv.Number, docDate.Format("02.01.2006"), inv.Counterpart))

	// Base and KDV lines on their side, each side adding up to the
	// invoice's rounded totals (a penny of rounding goes to the side's
	// biggest line), so the fiş balances in either mode.
	side := func(l Line, amount decimal.Decimal) Line {
		if purchase {
			l.Debit = amount
		} else {
			l.Credit = amount
		}
		return l
	}
	total = total.Round(2)
	bases := fitTotal(baseLines(in.Mode, desc, in.Items), net.Round(2))
	vats := fitTotal(vatLines(vatMain, vatText(purchase), inv.Number, in.Items, in.Plan), total.Sub(net.Round(2)))

	var lines []Line
	if !purchase {
		lines = append(lines, Line{Account: cari, Description: desc, Debit: total})
	}
	for _, g := range append(bases, vats...) {
		lines = append(lines, side(g.Line, g.Amount))
	}
	if purchase {
		lines = append(lines, Line{Account: cari, Description: desc, Credit: total})
	}
	e := Entry{
		Date: EntryDate(inv), Description: desc, DocumentType: docType, DocumentNo: inv.Number,
		DocumentDate: docDate, SourceID: fmt.Sprint(inv.ID), Lines: round(lines),
	}
	if !e.Balanced() {
		return Entry{}, refuse(ReasonTotalsMismatch, "borç ve alacak tutmuyor")
	}
	return e, nil
}

// EntryDate is the entry's date: the document date; a purchase whose KDV
// was moved to a later month (#640) is booked on the first day of that
// month, so it falls in the declared month and before the month-end KDV
// offset entry (191 → 391), which offices date on the last day.
func EntryDate(inv Invoice) time.Time {
	if inv.Direction == string(model.DirectionIncoming) && inv.VATDeductionPeriod != "" {
		if t, err := time.Parse("2006-01", inv.VATDeductionPeriod); err == nil {
			return t
		}
	}
	return inv.IssueDate
}

// supported refuses what the first version cannot book correctly.
func supported(in Input) error {
	inv := in.Invoice
	if inv.Excluded {
		return refuse(ReasonExcluded, "")
	}
	if inv.Status != "active" {
		return refuse(ReasonNotActive, inv.Status)
	}
	if inv.Currency != "" && inv.Currency != "TRY" {
		return refuse(ReasonForeignCurrency, inv.Currency)
	}
	switch inv.Type {
	case model.TypeSatis, model.TypeAlis:
	case model.TypeIade:
		return refuse(ReasonReturn, "")
	case model.TypeTevkifat:
		return refuse(ReasonWithholding, "")
	case model.TypeIstisna, model.TypeIhracKayitli:
		return refuse(ReasonExemption, inv.Type)
	default:
		return refuse(ReasonUnsupportedType, inv.Type)
	}
	if !inv.Withholding.IsZero() {
		return refuse(ReasonWithholding, "")
	}
	if !inv.Excise.IsZero() || !inv.Communications.IsZero() || !inv.IncomeTax.IsZero() {
		return refuse(ReasonSpecialTax, "")
	}
	if inv.GlobalExemptionCode != "" {
		return refuse(ReasonExemption, inv.GlobalExemptionCode)
	}
	if len(in.Items) == 0 {
		return refuse(ReasonNoItems, "")
	}
	for _, it := range in.Items {
		if !it.Withholding.IsZero() {
			return refuse(ReasonWithholding, "")
		}
		if !it.Excise.IsZero() || !it.Communications.IsZero() || !it.IncomeTax.IsZero() {
			return refuse(ReasonSpecialTax, "")
		}
		if it.ExemptionCode != "" {
			return refuse(ReasonExemption, it.ExemptionCode)
		}
		for _, t := range it.Taxes {
			if t.Amount.IsZero() && t.ExemptionCode == "" {
				continue
			}
			if t.Kind == "withholding" {
				return refuse(ReasonWithholding, "")
			}
			if t.ExemptionCode != "" {
				return refuse(ReasonExemption, t.ExemptionCode)
			}
			if t.TypeCode != vatTypeCode {
				return refuse(ReasonSpecialTax, t.TypeCode)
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
		if i, ok := idx[k]; ok {
			out[i].Amount = out[i].Amount.Add(it.Net)
			continue
		}
		idx[k] = len(out)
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
