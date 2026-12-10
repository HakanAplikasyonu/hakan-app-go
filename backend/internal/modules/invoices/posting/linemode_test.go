package posting

import (
	"errors"
	"strings"
	"testing"

	"github.com/shopspring/decimal"

	ae "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/accountingexport"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/demo"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/model"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/ublmap"
)

// Faturaları Luca'ya aktarma düzeni (#1160) over the demo UBL fixtures
// (temel satış, ticari, tevkifat, istisna, iade, döviz, e-arşiv; all fake):
// in both layouts the base lines add up to the invoice's
// TaxExclusiveAmount (LineExtensionAmount less the document allowances),
// the KDV lines to its TaxTotal (rate by rate), the line count follows the
// layout's rule, and the entry Build makes balances with the cari line
// equal to the invoice total. Tevkifat, istisna, iade and döviz are booked
// too (#1167): those balance, with their own cari and KDV rules.

// fixtureRefusals: none since #1167.
var fixtureRefusals = map[string]string{}

func ownTaxID(t *testing.T, file string) string {
	t.Helper()
	owner, _, _ := strings.Cut(file, "-")
	for _, tp := range demo.Taxpayers {
		if tp.Key == owner {
			return tp.TaxID
		}
	}
	t.Fatalf("%s: no demo taxpayer %q", file, owner)
	return ""
}

// fixtureInput is what the posting service would load for the invoice:
// every item on one approved account (so the vat_rate layout has to group
// by rate), no plan (KDV on the main 191 / 391).
func fixtureInput(inv model.Invoice, mode ae.InvoiceLineMode) Input {
	account := "600.01"
	if inv.Direction == model.DirectionIncoming {
		account = "153.01"
	}
	a := inv.Amounts
	in := Input{
		Invoice: Invoice{
			ID: 1, Number: inv.InvoiceNumber, Direction: string(inv.Direction), Type: inv.Type, Currency: inv.Currency,
			Status: "active", IssueDate: inv.IssueDate, Counterpart: inv.Counterparty.Name,
			TaxExclusive: a.TaxExclusiveAmount, Tax: a.TaxAmount, Payable: a.TaxInclusiveAmount,
			Withholding: a.WithholdingAmount, Excise: a.ExciseAmount, Communications: a.CommunicationsTaxAmount,
			IncomeTax: a.IncomeTaxWithholdingAmount, GlobalExemptionCode: inv.GlobalTaxExemptionCode,
		},
		Cari: "",
		Mode: mode,
	}
	if inv.Profile != nil {
		in.Invoice.Profile = *inv.Profile
	}
	if inv.ExchangeRate != nil {
		in.Invoice.ExchangeRate = *inv.ExchangeRate
	}
	for _, it := range inv.Items {
		r := it.TaxRate
		x := Item{
			LineNo: it.LineNo, Name: it.Name, Net: it.TaxExclusiveAmount, VAT: it.TotalTaxAmount, Rate: &r,
			Quantity: it.Quantity, Unit: it.UnitCode, UnitPrice: it.UnitPrice, Account: account,
			Withholding: it.WithholdingAmount, Excise: it.ExciseAmount, Communications: it.CommunicationsTaxAmount,
			IncomeTax: it.IncomeTaxWithholdingAmount, ExemptionCode: it.TaxExemptionCode,
			WithholdingCode: it.WithholdingCode, WithholdingRate: it.WithholdingRate,
		}
		for _, b := range it.TaxBreakdowns {
			amt, _ := decimal.NewFromString(b.TaxAmount)
			x.Taxes = append(x.Taxes, Tax{Kind: b.Kind, TypeCode: b.TaxTypeCode, Amount: amt, ExemptionCode: b.ExemptionCode})
		}
		in.Items = append(in.Items, x)
	}
	return in
}

func sumOf(gs []group) decimal.Decimal {
	var s decimal.Decimal
	for _, g := range gs {
		s = s.Add(g.Amount)
	}
	return s
}

func TestFixturesBothLineModes(t *testing.T) {
	files, err := demo.UBL("")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) < 9 {
		t.Fatalf("demo UBL files = %d", len(files))
	}
	for _, f := range files {
		r, err := ublmap.MapXML(f.Data, ublmap.Options{OwnTaxID: ownTaxID(t, f.Name)})
		if err != nil {
			t.Fatalf("%s: %v", f.Name, err)
		}
		inv := r.Invoice
		a := inv.Amounts
		for _, mode := range ae.InvoiceLineModes {
			t.Run(f.Name+"/"+string(mode), func(t *testing.T) {
				in := fixtureInput(inv, mode)
				purchase := inv.Direction == model.DirectionIncoming
				main := "391"
				if purchase {
					main = "191"
				}

				// The layout, for every fixture.
				bases := fitTotal(baseLines(mode, "fatura", in.Items), a.TaxExclusiveAmount.Round(2))
				vats := fitTotal(vatLines(main, vatText(purchase), inv.InvoiceNumber, in.Items, nil), a.TaxAmount.Round(2))
				if s := sumOf(bases); !s.Equal(a.TaxExclusiveAmount) || !s.Equal(a.LineExtensionAmount.Sub(a.AllowanceTotalAmount)) {
					t.Errorf("bases %s, TaxExclusive %s, LineExtension %s - %s", s, a.TaxExclusiveAmount, a.LineExtensionAmount, a.AllowanceTotalAmount)
				}
				if s := sumOf(vats); !s.Equal(a.TaxAmount) {
					t.Errorf("KDV lines %s, TaxTotal %s", s, a.TaxAmount)
				}
				byRate := map[string]decimal.Decimal{}
				for _, g := range vats {
					byRate[rateKey(g.Line.Rate)] = byRate[rateKey(g.Line.Rate)].Add(g.Amount)
				}
				// TaxSubtotals of one rate (tevkifat: one per withholding
				// code) add up to that rate's KDV line.
				ublByRate := map[string]decimal.Decimal{}
				for _, s := range inv.TaxSummaries {
					if !s.VAT.IsZero() {
						ublByRate[rateKey(&s.TaxRate)] = ublByRate[rateKey(&s.TaxRate)].Add(s.VAT)
					}
				}
				if len(ublByRate) != len(byRate) {
					t.Errorf("KDV rates: lines %v, UBL %v", byRate, ublByRate)
				}
				for k, v := range ublByRate {
					if got := byRate[k]; !got.Equal(v) {
						t.Errorf("KDV %%%s: lines %s, TaxSubtotals %s", k, got, v)
					}
				}
				rates := map[string]bool{}
				for _, it := range inv.Items {
					rates[rateKey(&it.TaxRate)] = true
				}
				switch mode {
				case ae.InvoiceLinesByVATRate:
					if len(bases) != len(rates) {
						t.Errorf("vat_rate: %d base lines, %d rates", len(bases), len(rates))
					}
					for _, g := range bases {
						if g.Line.Quantity == nil || !g.Line.Quantity.Equal(decimal.NewFromInt(1)) {
							t.Errorf("vat_rate quantity %v", g.Line.Quantity)
						}
					}
				case ae.InvoiceLinesByItem:
					if len(bases) != len(inv.Items) {
						t.Errorf("item: %d base lines, %d items", len(bases), len(inv.Items))
					}
					for i, g := range bases {
						if g.Line.Quantity == nil || !g.Line.Quantity.Equal(inv.Items[i].Quantity) {
							t.Errorf("item %d quantity %v, want %s", i+1, g.Line.Quantity, inv.Items[i].Quantity)
						}
						if !strings.HasPrefix(g.Line.Description, inv.Items[i].Name+" ") {
							t.Errorf("item %d description %q", i+1, g.Line.Description)
						}
					}
				}

				// The entry.
				e, err := Build(in)
				if code, refused := fixtureRefusals[f.Name]; refused {
					var rf *Refusal
					if !errors.As(err, &rf) || rf.Code != code {
						t.Fatalf("err = %v, want refusal %s", err, code)
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				if !e.Balanced() {
					t.Fatal("not balanced")
				}
				if k := KindOf(in.Invoice, in.Items); k.Foreign || k.Withholding || k.Return {
					// Their own tests check the lines (coverage_test.go).
					return
				}
				var debit, credit, base, vat, cari decimal.Decimal
				baseLines, vatLines := 0, 0
				for _, l := range e.Lines {
					debit, credit = debit.Add(l.Debit), credit.Add(l.Credit)
					amt := l.Debit.Add(l.Credit)
					switch {
					case l.VAT:
						vat = vat.Add(amt)
						vatLines++
					case strings.HasPrefix(l.Account, "120") || strings.HasPrefix(l.Account, "320"):
						cari = cari.Add(amt)
						if l.Quantity != nil {
							t.Errorf("cari line has quantity %s", l.Quantity)
						}
					default:
						base = base.Add(amt)
						baseLines++
					}
				}
				if !debit.Equal(credit) || !cari.Equal(a.TaxInclusiveAmount) || !cari.Equal(a.PayableAmount) {
					t.Errorf("debit %s credit %s cari %s, invoice %s", debit, credit, cari, a.PayableAmount)
				}
				if !base.Equal(a.TaxExclusiveAmount) || !vat.Equal(a.TaxAmount) {
					t.Errorf("base %s / KDV %s, invoice %s / %s", base, vat, a.TaxExclusiveAmount, a.TaxAmount)
				}
				if baseLines != len(bases) || vatLines != len(vats) || len(e.Lines) != len(bases)+len(vats)+1 {
					t.Errorf("lines %d (base %d, KDV %d), layout %d + %d + 1", len(e.Lines), baseLines, vatLines, len(bases), len(vats))
				}
			})
		}
	}
}

// Three items on two rates, one with a line discount, amounts with a third
// decimal: vat_rate gives one base line per rate, item one per item; both
// balance to the kuruş and the cari line is the invoice total.
func TestLineModesRoundingAndDiscount(t *testing.T) {
	base := func() Input {
		in := sales()
		in.Invoice.TaxExclusive, in.Invoice.Tax, in.Invoice.Payable = d("1100.00"), d("190.00"), d("1290.00")
		in.Items = []Item{
			{LineNo: 1, Name: "Kalem A", Net: d("333.333"), VAT: d("66.667"), Rate: rate("20"), Account: "600.01", Quantity: d("3"), Unit: "C62", UnitPrice: d("111.111")},
			// 10 x 50 less a 33.334 discount.
			{LineNo: 2, Name: "Kalem B", Net: d("466.667"), VAT: d("93.333"), Rate: rate("20"), Account: "600.01", Quantity: d("10"), Unit: "C62", UnitPrice: d("50")},
			{LineNo: 3, Name: "Kalem C", Net: d("300"), VAT: d("30"), Rate: rate("10"), Account: "600.01", Quantity: d("1.5"), Unit: "KGM", UnitPrice: d("200")},
		}
		return in
	}
	for _, c := range []struct {
		mode  ae.InvoiceLineMode
		bases []want
	}{
		{"", []want{{"600.01", "0", "800"}, {"600.01", "0", "300"}}},
		{ae.InvoiceLinesByVATRate, []want{{"600.01", "0", "800"}, {"600.01", "0", "300"}}},
		{ae.InvoiceLinesByItem, []want{{"600.01", "0", "333.33"}, {"600.01", "0", "466.67"}, {"600.01", "0", "300"}}},
	} {
		t.Run(string(c.mode), func(t *testing.T) {
			in := base()
			in.Mode = c.mode
			e, err := Build(in)
			if err != nil {
				t.Fatal(err)
			}
			ws := append([]want{{"120.01.002", "1290", "0"}}, c.bases...)
			ws = append(ws, want{"391.01", "0", "160"}, want{"391.01", "0", "30"})
			check(t, e, ws)
		})
	}
	in := base()
	in.Mode = ae.InvoiceLinesByItem
	e, _ := Build(in)
	if got := e.Lines[1].Description; got != "Kalem A 3 adet x 111,11" {
		t.Errorf("item description %q", got)
	}
	if got := e.Lines[3].Description; got != "Kalem C 1,5 kg x 200,00" || !e.Lines[3].Quantity.Equal(d("1.5")) {
		t.Errorf("item line %q / %v", got, e.Lines[3].Quantity)
	}
	if e.Lines[4].Quantity != nil || !e.Lines[4].VAT || e.Lines[4].Description != "Hesaplanan KDV %20 SAT2026000000007" {
		t.Errorf("KDV line %+v", e.Lines[4])
	}
}
