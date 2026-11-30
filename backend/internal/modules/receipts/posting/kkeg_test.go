package posting

import (
	"strings"
	"testing"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/accountrules/engine"
)

// #780 binek otomobil: giderin %30'u KKEG satırına ayrılır; KDV satırı ve
// ödeme değişmez, fiş dengede kalır. Uydurma tutarlar.
func TestExpenseEntryPassengerCarKKEG(t *testing.T) {
	day := time.Date(2026, 10, 9, 0, 0, 0, 0, time.UTC)
	line := func(e Entry) string {
		got := make([]string, len(e.Lines))
		for i, l := range e.Lines {
			got[i] = l.String()
		}
		return strings.Join(got, "|")
	}
	cases := []struct {
		name string
		in   ExpenseInput
		want string
	}{
		{"indirilen KDV", ExpenseInput{Date: day, Total: d("1200.00"), Tax: d("200.00"), Deductible: true,
			ExpenseAccount: "770.03.001", VATAccount: "191.01", PaymentAccount: "100.01", KKEGShare: PassengerCarKKEG, KKEGAccount: "770.03.099"},
			"770.03.001 D700.00 C0.00|770.03.099 D300.00 C0.00|191.01 D200.00 C0.00|100.01 D0.00 C1200.00"},
		{"kuruş yuvarlama", ExpenseInput{Date: day, Total: d("400.00"), Tax: d("66.67"), Deductible: true,
			ExpenseAccount: "770.03.001", VATAccount: "191.01", PaymentAccount: "100.01", KKEGShare: PassengerCarKKEG, KKEGAccount: "689"},
			"770.03.001 D233.33 C0.00|689 D100.00 C0.00|191.01 D66.67 C0.00|100.01 D0.00 C400.00"},
		{"KDV indirilmez", ExpenseInput{Date: day, Total: d("1000.00"), Tax: d("166.67"), Deductible: false,
			ExpenseAccount: "770.03.001", PaymentAccount: "100.01", KKEGShare: PassengerCarKKEG, KKEGAccount: "689"},
			"770.03.001 D700.00 C0.00|689 D300.00 C0.00|100.01 D0.00 C1000.00"},
		{"KDV payı da KKEG", ExpenseInput{Date: day, Total: d("1200.00"), Tax: d("200.00"), Deductible: true,
			ExpenseAccount: "770.03.001", VATAccount: "191.01", PaymentAccount: "100.01", KKEGShare: PassengerCarKKEG, KKEGAccount: "689", KKEGVAT: true},
			"770.03.001 D700.00 C0.00|689 D360.00 C0.00|191.01 D140.00 C0.00|100.01 D0.00 C1200.00"},
		{"ofis oranı %20", ExpenseInput{Date: day, Total: d("1200.00"), Tax: d("200.00"), Deductible: true,
			ExpenseAccount: "770.03.001", VATAccount: "191.01", PaymentAccount: "100.01", KKEGShare: d("0.2"), KKEGAccount: "689"},
			"770.03.001 D800.00 C0.00|689 D200.00 C0.00|191.01 D200.00 C0.00|100.01 D0.00 C1200.00"},
		{"binek değil", ExpenseInput{Date: day, Total: d("1200.00"), Tax: d("200.00"), Deductible: true,
			ExpenseAccount: "770.03.001", VATAccount: "191.01", PaymentAccount: "100.01"},
			"770.03.001 D1000.00 C0.00|191.01 D200.00 C0.00|100.01 D0.00 C1200.00"},
	}
	for _, c := range cases {
		e, err := ExpenseEntry(c.in)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if !e.Balanced() {
			t.Errorf("%s: unbalanced %v", c.name, e.Lines)
		}
		if got := line(e); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", c.name, got, c.want)
		}
	}
	e, _ := ExpenseEntry(cases[0].in)
	if !strings.Contains(e.Lines[1].Description, "binek oto %30 KKEG") {
		t.Fatalf("KKEG line must be marked: %q", e.Lines[1].Description)
	}
}

func TestKKEGAccountFor(t *testing.T) {
	cats := Merge(DefaultCategories, nil, nil)
	plan := []engine.PlanAccount{
		{Code: "770.03.001", Name: "AKARYAKIT GİDERLERİ", IsLeaf: true},
		{Code: "770.03.099", Name: "KKEG BİNEK OTO GİDERLERİ", IsLeaf: true},
		{Code: "770.09.099", Name: "KANUNEN KABUL EDİLMEYEN GİDERLER", IsLeaf: true},
		{Code: "689.01", Name: "KKEG", IsLeaf: true},
	}
	if got := KKEGAccountFor("770.03.001", cats, plan); got != "770.03.099" {
		t.Fatalf("same branch KKEG leaf: %s", got)
	}
	if got := KKEGAccountFor("770.05.001", cats, plan); got != "770.03.099" {
		t.Fatalf("first KKEG leaf under 770: %s", got)
	}
	if got := KKEGAccountFor("760.01", cats, plan); got != "689.01" {
		t.Fatalf("kkeg category account in the plan: %s", got)
	}
	if got := KKEGAccountFor("770", cats, nil); got != "689" {
		t.Fatalf("no plan: %s", got)
	}
}

func TestPassengerCarRule(t *testing.T) {
	cases := []struct {
		settings string
		share    string
		vat      bool
	}{
		{"", "0.3", false},
		{`{}`, "0.3", false},
		{`{"passenger_car_kkeg_rate": 20, "passenger_car_kkeg_vat": true}`, "0.2", true},
		{`{"passenger_car_kkeg_rate": 0}`, "0", false},
		{`{"passenger_car_kkeg_rate": 150}`, "0.3", false},
		{`{"passenger_car_kkeg_rate": "40"}`, "0.3", false},
		{`not json`, "0.3", false},
	}
	for _, c := range cases {
		share, vat := PassengerCarRule([]byte(c.settings))
		if !share.Equal(d(c.share)) || vat != c.vat {
			t.Errorf("%q: %s %v", c.settings, share, vat)
		}
	}
}
