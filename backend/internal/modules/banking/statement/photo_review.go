package statement

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"github.com/shopspring/decimal"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking"
)

// Photo and scanned statements with a review step (#1167). The photos (or
// the pages of a scanned PDF) are read into one table per page; the office
// sees the rows, the balance check and the row that breaks it, corrects a
// misread cell if needed and sends the reviewed pages back as the upload
// file (PhotoTableDoc). The import then runs exactly like any statement
// (account, duplicates, invoice matching) without reading the photos again,
// and a table whose balances do not add up is still refused.

// MaxPhotoPages bounds the photos (pages) of one statement.
const MaxPhotoPages = 10

// PhotoTableKind marks the reviewed table document.
const PhotoTableKind = "bank_statement_photo_table"

// ErrScannedNeedsReview: a scanned PDF sent with the review flag; the
// screen reads it with the review step instead of importing it directly.
var ErrScannedNeedsReview = errors.New("statement: scanned PDF; read it with the review step")

// PhotoTableDoc is the reviewed table of a photographed or scanned
// statement: each page's rows as read (and as the office corrected them),
// in page order. Every page starts with its header row; an account row
// ("Hesap", IBAN) may come before it.
type PhotoTableDoc struct {
	Kind  string       `json:"kind"`
	Pages [][][]string `json:"pages"`
}

// photoTableOf reads an uploaded reviewed table; ok is false for any other
// file.
func photoTableOf(data []byte) (PhotoTableDoc, bool) {
	t := bytes.TrimSpace(data)
	if len(t) == 0 || t[0] != '{' || !bytes.Contains(head(t, 128), []byte(PhotoTableKind)) {
		return PhotoTableDoc{}, false
	}
	var doc PhotoTableDoc
	if err := json.Unmarshal(t, &doc); err != nil || doc.Kind != PhotoTableKind {
		return PhotoTableDoc{}, false
	}
	return doc, true
}

// Limits of a reviewed table (the reader's own limits, with room for
// edits).
const (
	maxPhotoCells    = 40
	maxPhotoCellRune = 500
)

// ValidatePhotoPages checks the size of reviewed pages.
func ValidatePhotoPages(pages [][][]string) error {
	if len(pages) == 0 || len(pages) > MaxPhotoPages {
		return fmt.Errorf("%w: %d pages (1-%d)", ErrInvalidOverrides, len(pages), MaxPhotoPages)
	}
	for _, p := range pages {
		if len(p) > maxPhotoRows {
			return fmt.Errorf("%w: a page has %d rows", ErrInvalidOverrides, len(p))
		}
		for _, r := range p {
			if len(r) > maxPhotoCells {
				return fmt.Errorf("%w: a row has %d cells", ErrInvalidOverrides, len(r))
			}
			for _, c := range r {
				if len([]rune(c)) > maxPhotoCellRune {
					return fmt.Errorf("%w: a cell is too long", ErrInvalidOverrides)
				}
			}
		}
	}
	return nil
}

// rowOrigin is where a joined row came from: page and row, 1-based.
type rowOrigin struct{ Page, Row int }

// joinPhotoPages joins the pages in order. A later page's rows up to and
// including its header row are dropped (an account row above the header
// too); a page without a recognisable header loses its first row (the
// reader always writes one). origins maps every joined row to its page row.
func joinPhotoPages(pages [][][]string, format string, tpls []Template) ([][]string, []rowOrigin) {
	var rows [][]string
	var origins []rowOrigin
	for p, page := range pages {
		from := 0
		if p > 0 && len(page) > 0 {
			from = 1
			if hdr, _, _ := findHeader(page, format, tpls); hdr >= 0 {
				from = hdr + 1
			}
		}
		for r := from; r < len(page); r++ {
			rows = append(rows, page[r])
			origins = append(origins, rowOrigin{Page: p + 1, Row: r + 1})
		}
	}
	return rows, origins
}

// Labels of the opening and closing balance rows of a paper statement
// (normalised: upper case, no Turkish letters).
var (
	openingLabels = []string{"DEVREDEN", "DEVIR BAKIYE", "ONCEKI BAKIYE", "ACILIS BAKIYE", "GECEN DONEM", "NAKLI YEKUN", "ONCEKI SAYFA"}
	closingLabels = []string{"KAPANIS BAKIYE", "DONEM SONU BAKIYE", "SON BAKIYE", "GUN SONU BAKIYE", "HESAP BAKIYESI"}
)

func hasLabel(row []string, labels []string) bool {
	for _, c := range row {
		n := banking.NormalizeDescription(c)
		for _, l := range labels {
			if strings.Contains(n, l) {
				return true
			}
		}
	}
	return false
}

// rowBalance is the balance written on an opening / closing row: the
// balance column's cell, else the last cell that is an amount.
func rowBalance(row []string, cols map[column]int) (decimal.Decimal, bool) {
	if b := cell(row, cols, colBalance); b != "" {
		if d, err := parseAmount(b); err == nil {
			return d, true
		}
	}
	for i := len(row) - 1; i >= 0; i-- {
		c := strings.TrimSpace(row[i])
		if c == "" || strings.IndexFunc(c, unicode.IsDigit) < 0 {
			continue
		}
		if _, _, err := parseDate(c); err == nil {
			continue
		}
		if d, err := parseAmount(c); err == nil {
			return d, true
		}
	}
	return decimal.Decimal{}, false
}

// balanceRows takes the opening ("Devreden") and closing balance rows out
// of the movement rows (they are emptied, so row numbers stay): the first
// opening row and the last closing row are the statement's balances; a
// later page's "devreden" carry-over row is only dropped.
func balanceRows(rows [][]string, format string, tpls []Template) ([][]string, *decimal.Decimal, *decimal.Decimal) {
	hdr, cols, _ := findHeader(rows, format, tpls)
	if hdr < 0 {
		return rows, nil, nil
	}
	out := make([][]string, len(rows))
	copy(out, rows)
	var opening, closing *decimal.Decimal
	moved := false
	for i := hdr + 1; i < len(out); i++ {
		row := out[i]
		if blank(row) {
			continue
		}
		_, _, dateErr := parseDate(cell(row, cols, colDate))
		hasAmount := nonZero(cell(row, cols, colAmount)) || nonZero(cell(row, cols, colDebit)) || nonZero(cell(row, cols, colCredit))
		isOpen, isClose := hasLabel(row, openingLabels), hasLabel(row, closingLabels)
		switch {
		case (isOpen || isClose) && (!hasAmount || dateErr != nil):
			// A movement whose description holds the word keeps its
			// date and amount; a row without either is a balance row. A
			// "devreden" row after the first movement is a page's
			// carry-over: dropped, not the opening balance.
			if d, ok := rowBalance(row, cols); ok {
				v := d
				switch {
				case isOpen && opening == nil && !moved:
					opening = &v
				case isClose:
					closing = &v
				}
			}
			out[i] = nil
		case dateErr != nil && (isFooter(row) || hasLabel(row, []string{"TOPLAM"})):
			// A page total ("TOPLAM") between pages would end the table.
			out[i] = nil
		default:
			moved = true
		}
	}
	return out, opening, closing
}

// BalanceBreakError is a photo, scanned or text PDF statement whose
// balances do not add up: nothing is imported. Line is the movement at
// which the check fails (nil for a whole-statement mismatch); Row is its
// table row (1-based, joined pages) and Origin its page row.
type BalanceBreakError struct {
	Gap    Gap
	Line   *Line
	Row    int
	Origin *rowOrigin
}

func (e *BalanceBreakError) Error() string { return ErrPDFBalance.Error() + ": " + e.Gap.Reason }

// Is makes errors.Is(err, ErrPDFBalance) true.
func (e *BalanceBreakError) Is(target error) bool { return target == ErrPDFBalance }

// checkPhotoBalances: the running balance from the opening balance through
// every line to the closing balance. A table without any balance cannot be
// checked and is refused.
func checkPhotoBalances(st Statement) (*Gap, error) {
	n := len(st.Lines)
	hasBal := st.Lines[0].BalanceAfter != nil
	if !hasBal && (st.Opening == nil || st.Closing == nil) {
		return nil, fmt.Errorf("%w: no balance column", ErrPDFBalance)
	}
	if hasBal && st.Opening != nil {
		exp := st.Opening.Amount.Add(signed(st.Lines[0]))
		cur := decimal.RequireFromString(*st.Lines[0].BalanceAfter)
		if exp.Sub(cur).Abs().GreaterThan(tolerance) {
			return &Gap{AfterSequence: 0, Expected: exp, Actual: cur, Code: GapRunning,
				Reason: fmt.Sprintf("satır 1: devreden bakiye ± tutar = %s, bakiye %s", exp.StringFixed(2), cur.StringFixed(2))}, nil
		}
	}
	if g := CheckRunning(st.Lines); g != nil {
		return g, nil
	}
	if last := st.Lines[n-1]; last.BalanceAfter != nil && st.Closing != nil {
		cur := decimal.RequireFromString(*last.BalanceAfter)
		if cur.Sub(st.Closing.Amount).Abs().GreaterThan(tolerance) {
			return &Gap{AfterSequence: n - 1, Expected: cur, Actual: st.Closing.Amount, Code: GapClosing,
				Reason: fmt.Sprintf("son bakiye %s, kapanış %s", cur.StringFixed(2), st.Closing.Amount.StringFixed(2))}, nil
		}
	}
	if g := CheckBlock(st); g != nil {
		g.AfterSequence = n - 1
		return g, nil
	}
	return nil, nil
}

// lineRow is the table row (1-based) a line was read from; 0 if unknown.
func lineRow(l Line) int {
	if r, ok := l.Raw["row"].(int); ok {
		return r
	}
	return 0
}

// photoStatement reads the joined rows of a photographed or scanned
// statement: the opening / closing rows become the statement's balances
// and every balance must add up (BalanceBreakError otherwise).
func photoStatement(rows [][]string, origins []rowOrigin, format string, tpls []Template) (Statement, error) {
	rows, opening, closing := balanceRows(rows, format, tpls)
	st, err := ParseTabularWith(rows, format, tpls)
	if err != nil {
		return st, err
	}
	for i := range st.Lines {
		st.Lines[i].CaptureMethod = banking.CapturePDF
	}
	first, last := st.Lines[0].TransactionDate, st.Lines[len(st.Lines)-1].TransactionDate
	if opening != nil {
		st.Opening = &Balance{Date: first, Amount: *opening}
	}
	if closing != nil {
		st.Closing = &Balance{Date: last, Amount: *closing}
	}
	g, err := checkPhotoBalances(st)
	if err != nil {
		return st, err
	}
	if g != nil {
		e := &BalanceBreakError{Gap: *g}
		if g.AfterSequence >= 0 && g.AfterSequence < len(st.Lines) {
			l := st.Lines[g.AfterSequence]
			e.Line = &l
			e.Row = lineRow(l)
			if e.Row > 0 && e.Row <= len(origins) {
				o := origins[e.Row-1]
				e.Origin = &o
			}
		}
		return st, e
	}
	return st, nil
}

// photoTableStatement reads an uploaded reviewed table.
func photoTableStatement(doc PhotoTableDoc, tpls []Template) (Statement, error) {
	if err := ValidatePhotoPages(doc.Pages); err != nil {
		return Statement{}, err
	}
	rows, origins := joinPhotoPages(doc.Pages, FormatPhoto, tpls)
	st, err := photoStatement(rows, origins, FormatPhoto, tpls)
	st.Format = FormatPhoto
	return st, err
}

// PhotoIssue is the balance break of a reviewed table, for the screen.
type PhotoIssue struct {
	// Code: RUNNING_BALANCE_BREAK, CLOSING_MISMATCH or NO_BALANCE.
	Code string `json:"code"`
	// Page and Row (1-based) of the movement at which the check fails; 0
	// when the whole statement does not add up.
	Page        int    `json:"page"`
	Row         int    `json:"row"`
	Date        string `json:"date,omitempty"`
	Description string `json:"description,omitempty"`
	Amount      string `json:"amount,omitempty"`
	Direction   string `json:"direction,omitempty"`
	Expected    string `json:"expected,omitempty"`
	Actual      string `json:"actual,omitempty"`
}

// PhotoRowError is a row of the photo that could not be read.
type PhotoRowError struct {
	Page   int    `json:"page"`
	Row    int    `json:"row"`
	Reason string `json:"reason"`
}

// PhotoReview is what the review step shows: the pages as read, the
// movements' summary and the balance check.
type PhotoReview struct {
	Pages      [][][]string    `json:"pages"`
	Lines      int             `json:"lines"`
	From       string          `json:"from,omitempty"`
	To         string          `json:"to,omitempty"`
	TotalIn    string          `json:"total_in"`
	TotalOut   string          `json:"total_out"`
	Opening    *string         `json:"opening_balance,omitempty"`
	Closing    *string         `json:"closing_balance,omitempty"`
	IBAN       string          `json:"iban,omitempty"`
	BankID     string          `json:"bank_id,omitempty"`
	HasBalance bool            `json:"has_balance"`
	Balanced   bool            `json:"balanced"`
	Issue      *PhotoIssue     `json:"issue,omitempty"`
	RowErrors  []PhotoRowError `json:"row_errors,omitempty"`
}

// ReviewPhotoPages checks pages read from photos (or corrected by the
// office). A table whose movements cannot be found is ErrLayoutUnknown or
// a parse error; a balance break is reported in Issue, not as an error.
func ReviewPhotoPages(pages [][][]string, tpls []Template) (PhotoReview, error) {
	rev := PhotoReview{Pages: pages, TotalIn: "0.00", TotalOut: "0.00"}
	if err := ValidatePhotoPages(pages); err != nil {
		return rev, err
	}
	rows, origins := joinPhotoPages(pages, FormatPhoto, tpls)
	st, err := photoStatement(rows, origins, FormatPhoto, tpls)
	var be *BalanceBreakError
	switch {
	case err == nil:
		rev.Balanced = true
	case errors.As(err, &be):
		is := &PhotoIssue{Code: be.Gap.Code, Expected: be.Gap.Expected.StringFixed(2), Actual: be.Gap.Actual.StringFixed(2)}
		if be.Origin != nil {
			is.Page, is.Row = be.Origin.Page, be.Origin.Row
		}
		if be.Line != nil {
			is.Date = be.Line.TransactionDate.Format("2006-01-02")
			is.Description = be.Line.Description
			is.Amount = be.Line.Amount
			is.Direction = string(be.Line.Direction)
		}
		rev.Issue = is
	case errors.Is(err, ErrPDFBalance) && len(st.Lines) > 0:
		rev.Issue = &PhotoIssue{Code: "NO_BALANCE"}
	default:
		return rev, err
	}
	rev.Lines = len(st.Lines)
	rev.IBAN, rev.BankID = st.AccountIBAN, st.BankID
	rev.HasBalance = st.Lines[0].BalanceAfter != nil || (st.Opening != nil && st.Closing != nil)
	rev.From = st.Lines[0].TransactionDate.Format("2006-01-02")
	rev.To = st.Lines[len(st.Lines)-1].TransactionDate.Format("2006-01-02")
	in, out := decimal.Zero, decimal.Zero
	for _, l := range st.Lines {
		if l.Direction == banking.DirIn {
			in = in.Add(decimal.RequireFromString(l.Amount))
		} else {
			out = out.Add(decimal.RequireFromString(l.Amount))
		}
	}
	rev.TotalIn, rev.TotalOut = in.StringFixed(2), out.StringFixed(2)
	if st.Opening != nil {
		v := st.Opening.Amount.StringFixed(2)
		rev.Opening = &v
	}
	if st.Closing != nil {
		v := st.Closing.Amount.StringFixed(2)
		rev.Closing = &v
	}
	for _, e := range st.Errors {
		pe := PhotoRowError{Row: e.Row, Reason: e.Reason}
		if e.Row > 0 && e.Row <= len(origins) {
			pe.Page, pe.Row = origins[e.Row-1].Page, origins[e.Row-1].Row
		}
		rev.RowErrors = append(rev.RowErrors, pe)
	}
	return rev, nil
}

// PhotoReadRequest is one statement's photos, or one scanned PDF, to read
// for the review step.
type PhotoReadRequest struct {
	OrganizationID int64
	TaxpayerID     int64
	// Files in page order: images, or a single PDF.
	Files [][]byte
}

// ReadPhotoPages reads every photo (or every page of a scanned PDF) into
// its own table, in page order. Without a reader, with statement AI turned
// off or when a page cannot be read it is ErrPhotoUnreadable.
func (im *Importer) ReadPhotoPages(ctx context.Context, req PhotoReadRequest) ([][][]string, error) {
	if len(req.Files) == 0 || len(req.Files) > MaxPhotoPages {
		return nil, fmt.Errorf("%w: %d files (1-%d)", ErrUnsupported, len(req.Files), MaxPhotoPages)
	}
	if im.photo == nil {
		return nil, ErrPhotoUnreadable
	}
	ai, err := im.columnAI(ctx, req.OrganizationID)
	if err != nil {
		return nil, err
	}
	if im.ai != nil && ai == nil {
		return nil, ErrPhotoUnreadable
	}
	type img struct {
		media string
		data  []byte
	}
	var imgs []img
	for _, f := range req.Files {
		if m := photoMedia(f); m != "" {
			imgs = append(imgs, img{m, f})
			continue
		}
		if !bytes.HasPrefix(f, []byte("%PDF")) || len(req.Files) != 1 {
			return nil, fmt.Errorf("%w: send photos or one scanned PDF", ErrUnsupported)
		}
		pages, err := rasterizePDF(ctx, f)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrScannedPDF, err)
		}
		for _, p := range pages {
			imgs = append(imgs, img{"image/png", p})
		}
	}
	out := make([][][]string, 0, len(imgs))
	for i, p := range imgs {
		t, err := im.photo.ReadTable(ctx, PhotoRequest{OrganizationID: req.OrganizationID, TaxpayerID: req.TaxpayerID, MediaType: p.media, Data: p.data})
		if err != nil {
			return nil, fmt.Errorf("%w: page %s: %v", ErrPhotoUnreadable, strconv.Itoa(i+1), err)
		}
		out = append(out, t)
	}
	return out, nil
}

// PhotoTemplates are the office's saved layouts (the review reads the
// table with them like the import does).
func (im *Importer) PhotoTemplates(ctx context.Context, org int64) ([]Template, error) {
	return im.officeTemplates(ctx, org)
}
