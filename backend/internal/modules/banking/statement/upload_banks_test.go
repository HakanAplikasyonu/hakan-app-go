package statement

import (
	"fmt"
	"strings"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking"
)

// The bank catalog (GET /v1/tenant/bank-services) offers "ekstre yükleme
// ile" exactly for UploadBanks: each one needs a built-in layout and a
// synthetic fixture that parses (Oğuz: "Bankalarda sadece Vakıfbank vardı").
func TestUploadBanksHaveFixtures(t *testing.T) {
	ids := UploadBanks()
	if len(ids) < 11 {
		t.Fatalf("upload banks %v", ids)
	}
	fixtureBanks := map[string]bool{}
	for _, f := range bankFixtures {
		fixtureBanks[f.bank] = true
	}
	seen := map[string]bool{}
	for _, id := range ids {
		if seen[id] {
			t.Fatalf("%s listed twice", id)
		}
		seen[id] = true
		if !fixtureBanks[id] {
			t.Errorf("%s has a layout but no parsed fixture", id)
		}
		if banking.BankName(id) == id {
			t.Errorf("%s has no display name", id)
		}
	}
	for _, want := range []string{"ziraat", "halkbank", "vakifbank", "isbank", "garanti", "yapikredi", "akbank", "qnb", "denizbank", "teb", "kuveyt_turk"} {
		if !seen[want] {
			t.Errorf("%s missing from %v", want, ids)
		}
	}
}

// fakeTRIBAN builds a made-up Turkish IBAN of a bank code with valid
// mod-97 check digits (no real account).
func fakeTRIBAN(bankCode, account string) string {
	bban := bankCode + "0" + account
	rem := 0
	for _, ch := range bban + "292700" { // "TR00" moved to the end: T=29, R=27
		rem = (rem*10 + int(ch-'0')) % 97
	}
	return fmt.Sprintf("TR%02d%s", 98-rem, bban)
}

// Garanti BBVA is selectable (catalog, IBAN → bank) and its statement is
// parsed with the built-in layout; made-up data only.
func TestGarantiStatementSelectableAndParsed(t *testing.T) {
	found := false
	for _, id := range UploadBanks() {
		found = found || id == "garanti"
	}
	if !found {
		t.Fatal("garanti not offered for statement upload")
	}
	iban := fakeTRIBAN("00062", "0000000000777001")
	if len(iban) != 26 || BankFromIBAN(iban) != "garanti" {
		t.Fatalf("iban %s → %q", iban, BankFromIBAN(iban))
	}
	csv := strings.Join([]string{
		"Garanti BBVA",
		"Hesap Hareketleri;",
		"IBAN;" + iban,
		"Dönem;01.11.2026 - 30.11.2026",
		"",
		"Tarih;Açıklama;Etiket;Tutar;Bakiye;Dekont No",
		"03.11.2026;FAST Gelen - ORNEK TICARET LTD STI - Fatura 2026-77;Diğer;7.250,00;17.250,00;910001",
		"04.11.2026;EFT Giden - DENEME LOJISTIK A.S. - Navlun;Diğer;-1.180,40;16.069,60;910002",
		"04.11.2026;EFT UCRETI;Banka;-8,50;16.061,10;910003",
		"",
		"Toplam;;",
	}, "\n")
	sts, format, err := Parse("garanti-kasim.csv", []byte(csv))
	if err != nil {
		t.Fatal(err)
	}
	if format != "csv" || len(sts) != 1 {
		t.Fatalf("format %q, %d statements", format, len(sts))
	}
	st := sts[0]
	if st.BankID != "garanti" || st.AccountIBAN != iban {
		t.Fatalf("bank %q iban %q", st.BankID, st.AccountIBAN)
	}
	if st.Template == nil || st.Template.Source != SourceBuiltin || st.Template.BankID != "garanti" {
		t.Fatalf("template %+v", st.Template)
	}
	if len(st.Lines) != 3 || len(st.Errors) != 0 {
		t.Fatalf("lines %d errors %v", len(st.Lines), st.Errors)
	}
	if l := st.Lines[0]; l.Direction != banking.DirIn || !decimal.RequireFromString(l.Amount).Equal(decimal.NewFromInt(7250)) {
		t.Fatalf("first line %s %s", l.Direction, l.Amount)
	}
	if l := st.Lines[1]; l.Direction != banking.DirOut {
		t.Fatalf("second line %s", l.Direction)
	}
	if g := CheckRunning(st.Lines); g != nil {
		t.Fatalf("running balance: %s", g.Reason)
	}
}
