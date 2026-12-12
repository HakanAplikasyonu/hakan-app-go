package posting

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/accountingexport"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/accountrules/engine"
)

// makbuz: 14.000 TL brüt (two crops), %2 stopaj 280, borsa tescil 28,
// Bağ-Kur prim kesintisi 140; net 13.552.
func makbuz() Input {
	return Input{
		Invoice: Invoice{
			ID: 77, Number: "MM12026000000001", Direction: "incoming", Type: "ALIS", Currency: "TRY", Status: "active",
			IssueDate: time.Date(2026, 11, 5, 0, 0, 0, 0, time.UTC), Counterpart: "Deneme Üretici",
			DocumentClass: DocumentClassMustahsil,
			TaxExclusive:  d("14000"), Payable: d("14000"), IncomeTax: d("280"), Net: d("13552"),
		},
		Items: []Item{
			{LineNo: 1, Name: "Buğday", Net: d("10000"), Rate: rate("0"), Account: "153.01", Taxes: []Tax{
				{Kind: "tax", TypeCode: "0003", Name: "GV STOPAJI", Amount: d("200")},
				{Kind: "tax", TypeCode: "8001", Name: "BORSA TESCİL ÜCRETİ", Amount: d("20")},
				{Kind: "tax", TypeCode: "SGK", Name: "BAĞ-KUR PRİM KESİNTİSİ", Amount: d("100")},
			}, IncomeTax: d("200")},
			{LineNo: 2, Name: "Arpa", Net: d("4000"), Rate: rate("0"), Account: "153.01", Taxes: []Tax{
				{Kind: "tax", TypeCode: "0003", Name: "GV STOPAJI", Amount: d("80")},
				{Kind: "tax", TypeCode: "8001", Name: "BORSA TESCİL ÜCRETİ", Amount: d("8")},
				{Kind: "tax", TypeCode: "SGK", Name: "BAĞ-KUR PRİM KESİNTİSİ", Amount: d("40")},
			}, IncomeTax: d("80")},
		},
		Cari: "320.05.001",
		Plan: []engine.PlanAccount{
			{Code: "360.01", Name: "ÖDENECEK KDV", IsLeaf: true},
			{Code: "360.02", Name: "GELİR VERGİSİ STOPAJI", IsLeaf: true},
			{Code: "361.01", Name: "SGK PRİMLERİ", IsLeaf: true},
		},
	}
}

func TestMustahsilEntry(t *testing.T) {
	e, err := Build(makbuz())
	if err != nil {
		t.Fatal(err)
	}
	// 153 B brüt; 360 stopaj, 361 prim, 360 borsa; 320 net. Debit = credit.
	check(t, e, []want{
		{"153.01", "14000", "0"},
		{"360.02", "0", "280"},
		{"360", "0", "28"},
		{"361.01", "0", "140"},
		{"320.05.001", "0", "13552"},
	})
	if e.Group.Key != "incoming|mustahsil|TRY" || e.DocumentType != "invoice_purchase" || e.DocumentNo != "MM12026000000001" {
		t.Fatalf("group / type / no = %+v / %s / %s", e.Group, e.DocumentType, e.DocumentNo)
	}
	if !strings.HasPrefix(e.Lines[1].Description, "GV STOPAJI MM12026000000001") || !strings.HasPrefix(e.Description, "Müstahsil makbuzu MM12026000000001 (05.11.2026)") {
		t.Fatalf("descriptions = %q / %q", e.Lines[1].Description, e.Description)
	}
	if strings.Contains(e.Lines[0].Description, "KDV") {
		t.Fatalf("a makbuz has no KDV: %q", e.Lines[0].Description)
	}
}

func TestMustahsilEntryAccountSettingsAndCashPayment(t *testing.T) {
	in := makbuz()
	in.Accounts = TaxAccounts{ProducerWithholding: "360.09", ProducerSocialSecurity: "361.09", ProducerOtherDeductions: "336.01", ProducerPayment: "100.01"}
	in.Mode = accountingexport.InvoiceLinesByItem
	e, err := Build(in)
	if err != nil {
		t.Fatal(err)
	}
	check(t, e, []want{
		{"153.01", "10000", "0"},
		{"153.01", "4000", "0"},
		{"360.09", "0", "280"},
		{"336.01", "0", "28"},
		{"361.09", "0", "140"},
		{"100.01", "0", "13552"},
	})
}

func TestMustahsilEntryHeaderOnlyDeductions(t *testing.T) {
	in := makbuz()
	for i := range in.Items {
		in.Items[i].Taxes, in.Items[i].IncomeTax = nil, d("0")
	}
	e, err := Build(in)
	if err != nil {
		t.Fatal(err)
	}
	// Stopaj from the header; the rest (borsa + prim) on the other account.
	check(t, e, []want{
		{"153.01", "14000", "0"},
		{"360.02", "0", "280"},
		{"360", "0", "168"},
		{"320.05.001", "0", "13552"},
	})
}

func TestMustahsilEntryRefusals(t *testing.T) {
	cases := map[string]struct {
		edit func(*Input)
		code string
	}{
		"no account":  {func(in *Input) { in.Items[0].Account = "" }, ReasonItemAccount},
		"net wrong":   {func(in *Input) { in.Invoice.Net = d("13600") }, ReasonTotalsMismatch},
		"gross wrong": {func(in *Input) { in.Invoice.TaxExclusive = d("15000") }, ReasonTotalsMismatch},
		"stopaj wrong": {func(in *Input) {
			in.Invoice.IncomeTax = d("300")
		}, ReasonSpecialTax},
		"cancelled": {func(in *Input) { in.Invoice.Status = "cancelled" }, ReasonNotActive},
		"excluded":  {func(in *Input) { in.Invoice.Excluded = true }, ReasonExcluded},
	}
	for name, c := range cases {
		in := makbuz()
		c.edit(&in)
		_, err := Build(in)
		var r *Refusal
		if !errors.As(err, &r) || r.Code != c.code {
			t.Errorf("%s: err = %v, want %s", name, err, c.code)
		}
	}
}

func TestDeductionKind(t *testing.T) {
	for _, c := range []struct{ code, name, want string }{
		{"0003", "GV STOPAJI", DeductionStopaj},
		{"0011", "", DeductionStopaj},
		{"8001", "BORSA TESCİL ÜCRETİ", DeductionOther},
		{"9040", "MERA FONU", DeductionOther},
		{"SGK", "", DeductionSocial},
		{"9999", "Bağ-Kur prim kesintisi", DeductionSocial},
	} {
		if got := DeductionKind(c.code, c.name); got != c.want {
			t.Errorf("%s %s = %s, want %s", c.code, c.name, got, c.want)
		}
	}
}

func TestTaxAccountsNormalizeProducer(t *testing.T) {
	if _, err := (TaxAccounts{ProducerPayment: "kasa"}).Normalize(); !errors.Is(err, ErrTaxAccounts) {
		t.Fatalf("bad payment account: %v", err)
	}
	n, err := (TaxAccounts{ProducerWithholding: " 360.02 ", ProducerPayment: "102.01"}).Normalize()
	if err != nil || n.ProducerWithholding != "360.02" || n.ProducerPayment != "102.01" {
		t.Fatalf("normalize = %+v, %v", n, err)
	}
}
