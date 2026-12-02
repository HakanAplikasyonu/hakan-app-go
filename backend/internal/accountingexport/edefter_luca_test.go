package accountingexport

import (
	"errors"
	"testing"
)

// A kind without its own code takes the office's "Diğer" code; with
// neither the kind is reported before the file is written.
func TestLucaDocTypeOfficeDefault(t *testing.T) {
	codes := LucaDocTypes([]byte(`{"luca_document_type_codes":{"diger":"DG","z_raporu":"ZR"}}`))
	for doc, want := range map[string]string{"invoice_sales": "FT", "z_report": "ZR", "bank_transaction": "DG", "receipt": "DG", "": ""} {
		if got := LucaDocType(doc, codes); got != want {
			t.Errorf("LucaDocType(%q) = %q, want %q", doc, got, want)
		}
	}
	entries := []Entry{
		{No: "1", Type: EntryMahsup, DocumentType: "invoice_purchase"},
		{No: "2", Type: EntryMahsup, DocumentType: "bank_transaction"},
		{No: "3", Type: EntryMahsup, DocumentType: "z_report"},
		{No: "4", Type: EntryMahsup, DocumentType: "bank_transaction"},
		{No: "5", Type: EntryAcilis},
	}
	if miss := MissingLucaDocTypes(entries, codes); len(miss) != 0 {
		t.Fatalf("with Diğer: %+v", miss)
	}
	plain := LucaDocTypes(nil) // only FT / MK
	miss := MissingLucaDocTypes(entries, plain)
	if len(miss) != 2 || miss[0].Key != KindZReport.Key || miss[1].Key != KindBankSlip.Key {
		t.Fatalf("missing = %+v", miss)
	}
	var e *DocTypeMissingError
	if err := CheckLucaDocTypes(entries, plain, false); !errors.As(err, &e) || len(e.Kinds) != 2 {
		t.Fatalf("check = %v", err)
	}
	if err := CheckLucaDocTypes(entries, plain, true); err != nil {
		t.Fatalf("allowed: %v", err)
	}
	// e-Defter warning follows the same rule: the Diğer code fills it.
	if is := EDefterIssues(entries[1:2], codes); len(is) == 1 && is[0].Params["fields"] == "Belge Türü, Evrak No, Evrak Tarihi" {
		t.Fatalf("Diğer code not used: %+v", is)
	}
}

func TestFallbackDocNo(t *testing.T) {
	if got := FallbackDocNo("Z", "3f2a9c1b-0000-4000-8000-000000000001"); got != "Z-3F2A9C1B" {
		t.Fatalf("got %q", got)
	}
	if got := FallbackDocNo("MSF", "ab"); got != "MSF-AB" {
		t.Fatalf("short id: %q", got)
	}
	first, again := FallbackDocNo("FT", "x-1"), FallbackDocNo("FT", "x-1")
	if first != again || first != "FT-X1" {
		t.Fatalf("not stable: %q %q", first, again)
	}
}
