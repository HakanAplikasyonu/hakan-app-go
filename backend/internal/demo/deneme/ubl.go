package deneme

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"strings"

	"github.com/shopspring/decimal"
)

// UBL-TR 1.2 namespaces (the layout of internal/demo/ubl, which stays XSD
// and Schematron valid).
const (
	nsInvoice = "urn:oasis:names:specification:ubl:schema:xsd:Invoice-2"
	nsCAC     = "urn:oasis:names:specification:ubl:schema:xsd:CommonAggregateComponents-2"
	nsCBC     = "urn:oasis:names:specification:ubl:schema:xsd:CommonBasicComponents-2"
	nsEXT     = "urn:oasis:names:specification:ubl:schema:xsd:CommonExtensionComponents-2"
)

type xw struct{ b bytes.Buffer }

func (w *xw) open(tag string) { w.b.WriteString("<" + tag + ">") }

func (w *xw) close(tag string) { w.b.WriteString("</" + tag + ">") }

// el writes <tag attrs>text</tag> with the text escaped.
func (w *xw) el(tag, attrs, text string) {
	w.b.WriteString("<" + tag)
	if attrs != "" {
		w.b.WriteString(" " + attrs)
	}
	w.b.WriteString(">")
	_ = xml.EscapeText(&w.b, []byte(text))
	w.b.WriteString("</" + tag + ">")
}

func amt(d decimal.Decimal) string { return d.StringFixed(2) }

const try = `currencyID="TRY"`

// UBL renders inv as a UBL-TR invoice with own as its taxpayer's side.
func UBL(inv Invoice, own Party) []byte {
	w := &xw{}
	w.b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	w.b.WriteString(`<Invoice xmlns="` + nsInvoice + `" xmlns:cac="` + nsCAC + `" xmlns:cbc="` + nsCBC + `" xmlns:ext="` + nsEXT + `">`)
	w.b.WriteString(`<ext:UBLExtensions><ext:UBLExtension><ext:ExtensionContent><UBLTR xmlns="urn:ubltr:extension"/></ext:ExtensionContent></ext:UBLExtension></ext:UBLExtensions>`)
	w.el("cbc:UBLVersionID", "", "2.1")
	w.el("cbc:CustomizationID", "", "TR1.2")
	w.el("cbc:ProfileID", "", inv.Profile)
	w.el("cbc:ID", "", inv.Number)
	w.el("cbc:CopyIndicator", "", "false")
	w.el("cbc:UUID", "", inv.UUID)
	w.el("cbc:IssueDate", "", inv.Date.Format("2006-01-02"))
	w.el("cbc:IssueTime", "", inv.Time)
	w.el("cbc:InvoiceTypeCode", "", "SATIS")
	w.el("cbc:Note", "", "Deneme veri paketi: gerçek bir belge değildir.")
	w.el("cbc:DocumentCurrencyCode", "", "TRY")
	w.el("cbc:LineCountNumeric", "", fmt.Sprint(len(inv.Lines)))

	supplier, customer := own, inv.Counter
	if !inv.Sales {
		supplier, customer = inv.Counter, own
	}
	w.open("cac:Signature")
	w.el("cbc:ID", `schemeID="VKN_TCKN"`, supplier.VKN)
	w.open("cac:SignatoryParty")
	partyBody(w, supplier)
	w.close("cac:SignatoryParty")
	w.b.WriteString(`<cac:DigitalSignatureAttachment><cac:ExternalReference><cbc:URI>#Signature</cbc:URI></cac:ExternalReference></cac:DigitalSignatureAttachment>`)
	w.close("cac:Signature")
	w.open("cac:AccountingSupplierParty")
	party(w, supplier)
	w.close("cac:AccountingSupplierParty")
	w.open("cac:AccountingCustomerParty")
	party(w, customer)
	w.close("cac:AccountingCustomerParty")

	// Header VAT: one subtotal per rate, the sum of the lines' VAT.
	w.open("cac:TaxTotal")
	w.el("cbc:TaxAmount", try, amt(inv.VAT))
	for _, r := range inv.Rates() {
		var base, vat decimal.Decimal
		for _, l := range inv.Lines {
			if l.Rate == r {
				base, vat = base.Add(l.Base), vat.Add(l.VAT)
			}
		}
		taxSubtotal(w, base, vat, r)
	}
	w.close("cac:TaxTotal")
	w.open("cac:LegalMonetaryTotal")
	w.el("cbc:LineExtensionAmount", try, amt(inv.Base))
	w.el("cbc:TaxExclusiveAmount", try, amt(inv.Base))
	w.el("cbc:TaxInclusiveAmount", try, amt(inv.Total))
	w.el("cbc:PayableAmount", try, amt(inv.Total))
	w.close("cac:LegalMonetaryTotal")
	for i, l := range inv.Lines {
		w.open("cac:InvoiceLine")
		w.el("cbc:ID", "", fmt.Sprint(i+1))
		w.el("cbc:InvoicedQuantity", `unitCode="`+l.Unit+`"`, fmt.Sprint(l.Qty))
		w.el("cbc:LineExtensionAmount", try, amt(l.Base))
		w.open("cac:TaxTotal")
		w.el("cbc:TaxAmount", try, amt(l.VAT))
		taxSubtotal(w, l.Base, l.VAT, l.Rate)
		w.close("cac:TaxTotal")
		w.open("cac:Item")
		w.el("cbc:Name", "", l.Name)
		w.close("cac:Item")
		w.open("cac:Price")
		w.el("cbc:PriceAmount", try, amt(l.Price))
		w.close("cac:Price")
		w.close("cac:InvoiceLine")
	}
	w.b.WriteString("</Invoice>\n")
	return w.b.Bytes()
}

func taxSubtotal(w *xw, base, vat decimal.Decimal, rate int) {
	w.open("cac:TaxSubtotal")
	w.el("cbc:TaxableAmount", try, amt(base))
	w.el("cbc:TaxAmount", try, amt(vat))
	w.el("cbc:Percent", "", fmt.Sprint(rate))
	w.b.WriteString(`<cac:TaxCategory><cac:TaxScheme><cbc:Name>KDV</cbc:Name><cbc:TaxTypeCode>0015</cbc:TaxTypeCode></cac:TaxScheme></cac:TaxCategory>`)
	w.close("cac:TaxSubtotal")
}

func party(w *xw, p Party) {
	w.open("cac:Party")
	partyBody(w, p)
	w.close("cac:Party")
}

func partyBody(w *xw, p Party) {
	w.open("cac:PartyIdentification")
	w.el("cbc:ID", `schemeID="VKN"`, p.VKN)
	w.close("cac:PartyIdentification")
	w.open("cac:PartyName")
	w.el("cbc:Name", "", p.Name)
	w.close("cac:PartyName")
	w.open("cac:PostalAddress")
	w.el("cbc:StreetName", "", p.Street)
	w.el("cbc:BuildingNumber", "", p.Building)
	w.el("cbc:CitySubdivisionName", "", p.District)
	w.el("cbc:CityName", "", p.City)
	w.el("cbc:PostalZone", "", p.PostalZone)
	w.b.WriteString(`<cac:Country><cbc:IdentificationCode>TR</cbc:IdentificationCode><cbc:Name>Türkiye</cbc:Name></cac:Country>`)
	w.close("cac:PostalAddress")
	w.open("cac:PartyTaxScheme")
	w.open("cac:TaxScheme")
	w.el("cbc:Name", "", strings.TrimSpace(p.TaxOffice))
	w.close("cac:TaxScheme")
	w.close("cac:PartyTaxScheme")
}
