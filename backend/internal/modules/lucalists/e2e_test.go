package lucalists

import (
	"bytes"
	"os"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/xuri/excelize/v2"

	ae "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/accountingexport"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/accountrules/engine"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/model"
	invoiceposting "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/posting"
	receiptposting "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/posting"
)

// e2ePlan is a small fake chart with sub accounts for every code the
// sample vouchers use (Luca refuses a group account).
var e2ePlan = []engine.PlanAccount{
	{Code: "100"}, {Code: "100.01", Name: "MERKEZ KASA", IsLeaf: true},
	{Code: "102"}, {Code: "102.01", Name: "ÖRNEK BANKA TL", IsLeaf: true},
	{Code: "108"}, {Code: "108.01", Name: "POS", IsLeaf: true},
	{Code: "120"}, {Code: "120.01", Name: "ÖRNEK ALICI ŞTİ", IsLeaf: true},
	{Code: "153"}, {Code: "153.01", Name: "TİCARİ MALLAR", IsLeaf: true},
	{Code: "191"}, {Code: "191.20", Name: "İNDİRİLECEK KDV %20", IsLeaf: true}, {Code: "191.10", Name: "İNDİRİLECEK KDV %10", IsLeaf: true},
	{Code: "320"}, {Code: "320.01", Name: "ÖRNEK SATICI AŞ", IsLeaf: true},
	{Code: "391"}, {Code: "391.20", Name: "HESAPLANAN KDV %20", IsLeaf: true}, {Code: "391.10", Name: "HESAPLANAN KDV %10", IsLeaf: true},
	{Code: "600"}, {Code: "600.01", Name: "YURT İÇİ SATIŞLAR", IsLeaf: true},
	{Code: "770"}, {Code: "770.01", Name: "AKARYAKIT GİDERLERİ", IsLeaf: true},
}

func e2eInvoice(no string, dir model.Direction, typ string, net, vat string, acc, cari string) invoiceposting.Input {
	n, v := dd(net), dd(vat)
	r := dd("20")
	return invoiceposting.Input{
		Invoice: invoiceposting.Invoice{ID: 1, Number: no, Direction: string(dir), Type: typ, Currency: "TRY", Status: "active",
			IssueDate: day(5), Counterpart: "Örnek Ticaret Şirketi", TaxExclusive: n, Tax: v, Payable: n.Add(v)},
		Items: []invoiceposting.Item{{LineNo: 1, Name: "Ürün", Net: n, VAT: v, Rate: &r, Account: acc}},
		Cari:  cari, Plan: e2ePlan,
	}
}

// e2eEntries are the sample vouchers: 1 sales and 1 purchase invoice, 1
// fuel receipt, 1 Z report and 2 bank movements (all amounts made up).
func e2eEntries(t *testing.T, codes map[string]string) []ae.Entry {
	t.Helper()
	var docs []Doc
	add := func(d Doc, reason string) {
		if reason != "" {
			t.Fatalf("%s skipped: %s", d.No, reason)
		}
		docs = append(docs, d)
	}
	add(InvoiceDoc("00000000-0000-4000-8000-0000000000a1", uuid.New(), "1111111111",
		e2eInvoice("SAT2026000000001", model.DirectionOutgoing, model.TypeSatis, "1000.00", "200.00", "600.01", "120.01"), nil))
	add(InvoiceDoc("00000000-0000-4000-8000-0000000000b2", uuid.New(), "2222222222",
		e2eInvoice("ALS2026000000007", model.DirectionIncoming, model.TypeAlis, "500.00", "100.00", "153.01", "320.01"), nil))
	cash, card := dd("690.00"), dd("460.00")
	add(ZDoc(ZReport{UUID: uuid.New(), Date: day(10), ZNumber: "0042", OKC: "AB12345678", Currency: "TRY",
		Total: dd("1150.00"), Tax: dd("150.00"), Cash: &cash, Card: &card,
		Lines: []receiptposting.ZVatLine{{Rate: dd("20"), Base: dd("500.00"), Tax: dd("100.00")}, {Rate: dd("10"), Base: dd("500.00"), Tax: dd("50.00")}}}, e2ePlan))
	add(BankDoc(Movement{UUID: uuid.New(), ID: 501, Date: day(12), In: true, Amount: dd("1200.00"), Currency: "TRY",
		Description: "EFT GELEN ÖRNEK ALICI ŞTİ FATURA ÖDEMESİ", Counterparty: "Örnek Alıcı Şti", DocNo: "DK-778899",
		Account: "120.01", BankAccount: "102.01"}))
	add(BankDoc(Movement{UUID: uuid.New(), ID: 502, Date: day(15), Amount: dd("600.00"), Currency: "TRY",
		Description: "HAVALE GİDEN ÖRNEK SATICI AŞ", Counterparty: "Örnek Satıcı AŞ", Account: "320.01", BankAccount: "102.01"}))
	entries, _, check, skipped := Entries(docs)
	if len(skipped) > 0 {
		t.Fatalf("skipped %+v", skipped)
	}
	if len(check) > 0 {
		t.Fatalf("fallback accounts %+v", check)
	}
	// Akaryakıt fişi: the expenses' Luca file builds it the same way
	// (receipts/usecase lucaEntries).
	r := dd("20")
	fuel, err := receiptposting.ExpenseEntry(receiptposting.ExpenseInput{SourceID: "expense:x", Date: day(8), Total: dd("1200.00"),
		Tax: dd("200.00"), TaxRate: &r, Deductible: true, ExpenseAccount: "770.01", VATAccount: "191", PaymentAccount: "100.01",
		VendorName: "Örnek Petrol Ürünleri Tic. AŞ", ReceiptNumber: "0012", CategoryName: "Akaryakıt", Plan: e2ePlan,
		ReceiptType: "fuel_receipt"})
	if err != nil {
		t.Fatal(err)
	}
	d := day(8)
	fe := ae.Entry{ID: "fuel", No: strconv.Itoa(len(entries) + 1), Date: d, Type: ae.EntryMahsup, Description: fuel.Description, DocumentType: fuel.DocumentType}
	for _, l := range fuel.Lines {
		fe.Lines = append(fe.Lines, ae.Line{Account: l.Account, Description: l.Description, Debit: l.Debit, Credit: l.Credit,
			DocNo: "0012", DocDate: &d, TaxID: "3333333333"})
	}
	entries = append(entries, fe)
	if is := ae.EDefterIssues(entries, codes); len(is) > 0 {
		t.Fatalf("e-Defter issues %+v", is)
	}
	return entries
}

// #780 (Oğuz: faturalar ve Z raporlarının Luca'ya aktarılması kritik): the
// Luca fiş file of every document kind, checked row by row as Luca's
// Excel Veri Aktarımı reads it. LUCA_SAMPLE_OUT=<path> also saves the file
// for a manual upload to a test company.
func TestLucaFileEndToEnd(t *testing.T) {
	codes := ae.LucaDocTypes([]byte(`{"luca_document_type_codes":{"okc_fisi":"OKC","z_raporu":"ZR","dekont":"DK"}}`))
	entries := e2eEntries(t, codes)
	f, err := WriteFile(IncomingInvoices, "2026-10", entries, codes)
	if err != nil {
		t.Fatal(err)
	}
	if out := os.Getenv("LUCA_SAMPLE_OUT"); out != "" {
		if err := os.WriteFile(out, f.Data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	x, err := excelize.OpenReader(bytes.NewReader(f.Data))
	if err != nil {
		t.Fatal(err)
	}
	sheet := x.GetSheetName(0)
	rows, err := x.GetRows(sheet, excelize.Options{RawCellValue: true})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(rows[0], "|") != strings.Join(lucaHeader, "|") {
		t.Fatalf("header %v", rows[0])
	}
	if os.Getenv("LUCA_SAMPLE_OUT") != "" {
		for _, r := range rows {
			t.Log(strings.Join(r, " | "))
		}
	}
	col := map[string]int{}
	for i, h := range rows[0] {
		col[h] = i
	}
	at := func(r []string, h string) string {
		if i := col[h]; i < len(r) {
			return r[i]
		}
		return ""
	}
	leaf := map[string]bool{}
	for _, a := range e2ePlan {
		leaf[a.Code] = a.IsLeaf
	}
	type sum struct{ d, c decimal.Decimal }
	sums := map[string]*sum{}
	kinds := map[string]string{}
	vat := map[string]int{}
	for i, r := range rows[1:] {
		rn := i + 2
		no := at(r, "Fiş No")
		if sums[no] == nil {
			sums[no] = &sum{}
		}
		// Hesap kodu: plan alt hesabı (Luca grup hesabına kayıt almaz).
		if acc := at(r, "Hesap Kodu"); !leaf[acc] {
			t.Errorf("row %d: account %q is not a sub account", rn, acc)
		} else if strings.HasPrefix(acc, "191") || strings.HasPrefix(acc, "391") {
			vat[acc[:3]]++
		}
		// Tutarlar sayı hücresi, nokta ondalık (Excel), iki hane; satırın
		// öbür tarafı boş (Luca'nın kendi dosyasındaki gibi, 0 değil).
		for _, h := range []string{"Borç", "Alacak"} {
			if at(r, h) == "" {
				continue
			}
			v, err := decimal.NewFromString(at(r, h))
			if err != nil || !v.Equal(v.Round(2)) || v.IsNegative() {
				t.Errorf("row %d: %s %q", rn, h, at(r, h))
			}
			typ, _ := x.GetCellType(sheet, cell(col[h], rn))
			if typ == excelize.CellTypeSharedString || typ == excelize.CellTypeInlineString {
				t.Errorf("row %d: %s is text", rn, h)
			}
		}
		b, a := amtCell(at(r, "Borç")), amtCell(at(r, "Alacak"))
		if b.IsZero() == a.IsZero() {
			t.Errorf("row %d: one of Borç / Alacak must be set (%s / %s)", rn, b, a)
		}
		sums[no].d, sums[no].c = sums[no].d.Add(b), sums[no].c.Add(a)
		// Tarihler Excel tarih hücresi (seri sayı, gg.aa.yyyy biçimli).
		for _, h := range []string{"Fiş Tarihi", "Evrak Tarihi"} {
			if _, err := excelize.ExcelDateToTime(mustFloat(t, at(r, h)), false); err != nil {
				t.Errorf("row %d: %s %q is not an Excel date", rn, h, at(r, h))
			}
			s, _ := x.GetCellStyle(sheet, cell(col[h], rn))
			st, _ := x.GetStyle(s)
			if st == nil || st.CustomNumFmt == nil || *st.CustomNumFmt != "dd.mm.yyyy" {
				t.Errorf("row %d: %s format", rn, h)
			}
		}
		// e-Defter alanları (#990).
		if at(r, "Evrak No") == "" || at(r, "Belge Türü") == "" {
			t.Errorf("row %d: Evrak No / Belge Türü empty: %v", rn, r)
		}
		if k, ok := kinds[no]; ok && k != at(r, "Belge Türü") {
			t.Errorf("fiş %s: more than one Belge Türü", no) // Luca 20045
		}
		kinds[no] = at(r, "Belge Türü")
		// Metinler: geçerli UTF-8, Türkçe karakter korunur, makul uzunluk.
		for _, h := range []string{"Fiş Açıklama", "Detay Açıklama"} {
			v := at(r, h)
			if !utf8.ValidString(v) || utf8.RuneCountInString(v) > 250 {
				t.Errorf("row %d: %s %q", rn, h, v)
			}
		}
	}
	if len(sums) != 6 {
		t.Fatalf("%d vouchers, want 6", len(sums))
	}
	for no, s := range sums {
		if !s.d.Equal(s.c) || !s.d.IsPositive() {
			t.Errorf("fiş %s: borç %s alacak %s", no, s.d, s.c)
		}
	}
	if vat["191"] != 2 || vat["391"] != 3 {
		t.Errorf("VAT rows %v (191: alış + akaryakıt, 391: satış + Z %%20 / %%10)", vat)
	}
	want := map[string]bool{"FT": true, "OKC": true, "ZR": true, "DK": true}
	for _, k := range kinds {
		delete(want, k)
	}
	if len(want) > 0 {
		t.Errorf("Belge Türü not used: %v (%v)", want, kinds)
	}
	var all strings.Builder
	for _, r := range rows {
		all.WriteString(strings.Join(r, " "))
	}
	for _, s := range []string{"ETTN:00000000-0000-4000-8000-0000000000a1", "Örnek Ticaret Şirketi", "Örnek Petrol Ürünleri", "BNK-502", "DK-778899"} {
		if !strings.Contains(all.String(), s) {
			t.Errorf("file misses %q", s)
		}
	}
}

func cell(c, r int) string {
	s, _ := excelize.CoordinatesToCellName(c+1, r)
	return s
}

func mustFloat(t *testing.T, s string) float64 {
	t.Helper()
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		t.Errorf("not a number: %q", s)
	}
	return f
}
