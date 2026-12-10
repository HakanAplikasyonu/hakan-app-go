package posting

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/accountrules/engine"
)

// SourceKind is journal_draft_lines.source_kind of receipt lines.
const SourceKind = "receipt"

// Line is one journal line (journals.LineInput without the API details).
type Line struct {
	Account     string
	Description string
	Debit       decimal.Decimal
	Credit      decimal.Decimal
	SourceID    string
	Confidence  decimal.Decimal
}

// Entry is a balanced journal draft.
type Entry struct {
	Date         time.Time
	Description  string
	DocumentType string
	DocumentNo   string
	Lines        []Line
}

// PaymentMain is the main account a payment method is booked to. Unknown
// method: 100 Kasa (a receipt is most often paid in cash; the accountant
// changes it on the draft).
func PaymentMain(method string) (main, hint string) {
	switch method {
	case "bank_transfer":
		return "102", "banka"
	case "credit_card":
		return "309", "kredi kartı"
	case "check":
		return "103", "çek"
	case "promissory_note":
		return "321", "senet"
	case "credit":
		return "320", "satıcı"
	default:
		return "100", "kasa"
	}
}

// ExpenseInput is an approved expense.
type ExpenseInput struct {
	// Tolerance is the office's kuruş farkı eşiği (#1167); nil =
	// DefaultTolerance.
	Tolerance      *decimal.Decimal
	SourceID       string // "expense:<uuid>"
	Date           time.Time
	Total          decimal.Decimal
	Tax            decimal.Decimal // zero when unknown
	TaxRate        *decimal.Decimal
	Deductible     bool
	ExpenseAccount string
	VATAccount     string // main or full; resolved by rate
	PaymentAccount string // already resolved
	VendorName     string
	ReceiptNumber  string
	CategoryName   string
	Confidence     decimal.Decimal
	Plan           []engine.PlanAccount
	// VatLines is the per-rate breakdown (#780). When present the VAT is
	// booked on one 191 line per rate (the plan's sub-account of that rate)
	// and Tax / TaxRate are not used for the VAT lines. Empty: the old single
	// VAT line ("kırılım yok": NoBreakdownNote marks it when set).
	VatLines []VatRate
	// NoBreakdownNote is added to the single VAT line's description when
	// the expense has no breakdown (Luca export, #780).
	NoBreakdownNote string
	// KKEGShare: the part of the expense that is kanunen kabul edilmeyen
	// gider (#780: binek otomobil, PassengerCarKKEG). Zero: none. The
	// expense line is split: the share goes to KKEGAccount on its own line.
	KKEGShare   decimal.Decimal
	KKEGAccount string
	// KKEGVAT: the same share of the deductible VAT moves to the KKEG line
	// too (office setting, default off: the whole VAT stays in 191).
	KKEGVAT bool
	// ReceiptType is expenses.receipt_type; it picks the entry's document
	// type for the e-Defter (#780: Luca belge türü). Empty: ÖKC fişi.
	ReceiptType string
	// BaseAccounts: the taxpayer's gider fişi matrah account by rate
	// (#1167). The caller sets it only when the expense account was not
	// chosen by a person, a rule or the vendor's memory. One known rate:
	// that rate's account; several rates with their bases: one expense line
	// per rate. Not used with a KKEG share. Empty: ExpenseAccount.
	BaseAccounts RateAccounts
	// VATAccounts: the taxpayer's indirilecek KDV account by rate (#1167),
	// used instead of the plan's rate sub-account when it is under the same
	// main account as VATAccount. Empty: the plan decides.
	VATAccounts RateAccounts
	// DescriptionFormat: the taxpayer's fiş açıklaması (#1167); empty:
	// "kategori - satıcı - fiş no".
	DescriptionFormat string
}

// ExpenseDocumentType is the journal document type of an expense by its
// receipt type: a purchase invoice is an invoice, an ÖKC / akaryakıt fişi a
// receipt; the others (smm, expense_voucher, bank_fee, salary, tax_payment,
// other) keep their own name (accountingexport maps them to belge türü).
func ExpenseDocumentType(receiptType string) string {
	switch receiptType {
	case "", "okc_receipt", "fuel_receipt":
		return "receipt"
	case "purchase_invoice":
		return "invoice_purchase"
	}
	return receiptType
}

// PassengerCarKKEG: 30% of a binek otomobil's expenses is KKEG (GVK 40/5,
// KVK 11/1-b; the passenger car is not the business's main activity). The
// office may change the rate (SettingPassengerCarKKEGRate).
var PassengerCarKKEG = decimal.RequireFromString("0.30")

// KKEGNote marks the KKEG line of a binek otomobil expense.
const KKEGNote = "binek oto"

// Office settings (organizations.settings) of the binek otomobil KKEG.
const (
	// SettingPassengerCarKKEGRate: the KKEG percent (0–100); missing or
	// invalid: 30. 0 turns the split off.
	SettingPassengerCarKKEGRate = "passenger_car_kkeg_rate"
	// SettingPassengerCarKKEGVAT: the same share of the VAT is KKEG too;
	// missing: false.
	SettingPassengerCarKKEGVAT = "passenger_car_kkeg_vat"
)

// PassengerCarRule reads the office's binek otomobil KKEG share and VAT
// choice from the settings JSON.
func PassengerCarRule(settings []byte) (share decimal.Decimal, vat bool) {
	share = PassengerCarKKEG
	var m map[string]any
	if len(settings) == 0 || json.Unmarshal(settings, &m) != nil {
		return share, false
	}
	if r, ok := m[SettingPassengerCarKKEGRate].(float64); ok && r >= 0 && r <= 100 {
		share = decimal.NewFromFloat(r).Div(decimal.NewFromInt(100)).Round(4)
	}
	vat, _ = m[SettingPassengerCarKKEGVAT].(bool)
	return share, vat
}

// VatRate is the VAT of one rate.
type VatRate struct {
	Rate decimal.Decimal
	Tax  decimal.Decimal
	// Base is the rate's base (excl. VAT) when read; zero: unknown. Used
	// only to split the expense by rate (BaseAccounts).
	Base decimal.Decimal
}

// ExpenseEntry: gider (net) borç, indirilecek KDV borç, ödeme alacak.
// When the VAT is not deductible it is added to the expense line.
//
// Amounts are rounded to kuruş before the lines are built: the total and
// each VAT amount on their own, the net is what is left. Source amounts may
// carry four decimals (expenses.amount, expense_vat_lines.tax_amount are
// NUMERIC(18,4)); rounding every line afterwards could leave the entry a
// kuruş off and the Luca file would drop it.
func ExpenseEntry(in ExpenseInput) (Entry, error) {
	in.Total = in.Total.Round(2)
	if !in.Total.IsPositive() {
		return Entry{}, errNoAmount
	}
	in.Tax = in.Tax.Round(2)
	if len(in.VatLines) > 0 {
		vl := make([]VatRate, len(in.VatLines))
		for i, l := range in.VatLines {
			vl[i] = VatRate{Rate: l.Rate, Tax: l.Tax.Round(2), Base: l.Base.Round(2)}
		}
		in.VatLines = vl
	}
	tax := in.Tax
	if tax.IsNegative() || tax.GreaterThan(in.Total) {
		tax = decimal.Zero
	}
	desc := strings.TrimSpace(strings.Join(nonEmpty(in.CategoryName, in.VendorName, in.ReceiptNumber), " - "))
	if desc == "" {
		desc = "Masraf fişi"
	}
	header := "Masraf: " + desc
	if f := FormatDescription(in.DescriptionFormat, DescFields{Type: "Masraf", Vendor: in.VendorName, Category: in.CategoryName,
		DocNo: in.ReceiptNumber, Date: in.Date}); f != "" {
		desc, header = f, f
	}
	if len(in.VatLines) > 0 {
		tax = decimal.Zero
		for _, l := range in.VatLines {
			if l.Tax.IsPositive() {
				tax = tax.Add(l.Tax)
			}
		}
		if tax.GreaterThan(in.Total) {
			return Entry{}, errVATOverTotal
		}
	}
	net := in.Total.Sub(tax)
	var lines []Line
	if tax.IsPositive() && in.Deductible && len(in.VatLines) > 0 {
		vat := in.VATAccount
		if vat == "" {
			vat = "191"
		}
		lines = append(lines, expenseLines(in, desc, net)...)
		for _, l := range in.VatLines {
			if !l.Tax.IsPositive() {
				continue
			}
			// Oranın alt hesabı (Z raporunun 391'i gibi, rateLeaf): plan
			// oranlara bölünmüşse başka oranın hesabı seçilmez; o oranın
			// alt hesabı yoksa ana hesap kalır ve fiş kontrolü / Luca
			// çıktısı alt hesap açılmasını ister (Luca grup hesabına kayıt
			// almaz).
			acc := rateSetting(in.VATAccounts, l.Rate, vat)
			if acc == "" {
				acc = rateLeaf(vat, l.Rate, "kdv", in.Plan)
			}
			r := l.Rate
			lines = append(lines, Line{Account: acc, Description: "İndirilecek KDV " + rateText(&r), Debit: l.Tax, SourceID: in.SourceID, Confidence: in.Confidence})
		}
	} else if tax.IsPositive() && in.Deductible {
		vat := in.VATAccount
		if vat == "" {
			vat = "191"
		}
		if in.TaxRate != nil {
			if acc := rateSetting(in.VATAccounts, *in.TaxRate, vat); acc != "" {
				vat = acc
			} else {
				vat = rateLeaf(vat, *in.TaxRate, "kdv", in.Plan)
			}
		} else if in.NoBreakdownNote != "" {
			// Kırılım yok (#780): with several rate sub-accounts none is
			// picked (that would choose a rate); the main code stays and
			// the line is marked.
			if r := ResolveLeaf(vat, "kdv", in.Plan); !r.InPlan || r.Confidence.Equal(confExact) {
				vat = r.Code
			}
		} else {
			vat = ResolveLeaf(vat, "kdv", in.Plan).Code
		}
		lines = append(lines,
			Line{Account: expenseAccount(in), Description: desc, Debit: net, SourceID: in.SourceID, Confidence: in.Confidence},
			Line{Account: vat, Description: strings.TrimSpace("İndirilecek KDV " + rateText(in.TaxRate) + " " + in.NoBreakdownNote), Debit: tax, SourceID: in.SourceID, Confidence: in.Confidence})
	} else {
		lines = append(lines, Line{Account: expenseAccount(in), Description: desc, Debit: in.Total, SourceID: in.SourceID, Confidence: in.Confidence})
	}
	lines = splitKKEG(lines, in)
	lines = append(lines, Line{Account: in.PaymentAccount, Description: desc, Credit: in.Total, SourceID: in.SourceID, Confidence: in.Confidence})
	return Entry{Date: in.Date, Description: header, DocumentType: ExpenseDocumentType(in.ReceiptType), DocumentNo: in.ReceiptNumber, Lines: trimLines(lines)}, nil
}

// expenseAccount is the expense line's account: the BaseAccounts entry of
// the expense's one known rate (TaxRate, or a breakdown of one rate), else
// ExpenseAccount.
func expenseAccount(in ExpenseInput) string {
	if !in.BaseAccounts.Any() || in.KKEGShare.IsPositive() {
		return in.ExpenseAccount
	}
	var rate *decimal.Decimal
	switch {
	case len(in.VatLines) == 1:
		rate = &in.VatLines[0].Rate
	case len(in.VatLines) == 0 && in.TaxRate != nil:
		rate = in.TaxRate
	}
	if rate != nil {
		if acc := in.BaseAccounts.For(*rate); acc != "" {
			return acc
		}
	}
	return in.ExpenseAccount
}

// expenseLines are the expense (net) lines of a deductible expense with a
// breakdown: one line, or with BaseAccounts and several rates whose bases
// were read, one line per account (the rate's matrah account, else
// ExpenseAccount). The bases are fitted to net: a difference up to 10
// kuruş goes to the largest base; a larger one (or a missing base) keeps
// the single line.
func expenseLines(in ExpenseInput, desc string, net decimal.Decimal) []Line {
	single := []Line{{Account: expenseAccount(in), Description: desc, Debit: net, SourceID: in.SourceID, Confidence: in.Confidence}}
	if !in.BaseAccounts.Any() || in.KKEGShare.IsPositive() || len(in.VatLines) < 2 {
		return single
	}
	var sum decimal.Decimal
	for _, l := range in.VatLines {
		if l.Base.IsNegative() || (l.Tax.IsPositive() && !l.Base.IsPositive()) {
			return single
		}
		sum = sum.Add(l.Base)
	}
	diff := net.Sub(sum)
	if diff.Abs().GreaterThan(tolerance(in.Tolerance)) {
		return single
	}
	type part struct {
		code string
		amt  decimal.Decimal
	}
	var parts []part
	at := map[string]int{}
	for _, l := range in.VatLines {
		code := in.BaseAccounts.For(l.Rate)
		if code == "" {
			code = in.ExpenseAccount
		}
		i, ok := at[code]
		if !ok {
			i = len(parts)
			at[code] = i
			parts = append(parts, part{code: code})
		}
		parts[i].amt = parts[i].amt.Add(l.Base)
	}
	big := 0
	for i, p := range parts {
		if p.amt.GreaterThan(parts[big].amt) {
			big = i
		}
	}
	parts[big].amt = parts[big].amt.Add(diff)
	lines := make([]Line, 0, len(parts))
	for _, p := range parts {
		lines = append(lines, Line{Account: p.code, Description: desc, Debit: p.amt, SourceID: in.SourceID, Confidence: in.Confidence})
	}
	return lines
}

// PaymentAccount is the taxpayer's account for a payment method (#1167):
// cash (and an unknown method) the cash account, a credit card the card
// account; "" when not set or another method.
func (s AccountSettings) PaymentAccount(method string) string {
	switch main, _ := PaymentMain(method); main {
	case "100":
		return s.CashAccount
	case "309":
		return s.CardAccount
	}
	return ""
}

// splitKKEG moves KKEGShare of the expense line (the first line, always the
// expense) to the KKEG account, rounded to kuruş; the expense keeps the
// rest, so the entry still balances.
func splitKKEG(lines []Line, in ExpenseInput) []Line {
	if !in.KKEGShare.IsPositive() || in.KKEGAccount == "" || len(lines) == 0 {
		return lines
	}
	exp := lines[0]
	k := exp.Debit.Round(2).Mul(in.KKEGShare).Round(2)
	if !k.IsPositive() || !k.LessThan(exp.Debit.Round(2)) {
		return lines
	}
	lines[0].Debit = exp.Debit.Round(2).Sub(k)
	if in.KKEGVAT {
		// The lines after the expense are the deductible VAT lines.
		for i := 1; i < len(lines); i++ {
			v := lines[i].Debit.Round(2).Mul(in.KKEGShare).Round(2)
			lines[i].Debit = lines[i].Debit.Round(2).Sub(v)
			k = k.Add(v)
		}
	}
	pct := in.KKEGShare.Mul(decimal.NewFromInt(100)).Round(2).String()
	kkeg := Line{Account: in.KKEGAccount, Description: strings.TrimSpace(exp.Description + " (" + KKEGNote + " %" + pct + " KKEG)"),
		Debit: k, SourceID: exp.SourceID, Confidence: exp.Confidence}
	out := make([]Line, 0, len(lines)+1)
	out = append(out, lines[0], kkeg)
	return append(out, lines[1:]...)
}

func rateText(r *decimal.Decimal) string {
	if r == nil {
		return ""
	}
	return "%" + r.String()
}

func nonEmpty(s ...string) []string {
	var out []string
	for _, v := range s {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}

// trimLines drops zero lines and rounds to kuruş.
func trimLines(in []Line) []Line {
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

// Balanced reports whether debit equals credit.
func (e Entry) Balanced() bool {
	var d, c decimal.Decimal
	for _, l := range e.Lines {
		d, c = d.Add(l.Debit), c.Add(l.Credit)
	}
	return d.Equal(c)
}

// String is for logs and tests.
func (l Line) String() string {
	return fmt.Sprintf("%s D%s C%s", l.Account, l.Debit.StringFixed(2), l.Credit.StringFixed(2))
}
