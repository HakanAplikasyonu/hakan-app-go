package extract

import (
	"slices"
	"testing"
)

// fv is a read field (invented values; no real taxpayer data).
func fv(v string) Value { return Value{Raw: v, Value: v, Confidence: 0.95, Valid: true} }

// zFields is an invented Z report that adds up: %1 101,00 (1,00 KDV) and
// %20 120,00 (20,00 KDV), total 221,00, VAT 21,00, cash 100 + card 121.
func zFields() map[string]Value {
	return map[string]Value{
		FieldTotal: fv("221.00"), FieldTax: fv("21.00"), FieldCashAmount: fv("100.00"), FieldCardAmount: fv("121.00"),
		"vat_1_total": fv("101.00"), "vat_1_tax": fv("1.00"), "vat_20_total": fv("120.00"), "vat_20_tax": fv("20.00"),
	}
}

func with(base map[string]Value, kv ...string) map[string]Value {
	out := map[string]Value{}
	for k, v := range base {
		out[k] = v
	}
	for i := 0; i+1 < len(kv); i += 2 {
		if kv[i+1] == "" {
			delete(out, kv[i])
			continue
		}
		out[kv[i]] = fv(kv[i+1])
	}
	return out
}

func TestValidate(t *testing.T) {
	cases := []struct {
		name   string
		kind   string
		fields map[string]Value
		want   []string
		marked []string
	}{
		{"Z adds up", KindZReport, zFields(), nil, nil},
		{"kuruş rounding is fine", KindZReport, with(zFields(), FieldTotal, "221.04", FieldTax, "21.03", FieldCardAmount, "121.04"), nil, nil},
		{"rates do not add up to the total", KindZReport, with(zFields(), FieldTotal, "231.00", FieldCardAmount, "131.00"),
			[]string{CheckVatSum}, []string{FieldTotal}},
		{"rates' VAT is not the total VAT", KindZReport, with(zFields(), FieldTax, "25.00"),
			[]string{CheckVatTotal}, []string{FieldTax}},
		{"VAT is not matrah × rate", KindZReport, with(zFields(), "vat_20_tax", "24.00", FieldTax, "25.00", "vat_20_total", "120.00"),
			[]string{CheckVatRate}, []string{"vat_20_tax"}},
		{"cash + card is not the total", KindZReport, with(zFields(), FieldCardAmount, "100.00"),
			[]string{CheckPayment}, []string{FieldCashAmount, FieldCardAmount}},
		{"payment needs both sides", KindZReport, with(zFields(), FieldCardAmount, ""), nil, nil},
		{"a rate without its VAT is not checked", KindZReport, with(zFields(), "vat_20_tax", "", FieldTax, "99.00"), nil, nil},
		{"expense receipt: rates and total", KindExpense, with(zFields(), FieldCashAmount, "", FieldCardAmount, "", FieldTotal, "300.00"),
			[]string{CheckVatSum}, []string{FieldTotal}},
		{"expense receipt: payment is not checked", KindExpense, with(zFields(), FieldCardAmount, "1.00"), nil, nil},
		{"one rate without lines", KindExpense, map[string]Value{FieldTotal: fv("120.00"), FieldTax: fv("20.00"), FieldTaxRate: fv("20")}, nil, nil},
		{"one rate without lines, wrong VAT", KindFuel, map[string]Value{FieldTotal: fv("120.00"), FieldTax: fv("30.00"), FieldTaxRate: fv("20")},
			[]string{CheckVatRate}, []string{FieldTax}},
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
			for _, f := range c.marked {
				if !c.fields[f].NeedsReview() {
					t.Fatalf("%s does not need review", f)
				}
			}
		})
	}
}

// A Z report's VAT is the sum of each receipt's rounded VAT: with many
// receipts a few kuruş more is still a good read.
func TestValidateWidensRateToleranceByReceiptCount(t *testing.T) {
	f := with(zFields(), "vat_20_tax", "20.20", "vat_20_total", "120.20", FieldTax, "21.20", FieldTotal, "221.20", FieldCardAmount, "121.20")
	// matrah 100,00 → %20 = 20,00; read 20,20 (0,20 off).
	if got := CheckCodes(ReadChecks(KindZReport, f)); !slices.Equal(got, []string{CheckVatRate}) {
		t.Fatalf("without a receipt count: %v", got)
	}
	f[FieldReceiptCount] = fv("60") // 60 × 0,005 = 0,30
	if got := ReadChecks(KindZReport, f); len(got) != 0 {
		t.Fatalf("60 receipts: %v", CheckCodes(got))
	}
}

func TestReviewFieldsListsInconsistent(t *testing.T) {
	f := with(zFields(), FieldTotal, "231.00", FieldCardAmount, "131.00", FieldDate, "2026-10-14", FieldZNumber, "0123")
	MarkInconsistent(KindZReport, f)
	got := ReviewFields(KindZReport, f, nil)
	if !slices.Contains(got, FieldTotal) {
		t.Fatalf("review fields %v miss the total", got)
	}
	// Corrected by the office since: no longer listed.
	if got := ReviewFields(KindZReport, f, map[string]string{FieldTotal: "221.00"}); slices.Contains(got, FieldTotal) {
		t.Fatalf("corrected total still listed: %v", got)
	}
}
