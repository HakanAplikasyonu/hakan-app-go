package extract

import (
	"time"

	"github.com/shopspring/decimal"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/taxid"
)

// Field checks (#780 denetim): beyond the amounts agreeing with each other
// (validate.go), a read value must be possible at all. They are read checks
// like the others: the field is marked Inconsistent, goes to the review
// queue and the screens show the code. Nothing is blocked.
const (
	// CheckTaxID: the vendor's VKN (10 digits) / TCKN (11 digits) fails its
	// check digits (platform/taxid, the same check as on invoices) — most
	// often one digit read wrong.
	CheckTaxID = "READ_TAX_ID_INVALID"
	// CheckRateLegal: a VAT rate that is not in force on the receipt's date
	// (e.g. %18 on a receipt after 10.07.2023, or %15 on any date).
	CheckRateLegal = "READ_VAT_RATE_NOT_LEGAL"
	// CheckFutureDate: the receipt / Z report is dated after today (usually
	// a year or month read wrong).
	CheckFutureDate = "READ_DATE_IN_FUTURE"
	// CheckOKCSerial: a Z report without its ÖKC serial number; its Z number
	// continuity (Z_NUMBER_GAP …) cannot be checked. Not a field mark: the
	// screens show it as a notice.
	CheckOKCSerial = "READ_OKC_SERIAL_MISSING"
)

// vatRatePeriod is the set of VAT rates in force from a date on.
type vatRatePeriod struct {
	from  time.Time
	rates []string
}

// vatRatePeriods are the general VAT rates by date (KDV Kanunu md. 28,
// Cumhurbaşkanı kararları). %0 is an exempt sale. 10.07.2023: %8 → %10,
// %18 → %20 (karar 7346). Ordered by date; add a row when the rates change.
var vatRatePeriods = []vatRatePeriod{
	{from: time.Time{}, rates: []string{"0", "1", "8", "18"}},
	{from: time.Date(2023, 7, 10, 0, 0, 0, 0, time.UTC), rates: []string{"0", "1", "10", "20"}},
}

// LegalVATRates returns the VAT rates in force on day; with no date, every
// rate that has ever been in force (only an impossible rate is flagged).
func LegalVATRates(day *time.Time) []decimal.Decimal {
	seen := map[string]bool{}
	var out []decimal.Decimal
	add := func(rs []string) {
		for _, r := range rs {
			if !seen[r] {
				seen[r] = true
				out = append(out, decimal.RequireFromString(r))
			}
		}
	}
	if day == nil {
		for _, p := range vatRatePeriods {
			add(p.rates)
		}
		return out
	}
	cur := vatRatePeriods[0]
	for _, p := range vatRatePeriods[1:] {
		if !day.Before(p.from) {
			cur = p
		}
	}
	add(cur.rates)
	return out
}

// LegalVATRate reports whether rate is in force on day (nil = any date).
func LegalVATRate(rate decimal.Decimal, day *time.Time) bool {
	for _, r := range LegalVATRates(day) {
		if r.Equal(rate) {
			return true
		}
	}
	return false
}

var istanbul = func() *time.Location {
	if l, err := time.LoadLocation("Europe/Istanbul"); err == nil {
		return l
	}
	return time.FixedZone("TRT", 3*60*60)
}()

// Today is the office's current day (Europe/Istanbul); a variable for tests.
var Today = func() time.Time {
	n := time.Now().In(istanbul)
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC)
}

// Facts are the non-amount values the field checks look at, from a read or
// from the record after the office's corrections.
type Facts struct {
	Date        *time.Time
	VendorTaxID string
	// Rate is the single VAT rate of a receipt without rate lines; Rates
	// the rates of its rate lines.
	Rate  *decimal.Decimal
	Rates []decimal.Decimal
}

// FactsOf takes the facts of a read.
func FactsOf(fields map[string]Value) Facts {
	r := Result{Fields: fields}
	f := Facts{VendorTaxID: r.Get(FieldVendorTaxNumber)}
	if d, ok := parseDate(r.Get(FieldDate)); ok {
		f.Date = &d
	}
	if d, ok := r.Decimal(FieldTaxRate); ok {
		f.Rate = &d
	}
	for _, l := range r.VatLines() {
		f.Rates = append(f.Rates, l.Rate)
	}
	return f
}

// FieldChecks runs the field checks: the vendor's tax id, the VAT rates
// against the receipt's date, and a date after today. A check needs its
// value read; nothing is guessed.
func FieldChecks(kind string, f Facts) []Check {
	if kind != KindExpense && kind != KindFuel && kind != KindZReport {
		return nil
	}
	var out []Check
	if f.VendorTaxID != "" {
		if _, _, err := taxid.Parse(f.VendorTaxID); err != nil {
			out = append(out, Check{Code: CheckTaxID, Fields: []string{FieldVendorTaxNumber}})
		}
	}
	var rateFields []string
	for _, r := range f.Rates {
		if !LegalVATRate(r, f.Date) {
			rateFields = append(rateFields, "vat_"+r.String()+"_total")
		}
	}
	if len(f.Rates) == 0 && f.Rate != nil && !LegalVATRate(*f.Rate, f.Date) {
		rateFields = append(rateFields, FieldTaxRate)
	}
	if len(rateFields) > 0 {
		out = append(out, Check{Code: CheckRateLegal, Fields: rateFields})
	}
	if f.Date != nil && f.Date.After(Today()) {
		out = append(out, Check{Code: CheckFutureDate, Fields: []string{FieldDate}})
	}
	return out
}

// MissingOKCSerial reports whether a Z report lacks its ÖKC serial number
// (CheckOKCSerial).
func MissingOKCSerial(kind, serial string) bool {
	return kind == KindZReport && serial == ""
}
