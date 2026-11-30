package extract

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jung-kurt/gofpdf/v2"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/ai/provider"
)

// textPDF builds a one-page PDF with a text layer (uydurma fatura).
func textPDF(t *testing.T, lines ...string) []byte {
	t.Helper()
	p := gofpdf.New("P", "mm", "A4", "")
	p.AddPage()
	p.SetFont("Helvetica", "", 12)
	for _, l := range lines {
		p.Cell(0, 8, l)
		p.Ln(8)
	}
	var b bytes.Buffer
	if err := p.Output(&b); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

const invoiceAnswer = `{"kind":"purchase_invoice","kind_confidence":0.9,"fields":{"date":{"value":"12.11.2026","confidence":0.95},"vendor_name":{"value":"ORNEK KIRTASIYE LTD","confidence":0.9},"receipt_number":{"value":"ABC2026000000123","confidence":0.9},"total_amount":{"value":"1200,00","confidence":0.95},"tax_amount":{"value":"200,00","confidence":0.95},"vat_20_total":{"value":"1200,00","confidence":0.9},"vat_20_tax":{"value":"200,00","confidence":0.9}}}`

// #780 madde 11: PDF alış faturası metin katmanından okunur; görsel
// gönderilmez, metin maskeleyiciden geçer.
func TestReadPDFUsesTextLayer(t *testing.T) {
	data := textPDF(t, "ORNEK KIRTASIYE LTD", "FATURA NO ABC2026000000123", "TARIH 12.11.2026", "GENEL TOPLAM 1.200,00")
	ai := &fakeAI{answers: []string{"oops", invoiceAnswer}}
	r, err := New(ai).Read(context.Background(), Request{OrganizationID: 1, TaxpayerID: 2, MediaType: MediaPDF, Image: data, KindHint: KindPurchaseInvoice})
	if err != nil {
		t.Fatal(err)
	}
	if len(ai.calls) != 2 {
		t.Fatalf("calls %d (no transcript stage, one retry)", len(ai.calls))
	}
	for i, c := range ai.calls {
		if c.Purpose != PurposeFields || c.Masker == nil || c.Masker != ai.calls[0].Masker {
			t.Fatalf("call %d purpose %s masker %v", i, c.Purpose, c.Masker)
		}
		for _, b := range c.Messages[0].Content {
			if b.Type != provider.BlockText {
				t.Fatalf("call %d sends a %s block", i, b.Type)
			}
		}
		if !strings.Contains(c.Messages[0].Content[0].Text, "FATURA NO ABC2026000000123") {
			t.Fatalf("call %d lacks the PDF text: %q", i, c.Messages[0].Content[0].Text)
		}
	}
	if r.Kind != KindPurchaseInvoice || r.Get(FieldReceiptNumber) != "ABC2026000000123" || len(r.VatLines()) != 1 || !strings.Contains(r.OCRText, "GENEL TOPLAM") {
		t.Fatalf("result %+v", r)
	}
}

func TestReadScannedPDFIsUnreadable(t *testing.T) {
	ai := &fakeAI{answers: []string{invoiceAnswer}}
	_, err := New(ai).Read(context.Background(), Request{MediaType: MediaPDF, Image: textPDF(t)})
	if !errors.Is(err, ErrScannedPDF) || len(ai.calls) != 0 {
		t.Fatalf("err %v calls %d", err, len(ai.calls))
	}
	if _, err := DocumentText([]byte("not a pdf")); err == nil {
		t.Fatal("not a pdf accepted")
	}
}

func TestPurchaseInvoiceIsExpenseLike(t *testing.T) {
	for _, k := range []string{KindExpense, KindFuel, KindPurchaseInvoice} {
		if !ExpenseLike(k) {
			t.Errorf("%s", k)
		}
	}
	if ExpenseLike(KindZReport) || ExpenseLike(KindOther) {
		t.Fatal("z report / other are not expenses")
	}
	if FieldChecks(KindPurchaseInvoice, Facts{VendorTaxID: "123"}) == nil {
		t.Fatal("purchase invoice fields are checked")
	}
}
