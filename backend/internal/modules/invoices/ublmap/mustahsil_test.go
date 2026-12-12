package ublmap

import (
	"context"
	"errors"
	"strings"
	"testing"

	ubltr "github.com/furkanmeclis/go-ubltr"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/model"
)

func TestMustahsilFixtureIsValidCreditNote(t *testing.T) {
	data := fixture(t, "e-mustahsil.xml")
	kind, err := ubltr.Detect(data)
	if err != nil || kind != ubltr.KindCreditNote {
		t.Fatalf("Detect = %s, %v; want CreditNote", kind, err)
	}
	if err := ubltr.ValidateXSD(context.Background(), data); err != nil {
		t.Fatalf("XSD: %v", err)
	}
	items, err := Extract("e-mustahsil.xml", data, DefaultLimits)
	if err != nil || len(items) != 1 || items[0].Kind != ubltr.KindCreditNote {
		t.Fatalf("Extract = %+v, %v", items, err)
	}
}

func TestMapMustahsil(t *testing.T) {
	r, err := MapMustahsilXML(fixture(t, "e-mustahsil.xml"), Options{OwnTaxID: ownVKN})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Warnings) != 0 {
		t.Fatalf("warnings: %v", codes(r.Warnings))
	}
	inv := r.Invoice
	if inv.DocumentClass != "mustahsil" || inv.Direction != model.DirectionIncoming || inv.Type != model.TypeAlis {
		t.Fatalf("class / direction / type = %s / %s / %s", inv.DocumentClass, inv.Direction, inv.Type)
	}
	if inv.TypeCodeRaw != MustahsilTypeCode || inv.ProfileRaw != MustahsilProfile || inv.Profile != nil {
		t.Fatalf("type code / profile = %s / %s / %v", inv.TypeCodeRaw, inv.ProfileRaw, inv.Profile)
	}
	if inv.InvoiceNumber != "MM12026000000001" || inv.Period != "2026-11" || inv.UUID != "3f2a6b1c-0d4e-4c5f-9a8b-7c6d5e4f3a21" {
		t.Fatalf("number / period / uuid = %s / %s / %s", inv.InvoiceNumber, inv.Period, inv.UUID)
	}
	// The producer is the counterparty, not the issuing taxpayer.
	if inv.Counterparty.IdentityNumber != "10000000146" || inv.Counterparty.Name != "Deneme Üretici" || inv.Counterparty.LegalType != "individual" {
		t.Fatalf("producer = %+v", inv.Counterparty)
	}
	a := inv.Amounts
	eq(t, "gross", a.TaxExclusiveAmount, "14000")
	eq(t, "tax inclusive", a.TaxInclusiveAmount, "14000")
	eq(t, "vat", a.TaxAmount, "0")
	eq(t, "stopaj", a.IncomeTaxWithholdingAmount, "280")
	eq(t, "net", a.PayableAmount, "13692")
	if inv.IncomeTaxWithholdingRate == nil || !inv.IncomeTaxWithholdingRate.Equal(d("2")) {
		t.Fatalf("stopaj rate = %v", inv.IncomeTaxWithholdingRate)
	}
	if len(inv.Items) != 2 {
		t.Fatalf("items = %d", len(inv.Items))
	}
	it := inv.Items[0]
	if it.Name != "Buğday" || it.UnitCode != "KGM" {
		t.Fatalf("line 1 = %+v", it)
	}
	eq(t, "line 1 quantity", it.Quantity, "1000")
	eq(t, "line 1 price", it.UnitPrice, "10")
	eq(t, "line 1 gross", it.TaxExclusiveAmount, "10000")
	eq(t, "line 1 stopaj", it.IncomeTaxWithholdingAmount, "200")
	if len(it.TaxBreakdowns) != 2 || it.TaxBreakdowns[1].TaxTypeCode != "8001" || it.TaxBreakdowns[1].TaxAmount != "20.00" {
		t.Fatalf("line 1 deductions = %+v", it.TaxBreakdowns)
	}
}

func TestMapMustahsilOwnSideAndKind(t *testing.T) {
	data := fixture(t, "e-mustahsil.xml")
	_, err := MapMustahsilXML(data, Options{OwnTaxID: "1111111111"})
	var pm *PartyMismatchError
	if !errors.As(err, &pm) {
		t.Fatalf("other taxpayer: err = %v, want PartyMismatchError", err)
	}
	other := strings.Replace(string(data), "MUSTAHSILMAKBUZ", "IADE", 1)
	if _, err := MapMustahsilXML([]byte(other), Options{OwnTaxID: ownVKN}); !errors.Is(err, ErrNotMustahsil) {
		t.Fatalf("plain credit note: err = %v, want ErrNotMustahsil", err)
	}
	if !IsMustahsil("", "EARSIVBELGE") || IsMustahsil("SATIS", "EARSIVBELGE") {
		t.Fatal("IsMustahsil")
	}
}

func TestMapMustahsilDeductionsFromLinesAndNetMismatch(t *testing.T) {
	data := string(fixture(t, "e-mustahsil.xml"))
	// No header TaxTotal: the lines' deductions are used.
	start := strings.Index(data, "  <cac:TaxTotal>\n    <cbc:TaxAmount currencyID=\"TRY\">308.00")
	end := strings.Index(data, "  <cac:LegalMonetaryTotal>")
	noHeader := data[:start] + data[end:]
	r, err := MapMustahsilXML([]byte(noHeader), Options{OwnTaxID: ownVKN})
	if err != nil {
		t.Fatal(err)
	}
	eq(t, "stopaj from lines", r.Invoice.Amounts.IncomeTaxWithholdingAmount, "280")
	if len(r.Warnings) != 0 {
		t.Fatalf("warnings: %v", codes(r.Warnings))
	}
	// A net that is not gross − deductions is flagged.
	bad := strings.Replace(data, ">13692.00<", ">13700.00<", 1)
	r, err = MapMustahsilXML([]byte(bad), Options{OwnTaxID: ownVKN})
	if err != nil {
		t.Fatal(err)
	}
	if got := codes(r.Warnings); len(got) != 1 || got[0] != model.WarnPayableMismatch {
		t.Fatalf("warnings = %v, want PAYABLE_MISMATCH", got)
	}
}
