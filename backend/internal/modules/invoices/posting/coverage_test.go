package posting

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	ae "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/accountingexport"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/accountrules/engine"
)

// Fatura fişleştirme kapsamı (#1167): every kind books a balanced entry
// with the accounts the office's practice asks for.

var widePlan = append(append([]engine.PlanAccount{}, plan...),
	engine.PlanAccount{Code: "360", Name: "ÖDENECEK VERGİ VE FONLAR"},
	engine.PlanAccount{Code: "360.01", Name: "KDV TEVKİFATI", IsLeaf: true},
	engine.PlanAccount{Code: "360.02", Name: "GELİR VERGİSİ STOPAJI", IsLeaf: true},
	engine.PlanAccount{Code: "601", Name: "YURT DIŞI SATIŞLAR"},
	engine.PlanAccount{Code: "601.01", Name: "YURT DIŞI SATIŞLAR", IsLeaf: true},
	engine.PlanAccount{Code: "610", Name: "SATIŞTAN İADELER"},
	engine.PlanAccount{Code: "610.01", Name: "SATIŞTAN İADELER", IsLeaf: true},
)

func exportSale() Input {
	return Input{
		Invoice: Invoice{
			ID: 50, Number: "IHR2026000000001", Direction: "outgoing", Type: "ISTISNA", Profile: "IHRACAT", Currency: "TRY",
			Status: "active", IssueDate: time.Date(2026, 10, 20, 0, 0, 0, 0, time.UTC), Counterpart: "Yabancı Alıcı",
			TaxExclusive: d("1000"), Tax: d("0"), Payable: d("1000"), GlobalExemptionCode: "301",
		},
		Items: []Item{{LineNo: 1, Name: "Mal", Net: d("1000"), Rate: rate("0"), Account: "600.01", ExemptionCode: "301"}},
		Cari:  "120.01.002",
		Plan:  widePlan,
	}
}

func TestCoverageEntries(t *testing.T) {
	cases := []struct {
		name  string
		input func() Input
		want  []want
	}{
		{"foreign sale EUR", func() Input {
			in := sales()
			in.Invoice.Currency, in.Invoice.ExchangeRate = "EUR", d("35.1234")
			return in
		}, []want{{"120.01.002", "84296.16", "0"}, {"600.01", "0", "70246.80"}, {"391.01", "0", "14049.36"}}},
		{"foreign sale at realization rate", func() Input {
			in := sales()
			in.Invoice.Currency, in.Invoice.ExchangeRate = "EUR", d("35.1234")
			in.Invoice.RealizationRate = d("36")
			return in
		}, []want{{"120.01.002", "86400", "0"}, {"600.01", "0", "72000"}, {"391.01", "0", "14400"}}},
		{"withholding purchase", func() Input {
			in := purchase()
			in.Plan = widePlan
			in.Invoice.Type, in.Invoice.Withholding = "TEVKIFAT", d("100")
			in.Items[0].Withholding, in.Items[0].WithholdingCode, in.Items[0].WithholdingRate = d("100"), "603", d("50")
			return in
		}, []want{
			{"153.01", "1000", "0"}, {"770.01", "500", "0"}, {"191.01", "200", "0"}, {"191.02", "50", "0"},
			{"360.01", "0", "100"}, {"320.01.005", "0", "1650"},
		}},
		{"withholding purchase, account from the settings", func() Input {
			in := purchase()
			in.Plan = widePlan
			in.Accounts.PurchaseWithholding = "360.09"
			in.Invoice.Withholding = d("100")
			in.Items[0].Withholding, in.Items[0].WithholdingCode, in.Items[0].WithholdingRate = d("100"), "603", d("50")
			return in
		}, []want{
			{"153.01", "1000", "0"}, {"770.01", "500", "0"}, {"191.01", "200", "0"}, {"191.02", "50", "0"},
			{"360.09", "0", "100"}, {"320.01.005", "0", "1650"},
		}},
		{"withholding sale", func() Input {
			in := sales()
			in.Invoice.Type, in.Invoice.Withholding = "TEVKIFAT", d("216")
			in.Items[0].Withholding, in.Items[0].WithholdingCode, in.Items[0].WithholdingRate = d("216"), "603", d("90")
			return in
		}, []want{{"120.01.002", "2184", "0"}, {"600.01", "0", "2000"}, {"391.01", "0", "184"}}},
		{"export sale to 601", exportSale, []want{{"120.01.002", "1000", "0"}, {"601.01", "0", "1000"}}},
		{"export sale, 601 from the settings", func() Input {
			in := exportSale()
			in.Accounts.ExportSales = "601.05"
			return in
		}, []want{{"120.01.002", "1000", "0"}, {"601.05", "0", "1000"}}},
		{"domestic exemption stays on 600", func() Input {
			in := exportSale()
			in.Invoice.Profile, in.Invoice.GlobalExemptionCode, in.Items[0].ExemptionCode = "TICARIFATURA", "350", "350"
			return in
		}, []want{{"120.01.002", "1000", "0"}, {"600.01", "0", "1000"}}},
		{"ihraç kayıtlı sale stays on 600", func() Input {
			in := exportSale()
			in.Invoice.Type, in.Invoice.Profile, in.Invoice.GlobalExemptionCode, in.Items[0].ExemptionCode = "IHRACKAYITLI", "TICARIFATURA", "701", "701"
			return in
		}, []want{{"120.01.002", "1000", "0"}, {"600.01", "0", "1000"}}},
		{"exempt purchase, no KDV line", func() Input {
			in := purchase()
			in.Invoice.Type, in.Invoice.Tax, in.Invoice.Payable = "ISTISNA", d("0"), d("1500")
			in.Items[0].VAT, in.Items[1].VAT = d("0"), d("0")
			in.Items[0].ExemptionCode, in.Items[1].ExemptionCode = "350", "350"
			return in
		}, []want{{"153.01", "1000", "0"}, {"770.01", "500", "0"}, {"320.01.005", "0", "1500"}}},
		{"return from a customer", func() Input {
			in := purchase()
			in.Plan = widePlan
			in.Invoice.Type = "IADE"
			in.Invoice.TaxExclusive, in.Invoice.Tax, in.Invoice.Payable = d("1000"), d("200"), d("1200")
			in.Items = in.Items[:1]
			in.Items[0].VATAccount = "391.01" // a sales default: not the return's
			in.Cari = "120.01.002"
			return in
		}, []want{{"610.01", "1000", "0"}, {"191.01", "200", "0"}, {"120.01.002", "0", "1200"}}},
		{"return to a supplier", func() Input {
			in := sales()
			in.Plan = widePlan
			in.Invoice.Type = "IADE"
			in.Items[0].Account, in.Items[1].Account = "153.01", "153.01"
			in.Cari = "320.01.005"
			return in
		}, []want{{"320.01.005", "2400", "0"}, {"153.01", "0", "2000"}, {"191.01", "0", "400"}}},
		{"ÖİV on its own account", func() Input {
			in := purchase()
			in.Invoice.Communications, in.Invoice.Payable = d("37.5"), d("1787.5")
			in.Items[1].Communications = d("37.5")
			in.Items[1].Taxes = []Tax{{Kind: "tax", TypeCode: "0015", Amount: d("50")}, {Kind: "tax", TypeCode: "4080", Amount: d("37.5")}}
			in.Accounts.Special = map[string]string{"incoming:4080": "689.01"}
			return in
		}, []want{
			{"153.01", "1000", "0"}, {"770.01", "500", "0"}, {"689.01", "37.50", "0"},
			{"191.01", "200", "0"}, {"191.02", "50", "0"}, {"320.01.005", "0", "1787.50"},
		}},
		{"ÖTV to the line's account", func() Input {
			in := purchase()
			in.Invoice.Excise, in.Invoice.Payable = d("80"), d("1830")
			in.Items[0].Excise = d("80")
			in.Accounts.Special = map[string]string{"incoming:0071": SpecialToItem}
			return in
		}, []want{
			{"153.01", "1080", "0"}, {"770.01", "500", "0"},
			{"191.01", "200", "0"}, {"191.02", "50", "0"}, {"320.01.005", "0", "1830"},
		}},
		{"ÖTV on a sale", func() Input {
			in := sales()
			in.Invoice.Excise, in.Invoice.Payable = d("100"), d("2500")
			in.Items[0].Excise = d("100")
			in.Accounts.Special = map[string]string{"outgoing:0071": "360.03"}
			return in
		}, []want{{"120.01.002", "2500", "0"}, {"600.01", "0", "2000"}, {"360.03", "0", "100"}, {"391.01", "0", "400"}}},
	}
	for _, c := range cases {
		for _, mode := range ae.InvoiceLineModes {
			if mode == ae.InvoiceLinesByItem {
				continue // the item layout splits base lines; checked below
			}
			t.Run(c.name, func(t *testing.T) {
				in := c.input()
				in.Mode = mode
				e, err := Build(in)
				if err != nil {
					t.Fatal(err)
				}
				check(t, e, c.want)
			})
		}
		t.Run(c.name+"/item layout balances", func(t *testing.T) {
			in := c.input()
			in.Mode = ae.InvoiceLinesByItem
			e, err := Build(in)
			if err != nil {
				t.Fatal(err)
			}
			if !e.Balanced() {
				t.Fatal("not balanced")
			}
		})
	}
}

func TestForeignLineNotes(t *testing.T) {
	in := sales()
	in.Invoice.Currency, in.Invoice.ExchangeRate = "EUR", d("35.1234")
	e, err := Build(in)
	if err != nil {
		t.Fatal(err)
	}
	cari := e.Lines[0]
	if !strings.HasSuffix(cari.Description, "[2400,00 EUR x 35,1234]") || cari.Currency != "EUR" ||
		cari.ForeignAmount == nil || !cari.ForeignAmount.Equal(d("2400")) || !cari.ExchangeRate.Equal(d("35.1234")) {
		t.Fatalf("cari line %+v", cari)
	}
	if e.Group.Label != "Giden faturalar (EUR)" {
		t.Fatalf("group %+v", e.Group)
	}
}

// Many items at an awkward rate: each line is rounded on its own, the
// difference goes to the biggest matrah line and the cari is the invoice
// total at the rate.
func TestForeignRoundingToBase(t *testing.T) {
	in := sales()
	in.Mode = ae.InvoiceLinesByItem
	in.Invoice.Currency, in.Invoice.ExchangeRate = "USD", d("32.987654")
	in.Items = nil
	var net, vat decimal.Decimal
	for i := 1; i <= 7; i++ {
		n := d("13.33").Mul(decimal.NewFromInt(int64(i)))
		v := n.Mul(d("0.2")).Round(2)
		in.Items = append(in.Items, Item{LineNo: i, Name: "K", Net: n, VAT: v, Rate: rate("20"), Account: "600.01"})
		net, vat = net.Add(n), vat.Add(v)
	}
	in.Invoice.TaxExclusive, in.Invoice.Tax, in.Invoice.Payable = net, vat, net.Add(vat)
	e, err := Build(in)
	if err != nil {
		t.Fatal(err)
	}
	if !e.Balanced() || !e.Lines[0].Debit.Equal(net.Add(vat).Mul(d("32.987654")).Round(2)) {
		t.Fatalf("lines %+v", e.Lines)
	}
}

func TestRealizationDate(t *testing.T) {
	in := exportSale()
	r := time.Date(2026, 11, 5, 0, 0, 0, 0, time.UTC)
	in.Invoice.RealizationDate = &r
	e, err := Build(in)
	if err != nil {
		t.Fatal(err)
	}
	if !e.Date.Equal(r) || !e.DocumentDate.Equal(in.Invoice.IssueDate) {
		t.Fatalf("date %s, document date %s", e.Date, e.DocumentDate)
	}
}

func TestCoverageRefusals(t *testing.T) {
	// Return to a supplier still on a sales account.
	in := sales()
	in.Invoice.Type = "IADE"
	_, err := Build(in)
	var rf *Refusal
	if !errors.As(err, &rf) || rf.Code != ReasonItemAccount || rf.LineNo != 1 {
		t.Fatalf("err = %v", err)
	}
	// "Hesap seçilmeli": the tax type code comes back.
	in = purchase()
	in.Invoice.Communications, in.Invoice.Payable = d("37.5"), d("1787.5")
	in.Items[1].Communications = d("37.5")
	in.Accounts.Special = map[string]string{"outgoing:4080": "689.01"} // the other direction
	_, err = Build(in)
	if !errors.As(err, &rf) || rf.Code != ReasonSpecialTaxAccount || rf.Detail != "4080" {
		t.Fatalf("err = %v", err)
	}
}

func TestGroups(t *testing.T) {
	tev := purchase()
	tev.Invoice.Withholding = d("100")
	tev.Items[0].Withholding = d("100")
	eur := exportSale()
	eur.Invoice.Currency, eur.Invoice.Profile = "EUR", "TICARIFATURA"
	eur.Invoice.GlobalExemptionCode, eur.Items[0].ExemptionCode = "350", "350"
	exp := exportSale()
	exp.Invoice.Currency = "EUR"
	for _, c := range []struct {
		in    Input
		label string
	}{
		{tev, "Gelen tevkifatlı faturalar"},
		{eur, "Giden istisna e-faturalar (EUR)"},
		{exp, "Giden ihracat e-faturalar (EUR)"},
		{purchase(), "Gelen faturalar"},
	} {
		if g := GroupOf(c.in.Invoice, c.in.Items); g.Label != c.label {
			t.Errorf("group %+v, want %q", g, c.label)
		}
	}
	// Purchases and sales never share a group.
	p, s := purchase(), sales()
	if GroupOf(p.Invoice, p.Items).Key == GroupOf(s.Invoice, s.Items).Key {
		t.Fatal("purchase and sale share a group")
	}
}

func TestTaxAccountsNormalize(t *testing.T) {
	n, err := TaxAccounts{
		Special:             map[string]string{" incoming:4080 ": " 689.01 ", "outgoing:0071": "", "incoming:0071": "item"},
		PurchaseWithholding: " 360.01 ",
	}.Normalize()
	if err != nil {
		t.Fatal(err)
	}
	if len(n.Special) != 2 || n.Special["incoming:4080"] != "689.01" || n.Special["incoming:0071"] != SpecialToItem || n.PurchaseWithholding != "360.01" {
		t.Fatalf("normalized %+v", n)
	}
	for _, bad := range []TaxAccounts{
		{Special: map[string]string{"in:4080": "689"}},
		{Special: map[string]string{"incoming:4080": "kasa"}},
		{ExportSales: "60"},
	} {
		if _, err := bad.Normalize(); !errors.Is(err, ErrTaxAccounts) {
			t.Errorf("%+v: err = %v", bad, err)
		}
	}
	if got := ParseTaxAccounts([]byte(`{"special":{"incoming:4080":"689.01"}}`)); got.Special["incoming:4080"] != "689.01" {
		t.Fatalf("parsed %+v", got)
	}
}

func TestWithholdingText(t *testing.T) {
	if got := WithholdingText("603", d("90")); got != "KDV tevkifatı 9/10 (603)" {
		t.Fatal(got)
	}
	if got := WithholdingText("", d("25")); got != "KDV tevkifatı %25" {
		t.Fatal(got)
	}
}

// TestConvertTolerance: the kuruş farkı eşiği (#1167) decides whether the
// conversion's difference goes to the biggest base or the fiş is refused.
func TestConvertTolerance(t *testing.T) {
	run := func(tol string) ([]group, error) {
		bases := []group{{Amount: d("100")}}
		others := [][]group{{{Amount: d("20")}}, nil, nil, {{Amount: d("120.30")}}}
		err := convert(d("1"), d(tol), "USD", false, bases, others)
		return bases, err
	}
	_, err := run("0.10")
	var r *Refusal
	if !errors.As(err, &r) || r.Code != ReasonRounding || r.Detail != "0.30" {
		t.Fatalf("over the tolerance: %v", err)
	}
	bases, err := run("0.50")
	if err != nil || !bases[0].Amount.Equal(d("100.30")) {
		t.Fatalf("within: %v %v", err, bases[0].Amount)
	}
	if !(Input{}).tolerance().Equal(DefaultTolerance) {
		t.Fatal("default tolerance")
	}
}
