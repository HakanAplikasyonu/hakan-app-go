package extract

import "testing"

func TestProfileKind(t *testing.T) {
	cases := map[string]string{
		"": "", "EARSIVFATURA": DocKindEArsiv, " earsivfatura ": DocKindEArsiv,
		"TEMELFATURA": DocKindEFatura, "TICARIFATURA": DocKindEFatura, "IHRACAT": DocKindEFatura, "KAMU": DocKindEFatura,
	}
	for in, want := range cases {
		if got := ProfileKind(in); got != want {
			t.Errorf("ProfileKind(%q) = %q, want %q", in, got, want)
		}
	}
}

// The model's classification is normalized; an unknown answer is invalid.
func TestParseDocumentKind(t *testing.T) {
	cases := map[string]string{
		"e_fatura": DocKindEFatura, "e-Fatura": DocKindEFatura, "E-ARŞİV FATURA": DocKindEArsiv, "e_arsiv": DocKindEArsiv,
		"invoice": DocKindInvoice, "receipt": DocKindReceipt, "irsaliye": "",
	}
	for raw, want := range cases {
		r, err := Parse(`{"kind":"purchase_invoice","fields":{"document_kind":{"value":"` + raw + `","confidence":0.4},"ettn":{"value":"F47AC10B-58CC-4372-A567-0E02B2C3D479","confidence":0.4},"total_amount":{"value":"10,00","confidence":0.9}}}`)
		if err != nil {
			t.Fatal(err)
		}
		if got := r.Get(FieldDocumentKind); got != want {
			t.Errorf("%q: kind %q, want %q", raw, got, want)
		}
		if r.Get(FieldETTN) != "f47ac10b-58cc-4372-a567-0e02b2c3d479" {
			t.Errorf("ettn %q", r.Get(FieldETTN))
		}
		// A low-confidence classification does not lower the read's confidence.
		if r.MinConfidence() != 0.9 {
			t.Errorf("min confidence %v", r.MinConfidence())
		}
	}
	// A Z report carries no document kind.
	r, _ := Parse(`{"kind":"z_report","fields":{"document_kind":{"value":"e_fatura","confidence":1}}}`)
	if r.Get(FieldDocumentKind) != "" || r.DocumentKind() != "" {
		t.Fatalf("z report %+v", r.Fields)
	}
}

func TestDocumentKindFallback(t *testing.T) {
	if k := (Result{Kind: KindPurchaseInvoice}).DocumentKind(); k != DocKindInvoice {
		t.Errorf("purchase invoice: %q", k)
	}
	if k := (Result{Kind: KindFuel}).DocumentKind(); k != DocKindReceipt {
		t.Errorf("fuel: %q", k)
	}
	stored := map[string]Value{FieldDocumentKind: {Value: DocKindEArsiv, Valid: true}}
	if k := StoredDocumentKind(stored, "okc_receipt"); k != DocKindEArsiv {
		t.Errorf("stored: %q", k)
	}
	if k := StoredDocumentKind(nil, "purchase_invoice"); k != DocKindInvoice {
		t.Errorf("receipt type: %q", k)
	}
	if k := StoredDocumentKind(nil, "bank_fee"); k != "" {
		t.Errorf("other: %q", k)
	}
	if !IsInvoiceKind(DocKindEArsiv) || IsInvoiceKind(DocKindReceipt) || IsInvoiceKind("") {
		t.Error("IsInvoiceKind")
	}
}
