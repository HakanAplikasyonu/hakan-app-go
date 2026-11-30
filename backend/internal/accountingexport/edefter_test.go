package accountingexport

import (
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

// #780: Luca'ya giden fişin Belge Türü ofisin Luca kodudur; Evrak No,
// Evrak Tarihi ya da kodu eksik fiş uyarı alır.
func TestEDefterDocTypes(t *testing.T) {
	codes := LucaDocTypes([]byte(`{"luca_document_type_codes":{"dekont":"DK","makbuz":""}}`))
	if codes["fatura"] != "FT" || codes["dekont"] != "DK" || codes["makbuz"] != "" {
		t.Fatalf("codes %v", codes)
	}
	if LucaDocType("invoice_sales", codes) != "FT" || LucaDocType("bank_transaction", codes) != "DK" ||
		LucaDocType("z_report", codes) != "" || LucaDocType("", codes) != "" {
		t.Fatal("mapping")
	}
	if BankDocNo(" 123 ", 9) != "123" || BankDocNo("", 9) != "BNK-9" {
		t.Fatal("bank doc no")
	}
	day := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	line := func(no string, date *time.Time) Line {
		return Line{Account: "100", Debit: decimal.NewFromInt(1), DocNo: no, DocDate: date}
	}
	entries := []Entry{
		{No: "1", Type: EntryMahsup, DocumentType: "invoice_purchase", Lines: []Line{line("A1", &day)}},
		{No: "2", Type: EntryMahsup, DocumentType: "z_report", Lines: []Line{line("Z1", &day)}},
		{No: "3", Type: EntryMahsup, DocumentType: "bank_transaction", Lines: []Line{line("", nil)}},
		{No: "4", Type: EntryMahsup, Lines: []Line{line("", nil)}}, // belgesiz fiş
		{No: "5", Type: EntryAcilis, Lines: []Line{line("", nil)}},
	}
	is := EDefterIssues(entries, codes)
	if len(is) != 2 || is[0].EntryNo != "2" || is[0].Params["fields"] != "Belge Türü" ||
		is[1].EntryNo != "3" || is[1].Params["fields"] != "Evrak No, Evrak Tarihi" || is[0].Severity != SeverityWarning {
		t.Fatalf("issues %+v", is)
	}
}

// #780: belgesiz KDV tahakkuk fişi "KDV tahakkuku" türü, KDV-<ay> evrak no
// ve fiş tarihi alır; başka hesap içeren fişe dokunulmaz.
func TestFillVATAccrual(t *testing.T) {
	day := time.Date(2026, 10, 31, 0, 0, 0, 0, time.UTC)
	one := decimal.NewFromInt(100)
	e := Entry{No: "1", Type: EntryMahsup, Date: day, Lines: []Line{
		{Account: "391.01", Debit: one}, {Account: "191.20", Credit: decimal.NewFromInt(60)}, {Account: "360", Credit: decimal.NewFromInt(40)},
	}}
	FillVATAccrual(&e)
	if e.DocumentType != VATAccrualType || e.Lines[0].DocNo != "KDV-2026-10" || e.Lines[2].DocDate == nil {
		t.Fatalf("entry %+v", e)
	}
	codes := LucaDocTypes([]byte(`{"luca_document_type_codes":{"kdv_tahakkuku":"KT"}}`))
	if LucaDocType(e.DocumentType, codes) != "KT" || len(EDefterIssues([]Entry{e}, codes)) != 0 {
		t.Fatal("code / issues")
	}
	other := Entry{No: "2", Type: EntryMahsup, Date: day, Lines: []Line{{Account: "391", Debit: one}, {Account: "100", Credit: one}}}
	FillVATAccrual(&other)
	if other.DocumentType != "" || other.Lines[0].DocNo != "" {
		t.Fatalf("other %+v", other)
	}
}
