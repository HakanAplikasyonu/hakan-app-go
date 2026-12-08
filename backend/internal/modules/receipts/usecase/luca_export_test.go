package usecase

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/xuri/excelize/v2"

	ae "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/accountingexport"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/accountingexport/luca/lucatest"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/accountrules/engine"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/journals"
)

// Luca'ya aktar (#780): fiş dosyasıyla aynı 15 sütunlu başlık; her KDV
// oranı kendi 191 satırında, kırılımı olmayan masraf tek ve işaretli KDV
// satırıyla. Uydurma veriler.
func TestLucaExpenseFile(t *testing.T) {
	plan := []engine.PlanAccount{
		{Code: "770.01", Name: "GENEL GİDERLER", IsLeaf: true},
		{Code: "191.01", Name: "İNDİRİLECEK KDV %20", IsLeaf: true},
		{Code: "191.02", Name: "İNDİRİLECEK KDV %10", IsLeaf: true},
		{Code: "100.01", Name: "MERKEZ KASA", IsLeaf: true},
	}
	day := func(n int) time.Time { return time.Date(2026, 10, n, 0, 0, 0, 0, time.UTC) }
	xs := []lucaExpense{
		{ID: "b", Date: day(15), Total: dd("250"), Tax: dd("0"), Deductible: true, ExpenseAccount: "770.01",
			VATAccount: "191", PaymentAccount: "100.01", VendorName: "Örnek Büfe", ReceiptNumber: "B-2"},
		{ID: "a", Date: day(3), Total: dd("820"), Tax: dd("120"), Deductible: true, ExpenseAccount: "770.01",
			VATAccount: "191", PaymentAccount: "100.01", VendorName: "Örnek Kırtasiye", VendorTaxID: "1234567890",
			ReceiptNumber: "A-1", VatLines: []VatLine{{Rate: dd("20"), Base: dd("500"), Tax: dd("100")}, {Rate: dd("10"), Base: dd("200"), Tax: dd("20")}}},
		{ID: "c", Date: day(20), Total: dd("120"), Tax: dd("20"), Deductible: true, ExpenseAccount: "770.01",
			VATAccount: "191", PaymentAccount: "100.01", ReceiptNumber: "C-3"},
		// KDV toplamdan büyük: dosyaya alınmaz.
		{ID: "d", Date: day(21), Total: dd("10"), Tax: dd("50"), Deductible: true, ExpenseAccount: "770.01",
			VATAccount: "191", PaymentAccount: "100.01", VatLines: []VatLine{{Rate: dd("20"), Base: dd("0"), Tax: dd("50")}}},
	}
	entries, noBreakdown, skipped := lucaEntries(xs, plan)
	if len(entries) != 3 || noBreakdown != 2 || skipped != 1 {
		t.Fatalf("entries %d, no breakdown %d, skipped %d", len(entries), noBreakdown, skipped)
	}
	if entries[0].ID != "a" || entries[0].No != "1" || entries[2].No != "3" {
		t.Fatalf("order %+v", entries)
	}
	f, err := lucaFile("2026-10", entries, nil)
	if err != nil {
		t.Fatal(err)
	}
	if f.Name != "masraf_luca_fis_2026-10.xlsx" {
		t.Fatalf("name %q", f.Name)
	}
	x, err := excelize.OpenReader(bytes.NewReader(f.Data))
	if err != nil {
		t.Fatal(err)
	}
	rows, err := x.GetRows(x.GetSheetName(0))
	if err != nil {
		t.Fatal(err)
	}
	header := []string{"Fiş No", "Fiş Tarihi", "Fiş Açıklama", "Hesap Kodu", "Evrak No", "Evrak Tarihi", "Detay Açıklama",
		"Borç", "Alacak", "Miktar", "Belge Türü", "Para Birimi", "Kur", "Döviz Tutar", "TC/Vergi No"}
	for i, h := range header {
		if rows[0][i] != h {
			t.Fatalf("header %d = %q, want %q", i, rows[0][i], h)
		}
	}
	type row struct{ no, account, debit, credit string }
	var got []row
	for _, r := range rows[1:] {
		for len(r) < len(header) {
			r = append(r, "")
		}
		got = append(got, row{r[0], r[3], r[7], r[8]})
	}
	want := []row{
		{"1", "770.01", "700.00", ""}, {"1", "191.01", "100.00", ""}, {"1", "191.02", "20.00", ""}, {"1", "100.01", "", "820.00"},
		{"2", "770.01", "250.00", ""}, {"2", "100.01", "", "250.00"},
		{"3", "770.01", "100.00", ""}, {"3", "191", "20.00", ""}, {"3", "100.01", "", "120.00"},
	}
	if len(got) != len(want) {
		t.Fatalf("rows %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("row %d = %+v, want %+v", i, got[i], want[i])
		}
	}
	if rows[1][14] != "1234567890" || rows[1][4] != "A-1" {
		t.Errorf("tax id / evrak no: %q %q", rows[1][14], rows[1][4])
	}
	if d := rows[8][6]; d == "" || !bytes.Contains([]byte(d), []byte(NoBreakdownNote)) {
		t.Errorf("no-breakdown note missing: %q", d)
	}
}

// Çift aktarım koruması (#780): daha önce aktarılan masraf varsayılan olarak
// dışarıda kalır; tek tek (confirm) ya da hepsi birden yeniden dahil edilir.
func TestGuardExpenses(t *testing.T) {
	a, b, c := uuid.New(), uuid.New(), uuid.New()
	xs := []lucaExpense{{uuid: a, ID: a.String()}, {uuid: b, ID: b.String()}, {uuid: c, ID: c.String()}}
	prior := map[string]ExportMark{
		journals.ExpenseDocumentKey(a): {File: "masraf_luca_fis_2026-10.xlsx"},
		journals.ExpenseDocumentKey(b): {File: "luca_fis_2026-10.xlsx"},
	}
	out, confirmed, left := guardExpenses(xs, prior, nil, false)
	if len(out) != 1 || out[0].uuid != c || left != 2 || len(confirmed) != 0 {
		t.Fatalf("default: %d %v %d", len(out), confirmed, left)
	}
	out, confirmed, left = guardExpenses(xs, prior, []string{strings.ToUpper(journals.ExpenseDocumentKey(b))}, false)
	if len(out) != 2 || left != 1 || !confirmed[journals.ExpenseDocumentKey(b)] {
		t.Fatalf("confirm one: %d %v %d", len(out), confirmed, left)
	}
	out, confirmed, left = guardExpenses(xs, prior, nil, true)
	if len(out) != 3 || left != 0 || len(confirmed) != 2 {
		t.Fatalf("include all: %d %v %d", len(out), confirmed, left)
	}
}

// Golden (Luca hata 20042): every row has a Belge Türü and an Evrak No; a
// receipt whose number was not read gets a stable fallback from its id.
func TestLucaExpenseEveryRowHasDocTypeAndNo(t *testing.T) {
	day := time.Date(2026, 10, 3, 0, 0, 0, 0, time.UTC)
	xs := []lucaExpense{
		{ID: "9c1b2a3f-0000-4000-8000-000000000001", Date: day, Total: dd("120"), Tax: dd("20"), Deductible: true,
			ExpenseAccount: "770.01", VATAccount: "191", PaymentAccount: "100.01"},
		{ID: "e2", Date: day, Total: dd("60"), Tax: dd("10"), Deductible: true, ExpenseAccount: "770.01",
			VATAccount: "191", PaymentAccount: "100.01", ReceiptNumber: "F-77", ReceiptType: "purchase_invoice"},
	}
	entries, _, _ := lucaEntries(xs, nil)
	f, err := lucaFile("2026-10", entries, map[string]string{"fatura": "FT", "okc_fisi": "OKC"})
	if err != nil {
		t.Fatal(err)
	}
	x, err := excelize.OpenReader(bytes.NewReader(f.Data))
	if err != nil {
		t.Fatal(err)
	}
	rows, _ := x.GetRows(x.GetSheetName(0))
	want := map[string]string{"MSF-9C1B2A3F": "OKC", "F-77": "FT"}
	seen := map[string]bool{}
	for i, r := range rows[1:] {
		for len(r) < 15 {
			r = append(r, "")
		}
		if typ, ok := want[r[4]]; !ok || r[10] != typ {
			t.Errorf("row %d: Evrak No %q, Belge Türü %q", i+1, r[4], r[10])
		}
		seen[r[4]] = true
	}
	if len(seen) != 2 {
		t.Fatalf("documents %v", seen)
	}
}

// Golden (#780): the masraf file has the cell types and formats of the file
// Luca accepted (lucatest), with and without a KDV breakdown.
func TestLucaExpenseFileMatchesAcceptedLayout(t *testing.T) {
	day := time.Date(2026, 10, 3, 0, 0, 0, 0, time.UTC)
	xs := []lucaExpense{
		{ID: "a", Date: day, Total: dd("820"), Tax: dd("120"), Deductible: true, ExpenseAccount: "770.01",
			VATAccount: "191", PaymentAccount: "100.01", VendorName: "Örnek Kırtasiye", VendorTaxID: "1234567890",
			ReceiptNumber: "A-1", VatLines: []VatLine{{Rate: dd("20"), Base: dd("500"), Tax: dd("100")}, {Rate: dd("10"), Base: dd("200"), Tax: dd("20")}}},
		{ID: "b", Date: day, Total: dd("1"), Tax: dd("0"), Deductible: true, ExpenseAccount: "770.01",
			VATAccount: "191", PaymentAccount: "100.01", ReceiptNumber: "B-2"},
		{ID: "c", Date: day, Total: dd("120.50"), Tax: dd("20.08"), Deductible: true, ExpenseAccount: "770.01",
			VATAccount: "191", PaymentAccount: "108.01"},
	}
	entries, _, skipped := lucaEntries(xs, nil)
	if skipped != 0 {
		t.Fatalf("skipped %d", skipped)
	}
	f, err := lucaFile("2026-10", entries, map[string]string{"fatura": "FT", "okc_fisi": "OKC", "diger": "DG"})
	if err != nil {
		t.Fatal(err)
	}
	p, err := lucatest.Problems(f.Data)
	if err != nil || len(p) != 0 {
		t.Fatalf("%v\n%s", err, strings.Join(p, "\n"))
	}
	if dir := os.Getenv("LUCA_SAMPLE_DIR"); dir != "" {
		if err := os.WriteFile(filepath.Join(dir, f.Name), f.Data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// Plan denetiminin satırları: grup hesabı ve planda olmayan hesap ayrı
// nedenle, uyarılı (dosyada kalan) masraf kontrol listesinde.
func TestPlanRows(t *testing.T) {
	day := time.Date(2026, 10, 12, 0, 0, 0, 0, time.UTC)
	byID := map[string]lucaExpense{
		"a": {ID: "a", ReceiptNumber: "ORN-A", Date: day},
		"b": {ID: "b", VendorName: "Örnek Satıcı", Date: day},
		"c": {ID: "c", ReceiptNumber: "ORN-C", Date: day},
	}
	entries := []ae.Entry{{ID: "a"}, {ID: "b"}, {ID: "c"}}
	plan := ae.PlanCheck{
		Dropped: map[string][]string{"a": {"770", "191.99"}},
		Group:   map[string][]string{"a": {"770"}},
		Warned:  map[string][]string{"c": {"760.05"}},
	}
	skipped, check := planRows(nil, nil, entries, plan, byID)
	if len(skipped) != 2 || skipped[0] != (LucaRow{DocumentNo: "ORN-A", Date: "2026-10-12", Reason: ae.IssueAccountIsGroup, Account: "770"}) ||
		skipped[1] != (LucaRow{DocumentNo: "ORN-A", Date: "2026-10-12", Reason: planNotInPlan, Account: "191.99"}) {
		t.Fatalf("skipped = %+v", skipped)
	}
	if len(check) != 1 || check[0].DocumentNo != "ORN-C" || check[0].Account != "760.05" {
		t.Fatalf("check = %+v", check)
	}
	// Fiş numarası okunmamış masraf satıcı adıyla görünür.
	if r := byID["b"].row(LucaSkipUnbalanced, ""); r.DocumentNo != "Örnek Satıcı" {
		t.Fatalf("row without a number = %+v", r)
	}
}
