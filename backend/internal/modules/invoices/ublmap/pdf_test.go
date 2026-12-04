package ublmap

import (
	"archive/zip"
	"bytes"
	"errors"
	"os"
	"testing"

	ubltr "github.com/furkanmeclis/go-ubltr"
	"github.com/jung-kurt/gofpdf/v2"
)

func pdfFileWith(t *testing.T, files ...gofpdf.Attachment) []byte {
	t.Helper()
	p := gofpdf.New("P", "mm", "A4", "")
	p.SetAttachments(files)
	p.AddPage()
	p.SetFont("Helvetica", "", 12)
	p.Cell(0, 8, "Ornek fatura")
	var b bytes.Buffer
	if err := p.Output(&b); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func zipWith(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for name, c := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(c); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestExtractPDF(t *testing.T) {
	xml, err := os.ReadFile("../../../demo/ubl/selin-01-temel-alis.xml")
	if err != nil {
		t.Fatal(err)
	}
	other := []byte(`<?xml version="1.0"?><rsm:CrossIndustryInvoice xmlns:rsm="urn:x"/>`)
	withXML := pdfFileWith(t, gofpdf.Attachment{Content: other, Filename: "factur-x.xml"}, gofpdf.Attachment{Content: xml, Filename: "f.xml"})
	withZIP := pdfFileWith(t, gofpdf.Attachment{Content: zipWith(t, map[string][]byte{"f.xml": xml}), Filename: "f.zip"})
	plain := pdfFileWith(t)

	for name, data := range map[string][]byte{
		"xml": withXML, "zip": withZIP,
		"pdf and its own xml in one zip": zipWith(t, map[string][]byte{"a.pdf": withXML, "a.xml": xml, "b.pdf": plain}),
		"only pdfs in a zip":             zipWith(t, map[string][]byte{"a.pdf": withXML, "b.pdf": plain}),
	} {
		items, err := Extract("f.pdf", data, DefaultLimits)
		if err != nil || len(items) != 1 || items[0].Err != nil || items[0].Kind != ubltr.KindInvoice || !bytes.Equal(items[0].XML, xml) {
			t.Fatalf("%s: %v, %d items", name, err, len(items))
		}
	}
	for name, data := range map[string][]byte{"no attachment": plain, "broken": []byte("%PDF-1.7 broken"), "cut": withXML[:len(withXML)/2]} {
		if _, err := Extract("f.pdf", data, DefaultLimits); !errors.Is(err, ErrPDFWithoutUBL) || !errors.Is(err, ErrNotUBL) {
			t.Fatalf("%s: %v", name, err)
		}
	}
	small := DefaultLimits
	small.MaxFileBytes = 100
	if _, err := Extract("f.pdf", withXML, small); !errors.Is(err, ErrPDFWithoutUBL) {
		t.Fatalf("an attachment over the limit was read: %v", err)
	}
}

func TestReadDocument(t *testing.T) {
	xml, err := os.ReadFile("../../../demo/ubl/selin-01-temel-alis.xml")
	if err != nil {
		t.Fatal(err)
	}
	inv, buyer, err := ReadDocument(xml)
	if err != nil || inv.Counterparty.TaxNumber != "9000000017" || buyer.IdentityNumber != "10000000146" || inv.InvoiceNumber != "ATL2026000000108" {
		t.Fatalf("%v %+v %+v", err, inv.Counterparty, buyer)
	}
	if _, _, err := ReadDocument([]byte("<x/>")); err == nil {
		t.Fatal("not an invoice")
	}
}
