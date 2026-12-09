package extract

import (
	"strings"

	"github.com/google/uuid"
)

// What the uploaded document really is (the accountant's request: a
// supermarket e-Arşiv invoice uploaded as an expense receipt must not look
// like a plain receipt, and an e-Fatura that the integrator already
// delivered must not be booked twice). The order of trust is the same as
// for the other fields: UBL ProfileID > GİB QR "senaryo" > the model.
const (
	// FieldDocumentKind is one of the DocKind* values.
	FieldDocumentKind = "document_kind"
	// FieldETTN is the invoice's ETTN (UUID), lower-case canonical form.
	FieldETTN = "ettn"
)

// DocumentFields are the document identity fields. Like the buyer fields
// they are stored with the read (expenses.ocr_fields) but not sent to the
// review queue.
var DocumentFields = []string{FieldDocumentKind, FieldETTN}

// Document kinds.
const (
	DocKindEFatura = "e_fatura"
	DocKindEArsiv  = "e_arsiv"
	// DocKindInvoice: an invoice whose e-document type is not known (paper,
	// or a print without the e-Fatura / e-Arşiv mark).
	DocKindInvoice = "invoice"
	// DocKindReceipt: ÖKC (cash register) receipt, fuel receipt and the like.
	DocKindReceipt = "receipt"
)

// IsInvoiceKind reports whether a document kind is an invoice of any type.
func IsInvoiceKind(k string) bool {
	return k == DocKindEFatura || k == DocKindEArsiv || k == DocKindInvoice
}

// ProfileKind maps a UBL ProfileID or a GİB QR "senaryo" to a document kind:
// EARSIVFATURA is e-Arşiv, every other e-invoice scenario (TEMELFATURA,
// TICARIFATURA, IHRACAT, KAMU …) is e-Fatura; "" when empty.
func ProfileKind(profile string) string {
	p := strings.ToUpper(strings.TrimSpace(profile))
	switch {
	case p == "":
		return ""
	case p == "EARSIVFATURA" || strings.Contains(p, "ARSIV"):
		return DocKindEArsiv
	default:
		return DocKindEFatura
	}
}

// normDocumentKind normalizes the model's answer (or a stored value).
func normDocumentKind(raw string) (string, bool) {
	n := strings.NewReplacer("-", "", "_", "", " ", "", "ş", "s", "ı", "i").Replace(normText(raw))
	switch {
	case strings.Contains(n, "arsiv"):
		return DocKindEArsiv, true
	case n == "efatura" || n == "einvoice":
		return DocKindEFatura, true
	case n == "invoice" || n == "fatura" || n == "purchaseinvoice":
		return DocKindInvoice, true
	case n == "receipt" || n == "fis" || n == "okc" || n == "okcreceipt":
		return DocKindReceipt, true
	}
	return "", false
}

// normETTN validates an ETTN and returns its canonical form.
func normETTN(raw string) (string, bool) {
	id, err := uuid.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "", false
	}
	return id.String(), true
}

// DocumentKind is what the document is: what the document itself or the
// model said, else derived from the read kind (an invoice of unknown type,
// a receipt); "" for a Z report or an unknown document.
func (r Result) DocumentKind() string {
	if k := r.Get(FieldDocumentKind); k != "" {
		return k
	}
	return KindDocument(r.Kind)
}

// KindDocument is the document kind a read kind implies when nothing more
// is known.
func KindDocument(kind string) string {
	switch kind {
	case KindPurchaseInvoice:
		return DocKindInvoice
	case KindExpense, KindFuel:
		return DocKindReceipt
	}
	return ""
}

// StoredDocumentKind is the document kind of a stored read
// (expenses.ocr_fields) with the expense's receipt type as the fallback
// (purchase_invoice → invoice, okc_receipt / fuel_receipt → receipt).
func StoredDocumentKind(fields map[string]Value, receiptType string) string {
	if v, ok := fields[FieldDocumentKind]; ok && v.Valid && v.Value != "" {
		return v.Value
	}
	switch receiptType {
	case "purchase_invoice":
		return DocKindInvoice
	case "okc_receipt", "fuel_receipt":
		return DocKindReceipt
	}
	return ""
}
