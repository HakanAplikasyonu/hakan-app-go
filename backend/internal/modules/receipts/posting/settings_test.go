package posting

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/accountrules/engine"
)

func lineList(e Entry) string {
	got := make([]string, 0, len(e.Lines))
	for _, l := range e.Lines {
		got = append(got, l.String())
	}
	return strings.Join(got, "|")
}

var settingsDate = time.Date(2026, 10, 12, 0, 0, 0, 0, time.UTC)

func settingsExpense() ExpenseInput {
	return ExpenseInput{
		SourceID: "expense:x", Date: settingsDate, Total: d("820"), Tax: d("120"),
		Deductible: true, ExpenseAccount: "770.01", VATAccount: "191", PaymentAccount: "100.01", Plan: ratePlan,
		VendorName: "Örnek Market", ReceiptNumber: "F12", CategoryName: "Genel yönetim gideri",
		VatLines: []VatRate{{Rate: d("20"), Tax: d("100"), Base: d("500")}, {Rate: d("10"), Tax: d("20"), Base: d("200")}},
	}
}

// Ayar yok (#1167): fiş bugünkü gibi kurulur.
func TestExpenseEntryWithoutSettings(t *testing.T) {
	e, err := ExpenseEntry(settingsExpense())
	if err != nil || !e.Balanced() {
		t.Fatalf("%v %+v", err, e)
	}
	if got, want := lineList(e), "770.01 D700.00 C0.00|191.01 D100.00 C0.00|191.02 D20.00 C0.00|100.01 D0.00 C820.00"; got != want {
		t.Fatalf("lines %s", got)
	}
	if e.Description != "Masraf: Genel yönetim gideri - Örnek Market - F12" {
		t.Fatalf("description %q", e.Description)
	}
}

// Oran bazında matrah ve KDV hesabı (#1167): her oranın matrahı kendi
// gider hesabına, KDV'si ayardaki 191 hesabına; açıklama biçimi uygulanır.
func TestExpenseEntryWithSettings(t *testing.T) {
	in := settingsExpense()
	in.BaseAccounts = RateAccounts{Rate10: "770.01.010", Rate20: "770.01.020"}
	in.VATAccounts = RateAccounts{Rate10: "191.10", Rate20: "191.20"}
	in.DescriptionFormat = "{satici} - {belge_no} / {tarih}"
	e, err := ExpenseEntry(in)
	if err != nil || !e.Balanced() {
		t.Fatalf("%v %+v", err, e)
	}
	want := "770.01.020 D500.00 C0.00|770.01.010 D200.00 C0.00|191.20 D100.00 C0.00|191.10 D20.00 C0.00|100.01 D0.00 C820.00"
	if got := lineList(e); got != want {
		t.Fatalf("lines %s", got)
	}
	if e.Description != "Örnek Market - F12 / 12.10.2026" || e.Lines[0].Description != e.Description {
		t.Fatalf("description %q / %q", e.Description, e.Lines[0].Description)
	}
}

// Matrahlar netten 10 kuruşa kadar saparsa fark en büyük matraha; daha
// fazla saparsa tek gider satırı kalır.
func TestExpenseEntryBaseSplitTolerance(t *testing.T) {
	in := settingsExpense()
	in.BaseAccounts = RateAccounts{Rate10: "770.01.010", Rate20: "770.01.020"}
	in.VatLines[0].Base = d("499.95")
	e, err := ExpenseEntry(in)
	if err != nil || !e.Balanced() || e.Lines[0].Account != "770.01.020" || !e.Lines[0].Debit.Equal(d("500")) {
		t.Fatalf("%v %s", err, lineList(e))
	}
	in.VatLines[0].Base = d("400")
	e, err = ExpenseEntry(in)
	if err != nil || !e.Balanced() || e.Lines[0].Account != "770.01" || !e.Lines[0].Debit.Equal(d("700")) {
		t.Fatalf("%v %s", err, lineList(e))
	}
}

// Tek oran (okunan oran): o oranın matrah ve KDV hesabı.
func TestExpenseEntrySingleRateSettings(t *testing.T) {
	r := d("20")
	e, err := ExpenseEntry(ExpenseInput{
		Date: settingsDate, Total: d("120"), Tax: d("20"), TaxRate: &r, Deductible: true,
		ExpenseAccount: "770.01", VATAccount: "191", PaymentAccount: "100.01", Plan: ratePlan,
		BaseAccounts: RateAccounts{Rate20: "770.01.020"}, VATAccounts: RateAccounts{Rate20: "191.20"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := lineList(e), "770.01.020 D100.00 C0.00|191.20 D20.00 C0.00|100.01 D0.00 C120.00"; got != want {
		t.Fatalf("lines %s", got)
	}
}

// Kategorinin KDV'si başka ana hesaptaysa (ör. 192) ayardaki 191 hesabı
// kullanılmaz; KKEG payı olan giderde matrah ayarı uygulanmaz.
func TestExpenseEntrySettingsKeepOtherMain(t *testing.T) {
	in := settingsExpense()
	in.VATAccount = "192"
	in.VATAccounts = RateAccounts{Rate10: "191.10", Rate20: "191.20"}
	e, err := ExpenseEntry(in)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range e.Lines {
		if strings.HasPrefix(l.Account, "191") {
			t.Fatalf("lines %s", lineList(e))
		}
	}
	in = settingsExpense()
	in.BaseAccounts = RateAccounts{Rate10: "770.01.010", Rate20: "770.01.020"}
	in.KKEGShare, in.KKEGAccount = d("0.30"), "770.01.099"
	e, err = ExpenseEntry(in)
	if err != nil || !e.Balanced() || e.Lines[0].Account != "770.01" {
		t.Fatalf("%v %s", err, lineList(e))
	}
}

func TestPaymentAccountSetting(t *testing.T) {
	s := AccountSettings{CashAccount: "100.02", CardAccount: "309.01"}
	for method, want := range map[string]string{"": "100.02", "cash": "100.02", "credit_card": "309.01", "bank_transfer": "", "credit": ""} {
		if got := s.PaymentAccount(method); got != want {
			t.Fatalf("%q: %q, want %q", method, got, want)
		}
	}
	if got := (AccountSettings{}).PaymentAccount("cash"); got != "" {
		t.Fatalf("empty settings: %q", got)
	}
}

var zPlan = []engine.PlanAccount{
	{Code: "100.01", Name: "MERKEZ KASA", IsLeaf: true},
	{Code: "108.01", Name: "POS BANKA", IsLeaf: true},
	{Code: "600.01", Name: "YURT İÇİ SATIŞLAR", IsLeaf: true},
	{Code: "391.01", Name: "HESAPLANAN KDV", IsLeaf: true},
}

func settingsZ() ZInput {
	card := d("300")
	return ZInput{SourceID: "retail_sale:x", Date: settingsDate, ZNumber: "0042", OKC: "OKC1", Total: d("1200"), Card: &card,
		Lines: []ZVatLine{{Rate: d("20"), Base: d("800"), Tax: d("160")}, {Rate: d("10"), Base: d("218.18"), Tax: d("21.82")}},
		Plan:  zPlan, CardAccount: "108.01"}
}

// Z raporu ayarsız: bugünkü hesaplar.
func TestZEntryWithoutSettings(t *testing.T) {
	e, err := ZEntry(settingsZ())
	if err != nil || !e.Balanced() {
		t.Fatalf("%v %+v", err, e)
	}
	want := "100.01 D900.00 C0.00|108.01 D300.00 C0.00|600.01 D0.00 C800.00|391.01 D0.00 C160.00|600.01 D0.00 C218.18|391.01 D0.00 C21.82"
	if got := lineList(e); got != want {
		t.Fatalf("lines %s", got)
	}
	if e.Description != "Z raporu 0042 (OKC1)" {
		t.Fatalf("description %q", e.Description)
	}
}

// Z raporu ayarlı (#1167): kasa, POS, oran bazında satış ve KDV hesabı;
// ayarı olmayan oran plandan.
func TestZEntryWithSettings(t *testing.T) {
	in := settingsZ()
	in.Accounts = AccountSettings{CashAccount: "100.05", POSAccount: "108.07",
		ZSales: RateAccounts{Rate20: "600.20"}, ZVAT: RateAccounts{Rate20: "391.20", Rate10: "391.10"},
		DescriptionFormat: "{tur} {belge_no} {tarih}"}
	e, err := ZEntry(in)
	if err != nil || !e.Balanced() {
		t.Fatalf("%v %+v", err, e)
	}
	want := "100.05 D900.00 C0.00|108.07 D300.00 C0.00|600.20 D0.00 C800.00|391.20 D0.00 C160.00|600.01 D0.00 C218.18|391.10 D0.00 C21.82"
	if got := lineList(e); got != want {
		t.Fatalf("lines %s", got)
	}
	if e.Description != "Z raporu 0042 12.10.2026" {
		t.Fatalf("description %q", e.Description)
	}
}

func TestFormatDescription(t *testing.T) {
	f := DescFields{Type: "Masraf", Vendor: "Örnek Kırtasiye", DocNo: "", Category: "Kırtasiye", Date: settingsDate}
	cases := map[string]string{
		"":                                    "",
		"{satici} - {belge_no}":               "Örnek Kırtasiye",
		"{belge_no} - {satici} - {kategori}":  "Örnek Kırtasiye - Kırtasiye",
		"{tur}: {satici} ({okc}) {tarih}":     "Masraf: Örnek Kırtasiye 12.10.2026",
		"{belge_no}":                          "",
		"Gider {kategori}/{belge_no}/{tarih}": "Gider Kırtasiye / 12.10.2026",
	}
	for format, want := range cases {
		if got := FormatDescription(format, f); got != want {
			t.Errorf("%q: %q, want %q", format, got, want)
		}
	}
}

func TestAccountSettingsNormalize(t *testing.T) {
	ok := AccountSettings{CashAccount: " 100.01 ", ExpenseVAT: RateAccounts{Rate20: "191.01.020"}, GroupDays: 31, MaxLines: 50,
		DescriptionFormat: " {satici} "}
	n, err := ok.Normalize()
	if err != nil || n.CashAccount != "100.01" || n.DescriptionFormat != "{satici}" {
		t.Fatalf("%v %+v", err, n)
	}
	bad := []AccountSettings{
		{CashAccount: "kasa"},
		{ZSales: RateAccounts{Rate1: "60"}},
		{ExpenseBase: RateAccounts{Rate0: "770"}},
		{ZVAT: RateAccounts{Rate0: "391"}},
		{GroupDays: 32},
		{MaxLines: 2},
		{MaxLines: -1},
		{DescriptionFormat: strings.Repeat("x", MaxDescriptionFormat+1)},
	}
	for _, b := range bad {
		if _, err := b.Normalize(); !errors.Is(err, ErrSettings) {
			t.Errorf("%+v: %v", b, err)
		}
	}
	if s := ParseAccountSettings([]byte(`{"cash_account":"kasa"}`)); s.CashAccount != "" {
		t.Fatalf("invalid stored value used: %+v", s)
	}
	if s := ParseAccountSettings([]byte(`{"pos_account":"108.01","z_sales_accounts":{"rate_0":"600.00"}}`)); s.POSAccount != "108.01" || s.ZSales.Rate0 != "600.00" {
		t.Fatalf("%+v", s)
	}
}
