package extract

import (
	"github.com/shopspring/decimal"
)

// Read checks (Oğuz'un şikâyeti: "doğru yansımıyor"): a read whose amounts
// do not agree with each other is not stored silently. The fields involved
// are marked Inconsistent (they go to the review queue and are flagged
// "kontrol et" like a low-confidence field) and the capture, the mobile
// preview and the office's Z report screen show "okuma kontrol edilmeli".
const (
	// CheckVatSum: the per-rate totals (incl. VAT) do not add up to the
	// grand total.
	CheckVatSum = "READ_VAT_SUM_MISMATCH"
	// CheckVatTotal: the per-rate VATs do not add up to the total VAT.
	CheckVatTotal = "READ_VAT_TOTAL_MISMATCH"
	// CheckVatRate: a rate's VAT is not its matrah × rate.
	CheckVatRate = "READ_VAT_RATE_MISMATCH"
	// CheckPayment: cash + card is not the Z report's grand total.
	CheckPayment = "READ_PAYMENT_MISMATCH"
)

// Tolerance is the rounding allowed between amounts that must agree (a few
// kuruş on the printout).
var Tolerance = decimal.RequireFromString("0.05")

// perReceiptRounding widens the rate check of a Z report: its VAT is the
// sum of each receipt's rounded VAT, up to half a kuruş per receipt.
var perReceiptRounding = decimal.RequireFromString("0.005")

// Check is one failed read check and the fields it concerns.
type Check struct {
	Code   string
	Fields []string
}

// Amounts are the amounts a read check compares (from a read, or from the
// record after the office's corrections).
type Amounts struct {
	Total, Tax, Cash, Card *decimal.Decimal
	// Rate is the single VAT rate of a receipt without rate lines.
	Rate  *decimal.Decimal
	Lines []ZVat
	// ReceiptCount is the Z report's receipt count (0 = unknown).
	ReceiptCount int64
}

// AmountsOf takes the amounts of a read.
func AmountsOf(fields map[string]Value) Amounts {
	r := Result{Fields: fields}
	get := func(f string) *decimal.Decimal {
		if d, ok := r.Decimal(f); ok {
			return &d
		}
		return nil
	}
	a := Amounts{Total: get(FieldTotal), Tax: get(FieldTax), Cash: get(FieldCashAmount), Card: get(FieldCardAmount), Rate: get(FieldTaxRate), Lines: r.VatLines()}
	if n := get(FieldReceiptCount); n != nil && n.IsInteger() && n.IsPositive() {
		a.ReceiptCount = n.IntPart()
	}
	return a
}

// Validate checks that the amounts of a read agree: the rates add up to the
// grand total and to the total VAT, each rate's VAT is its matrah × rate,
// and on a Z report cash + card is the grand total. A check needs both of
// its sides read; nothing is guessed.
func Validate(kind string, a Amounts) []Check {
	var out []Check
	if len(a.Lines) > 0 && a.Total != nil {
		sum := decimal.Zero
		for _, l := range a.Lines {
			sum = sum.Add(l.Total)
		}
		if differ(sum, *a.Total, Tolerance) {
			out = append(out, Check{Code: CheckVatSum, Fields: []string{FieldTotal}})
		}
	}
	allTax := len(a.Lines) > 0
	taxSum := decimal.Zero
	for _, l := range a.Lines {
		allTax = allTax && l.TaxRead
		taxSum = taxSum.Add(l.Tax)
	}
	if allTax && a.Tax != nil && differ(taxSum, *a.Tax, Tolerance) {
		out = append(out, Check{Code: CheckVatTotal, Fields: []string{FieldTax}})
	}
	rateTol := Tolerance
	if kind == KindZReport && a.ReceiptCount > 0 {
		if w := perReceiptRounding.Mul(decimal.NewFromInt(a.ReceiptCount)); w.GreaterThan(rateTol) {
			rateTol = w
		}
	}
	var rateFields []string
	for _, l := range a.Lines {
		if !l.TaxRead {
			continue
		}
		base := l.Total.Sub(l.Tax)
		want := base.Mul(l.Rate).Div(decimal.NewFromInt(100)).Round(2)
		if differ(want, l.Tax, rateTol) {
			rateFields = append(rateFields, "vat_"+l.Rate.String()+"_tax")
		}
	}
	// A receipt with one rate and no rate lines: its VAT against its rate.
	if len(a.Lines) == 0 && a.Rate != nil && a.Rate.IsPositive() && a.Total != nil && a.Tax != nil {
		want := a.Total.Sub(*a.Tax).Mul(*a.Rate).Div(decimal.NewFromInt(100)).Round(2)
		if differ(want, *a.Tax, rateTol) {
			rateFields = append(rateFields, FieldTax)
		}
	}
	if len(rateFields) > 0 {
		out = append(out, Check{Code: CheckVatRate, Fields: rateFields})
	}
	if kind == KindZReport && a.Cash != nil && a.Card != nil && a.Total != nil && differ(a.Cash.Add(*a.Card), *a.Total, Tolerance) {
		out = append(out, Check{Code: CheckPayment, Fields: []string{FieldCashAmount, FieldCardAmount}})
	}
	return out
}

func differ(a, b, tol decimal.Decimal) bool { return a.Sub(b).Abs().GreaterThan(tol) }

// CheckCodes lists the codes of checks.
func CheckCodes(checks []Check) []string {
	if len(checks) == 0 {
		return nil
	}
	out := make([]string, 0, len(checks))
	for _, c := range checks {
		out = append(out, c.Code)
	}
	return out
}

// ReadChecks runs Validate and the field checks (legal.go) on a read's
// fields.
func ReadChecks(kind string, fields map[string]Value) []Check {
	return append(Validate(kind, AmountsOf(fields)), FieldChecks(kind, FactsOf(fields))...)
}

// MarkInconsistent marks the fields of the failed read checks (in place)
// and returns the checks.
func MarkInconsistent(kind string, fields map[string]Value) []Check {
	checks := ReadChecks(kind, fields)
	for _, c := range checks {
		for _, f := range c.Fields {
			if v, ok := fields[f]; ok {
				v.Inconsistent = true
				fields[f] = v
			}
		}
	}
	return checks
}
