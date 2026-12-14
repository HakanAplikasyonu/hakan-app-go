package documents

// Sohbetten gelen dosyalar (HAKAN Asistan, #1167). Müşavir mükelleften gelen
// her şeyi tek pencereye bırakır: Z raporu ve fiş fotoğrafları, banka
// ekstresi (PDF / Excel / CSV / MT940), e-fatura XML'i ya da ZIP'i, Luca
// dökümleri. ClassifyChat, ajan klasöründeki Classify'ı genişletir: ajan
// klasörü yalnız Luca dökümü ve yabancı fatura PDF'i alırken sohbete her tür
// gelir, bu yüzden PDF'in de içine bakılır.

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/ledongthuc/pdf"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking/statement"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/ublmap"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/extract"
)

// Kinds a chat file may also be.
const (
	// KindBankStatement: a bank statement (PDF, Excel, CSV, MT940 or a
	// photo named as one) for the statement intake.
	KindBankStatement = "bank_statement"
	// KindEInvoice: an e-Fatura / e-Arşiv UBL (XML, or a PDF that carries
	// it) for the UBL upload.
	KindEInvoice = "e_invoice"
)

// ChatKinds are the kinds the office may pick for a chat file.
var ChatKinds = []string{KindReceipt, KindBankStatement, KindEInvoice, KindPayroll, KindTrialBalance, KindAccountPlan, KindForeignInvoice}

// ValidChatKind reports whether k is a kind of a chat file.
func ValidChatKind(k string) bool {
	return ValidKind(k) || k == KindBankStatement || k == KindEInvoice
}

// ValidReceiptKind reports whether k is a receipt capture kind hint.
func ValidReceiptKind(k string) bool {
	switch k {
	case "", extract.KindExpense, extract.KindFuel, extract.KindZReport, extract.KindPurchaseInvoice:
		return true
	}
	return false
}

// ClassifyChat recognises a file dropped into the assistant chat. It never
// fails: an unrecognised file is KindUnknown (the chat asks).
func ClassifyChat(name string, data []byte) Classified {
	out := Classified{Kind: KindUnknown}
	if len(data) == 0 {
		return out
	}
	nameIDs := TaxIDsIn(strings.TrimSuffix(filepath.Base(name), filepath.Ext(name)))
	switch {
	case isUBLXML(data):
		return ublClassified(data, nameIDs)
	case bytes.HasPrefix(data, []byte("%PDF-")):
		return pdfClassified(name, data, nameIDs)
	case Photo(data):
		out.Kind, out.TaxIDs = KindReceipt, nameIDs
		out.ReceiptKind = receiptKindByName(name)
		if out.ReceiptKind == "" && bankByName(name) {
			out.Kind = KindBankStatement
		}
		return out
	}
	if spreadsheet(name, data) || statement.Detect(name, data) == "mt940" {
		c := Classify(name, data)
		if c.Kind != KindUnknown {
			return c
		}
		if bc, ok := bankClassified(name, data, nameIDs); ok {
			return bc
		}
	}
	return out
}

// IsArchive reports whether data is a ZIP archive the chat unpacks: a ZIP
// that is not an Office document (xlsx / docx are ZIPs too).
func IsArchive(data []byte) bool {
	if !bytes.HasPrefix(data, []byte("PK\x03\x04")) {
		return false
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return false
	}
	for _, f := range zr.File {
		if f.Name == "[Content_Types].xml" {
			return false
		}
	}
	return true
}

// ArchiveEntry is one file of an unpacked ZIP.
type ArchiveEntry struct {
	Name string
	Data []byte
}

// Archive limits: a ZIP may hold this many files of at most MaxFileBytes;
// all together at most maxArchiveTotal (ZIP bombs).
const (
	MaxArchiveEntries = 200
	maxArchiveTotal   = 100 << 20
)

// Unzip returns the files of a ZIP (folders, hidden files and macOS
// resource forks left out). A nested ZIP is returned as one entry; the
// caller does not unpack it again.
func Unzip(data []byte) ([]ArchiveEntry, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("%w: the ZIP cannot be read", ErrInvalid)
	}
	var (
		out   []ArchiveEntry
		total int64
	)
	for _, f := range zr.File {
		base := filepath.Base(strings.ReplaceAll(f.Name, `\`, "/"))
		if f.FileInfo().IsDir() || strings.HasPrefix(f.Name, "__MACOSX/") || strings.HasPrefix(base, ".") || base == "" {
			continue
		}
		if len(out) >= MaxArchiveEntries {
			return nil, fmt.Errorf("%w: the ZIP has more than %d files", ErrInvalid, MaxArchiveEntries)
		}
		if f.UncompressedSize64 > MaxFileBytes {
			return nil, fmt.Errorf("%w: a file in the ZIP is larger than 20 MB", ErrInvalid)
		}
		rc, err := f.Open()
		if err != nil {
			return nil, fmt.Errorf("%w: the ZIP cannot be read", ErrInvalid)
		}
		b, err := io.ReadAll(io.LimitReader(rc, MaxFileBytes+1))
		_ = rc.Close()
		if err != nil || len(b) > MaxFileBytes {
			return nil, fmt.Errorf("%w: the ZIP cannot be read", ErrInvalid)
		}
		total += int64(len(b))
		if total > maxArchiveTotal {
			return nil, fmt.Errorf("%w: the ZIP is too large", ErrInvalid)
		}
		out = append(out, ArchiveEntry{Name: base, Data: b})
	}
	return out, nil
}

var (
	ublRootRe   = regexp.MustCompile(`<(?:[A-Za-z0-9_]+:)?(Invoice|CreditNote|DespatchAdvice|ApplicationResponse|StandardBusinessDocument)[\s>]`)
	ublIDRe     = regexp.MustCompile(`schemeID="(?:VKN|TCKN)"[^>]*>\s*([0-9]{10,11})\s*<`)
	ublIssueRe  = regexp.MustCompile(`<(?:[A-Za-z0-9_]+:)?IssueDate\b[^>]*>\s*([0-9]{4})-([0-9]{2})-[0-9]{2}`)
	ublProfRe   = regexp.MustCompile(`<(?:[A-Za-z0-9_]+:)?ProfileID>\s*([A-Z]+)`)
	monthNameRe = regexp.MustCompile(`^(20[0-9]{2})-(0[1-9]|1[0-2])$`)
)

func isUBLXML(data []byte) bool {
	if ublmap.Sniff(data) != ublmap.PayloadXML {
		return false
	}
	head := data
	if len(head) > 8192 {
		head = head[:8192]
	}
	return ublRootRe.Match(head) && bytes.Contains(data, []byte("oasis"))
}

// ublClassified reads the parties' VKN / TCKN and the issue month of a UBL.
func ublClassified(data []byte, nameIDs []string) Classified {
	out := Classified{Kind: KindEInvoice}
	var ids []string
	for _, m := range ublIDRe.FindAllSubmatch(data, -1) {
		ids = append(ids, string(m[1]))
	}
	out.TaxIDs = unique(append(ids, nameIDs...))
	if m := ublIssueRe.FindSubmatch(data); m != nil {
		if p := string(m[1]) + "-" + string(m[2]); monthNameRe.MatchString(p) {
			out.Period = p
		}
	}
	if m := ublProfRe.FindSubmatch(data); m != nil && string(m[1]) == "EARSIVFATURA" {
		out.Detail = "e_arsiv"
	}
	return out
}

// pdfClassified: a PDF that carries its UBL is an e-invoice; a statement
// PDF a bank statement; one with "Z RAPORU" a Z report; an English invoice
// without "fatura" a foreign service invoice; anything else a receipt or
// invoice for the receipt capture (it reads PDFs).
func pdfClassified(name string, data []byte, nameIDs []string) Classified {
	if items, err := ublmap.Extract(name, data, ublmap.DefaultLimits); err == nil && len(items) > 0 && items[0].Err == nil {
		c := ublClassified(items[0].XML, nameIDs)
		return c
	}
	if bc, ok := bankClassified(name, data, nameIDs); ok {
		return bc
	}
	text := foldText(pdfPlainText(data))
	out := Classified{Kind: KindReceipt, TaxIDs: unique(append(TaxIDsIn(text), nameIDs...))}
	switch {
	case strings.Contains(text, "z raporu") || strings.Contains(text, "z rapor no") || receiptKindByName(name) == extract.KindZReport:
		out.ReceiptKind = extract.KindZReport
	case strings.Contains(text, "invoice") && !strings.Contains(text, "fatura"):
		out.Kind = KindForeignInvoice
	case strings.Contains(text, "fatura"):
		out.ReceiptKind = extract.KindPurchaseInvoice
	default:
		out.ReceiptKind = receiptKindByName(name)
	}
	if out.Kind == KindReceipt && text == "" && bankByName(name) {
		// A scanned statement: the intake reads it page by page.
		out.Kind, out.ReceiptKind = KindBankStatement, ""
	}
	return out
}

// bankClassified tries the statement parsers (built-in bank layouts).
func bankClassified(name string, data []byte, nameIDs []string) (Classified, bool) {
	sts, _, err := statement.Parse(name, data)
	if err != nil || len(sts) == 0 {
		return Classified{}, false
	}
	lines := 0
	var last time.Time
	for _, st := range sts {
		lines += len(st.Lines)
		for _, l := range st.Lines {
			at := l.BookedAt
			if at.IsZero() {
				at = l.TransactionDate // MT940 gives the entry date only
			}
			if at.After(last) {
				last = at
			}
		}
	}
	if lines == 0 {
		return Classified{}, false
	}
	out := Classified{Kind: KindBankStatement, TaxIDs: nameIDs, Lines: lines}
	if !last.IsZero() {
		out.Period = last.Format("2006-01")
	}
	return out, true
}

// receiptKindByName reads a hint from the file name ("Z raporu.jpg",
// "akaryakit_fisi.png").
func receiptKindByName(name string) string {
	f := foldText(strings.TrimSuffix(filepath.Base(name), filepath.Ext(name)))
	ws := strings.FieldsFunc(f, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	for i, w := range ws {
		switch {
		case w == "z" && i+1 < len(ws) && strings.HasPrefix(ws[i+1], "rapor"),
			strings.HasPrefix(w, "zrapor"), w == "z" && len(ws) == 1:
			return extract.KindZReport
		case strings.HasPrefix(w, "akaryakit"), strings.HasPrefix(w, "benzin"), strings.HasPrefix(w, "motorin"),
			strings.HasPrefix(w, "yakit"), w == "fuel", strings.HasPrefix(w, "mazot"):
			return extract.KindFuel
		case strings.HasPrefix(w, "masraf"), strings.HasPrefix(w, "gider"), strings.HasPrefix(w, "fis"):
			return extract.KindExpense
		}
	}
	return ""
}

func bankByName(name string) bool {
	f := foldText(filepath.Base(name))
	return strings.Contains(f, "ekstre") || strings.Contains(f, "hesap hareket") || strings.Contains(f, "hesap_hareket") ||
		strings.Contains(f, "hesaphareket") || strings.Contains(f, "statement")
}

// foldText lowercases Turkish text and drops its diacritics.
func foldText(s string) string {
	s = strings.ToLowerSpecial(unicode.TurkishCase, s)
	return strings.NewReplacer("ç", "c", "ğ", "g", "ı", "i", "ö", "o", "ş", "s", "ü", "u", "â", "a", "î", "i", "û", "u").Replace(s)
}

// maxPDFTextPages bounds the pages read for keywords.
const maxPDFTextPages = 3

// pdfPlainText is the text of the first pages ("" for a scanned or broken
// PDF; the reader panics on some damaged files).
func pdfPlainText(data []byte) (text string) {
	defer func() {
		if recover() != nil {
			text = ""
		}
	}()
	r, err := pdf.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return ""
	}
	var sb strings.Builder
	for i := 1; i <= r.NumPage() && i <= maxPDFTextPages; i++ {
		p := r.Page(i)
		if p.V.IsNull() {
			continue
		}
		t, err := p.GetPlainText(nil)
		if err != nil {
			continue
		}
		sb.WriteString(t)
		sb.WriteString(" ")
	}
	return sb.String()
}
