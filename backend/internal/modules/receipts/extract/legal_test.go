package extract

import (
	"slices"
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

// fixToday pins the office's day for a test.
func fixToday(t *testing.T, day string) {
	t.Helper()
	d, err := time.Parse(time.DateOnly, day)
	if err != nil {
		t.Fatal(err)
	}
	prev := Today
	Today = func() time.Time { return d }
	t.Cleanup(func() { Today = prev })
}

func day(s string) *time.Time {
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return &d
}

// The VAT rates in force change on 10.07.2023 (%8 → %10, %18 → %20).
func TestLegalVATRatesByDate(t *testing.T) {
	cases := []struct {
		rate  string
		day   *time.Time
		legal bool
	}{
		{"18", day("2023-07-09"), true},
		{"8", day("2023-07-09"), true},
		{"20", day("2023-07-09"), false},
		{"10", day("2023-07-09"), false},
		{"18", day("2023-07-10"), false},
		{"8", day("2023-07-10"), false},
		{"20", day("2023-07-10"), true},
		{"10", day("2023-07-10"), true},
		{"1", day("2023-07-09"), true},
		{"1", day("2026-11-01"), true},
		{"0", day("2026-11-01"), true},
		{"20.00", day("2026-11-01"), true},
		{"15", day("2026-11-01"), false},
		// No date: only a rate never in force is flagged.
		{"18", nil, true},
		{"20", nil, true},
		{"15", nil, false},
	}
	for _, c := range cases {
		if got := LegalVATRate(decimal.RequireFromString(c.rate), c.day); got != c.legal {
			t.Errorf("rate %s on %v: legal = %v, want %v", c.rate, c.day, got, c.legal)
		}
	}
}

func TestFieldChecks(t *testing.T) {
	fixToday(t, "2026-11-29")
	cases := []struct {
		name   string
		kind   string
		fields map[string]Value
		want   []string
		marked []string
	}{
		{"valid VKN", KindExpense, map[string]Value{FieldVendorTaxNumber: fv("1234567890")}, nil, nil},
		{"valid TCKN", KindExpense, map[string]Value{FieldVendorTaxNumber: fv("10000000146")}, nil, nil},
		{"VKN with one digit read wrong", KindExpense, map[string]Value{FieldVendorTaxNumber: fv("1234567891")},
			[]string{CheckTaxID}, []string{FieldVendorTaxNumber}},
		{"TCKN failing its check digits", KindFuel, map[string]Value{FieldVendorTaxNumber: fv("10000000147")},
			[]string{CheckTaxID}, []string{FieldVendorTaxNumber}},
		{"Z report vendor VKN", KindZReport, map[string]Value{FieldVendorTaxNumber: fv("1234567891")},
			[]string{CheckTaxID}, []string{FieldVendorTaxNumber}},
		{"%18 on a 2026 receipt", KindExpense, map[string]Value{FieldDate: fv("2026-11-02"), FieldTaxRate: fv("18")},
			[]string{CheckRateLegal}, []string{FieldTaxRate}},
		{"%18 on a June 2023 receipt", KindExpense, map[string]Value{FieldDate: fv("2023-06-30"), FieldTaxRate: fv("18")}, nil, nil},
		{"%20 on a 2026 receipt", KindExpense, map[string]Value{FieldDate: fv("2026-11-02"), FieldTaxRate: fv("20")}, nil, nil},
		{"%15 without a date", KindExpense, map[string]Value{FieldTaxRate: fv("15")},
			[]string{CheckRateLegal}, []string{FieldTaxRate}},
		{"Z report rate line %8 after the change", KindZReport, map[string]Value{FieldDate: fv("2026-11-02"),
			"vat_8_total": fv("108.00"), "vat_8_tax": fv("8.00"), "vat_20_total": fv("120.00"), "vat_20_tax": fv("20.00")},
			[]string{CheckRateLegal}, []string{"vat_8_total"}},
		{"Z report rate lines before the change", KindZReport, map[string]Value{FieldDate: fv("2023-07-09"),
			"vat_8_total": fv("108.00"), "vat_8_tax": fv("8.00"), "vat_18_total": fv("118.00"), "vat_18_tax": fv("18.00")}, nil, nil},
		{"dated today", KindExpense, map[string]Value{FieldDate: fv("2026-11-29")}, nil, nil},
		{"dated tomorrow", KindExpense, map[string]Value{FieldDate: fv("2026-11-30")},
			[]string{CheckFutureDate}, []string{FieldDate}},
		{"Z report dated next year", KindZReport, map[string]Value{FieldDate: fv("2027-11-28")},
			[]string{CheckFutureDate}, []string{FieldDate}},
		{"not a receipt", KindOther, map[string]Value{FieldVendorTaxNumber: fv("1234567891"), FieldDate: fv("2027-01-01")}, nil, nil},
		{"nothing read", KindExpense, map[string]Value{}, nil, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := CheckCodes(MarkInconsistent(c.kind, c.fields))
			if !slices.Equal(got, c.want) {
				t.Fatalf("checks = %v, want %v", got, c.want)
			}
			var marked []string
			for f, v := range c.fields {
				if v.Inconsistent {
					marked = append(marked, f)
				}
			}
			slices.Sort(marked)
			want := slices.Clone(c.marked)
			slices.Sort(want)
			if !slices.Equal(marked, want) {
				t.Fatalf("marked = %v, want %v", marked, want)
			}
		})
	}
}

// An invalid VKN keeps its digits (the office sees what was read) and goes
// to "kontrol et" like a low-confidence field.
func TestInvalidTaxIDIsReviewed(t *testing.T) {
	fixToday(t, "2026-11-29")
	r, err := Parse(`{"kind":"expense_receipt","kind_confidence":0.9,"fields":{"vendor_tax_number":{"value":"123 456 7891","confidence":0.95}}}`)
	if err != nil {
		t.Fatal(err)
	}
	MarkInconsistent(r.Kind, r.Fields)
	if r.Get(FieldVendorTaxNumber) != "1234567891" {
		t.Fatalf("value = %q", r.Get(FieldVendorTaxNumber))
	}
	if got := ReviewFields(KindExpense, r.Fields, nil); !slices.Contains(got, FieldVendorTaxNumber) {
		t.Fatalf("review = %v", got)
	}
}

func TestMissingOKCSerial(t *testing.T) {
	if !MissingOKCSerial(KindZReport, "") {
		t.Fatal("a Z report without a serial must be flagged")
	}
	if MissingOKCSerial(KindZReport, "JH20099999") || MissingOKCSerial(KindExpense, "") {
		t.Fatal("flagged without reason")
	}
}
