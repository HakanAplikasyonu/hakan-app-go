package extract

import (
	"context"

	ubltr "github.com/furkanmeclis/go-ubltr"
	"github.com/shopspring/decimal"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/model"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/ublmap"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/gibqr"
)

// Machine-readable data on an invoice (#963), read on the server before the
// model is asked. The order of trust is UBL > GİB QR code > model:
//
//   - A PDF with its UBL attached is read from the UBL alone; the model is
//     not called and nothing leaves the server.
//   - The GİB QR code of a PDF or photo holds the header and the VAT lines.
//     The model still reads what the code does not have (the seller's name,
//     a plate), and the code's values replace the model's.
//
// What is sent to the model and how it is masked does not change.

// Models stored with a read that did not use the AI.
const (
	ModelUBL = "embedded_ubl"
	ModelQR  = "gib_qr"
)

// amountFields are the fields a document in another currency must not fill:
// the draft's amounts are TRY.
var amountFields = append([]string{FieldTotal, FieldTax, FieldTaxRate}, VatFields...)

// machineRead is what the document itself says.
type machineRead struct {
	fields map[string]Value
	// complete: no need to ask the model (the UBL).
	complete bool
	// foreign: the document is not in TRY.
	foreign bool
	model   string
}

// readMachine looks for an embedded UBL, then for the GİB QR code; nil when
// the document has neither. A Z report has none of them.
func readMachine(ctx context.Context, req Request) *machineRead {
	if req.KindHint == KindZReport {
		return nil
	}
	if req.MediaType == MediaPDF {
		if m := fromUBL(req.Image); m != nil {
			return m
		}
		if inv, ok := gibqr.FromPDF(ctx, req.Image); ok {
			return fromQR(inv)
		}
		return nil
	}
	if inv, ok := gibqr.FromImageBytes(ctx, req.Image); ok {
		return fromQR(inv)
	}
	return nil
}

func fromUBL(data []byte) *machineRead {
	items, err := ublmap.Extract("", data, ublmap.DefaultLimits)
	if err != nil {
		return nil
	}
	for _, it := range items {
		if it.Err != nil || it.Kind != ubltr.KindInvoice {
			continue
		}
		inv, buyer, err := ublmap.ReadDocument(it.XML)
		if err != nil {
			continue
		}
		m := &machineRead{fields: map[string]Value{}, complete: true, model: ModelUBL, foreign: inv.Currency != "" && inv.Currency != "TRY"}
		m.set(FieldDate, inv.IssueDate.Format("2006-01-02"))
		m.set(FieldReceiptNumber, inv.InvoiceNumber)
		m.set(FieldVendorTaxNumber, partyID(inv.Counterparty))
		m.set(FieldVendorName, partyName(inv.Counterparty))
		m.set(FieldBuyerTaxNumber, partyID(buyer))
		m.set(FieldBuyerName, partyName(buyer))
		// e-Fatura or e-Arşiv by the ProfileID; the ETTN for the duplicate
		// check against the integrator's invoices.
		if inv.Profile != nil {
			m.set(FieldDocumentKind, ProfileKind(*inv.Profile))
		} else {
			m.set(FieldDocumentKind, ProfileKind(inv.ProfileRaw))
		}
		m.set(FieldETTN, inv.UUID)
		if !m.foreign {
			m.amount(FieldTotal, inv.Amounts.PayableAmount)
			m.amount(FieldTax, inv.Amounts.TaxAmount)
			lines := map[string]*ZVat{}
			for _, s := range inv.TaxSummaries {
				k := s.TaxRate.String()
				if lines[k] == nil {
					lines[k] = &ZVat{Rate: s.TaxRate}
				}
				lines[k].Total = lines[k].Total.Add(s.Base).Add(s.VAT)
				lines[k].Tax = lines[k].Tax.Add(s.VAT)
			}
			for _, l := range lines {
				m.rate(l.Rate, &l.Total, &l.Tax, len(lines) == 1)
			}
		}
		return m
	}
	return nil
}

func fromQR(inv gibqr.Invoice) *machineRead {
	m := &machineRead{fields: map[string]Value{}, model: ModelQR, foreign: inv.Currency != "" && inv.Currency != "TRY"}
	m.set(FieldDate, inv.Date.Format("2006-01-02"))
	m.set(FieldReceiptNumber, inv.Number)
	m.set(FieldVendorTaxNumber, inv.SellerTaxID)
	m.set(FieldBuyerTaxNumber, inv.BuyerTaxID)
	m.set(FieldDocumentKind, ProfileKind(inv.Scenario))
	m.set(FieldETTN, inv.ETTN)
	if m.foreign {
		return m
	}
	switch {
	case inv.Payable != nil:
		m.amount(FieldTotal, *inv.Payable)
	case inv.TaxInclusive != nil:
		m.amount(FieldTotal, *inv.TaxInclusive)
	}
	if vat, ok := inv.VATTotal(); ok {
		m.amount(FieldTax, vat)
	}
	for _, r := range inv.Rates {
		var total *decimal.Decimal
		if r.Base != nil && r.VAT != nil {
			t := r.Base.Add(*r.VAT)
			total = &t
		}
		m.rate(r.Rate, total, r.VAT, len(inv.Rates) == 1)
	}
	return m
}

func (m *machineRead) set(field, v string) {
	if v == "" {
		return
	}
	if n, ok := Normalize(field, v); ok {
		m.fields[field] = Value{Raw: v, Value: n, Confidence: 1, Valid: true}
	}
}

func (m *machineRead) amount(field string, d decimal.Decimal) {
	v := d.Abs().StringFixed(2)
	m.fields[field] = Value{Raw: v, Value: v, Confidence: 1, Valid: true}
}

// rate sets one VAT line; only: it is the document's single rate.
func (m *machineRead) rate(rate decimal.Decimal, total, tax *decimal.Decimal, only bool) {
	key := "vat_" + rate.String()
	if _, _, known := VatField(key + "_total"); !known {
		return
	}
	if total != nil {
		m.amount(key+"_total", *total)
	}
	if tax != nil {
		m.amount(key+"_tax", *tax)
	}
	if only {
		m.set(FieldTaxRate, rate.String())
	}
}

// result is the read without the model.
func (m *machineRead) result(hint string) Result {
	r := Result{Kind: KindPurchaseInvoice, KindConfidence: 1, Fields: m.fields, Model: m.model}
	if hint == KindFuel {
		r.Kind = KindFuel
	}
	return r
}

// over puts the document's own values over a model read. The model's VAT
// lines are dropped when the document has its own, and its amounts when the
// document is in another currency (the office enters the TRY amounts).
func (m *machineRead) over(r Result) Result {
	if r.Kind != KindFuel {
		r.Kind = KindPurchaseInvoice
	}
	r.KindConfidence = 1
	drop := []string{}
	switch {
	case m.foreign:
		drop = amountFields
	case m.hasRates():
		drop = append(append(drop, VatFields...), FieldTaxRate)
	}
	fields := make(map[string]Value, len(r.Fields)+len(m.fields))
	for f, v := range r.Fields {
		fields[f] = v
	}
	for _, f := range drop {
		delete(fields, f)
	}
	for f, v := range m.fields {
		fields[f] = v
	}
	r.Fields = fields
	return r
}

func (m *machineRead) hasRates() bool {
	for _, f := range VatFields {
		if _, ok := m.fields[f]; ok {
			return true
		}
	}
	return false
}

func partyID(p model.Party) string {
	if p.TaxNumber != "" {
		return p.TaxNumber
	}
	return p.IdentityNumber
}

func partyName(p model.Party) string {
	if p.Name != "" {
		return p.Name
	}
	if p.LastName == "" {
		return p.FirstName
	}
	if p.FirstName == "" {
		return p.LastName
	}
	return p.FirstName + " " + p.LastName
}
