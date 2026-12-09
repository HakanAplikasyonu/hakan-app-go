package extract

import (
	"bytes"
	"context"
	"image/png"
	"os"
	"os/exec"
	"testing"

	"github.com/jung-kurt/gofpdf/v2"
	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
)

// pdfWith builds a PDF with a text layer and, when given, an attached file
// and a QR code (invented invoices only).
func pdfWith(t *testing.T, text string, attached []byte, code string) []byte {
	t.Helper()
	p := gofpdf.New("P", "mm", "A4", "")
	if attached != nil {
		p.SetAttachments([]gofpdf.Attachment{
			{Content: []byte("not an invoice"), Filename: "not.txt"},
			{Content: attached, Filename: "fatura.xml"},
		})
	}
	p.AddPage()
	p.SetFont("Helvetica", "", 12)
	p.Cell(0, 8, text)
	if code != "" {
		p.RegisterImageOptionsReader("code", gofpdf.ImageOptions{ImageType: "PNG"}, bytes.NewReader(qrPNG(t, code)))
		p.ImageOptions("code", 150, 10, 45, 45, false, gofpdf.ImageOptions{}, 0, "")
	}
	var b bytes.Buffer
	if err := p.Output(&b); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func qrPNG(t *testing.T, code string) []byte {
	t.Helper()
	m, err := qrcode.NewQRCodeWriter().Encode(code, gozxing.BarcodeFormat_QR_CODE, 500, 500, nil)
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	if err := png.Encode(&b, m); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func demoUBL(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("../../../demo/ubl/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func wantFields(t *testing.T, r Result, want map[string]string) {
	t.Helper()
	for f, v := range want {
		if r.Get(f) != v {
			t.Errorf("%s = %q, want %q", f, r.Get(f), v)
		}
	}
}

// #963: a PDF with its UBL attached is read from the UBL; the model is not
// asked, so nothing leaves the server (and no AI is needed).
func TestReadPDFWithEmbeddedUBL(t *testing.T) {
	data := pdfWith(t, "baska bir tutar 999,99", demoUBL(t, "selin-01-temel-alis.xml"), "")
	ai := &fakeAI{answers: []string{invoiceAnswer}}
	for name, e := range map[string]*Extractor{"ai": New(ai), "no ai": New(nil)} {
		r, err := e.Read(context.Background(), Request{MediaType: MediaPDF, Image: data})
		if err != nil || len(ai.calls) != 0 {
			t.Fatalf("%s: %v calls %d", name, err, len(ai.calls))
		}
		wantFields(t, r, map[string]string{
			FieldDate: "2026-10-01", FieldReceiptNumber: "ATL2026000000108", FieldVendorTaxNumber: "9000000017",
			FieldVendorName: "Atlas Gıda Ticaret A.Ş.", FieldBuyerTaxNumber: "10000000146",
			FieldTotal: "492.00", FieldTax: "72.00", FieldTaxRate: "",
			"vat_20_total": "360.00", "vat_20_tax": "60.00", "vat_10_total": "132.00", "vat_10_tax": "12.00",
			FieldDocumentKind: DocKindEFatura, FieldETTN: "61b95df5-24df-5952-ab4c-625ddff1b3d1",
		})
		if r.Kind != KindPurchaseInvoice || r.Model != ModelUBL || r.MinConfidence() != 1 {
			t.Fatalf("%s: %+v", name, r)
		}
		if c := Validate(r.Kind, AmountsOf(r.Fields)); len(c) != 0 {
			t.Fatalf("%s: checks %+v", name, c)
		}
	}
}

// The draft's amounts are TRY: those of an invoice in another currency are
// left to the office.
func TestEmbeddedUBLInForeignCurrencyHasNoAmounts(t *testing.T) {
	r, err := New(nil).Read(context.Background(), Request{MediaType: MediaPDF, Image: pdfWith(t, "x", demoUBL(t, "atlas-06-doviz-usd.xml"), "")})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range amountFields {
		if _, ok := r.Fields[f]; ok {
			t.Errorf("%s kept", f)
		}
	}
	if r.Get(FieldVendorTaxNumber) != "9000000017" {
		t.Fatalf("%+v", r.Fields)
	}
}

const qrText = `{"vkntckn":"1234567890","avkntckn":"9000000017","senaryo":"EARSIVFATURA","tip":"SATIS","tarih":"2026-11-12","no":"ABC2026000000128","ettn":"f47ac10b-58cc-4372-a567-0e02b2c3d479","parabirimi":"TRY","kdvmatrah(10)":"1000.00","hesaplanankdv(10)":"100.00","vergidahil":"1100.00","odenecek":"1100.00"}`

// The code's values replace what the model misread (number, total, rate);
// the seller's name still comes from the model.
func TestReadPhotoWithGIBCode(t *testing.T) {
	ai := &fakeAI{answers: []string{"döküm", invoiceAnswer}}
	r, err := New(ai).Read(context.Background(), Request{MediaType: "image/png", Image: qrPNG(t, qrText)})
	if err != nil || len(ai.calls) != 2 {
		t.Fatalf("%v calls %d", err, len(ai.calls))
	}
	wantFields(t, r, map[string]string{
		FieldReceiptNumber: "ABC2026000000128", FieldTotal: "1100.00", FieldTax: "100.00", FieldTaxRate: "10",
		FieldVendorTaxNumber: "1234567890", FieldVendorName: "ORNEK KIRTASIYE LTD", "vat_10_total": "1100.00", "vat_20_total": "",
		// "senaryo":"EARSIVFATURA" and the code's ETTN.
		FieldDocumentKind: DocKindEArsiv, FieldETTN: "f47ac10b-58cc-4372-a567-0e02b2c3d479", FieldBuyerTaxNumber: "9000000017",
	})
	if r.Kind != KindPurchaseInvoice || r.Model != "claude-x" || len(r.VatLines()) != 1 {
		t.Fatalf("%+v", r)
	}
}

// Without the model (not configured, or the read failed) the code is the
// read: the office only adds the seller's name.
func TestReadCodeWithoutAI(t *testing.T) {
	for name, e := range map[string]*Extractor{"none": New(nil), "invalid answers": New(&fakeAI{answers: []string{"oops"}})} {
		r, err := e.Read(context.Background(), Request{MediaType: "image/png", Image: qrPNG(t, qrText), KindHint: KindFuel})
		if err != nil || r.Model != ModelQR || r.Kind != KindFuel || r.Get(FieldTotal) != "1100.00" {
			t.Fatalf("%s: %v %+v", name, err, r)
		}
		if got := ReviewFields(r.Kind, r.Fields, map[string]string{}); len(got) != 1 || got[0] != FieldVendorName {
			t.Fatalf("%s: review %v", name, got)
		}
	}
}

// A Z report is never read from a code, a plain photo reads as before.
func TestReadWithoutCodeIsUnchanged(t *testing.T) {
	if m := readMachine(context.Background(), Request{MediaType: "image/png", Image: qrPNG(t, qrText), KindHint: KindZReport}); m != nil {
		t.Fatalf("z report %+v", m)
	}
	if m := readMachine(context.Background(), Request{MediaType: "image/png", Image: qrPNG(t, "https://example.com")}); m != nil {
		t.Fatalf("other code %+v", m)
	}
}

// A scanned PDF without a text layer is readable when it has the code.
func TestReadScannedPDFWithCode(t *testing.T) {
	if _, err := exec.LookPath("pdftoppm"); err != nil {
		t.Skip("pdftoppm is not installed")
	}
	ai := &fakeAI{answers: []string{invoiceAnswer}}
	r, err := New(ai).Read(context.Background(), Request{MediaType: MediaPDF, Image: pdfWith(t, "", nil, qrText)})
	if err != nil || len(ai.calls) != 0 || r.Model != ModelQR || r.Get(FieldReceiptNumber) != "ABC2026000000128" {
		t.Fatalf("%v calls %d %+v", err, len(ai.calls), r)
	}
}

func TestForeignCodeDropsModelAmounts(t *testing.T) {
	r, err := Parse(invoiceAnswer)
	if err != nil {
		t.Fatal(err)
	}
	out := (&machineRead{foreign: true, fields: map[string]Value{}}).over(r)
	if out.Get(FieldTotal) != "" || len(out.VatLines()) != 0 || out.Get(FieldVendorName) == "" {
		t.Fatalf("%+v", out.Fields)
	}
	if r.Get(FieldTotal) != "1200.00" {
		t.Fatal("the model's read was changed in place")
	}
}
