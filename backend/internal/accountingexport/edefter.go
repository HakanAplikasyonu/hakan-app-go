package accountingexport

import (
	"encoding/json"
	"strconv"
	"strings"
)

// e-Defter document fields (#780). GİB's e-Defter Uygulama Kılavuzu (V1.11 /
// V1.12, "documentType") allows only these belge türleri; a line that comes
// from a document carries its type, number and date, and "other" needs the
// document's own name (bordro, dekont …), never a transaction name.
const (
	EDefterInvoice  = "invoice"  // Fatura
	EDefterReceipt  = "receipt"  // Makbuz
	EDefterCheck    = "check"    // Çek
	EDefterVoucher  = "voucher"  // Senet
	EDefterShipment = "shipment" // Navlun
	EDefterOther    = "other"    // Diğer (açıklama zorunlu)
)

// DocKind is what a HAKAN document is for the e-Defter: the office's Luca
// belge türü code is set per Key, GIB is the kılavuz's documentType and
// Label the "Diğer" description.
type DocKind struct {
	Key   string
	GIB   string
	Label string
}

// Document kinds HAKAN writes (Key: the office setting's key).
var (
	KindInvoice     = DocKind{Key: "fatura", GIB: EDefterInvoice, Label: "Fatura"}
	KindOKC         = DocKind{Key: "okc_fisi", GIB: EDefterOther, Label: "ÖKC fişi"}
	KindZReport     = DocKind{Key: "z_raporu", GIB: EDefterOther, Label: "Z raporu"}
	KindBankSlip    = DocKind{Key: "dekont", GIB: EDefterOther, Label: "Dekont"}
	KindPayroll     = DocKind{Key: "bordro", GIB: EDefterOther, Label: "Bordro"}
	KindVATAccrual  = DocKind{Key: "kdv_tahakkuku", GIB: EDefterOther, Label: "KDV tahakkuku"}
	KindSMM         = DocKind{Key: "serbest_meslek_makbuzu", GIB: EDefterOther, Label: "Serbest meslek makbuzu"}
	KindExpenseSlip = DocKind{Key: "gider_pusulasi", GIB: EDefterOther, Label: "Gider pusulası"}
	KindReceipt     = DocKind{Key: "makbuz", GIB: EDefterReceipt, Label: "Makbuz"}
	KindCheck       = DocKind{Key: "cek", GIB: EDefterCheck, Label: "Çek"}
	KindVoucher     = DocKind{Key: "senet", GIB: EDefterVoucher, Label: "Senet"}
	KindOther       = DocKind{Key: "diger", GIB: EDefterOther, Label: "Diğer"}
)

// DocKinds lists the kinds in the order the settings screen shows them.
var DocKinds = []DocKind{KindInvoice, KindOKC, KindZReport, KindBankSlip, KindPayroll, KindVATAccrual, KindSMM,
	KindExpenseSlip, KindReceipt, KindCheck, KindVoucher, KindOther}

// docKindOf maps an entry's DocumentType (journal_drafts.document_type and
// the posting packages' values) to its kind. ok is false for an entry with
// no document type (açılış / kapanış or a manual entry without one).
func docKindOf(documentType string) (DocKind, bool) {
	t := strings.TrimSpace(documentType)
	switch strings.ToLower(t) {
	case "":
		return DocKind{}, false
	case "invoice", "invoice_sales", "invoice_purchase", "purchase_invoice", "fatura", "e-fatura", "e-arşiv":
		return KindInvoice, true
	case "receipt", "okc_receipt", "fuel_receipt", "okc_fisi":
		return KindOKC, true
	case "z_report", "z_raporu":
		return KindZReport, true
	case "bank_transaction", "bank_fee", "dekont":
		return KindBankSlip, true
	case "bordro", "salary", "payroll":
		return KindPayroll, true
	case VATAccrualType, "kdv_tahakkuku":
		return KindVATAccrual, true
	case "smm", "serbest_meslek_makbuzu":
		return KindSMM, true
	case "expense_voucher", "gider_pusulasi":
		return KindExpenseSlip, true
	case "makbuz", "tax_payment":
		return KindReceipt, true
	case "check", "cek", "çek":
		return KindCheck, true
	case "voucher", "senet":
		return KindVoucher, true
	}
	return KindOther, true
}

// SettingLucaDocTypes is the office setting (organizations.settings) that
// holds the office's Luca belge türü code per kind key. Luca's codes are
// defined per office (Yönetici → Diğer Tanımlar → Belge Türleri).
const SettingLucaDocTypes = "luca_document_type_codes"

// DefaultLucaDocTypes are the codes Luca's help pages use (FT: fatura, MK:
// makbuz). The office sets the others.
var DefaultLucaDocTypes = map[string]string{KindInvoice.Key: "FT", KindReceipt.Key: "MK"}

// LucaDocTypes reads the office's codes from the settings JSON over the
// defaults; an empty value in the setting clears a default.
func LucaDocTypes(settings []byte) map[string]string {
	out := map[string]string{}
	for k, v := range DefaultLucaDocTypes {
		out[k] = v
	}
	var m map[string]any
	if len(settings) == 0 || json.Unmarshal(settings, &m) != nil {
		return out
	}
	codes, _ := m[SettingLucaDocTypes].(map[string]any)
	for _, k := range DocKinds {
		if v, ok := codes[k.Key].(string); ok {
			if v = strings.TrimSpace(v); v == "" {
				delete(out, k.Key)
			} else {
				out[k.Key] = v
			}
		}
	}
	return out
}

// LucaDocType is the Luca belge türü code of an entry: the office's code of
// its kind, else the office's "Diğer" code (the office default); "" when
// the entry has no document type or the office has neither code.
func LucaDocType(documentType string, codes map[string]string) string {
	k, ok := docKindOf(documentType)
	if !ok {
		return ""
	}
	if c := codes[k.Key]; c != "" {
		return c
	}
	return codes[KindOther.Key]
}

// MissingLucaDocTypes lists the document kinds (DocKinds order) of the
// mahsup vouchers that would go to Luca with an empty Belge Türü: the
// office has no code for the kind and no "Diğer" code. The list exports
// ask the accountant before writing such a file.
func MissingLucaDocTypes(entries []Entry, codes map[string]string) []DocKind {
	miss := map[string]bool{}
	for _, e := range entries {
		if e.Type != EntryMahsup {
			continue
		}
		if k, ok := docKindOf(e.DocumentType); ok && LucaDocType(e.DocumentType, codes) == "" {
			miss[k.Key] = true
		}
	}
	var out []DocKind
	for _, k := range DocKinds {
		if miss[k.Key] {
			out = append(out, k)
		}
	}
	return out
}

// DocTypeMissingError: vouchers of these kinds (DocKind keys) would go to
// Luca with an empty Belge Türü. The list and expense exports return it
// before writing the file; the screen warns and may ask again with
// allow_missing_doc_type.
type DocTypeMissingError struct{ Kinds []string }

func (e *DocTypeMissingError) Error() string {
	return "accountingexport: no Luca belge türü code for " + strings.Join(e.Kinds, ", ")
}

// CheckLucaDocTypes returns a *DocTypeMissingError when a voucher would go
// with an empty Belge Türü and the export was not told to go on anyway.
func CheckLucaDocTypes(entries []Entry, codes map[string]string, allow bool) error {
	miss := MissingLucaDocTypes(entries, codes)
	if len(miss) == 0 || allow {
		return nil
	}
	err := &DocTypeMissingError{}
	for _, k := range miss {
		err.Kinds = append(err.Kinds, k.Key)
	}
	return err
}

// FallbackDocNo is the Evrak No of a document that has none (a Z report
// without its number, a receipt whose number was not read): prefix, a dash
// and the first eight letters / digits of its id in upper case
// ("Z-3F2A9C1B"). It is stable, so the same document gets the same number
// in every file; Luca refuses an empty Evrak No (hata 20042).
func FallbackDocNo(prefix, id string) string {
	var b strings.Builder
	for _, r := range id {
		if b.Len() == 8 {
			break
		}
		if (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
			b.WriteRune(r)
		}
	}
	return prefix + "-" + strings.ToUpper(b.String())
}

// IssueEDefterIncomplete: a voucher line that goes to the program lacks an
// e-Defter document field (Evrak No, Evrak Tarihi or Belge Türü); Luca
// lists it among "E-Defter uyumsuz fişler" and the accountant fills it by
// hand. A warning: the file is still written.
const IssueEDefterIncomplete = "EDEFTER_INCOMPLETE"

// BankDocNo is the Evrak No of a bank movement: the bank's dekont number or
// reference, else a stable number of the movement (Luca: "Evrak No boş
// olamaz").
func BankDocNo(receiptNo string, id int64) string {
	if s := strings.TrimSpace(receiptNo); s != "" {
		return s
	}
	return "BNK-" + strconv.FormatInt(id, 10)
}

// EDefterIssues checks every mahsup voucher's document fields. Açılış and
// kapanış vouchers carry no document (kılavuz: the fields are left out).
// One warning per voucher lists the missing fields.
func EDefterIssues(entries []Entry, codes map[string]string) []Issue {
	var out []Issue
	for _, e := range entries {
		if e.Type != EntryMahsup {
			continue
		}
		k, hasType := docKindOf(e.DocumentType)
		if !hasType && !hasDocument(e) {
			continue // no document: the kılavuz leaves all three out
		}
		var missing []string
		if !hasType || LucaDocType(e.DocumentType, codes) == "" {
			missing = append(missing, "Belge Türü")
		}
		noNo, noDate := false, false
		for _, l := range e.Lines {
			noNo = noNo || strings.TrimSpace(l.DocNo) == ""
			noDate = noDate || l.DocDate == nil
		}
		if noNo {
			missing = append(missing, "Evrak No")
		}
		if noDate {
			missing = append(missing, "Evrak Tarihi")
		}
		if len(missing) == 0 {
			continue
		}
		p := map[string]any{"fields": strings.Join(missing, ", ")} // Luca column names
		if hasType {
			p["kind"] = k.Key
		}
		out = append(out, Issue{Code: IssueEDefterIncomplete, Severity: SeverityWarning, EntryNo: e.No, Params: p})
	}
	return out
}

func hasDocument(e Entry) bool {
	for _, l := range e.Lines {
		if strings.TrimSpace(l.DocNo) != "" {
			return true
		}
	}
	return false
}

// VATAccrualType is the document type of a KDV tahakkuk fişi (191 / 391
// closed against 190 / 360).
const VATAccrualType = "vat_accrual"

// vatAccrualAccounts are the main accounts a KDV tahakkuk fişi touches.
var vatAccrualAccounts = map[string]bool{"190": true, "191": true, "360": true, "391": true}

// FillVATAccrual gives a KDV tahakkuk fişi without a document its e-Defter
// fields (#780: these are the vouchers Luca lists most often as
// uyumsuz): document type KDV tahakkuku ("other"), Evrak No
// "KDV-<YYYY-MM>" and the voucher date. A mahsup voucher is one when its
// lines only touch 190 / 191 / 360 / 391 and it closes 391 against 191.
// Lines that already carry a number or date keep them.
func FillVATAccrual(e *Entry) {
	if e.Type != EntryMahsup || strings.TrimSpace(e.DocumentType) != "" || len(e.Lines) == 0 {
		return
	}
	seen := map[string]bool{}
	for _, l := range e.Lines {
		main := l.Account
		if len(main) > 3 {
			main = main[:3]
		}
		if !vatAccrualAccounts[main] {
			return
		}
		seen[main] = true
	}
	if !seen["391"] || !seen["191"] {
		return
	}
	e.DocumentType = VATAccrualType
	no := "KDV-" + e.Date.Format("2006-01")
	for i := range e.Lines {
		if strings.TrimSpace(e.Lines[i].DocNo) == "" {
			e.Lines[i].DocNo = no
		}
		if e.Lines[i].DocDate == nil {
			d := e.Date
			e.Lines[i].DocDate = &d
		}
	}
}
