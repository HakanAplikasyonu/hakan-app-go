package ublmap

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"

	ubltr "github.com/furkanmeclis/go-ubltr"
	"github.com/furkanmeclis/go-ubltr/schema/ubltr121/cac"
	"github.com/furkanmeclis/go-ubltr/schema/ubltr121/creditnote"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/model"
)

// e-Müstahsil makbuzu (#1167): GİB's UBL-TR CreditNote with
// CreditNoteTypeCode MUSTAHSILMAKBUZ (ProfileID EARSIVBELGE). The taxpayer
// buying the crop issues it: the taxpayer is the AccountingSupplierParty,
// the producer (müstahsil, usually a TCKN) the AccountingCustomerParty.
//
// It is stored as an incoming invoice (document_class mustahsil, type
// ALIS) so returns, the bookkeeping and the MUHSGK zirai kazanç row read it
// like any purchase:
//
//	tax_exclusive = tax_inclusive = gross (the crop's value, no KDV);
//	income_tax_withholding = gelir vergisi stopajı (0003 / 0011);
//	payable = net paid to the producer (gross − stopaj − other deductions:
//	  borsa tescil ücreti, SGK / Bağ-Kur prim kesintisi, mera fonu …).
//
// The lines keep every deduction as a "tax" breakdown with its code, so
// the fiş can book each to its account.

// MustahsilTypeCode is the CreditNoteTypeCode of an e-Müstahsil makbuzu.
const MustahsilTypeCode = "MUSTAHSILMAKBUZ"

// MustahsilProfile is the ProfileID of GİB's e-Arşiv belgeleri (e-MM, e-SMM).
const MustahsilProfile = "EARSIVBELGE"

// DocumentClassMustahsil is invoices.document_class of a makbuz.
const DocumentClassMustahsil = "mustahsil"

// ErrNotMustahsil: the CreditNote is not an e-Müstahsil makbuzu.
var ErrNotMustahsil = errors.New("ublmap: the credit note is not an e-Müstahsil makbuzu")

// IsMustahsil reports whether a CreditNote's type code (or, when it has
// none, its profile) marks an e-Müstahsil makbuzu.
func IsMustahsil(typeCode, profile string) bool {
	t := strings.ToUpper(strings.TrimSpace(typeCode))
	if t != "" {
		return strings.Contains(t, "MUSTAHSIL")
	}
	return strings.ToUpper(strings.TrimSpace(profile)) == MustahsilProfile
}

// MapMustahsilXML unmarshals one CreditNote document and maps it as an
// e-Müstahsil makbuzu.
func MapMustahsilXML(data []byte, opt Options) (*Result, error) {
	var cn creditnote.CreditNote
	if err := ubltr.Unmarshal(data, &cn); err != nil {
		return nil, fmt.Errorf("ublmap: unmarshal: %w", err)
	}
	return MapMustahsil(&cn, data, opt)
}

// MapMustahsil maps a parsed e-Müstahsil makbuzu.
func MapMustahsil(cn *creditnote.CreditNote, raw []byte, opt Options) (*Result, error) {
	own := model.DigitsOnly(opt.OwnTaxID)
	if own == "" {
		return nil, ErrNoOwnTaxID
	}
	typeCode, profile := "", ""
	if cn.CreditNoteTypeCode != nil {
		typeCode = strings.ToUpper(strings.TrimSpace(cn.CreditNoteTypeCode.Value))
	}
	if cn.ProfileID != nil {
		profile = strings.ToUpper(strings.TrimSpace(cn.ProfileID.Value))
	}
	if !IsMustahsil(typeCode, profile) {
		return nil, ErrNotMustahsil
	}
	m := newMustahsil(opt, model.CaptureUBLUpload, typeCode, profile)
	out := &m.res.Invoice

	ettn, err := uuid.Parse(strings.TrimSpace(cn.UUID.Value))
	if err != nil {
		return nil, ErrInvalidETTN
	}
	out.UUID = ettn.String()
	out.SourceID = out.UUID
	out.InvoiceNumber = model.NormalizeInvoiceNumber(cn.ID.Value)
	issue, err := parseDate(cn.IssueDate.Value)
	if err != nil {
		return nil, ErrIssueDate
	}
	out.IssueDate = issue
	out.Period = issue.Format("2006-01")
	if cn.IssueTime != nil {
		out.IssueTime = strings.TrimSpace(cn.IssueTime.Value)
	}

	// The taxpayer issues the makbuz (supplier side); the producer is the
	// other side.
	supplier := &cn.AccountingSupplierParty.Party
	customer := &cn.AccountingCustomerParty.Party
	sIDs, cIDs := partyTaxIDs(supplier), partyTaxIDs(customer)
	switch {
	case contains(sIDs, own):
		out.Counterparty = m.party(customer)
	case contains(cIDs, own):
		out.Counterparty = m.party(supplier)
	default:
		return nil, &PartyMismatchError{OwnTaxID: own, SupplierIDs: sIDs, CustomerIDs: cIDs, Direction: model.DirectionIncoming}
	}

	out.Currency = "TRY"
	if cn.DocumentCurrencyCode != nil {
		out.Currency = model.NormalizeCurrency(cn.DocumentCurrencyCode.Value)
	}
	var notes []string
	for _, n := range cn.Note {
		if v := strings.TrimSpace(n.Value); v != "" {
			notes = append(notes, v)
		}
	}
	out.Notes = strings.Join(notes, "\n")

	// Lines: the crop bought; every deduction stays on the line as a tax
	// breakdown with its code.
	var lineGross, lineStopaj, lineDeductions decimal.Decimal
	for i, l := range cn.CreditNoteLine {
		it := mustahsilLine(i, l)
		out.Items = append(out.Items, it)
		lineGross = lineGross.Add(it.TaxExclusiveAmount)
		lineStopaj = lineStopaj.Add(it.IncomeTaxWithholdingAmount)
		for _, b := range it.TaxBreakdowns {
			lineDeductions = lineDeductions.Add(decOrZero(b.TaxAmount))
		}
	}

	// Header deductions: cac:TaxTotal; the lines' when the header has none.
	var stopaj, deductions decimal.Decimal
	headerTaxes := false
	for _, tt := range cn.TaxTotal {
		for _, st := range tt.TaxSubtotal {
			headerTaxes = true
			amt := decOrZero(st.TaxAmount.Value)
			deductions = deductions.Add(amt)
			if taxField(taxTypeCode(st)) == fieldIncomeTaxWithholding {
				stopaj = stopaj.Add(amt)
				if out.IncomeTaxWithholdingRate == nil && st.Percent != nil {
					r := percent(st)
					out.IncomeTaxWithholdingRate = &r
				}
			}
		}
	}
	if !headerTaxes {
		stopaj, deductions = lineStopaj, lineDeductions
		for _, it := range out.Items {
			for _, b := range it.TaxBreakdowns {
				if taxField(b.TaxTypeCode) == fieldIncomeTaxWithholding && b.Percent != "" && out.IncomeTaxWithholdingRate == nil {
					r := model.NormalizePercent(decOrZero(b.Percent))
					out.IncomeTaxWithholdingRate = &r
				}
			}
		}
	}

	lmt := cn.LegalMonetaryTotal
	gross := decOrZero(lmt.LineExtensionAmount.Value)
	if gross.IsZero() {
		gross = lineGross
	}
	net := decOrZero(lmt.PayableAmount.Value)
	if net.IsZero() {
		net = gross.Sub(deductions)
	}
	m.mustahsilTotals(gross, net, stopaj, deductions, lineGross)
	if raw != nil {
		sum := sha256.Sum256(raw)
		out.ContentHash = hex.EncodeToString(sum[:])
	}
	return m.res, nil
}

// newMustahsil starts a makbuz with the fields every e-Müstahsil makbuzu
// has, whether read from its XML or from the GİB portal's Excel list. The
// mapper's party reader and warnings work on any document.
func newMustahsil(opt Options, capture, typeCode, profile string) *mapper {
	m := &mapper{res: &Result{}}
	out := &m.res.Invoice
	out.SourceSystem = firstNonEmpty(opt.SourceSystem, "manual_upload")
	out.CaptureMethod = firstNonEmpty(opt.CaptureMethod, capture)
	out.DocumentClass = DocumentClassMustahsil
	out.RawPayload = map[string]any{"document": "e-mustahsil"}
	out.Direction = model.DirectionIncoming
	out.Type = model.TypeAlis
	out.TypeCodeRaw = firstNonEmpty(typeCode, MustahsilTypeCode)
	out.ProfileRaw = profile
	return m
}

// mustahsilTotals sets a makbuz's amounts (no KDV: the gross is both the
// base and the total) and checks that the lines add up to the gross and
// the deductions to gross − net.
func (m *mapper) mustahsilTotals(gross, net, stopaj, deductions, lineGross decimal.Decimal) {
	out := &m.res.Invoice
	out.Amounts.LineExtensionAmount = gross
	out.Amounts.TaxExclusiveAmount = gross
	out.Amounts.TaxInclusiveAmount = gross
	out.Amounts.IncomeTaxWithholdingAmount = stopaj
	out.Amounts.PayableAmount = net
	out.Amounts.PayableAmountTRY = net
	out.TaxSummaries = []model.TaxSummary{{Base: gross}}
	out.HasItems = len(out.Items) > 0
	out.TaxSummarySource = model.TaxSummaryFromItems
	if !out.HasItems {
		out.TaxSummarySource = model.TaxSummaryFromHeaderEstimate
	}
	if out.HasItems && exceeds(lineGross, gross) {
		m.warn(model.WarnBaseTotalMismatch, map[string]any{"expected": gross.StringFixed(2), "actual": lineGross.StringFixed(2)})
	}
	if exceeds(gross.Sub(deductions), net) {
		m.warn(model.WarnPayableMismatch, map[string]any{"expected": net.StringFixed(2), "actual": gross.Sub(deductions).StringFixed(2)})
	}
}

func mustahsilLine(idx int, l cac.CreditNoteLineType) model.InvoiceItem {
	it := model.InvoiceItem{LineNo: idx + 1, LineType: model.LineGoods, TaxBreakdowns: []model.TaxBreakdown{}}
	if n, err := strconv.Atoi(strings.TrimSpace(l.ID.Value)); err == nil && n > 0 {
		it.LineNo = n
	}
	if l.Item != nil {
		it.Name = strings.TrimSpace(l.Item.Name.Value)
		if l.Item.Description != nil {
			it.Description = strings.TrimSpace(l.Item.Description.Value)
		}
	}
	if q := l.CreditedQuantity; q != nil {
		it.Quantity = decOrZero(q.Value)
		it.UnitCode = strings.TrimSpace(q.UnitCode)
	}
	if l.Price != nil {
		it.UnitPrice = decOrZero(l.Price.PriceAmount.Value)
	}
	if l.LineExtensionAmount != nil {
		it.TaxExclusiveAmount = decOrZero(l.LineExtensionAmount.Value)
	} else {
		it.TaxExclusiveAmount = it.Quantity.Mul(it.UnitPrice).Round(2)
	}
	it.LineExtensionAmount = it.TaxExclusiveAmount
	it.TaxInclusiveAmount = it.TaxExclusiveAmount
	for _, tt := range l.TaxTotal {
		for _, st := range tt.TaxSubtotal {
			it.TaxBreakdowns = append(it.TaxBreakdowns, breakdown("tax", st))
			if taxField(taxTypeCode(st)) == fieldIncomeTaxWithholding {
				it.IncomeTaxWithholdingAmount = it.IncomeTaxWithholdingAmount.Add(decOrZero(st.TaxAmount.Value))
			}
		}
	}
	return it
}
