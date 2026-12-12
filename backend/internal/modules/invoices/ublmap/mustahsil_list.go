package ublmap

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/excelimport/parse"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/model"
)

// e-Müstahsil makbuz list (#1167): offices often get the GİB portal's Excel
// export of the makbuzlar instead of their XMLs. One row is one makbuz (or
// one crop line of it: rows with the same makbuz no are one makbuz). Each
// makbuz becomes the same invoice MapMustahsil makes from the XML: document
// class mustahsil, gross as base and total, every deduction a "tax"
// breakdown on its line (stopaj 0003, SGK / Bağ-Kur prim kesintisi, borsa
// tescil ücreti 8001, mera fonu 9040, other), so the fiş and the returns
// read it the same way.
//
// The headers are matched by their words (case and Turkish letters
// ignored), with a few synonyms; the column order does not matter.

// ErrNoListHeader: the workbook has no makbuz list header (makbuz no,
// tarih and brüt or net tutar on one row).
var ErrNoListHeader = errors.New("ublmap: no e-Müstahsil list header (makbuz no, tarih, brüt / net tutar)")

// Row error codes of a makbuz list.
const (
	ListRowNumber    = "row_number_missing"
	ListRowDate      = "row_date_invalid"
	ListRowProducer  = "row_producer_id_invalid"
	ListRowAmount    = "row_amount_invalid"
	ListRowGross     = "row_gross_missing"
	ListRowNegative  = "row_net_negative"
	ListRowConflict  = "row_conflict"
	ListRowCancelled = "row_cancelled"
)

// ListMakbuz is one makbuz of a list: mapped, or why its rows were not
// read (Result nil, Code set). A makbuz with one bad row is not read at
// all: it is never stored with a line missing.
type ListMakbuz struct {
	// Rows are the 1-based sheet rows of the makbuz.
	Rows   []int
	Number string
	Result *Result
	Code   string
	Detail string
}

// IsWorkbook reports whether data is an .xlsx workbook (a ZIP with
// xl/workbook.xml), not a ZIP of invoice XMLs.
func IsWorkbook(data []byte) bool {
	if Sniff(data) != PayloadZIP {
		return false
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return false
	}
	for _, f := range zr.File {
		if f.Name == "xl/workbook.xml" {
			return true
		}
	}
	return false
}

type listField int

const (
	lfNone listField = iota
	lfNumber
	lfDate
	lfETTN
	lfProducer
	lfTaxID
	lfProduct
	lfQuantity
	lfUnit
	lfPrice
	lfGross
	lfRate
	lfStopaj
	lfSocial
	lfOther
	lfNet
	lfStatus
)

// listHeader classifies one header cell. The order matters: "Stopaj
// Tutarı" is stopaj, not gross; "Makbuz Tarihi" is the date, not the
// number; "Satıcı TCKN" the id, not the name.
func listHeader(h string) listField {
	n := parse.Normalize(h)
	if n == "" {
		return lfNone
	}
	// has: a word of the header starts with w (w may span words).
	has := func(ws ...string) bool {
		for _, w := range ws {
			if strings.Contains(" "+n, " "+w) {
				return true
			}
		}
		return false
	}
	switch {
	case has("ettn", "uuid"):
		return lfETTN
	case has("toplam kesinti", "kesinti toplam", "kesintiler toplam"):
		return lfNone // a sum of the deduction columns: not counted twice
	case strings.Contains(n, "%") || has("oran"):
		if has("stopaj", "gelir vergisi", "gv", "g v") {
			return lfRate
		}
		return lfNone
	case has("durum", "iptal"):
		return lfStatus
	case has("net", "odenen", "odenecek"):
		return lfNet
	case has("stopaj", "gelir vergisi", "gv", "g v"):
		return lfStopaj
	case has("sgk", "bag kur", "bagkur", "sosyal guvenlik", "prim"):
		return lfSocial
	case has("borsa", "mera", "fon", "kesinti", "tescil"):
		return lfOther
	case has("tckn", "vkn", "tc kimlik", "t c kimlik", "kimlik no", "vergi no", "vergi kimlik", "tc no"):
		return lfTaxID
	case has("tarih"):
		return lfDate
	case has("birim fiyat", "fiyat"):
		return lfPrice
	case has("miktar"):
		return lfQuantity
	case n == "birim" || has("olcu birim"):
		return lfUnit
	case has("brut", "mal bedel", "tutar", "bedel", "toplam"):
		return lfGross
	case has("urun", "mal cins", "malin cins", "cins", "mal adi", "malin adi", "mal hizmet", "aciklama"):
		return lfProduct
	case has("sira") && !has("makbuz", "belge"):
		return lfNone // the list's row index
	case has("makbuz", "belge no", "belge numara", "numara", "no"):
		return lfNumber
	case has("satici", "mustahsil", "uretici", "ad soyad", "adi soyadi", "unvan", "adi"):
		return lfProducer
	}
	return lfNone
}

// listColumns is a header row: the first column of each field, every
// column of the deductions (borsa tescil, mera fonu … may each have one).
type listColumns struct {
	at     map[listField]int
	social []int
	other  []int
	header []string
}

func makbuzHeader(h string) bool {
	n := parse.Normalize(h)
	return strings.Contains(n, "makbuz") || strings.Contains(n, "belge")
}

func readListHeader(row []string) (listColumns, bool) {
	c := listColumns{at: map[listField]int{}, header: row}
	for j, h := range row {
		f := listHeader(h)
		switch f {
		case lfNone:
			continue
		case lfSocial:
			c.social = append(c.social, j)
		case lfOther:
			c.other = append(c.other, j)
		default:
			prev, ok := c.at[f]
			// Of two date or number columns the makbuz's own wins
			// ("Makbuz Tarihi" over "Ödeme Tarihi").
			if !ok || (makbuzHeader(h) && !makbuzHeader(row[prev])) {
				c.at[f] = j
			}
		}
	}
	_, number := c.at[lfNumber]
	_, date := c.at[lfDate]
	_, gross := c.at[lfGross]
	_, net := c.at[lfNet]
	_, qty := c.at[lfQuantity]
	_, price := c.at[lfPrice]
	return c, number && date && (gross || net || (qty && price))
}

// listHeaderScan is how many rows above the header a sheet may have (the
// portal puts a title and the query dates above the list).
const listHeaderScan = 30

// MapMustahsilList reads a GİB portal e-Müstahsil list (.xlsx). It fails
// only when the file is not a readable workbook or has no list header; a
// bad row is returned as a ListMakbuz with Code set.
func MapMustahsilList(data []byte, opt Options) ([]ListMakbuz, error) {
	if model.DigitsOnly(opt.OwnTaxID) == "" {
		return nil, ErrNoOwnTaxID
	}
	_, sheets, err := parse.Read("list.xlsx", data)
	if err != nil {
		return nil, err
	}
	for _, s := range sheets {
		for i := 0; i < len(s.Rows) && i < listHeaderScan; i++ {
			cols, ok := readListHeader(s.Rows[i])
			if !ok {
				continue
			}
			return mapList(s.Rows, i, cols, opt), nil
		}
	}
	return nil, ErrNoListHeader
}

// listDeduction is one deduction of a row.
type listDeduction struct {
	code, name string
	amount     decimal.Decimal
}

// listRow is one parsed data row.
type listRow struct {
	line                      int
	number, ettn, name, taxID string
	product, unit             string
	date                      time.Time
	qty, price, gross         decimal.Decimal
	rate                      *decimal.Decimal
	stopaj, net               decimal.Decimal
	deductions                []listDeduction
	code, detail              string
	cells                     []string
}

func mapList(rows [][]string, headerAt int, cols listColumns, opt Options) []ListMakbuz {
	// Number style per amount column: raw xlsx numbers are 1234.5, typed
	// text may be 1.234,50.
	styles := map[int]parse.NumberStyle{}
	style := func(j int) parse.NumberStyle {
		if st, ok := styles[j]; ok {
			return st
		}
		var vals []string
		for _, r := range rows[headerAt+1:] {
			if j < len(r) && r[j] != "" {
				vals = append(vals, r[j])
			}
		}
		styles[j] = parse.DetectNumberStyle(vals)
		return styles[j]
	}

	var out []ListMakbuz
	byNumber := map[string]int{}
	var groups [][]listRow
	for i := headerAt + 1; i < len(rows); i++ {
		row := rows[i]
		if listEmpty(row) || parse.IsTotalRow(row) {
			continue
		}
		r, skip := readListRow(row, i+1, cols, style)
		if skip {
			continue
		}
		if r.number == "" {
			out = append(out, ListMakbuz{Rows: []int{r.line}, Code: r.code, Detail: r.detail})
			continue
		}
		g, ok := byNumber[r.number]
		if !ok {
			byNumber[r.number] = len(groups)
			groups = append(groups, []listRow{r})
			continue
		}
		first := groups[g][0]
		if r.code == "" && first.code == "" && (!r.date.Equal(first.date) || r.taxID != first.taxID) {
			r.code, r.detail = ListRowConflict, fmt.Sprintf("makbuz %s: another date or producer on row %d", r.number, first.line)
		}
		groups[g] = append(groups[g], r)
	}
	for _, g := range groups {
		mk := ListMakbuz{Number: g[0].number}
		for _, r := range g {
			mk.Rows = append(mk.Rows, r.line)
			if mk.Code == "" && r.code != "" {
				mk.Code, mk.Detail = r.code, r.detail
			}
		}
		if mk.Code == "" {
			mk.Result = mapListMakbuz(g, opt)
		}
		out = append(out, mk)
	}
	return out
}

func listEmpty(row []string) bool {
	for _, c := range row {
		if strings.TrimSpace(c) != "" {
			return false
		}
	}
	return true
}

// readListRow parses one row; skip is true for a row that is not a makbuz
// (a note under the list: no number and no amount).
func readListRow(row []string, line int, cols listColumns, style func(int) parse.NumberStyle) (listRow, bool) {
	cell := func(j int) string {
		if j < len(row) {
			return strings.TrimSpace(row[j])
		}
		return ""
	}
	field := func(f listField) string {
		if j, ok := cols.at[f]; ok {
			return cell(j)
		}
		return ""
	}
	r := listRow{line: line, cells: row}
	fail := func(code, detail string) {
		if r.code == "" {
			r.code, r.detail = code, detail
		}
	}
	// amount reads a money column: ok false when the cell is not a
	// non-negative number; present false when it is empty.
	anyAmount := false
	amount := func(j int, what string) (decimal.Decimal, bool) {
		v := cell(j)
		if v == "" {
			return decimal.Zero, false
		}
		anyAmount = true
		d, neg, ok := parse.ParseAmount(v, style(j))
		if !ok || neg {
			fail(ListRowAmount, fmt.Sprintf("%s: %q is not an amount", what, v))
			return decimal.Zero, false
		}
		return d.Round(2), true
	}

	r.number = model.NormalizeInvoiceNumber(field(lfNumber))
	r.ettn = field(lfETTN)
	r.name = field(lfProducer)
	r.product = field(lfProduct)
	r.unit = field(lfUnit)

	var grossOK, netOK bool
	if j, ok := cols.at[lfGross]; ok {
		r.gross, grossOK = amount(j, "brüt")
	}
	if j, ok := cols.at[lfNet]; ok {
		r.net, netOK = amount(j, "net")
	}
	if j, ok := cols.at[lfStopaj]; ok {
		r.stopaj, _ = amount(j, "stopaj")
	}
	for _, j := range cols.social {
		if d, ok := amount(j, "sgk"); ok && d.IsPositive() {
			r.deductions = append(r.deductions, listDeduction{name: "SGK / Bağ-Kur prim kesintisi", amount: d})
		}
	}
	for _, j := range cols.other {
		if d, ok := amount(j, "kesinti"); ok && d.IsPositive() {
			name := strings.Join(strings.Fields(cols.header[j]), " ")
			r.deductions = append(r.deductions, listDeduction{code: otherDeductionCode(name), name: name, amount: d})
		}
	}
	var qtyOK, priceOK bool
	if j, ok := cols.at[lfQuantity]; ok {
		if v := cell(j); v != "" {
			r.qty, _, qtyOK = parse.ParseAmount(v, style(j))
		}
	}
	if j, ok := cols.at[lfPrice]; ok {
		if v := cell(j); v != "" {
			r.price, _, priceOK = parse.ParseAmount(v, style(j))
		}
	}
	if j, ok := cols.at[lfRate]; ok {
		if d, ok := parse.Rate(cell(j)); ok {
			r.rate = &d
		}
	}

	if r.number == "" {
		if !anyAmount {
			return r, true
		}
		fail(ListRowNumber, "makbuz no is empty")
		return r, false
	}
	if st := parse.Normalize(field(lfStatus)); strings.Contains(st, "iptal") {
		fail(ListRowCancelled, "the makbuz is cancelled")
		return r, false
	}
	if d, ok := parse.ParseDate(field(lfDate)); ok {
		r.date = d
	} else {
		fail(ListRowDate, fmt.Sprintf("tarih %q is not a date", field(lfDate)))
	}
	if _, _, ok := model.ClassifyTaxID(field(lfTaxID)); ok {
		r.taxID = model.DigitsOnly(field(lfTaxID))
	} else {
		fail(ListRowProducer, fmt.Sprintf("producer VKN / TCKN %q is not 10 or 11 digits", field(lfTaxID)))
	}
	if !grossOK && qtyOK && priceOK {
		r.gross, grossOK = r.qty.Mul(r.price).Round(2), true
	}
	if !grossOK && netOK {
		// Only the net: the gross is net + the deductions.
		r.gross, grossOK = r.net.Add(r.stopaj).Add(sumDeductions(r.deductions)), true
	}
	if !grossOK || !r.gross.IsPositive() {
		fail(ListRowGross, "brüt tutar is empty")
		return r, false
	}
	ded := r.stopaj.Add(sumDeductions(r.deductions))
	if netOK && len(cols.other) == 0 {
		// The list has no column for the other deductions (borsa tescil,
		// mera fonu …): what the net leaves out is one "other" deduction,
		// as the XML path books header-only deductions.
		if rest := r.gross.Sub(ded).Sub(r.net).Round(2); rest.IsPositive() {
			r.deductions = append(r.deductions, listDeduction{name: "Diğer kesintiler", amount: rest})
			ded = ded.Add(rest)
		}
	}
	if !netOK {
		r.net = r.gross.Sub(ded)
	}
	if r.gross.Sub(ded).IsNegative() {
		fail(ListRowNegative, fmt.Sprintf("deductions %s exceed the gross %s", ded.StringFixed(2), r.gross.StringFixed(2)))
	}
	return r, false
}

func sumDeductions(ds []listDeduction) decimal.Decimal {
	var s decimal.Decimal
	for _, d := range ds {
		s = s.Add(d.amount)
	}
	return s
}

// otherDeductionCode is the GİB code of a deduction column (borsa tescil
// ücreti 8001, mera fonu 9040), "" for any other.
func otherDeductionCode(header string) string {
	n := parse.Normalize(header)
	switch {
	case strings.Contains(n, "borsa"):
		return "8001"
	case strings.Contains(n, "mera"):
		return "9040"
	}
	return ""
}

// listUnits maps the units a list writes to UN/ECE codes (as in the XML).
var listUnits = map[string]string{
	"kg": "KGM", "kilogram": "KGM", "ton": "TNE", "lt": "LTR", "litre": "LTR",
	"adet": "C62", "ad": "C62", "bas": "C62", "demet": "C62", "m3": "MTQ",
}

func listUnit(s string) string {
	n := strings.ReplaceAll(parse.Normalize(s), " ", "")
	if c, ok := listUnits[n]; ok {
		return c
	}
	return strings.ToUpper(strings.TrimSpace(s))
}

var hundredPercent = decimal.NewFromInt(100)

// mapListMakbuz builds the invoice of one makbuz from its rows.
func mapListMakbuz(rows []listRow, opt Options) *Result {
	first := rows[0]
	m := newMustahsil(opt, model.CaptureExcelImport, MustahsilTypeCode, MustahsilProfile)
	out := &m.res.Invoice
	out.RawPayload["source"] = "gib_excel_list"
	lines := make([]int, len(rows))
	for i, r := range rows {
		lines[i] = r.line
	}
	out.RawPayload["rows"] = lines
	out.InvoiceNumber = first.number
	out.IssueDate = first.date
	out.Period = first.date.Format("2006-01")
	if id, err := uuid.Parse(first.ettn); err == nil {
		// The list's ETTN: the makbuz's XML, uploaded before or after,
		// is the same invoice.
		out.UUID = id.String()
	}
	vkn, tckn, _ := model.ClassifyTaxID(first.taxID)
	out.Counterparty = model.Party{TaxNumber: vkn, IdentityNumber: tckn, Name: first.name, LegalType: "corporate"}
	if vkn == "" {
		out.Counterparty.LegalType = "individual"
	}
	// One source id per makbuz: the same list again is "already there";
	// the XML (another source, higher priority) rewrites it.
	out.SourceID = "excel:" + first.number + "|" + first.taxID + "|" + first.date.Format("2006-01-02")
	out.Currency = "TRY"

	var gross, stopaj, deductions, net decimal.Decimal
	h := sha256.New()
	for i, r := range rows {
		it := model.InvoiceItem{
			LineNo: i + 1, LineType: model.LineGoods, Name: r.product,
			Quantity: r.qty, UnitPrice: r.price, UnitCode: listUnit(r.unit),
			TaxExclusiveAmount: r.gross, LineExtensionAmount: r.gross, TaxInclusiveAmount: r.gross,
			IncomeTaxWithholdingAmount: r.stopaj, TaxBreakdowns: []model.TaxBreakdown{},
		}
		if it.UnitPrice.IsZero() && it.Quantity.IsPositive() {
			it.UnitPrice = r.gross.Div(it.Quantity).Round(4)
		}
		if r.stopaj.IsPositive() {
			rate := r.rate
			if rate == nil {
				p := r.stopaj.Div(r.gross).Mul(hundredPercent).Round(2)
				rate = &p
			}
			it.TaxBreakdowns = append(it.TaxBreakdowns, model.TaxBreakdown{
				Kind: "tax", TaxTypeCode: "0003", Name: "GV STOPAJI", TaxableAmount: r.gross.StringFixed(2),
				TaxAmount: r.stopaj.StringFixed(2), Percent: rate.String(), Currency: "TRY",
			})
			if out.IncomeTaxWithholdingRate == nil {
				p := model.NormalizePercent(*rate)
				out.IncomeTaxWithholdingRate = &p
			}
		}
		for _, d := range r.deductions {
			it.TaxBreakdowns = append(it.TaxBreakdowns, model.TaxBreakdown{
				Kind: "tax", TaxTypeCode: d.code, Name: d.name, TaxableAmount: r.gross.StringFixed(2),
				TaxAmount: d.amount.StringFixed(2), Currency: "TRY",
			})
		}
		out.Items = append(out.Items, it)
		gross = gross.Add(r.gross)
		stopaj = stopaj.Add(r.stopaj)
		deductions = deductions.Add(r.stopaj).Add(sumDeductions(r.deductions))
		net = net.Add(r.net)
		_, _ = h.Write([]byte(strings.Join(r.cells, "\x1f") + "\x1e"))
	}
	m.mustahsilTotals(gross, net, stopaj, deductions, gross)
	out.ContentHash = hex.EncodeToString(h.Sum(nil))
	return m.res
}
