package luca

import (
	"bytes"
	"fmt"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"github.com/xuri/excelize/v2"

	ae "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/accountingexport"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/accountingexport/luca/lucatest"
)

// The header row of Luca's own fiş Excel (Oğuz'un geri bildirimi), in order.
var lucaHeader = []string{
	"Fiş No", "Fiş Tarihi", "Fiş Açıklama", "Hesap Kodu", "Evrak No", "Evrak Tarihi",
	"Detay Açıklama", "Borç", "Alacak", "Miktar", "Belge Türü", "Para Birimi", "Kur",
	"Döviz Tutar", "TC/Vergi No",
}

// amt reads an amount cell; the empty side of a line is zero.
func amt(s string) decimal.Decimal {
	if s == "" {
		return decimal.Zero
	}
	return d(s)
}

func openDefault(t *testing.T) ae.Driver {
	t.Helper()
	drv, err := ae.Open(Name, ae.Config{})
	if err != nil {
		t.Fatal(err)
	}
	return drv
}

// invoiceEntry is one made-up purchase invoice: expense and VAT on the debit
// side, the supplier on the credit side; every line carries the invoice.
func invoiceEntry(no, invNo, taxID string, date time.Time, net, vat string) ae.Entry {
	doc := date
	total := d(net).Add(d(vat)).StringFixed(2)
	src := ae.SourceRef{Kind: "invoice", ID: no, ETTN: fmt.Sprintf("00000000-0000-4000-8000-0000000000%s", no)}
	line := func(acc, desc string, dr, cr string) ae.Line {
		return ae.Line{Account: acc, Description: desc, Debit: d(dr), Credit: d(cr), DocNo: invNo, DocDate: &doc, TaxID: taxID, Source: src}
	}
	return ae.Entry{
		ID: "inv-" + no, No: no, Date: date, Type: ae.EntryMahsup, Description: "Alış faturası " + invNo, DocumentType: "Fatura",
		Lines: []ae.Line{
			line("770.01", "Kırtasiye", net, "0"),
			line("191.20", "KDV %20", vat, "0"),
			line("320.01.001", "Örnek Tedarikçi", "0", total),
		},
	}
}

func TestDefaultTemplateIsLucaLayout(t *testing.T) {
	info := openDefault(t).Info()
	if info.TemplateVer != DefaultTemplate || DefaultTemplate != "verified-1" || !info.Verified || info.FileTypes[0] != "xlsx" {
		t.Fatalf("info: %+v", info)
	}
}

// Header order, one fiş per invoice, VAT on its own row, every fiş balanced.
func TestLucaExportOneVoucherPerInvoice(t *testing.T) {
	b := ae.Batch{Period: "2026-10", Entries: []ae.Entry{
		invoiceEntry("1", "ABC2026000000001", "1234567890", day, "1000", "200"),
		invoiceEntry("2", "ABC2026000000002", "10000000146", day.AddDate(0, 0, 2), "250.50", "50.10"),
	}}
	res, w := run(t, openDefault(t), b)
	if len(res.Files) != 1 || res.Files[0].Name != "luca_fis_2026-10.xlsx" || res.Files[0].Entries != 2 {
		t.Fatalf("result: %+v", res)
	}
	for _, is := range res.Issues {
		if is.Code == ae.IssueTemplateUnverified {
			t.Fatalf("verified template warned: %+v", res.Issues)
		}
	}
	got := rows(t, w, "luca_fis_2026-10.xlsx")
	if fmt.Sprint(got[0]) != fmt.Sprint(lucaHeader) {
		t.Fatalf("header:\n got %v\nwant %v", got[0], lucaHeader)
	}
	if len(got) != 1+6 {
		t.Fatalf("rows: %d", len(got))
	}
	col := map[string]int{}
	for i, h := range lucaHeader {
		col[h] = i
	}
	at := func(r []string, h string) string {
		if i := col[h]; i < len(r) {
			return r[i]
		}
		return ""
	}
	type sums struct{ debit, credit decimal.Decimal }
	vouchers := map[string]*sums{}
	docs := map[string]map[string]bool{}
	vatRows := 0
	for _, r := range got[1:] {
		no := at(r, "Fiş No")
		if vouchers[no] == nil {
			vouchers[no], docs[no] = &sums{}, map[string]bool{}
		}
		vouchers[no].debit = vouchers[no].debit.Add(amt(at(r, "Borç")))
		vouchers[no].credit = vouchers[no].credit.Add(amt(at(r, "Alacak")))
		docs[no][at(r, "Evrak No")] = true
		if at(r, "Hesap Kodu") == "191.20" {
			vatRows++
			if at(r, "Alacak") != "" {
				t.Fatalf("VAT row on credit: %v", r)
			}
		}
		if at(r, "Fiş Açıklama") == "" || at(r, "Belge Türü") != "FT" || at(r, "Fiş Tarihi") == "" || at(r, "Evrak Tarihi") == "" {
			t.Fatalf("row: %v", r)
		}
	}
	if len(vouchers) != 2 || vatRows != 2 {
		t.Fatalf("vouchers %d, VAT rows %d", len(vouchers), vatRows)
	}
	for no, s := range vouchers {
		if !s.debit.Equal(s.credit) || s.debit.IsZero() {
			t.Fatalf("fiş %s not balanced: %s / %s", no, s.debit, s.credit)
		}
		if len(docs[no]) != 1 {
			t.Fatalf("fiş %s spans invoices: %v", no, docs[no])
		}
	}
	// Counterparty VKN / TCKN and the ETTN in the line description.
	first := got[1]
	if at(first, "TC/Vergi No") != "1234567890" || at(got[4], "TC/Vergi No") != "10000000146" {
		t.Fatalf("tax ids: %v / %v", first, got[4])
	}
	if want := "Kırtasiye ETTN:00000000-0000-4000-8000-00000000001"; at(first, "Detay Açıklama") != want {
		t.Fatalf("detail: %q", at(first, "Detay Açıklama"))
	}
}

// An unbalanced invoice entry blocks the file.
func TestLucaExportUnbalancedBlocks(t *testing.T) {
	e := invoiceEntry("1", "ABC2026000000001", "1234567890", day, "1000", "200")
	e.Lines[1].Debit = d("199")
	res, w := run(t, openDefault(t), ae.Batch{Entries: []ae.Entry{e}})
	if !ae.HasBlocker(res.Issues) || len(res.Files) != 0 || len(w.Names()) != 0 {
		t.Fatalf("result: %+v", res)
	}
}

// Foreign currency lines fill Para Birimi, Kur and Döviz Tutar.
func TestLucaExportForeignCurrency(t *testing.T) {
	rate, fx := d("35.5"), d("100")
	e := entry("9", day,
		ae.Line{Account: "120.01", Debit: d("3550"), Currency: "USD", ExchangeRate: &rate, ForeignAmount: &fx},
		cr("600.01", "3550"))
	_, w := run(t, openDefault(t), ae.Batch{Entries: []ae.Entry{e}})
	got := rows(t, w, "luca_fis.xlsx")
	r := got[1]
	if r[11] != "USD" || d(r[12]).Cmp(rate) != 0 || d(r[13]).Cmp(fx) != 0 {
		t.Fatalf("row: %v", r)
	}
}

// A sub-account with Turkish letters ("320.01.Ç001", as Luca writes it)
// goes to Luca exactly as it is: no transliteration, no dropped row.
func TestLucaExportTurkishLetterAccount(t *testing.T) {
	e := invoiceEntry("1", "ABC2026000000001", "1234567890", day, "1000", "200")
	e.Lines[2].Account = "320.01.Ç001"
	e.Lines[0].Account = "770.01.İ01"
	res, w := run(t, openDefault(t), ae.Batch{Period: "2026-10", Entries: []ae.Entry{e}})
	if len(res.Files) != 1 || res.Files[0].Entries != 1 {
		t.Fatalf("result: %+v", res)
	}
	got := rows(t, w, "luca_fis_2026-10.xlsx")
	col := -1
	for i, h := range got[0] {
		if h == "Hesap Kodu" {
			col = i
		}
	}
	var codes []string
	for _, r := range got[1:] {
		codes = append(codes, r[col])
	}
	if fmt.Sprint(codes) != "[770.01.İ01 191.20 320.01.Ç001]" {
		t.Fatalf("codes: %v", codes)
	}
}

// Luca's Şablon İndir layout cell by cell (#780: "tutarlar 0 geliyor"):
// every line's amount is a number cell on its own side, the other side is
// empty (not 0, as in the file Luca accepted), no formula, and no total row
// after the last fiş line.
func TestLucaExportAmountCells(t *testing.T) {
	b := ae.Batch{Period: "2026-10", Entries: []ae.Entry{
		invoiceEntry("1", "ABC2026000000001", "1234567890", day, "1234.56", "246.91"),
		invoiceEntry("2", "ABC2026000000002", "10000000146", day.AddDate(0, 0, 1), "1", "0.20"),
	}}
	_, w := run(t, openDefault(t), b)
	data, _ := w.File("luca_fis_2026-10.xlsx")
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if p, err := lucatest.Problems(data); err != nil || len(p) != 0 {
		t.Fatalf("layout: %v %v", err, p)
	}
	sheet := f.GetSheetList()[0]
	all, err := f.GetRows(sheet, excelize.Options{RawCellValue: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 1+6 {
		t.Fatalf("rows: %d (a total row?)", len(all))
	}
	want := [][2]string{ // Borç, Alacak per line
		{"1234.56", ""}, {"246.91", ""}, {"", "1481.47"},
		{"1", ""}, {"0.2", ""}, {"", "1.2"},
	}
	for i, w := range want {
		row := i + 2
		for j, col := range []string{"H", "I"} {
			ref := fmt.Sprintf("%s%d", col, row)
			v, _ := f.GetCellValue(sheet, ref, excelize.Options{RawCellValue: true})
			if v != w[j] {
				t.Fatalf("%s = %q, want %q", ref, v, w[j])
			}
			if fx, _ := f.GetCellFormula(sheet, ref); fx != "" {
				t.Fatalf("%s is a formula: %s", ref, fx)
			}
			if w[j] == "" {
				continue
			}
			if typ, _ := f.GetCellType(sheet, ref); typ == excelize.CellTypeSharedString || typ == excelize.CellTypeInlineString {
				t.Fatalf("%s is text, not a number", ref)
			}
			// Excel's built-in "0.00", the format of the file Luca accepted.
			id, _ := f.GetCellStyle(sheet, ref)
			if st, err := f.GetStyle(id); err != nil || st.NumFmt != 2 || st.CustomNumFmt != nil {
				t.Fatalf("%s number format: %+v %v", ref, st, err)
			}
		}
	}
}
