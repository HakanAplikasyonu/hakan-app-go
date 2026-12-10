// Package luca is the "luca" accounting export driver (issue #29, docs/02 §1,
// §3): Luca "Excel Veri Aktarımı" muhasebe fişi files.
//
// The layout (headers, order, date and decimal format, voucher type values)
// is data in templates/fis_<version>.yaml, never code. The default
// "verified-1" follows the header row of Luca's own fiş Excel (15 columns,
// Fiş No … TC/Vergi No); the older "unverified-1" / "unverified-2" layouts
// stay selectable by version.
//
// Rules from the Luca help pages: rows with the same Fiş No and Fiş Tarihi
// form one voucher; at most 50 vouchers per upload; at most 400 lines per
// mahsup voucher. Bigger batches become several files, longer mahsup vouchers
// become several balanced vouchers.
package luca

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"sort"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"github.com/xuri/excelize/v2"

	ae "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/accountingexport"
)

// Name is the driver name.
const Name = "luca"

// DefaultTemplate is used when Config.Template is empty.
const DefaultTemplate = "verified-1"

// ContentType of the produced files.
const ContentType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"

//go:embed templates/*.yaml
var templates embed.FS

func init() {
	ae.Register(Name, func(cfg ae.Config) (ae.Driver, error) {
		v := cfg.Template
		if v == "" {
			v = DefaultTemplate
		}
		t, err := LoadTemplate(templates, v)
		if err != nil {
			return nil, err
		}
		return New(t)
	})
}

// LoadTemplate reads templates/fis_<version>.yaml from fsys.
func LoadTemplate(fsys fs.FS, version string) (ae.Template, error) {
	return ae.LoadTemplate(fsys, fmt.Sprintf("templates/fis_%s.yaml", version))
}

// Versions lists the embedded template versions.
func Versions() []string {
	matches, _ := fs.Glob(templates, "templates/fis_*.yaml")
	out := make([]string, 0, len(matches))
	for _, m := range matches {
		out = append(out, strings.TrimSuffix(strings.TrimPrefix(m, "templates/fis_"), ".yaml"))
	}
	sort.Strings(out)
	return out
}

// Column keys a template may use.
var knownKeys = map[string]bool{
	"entry_no": true, "entry_date": true, "account": true, "debit": true, "credit": true,
	"description": true, "entry_description": true, "entry_type": true, "document_type": true,
	"doc_no": true, "doc_date": true, "quantity": true, "currency": true, "exchange_rate": true,
	"foreign_amount": true, "source_id": true, "ettn": true, "description_source": true, "tax_id": true,
}

// New builds a driver from a template (tests, or a template loaded elsewhere).
func New(t ae.Template) (ae.Driver, error) {
	if t.Driver != Name {
		return nil, fmt.Errorf("%w: template is for driver %q", ae.ErrTemplate, t.Driver)
	}
	if t.File.Format != "xlsx" {
		return nil, fmt.Errorf("%w: file format %q is not supported yet", ae.ErrTemplate, t.File.Format)
	}
	keys := map[string]bool{}
	for _, c := range t.Columns {
		if !knownKeys[c.Key] {
			return nil, fmt.Errorf("%w: unknown column key %q", ae.ErrTemplate, c.Key)
		}
		keys[c.Key] = true
	}
	for _, k := range []string{"entry_no", "entry_date", "account", "debit", "credit"} {
		if !keys[k] {
			return nil, fmt.Errorf("%w: column %q is required by Luca", ae.ErrTemplate, k)
		}
	}
	return &driver{t: t}, nil
}

type driver struct{ t ae.Template }

func (d *driver) Info() ae.DriverInfo {
	return ae.DriverInfo{
		Name: Name, TemplateVer: d.t.Version, Limits: d.t.Limits, EntryTypes: d.t.EntryTypes,
		FileTypes: []string{d.t.File.Format}, Verified: d.t.Verified,
	}
}

// Validate adds the Luca rules to the common checks: the voucher type must be
// in the template, and a mahsup voucher longer than the limit must split into
// balanced vouchers (otherwise blocker).
func (d *driver) Validate(_ context.Context, b ae.Batch) []ae.Issue {
	issues := ae.CommonIssues(b)
	if !d.t.Verified {
		issues = append(issues, ae.Issue{Code: ae.IssueTemplateUnverified, Severity: ae.SeverityWarning,
			Params: map[string]any{"driver": Name, "template": d.t.Version}})
	}
	entries, _ := ae.SelectEntries(b)
	if d.writesDocType() {
		// e-Defter (#780): Evrak No, Evrak Tarihi and Belge Türü of every
		// voucher, so Luca does not list it among "E-Defter uyumsuz fişler".
		issues = append(issues, ae.EDefterIssues(entries, docTypes(b))...)
	}
	for _, e := range entries {
		if _, ok := d.t.EntryTypes[e.Type]; !ok {
			issues = append(issues, ae.Issue{Code: ae.IssueUnsupportedType, Severity: ae.SeverityBlocker, EntryNo: e.No,
				Params: map[string]any{"entry_type": string(e.Type)}})
			continue
		}
		if e.Type == ae.EntryMahsup && d.t.Limits.MaxLinesPerEntry > 0 && len(e.Lines) > d.t.Limits.MaxLinesPerEntry {
			if _, ok := ae.SplitEntry(e, d.t.Limits.MaxLinesPerEntry); !ok {
				issues = append(issues, ae.Issue{Code: ae.IssueSplitImpossible, Severity: ae.SeverityBlocker, EntryNo: e.No,
					Params: map[string]any{"lines": len(e.Lines), "max_lines": d.t.Limits.MaxLinesPerEntry}})
			}
		}
	}
	return issues
}

func (d *driver) Export(ctx context.Context, b ae.Batch, w ae.FileWriter) (ae.Result, error) {
	issues := d.Validate(ctx, b)
	res := ae.Result{Issues: issues}
	if ae.HasBlocker(issues) {
		return res, nil
	}
	entries, groups := d.files(b)
	for _, e := range entries {
		res.EntryIDs = append(res.EntryIDs, e.ID)
	}
	codes := docTypes(b)
	for i, g := range groups {
		s := d.sheet(g, codes)
		s.File = fileName(b.Period, i+1, len(groups))
		data, err := d.WriteSheet(s)
		if err != nil {
			return res, err
		}
		f, err := ae.WriteFile(w, s.File, ContentType, data, len(g))
		if err != nil {
			return res, err
		}
		res.Files = append(res.Files, f)
		for _, v := range g {
			res.AddEntryFile(v.ID, f.Name)
		}
	}
	return res, nil
}

// files is the selected entries and the vouchers of each file: mahsup
// entries longer than the limit split into balanced vouchers (one that
// cannot split stays whole; Validate blocks it before Export), at most
// MaxEntriesPerFile vouchers a file.
func (d *driver) files(b ae.Batch) ([]ae.Entry, [][]ae.Entry) {
	entries, _ := ae.SelectEntries(b)
	var vouchers []ae.Entry
	for _, e := range entries {
		pieces := []ae.Entry{e}
		if e.Type == ae.EntryMahsup {
			if p, ok := ae.SplitEntry(e, d.t.Limits.MaxLinesPerEntry); ok {
				pieces = p
			}
		}
		vouchers = append(vouchers, pieces...)
	}
	return entries, ae.SplitIntoFiles(vouchers, d.t.Limits.MaxEntriesPerFile)
}

// Layout is the template's empty sheet.
func (d *driver) Layout() ae.Sheet {
	name := d.t.File.Sheet
	if name == "" {
		name = "Sheet1"
	}
	cols := make([]ae.SheetColumn, 0, len(d.t.Columns))
	for _, c := range d.t.Columns {
		cols = append(cols, ae.SheetColumn{Key: c.Key, Header: c.Header})
	}
	return ae.Sheet{Name: name, HeaderRow: d.t.File.HeaderRow, Columns: cols, Rows: []ae.SheetRow{}}
}

// Sheets are the files Export writes for b, as data (no validation).
func (d *driver) Sheets(b ae.Batch) []ae.Sheet {
	_, groups := d.files(b)
	codes := docTypes(b)
	out := make([]ae.Sheet, 0, len(groups))
	for i, g := range groups {
		s := d.sheet(g, codes)
		s.File = fileName(b.Period, i+1, len(groups))
		out = append(out, s)
	}
	return out
}

// sheet is one file's rows: every line of every voucher, one cell per
// template column. The only place the column values are worked out; the
// xlsx writer and the Excel view both read it.
func (d *driver) sheet(vouchers []ae.Entry, codes map[string]string) ae.Sheet {
	s := d.Layout()
	s.Entries = len(vouchers)
	for _, e := range vouchers {
		for _, l := range e.Lines {
			row := ae.SheetRow{EntryID: e.ID, EntryNo: e.No, LineNo: l.LineNo, Cells: make([]*ae.Cell, len(d.t.Columns))}
			for i, c := range d.t.Columns {
				row.Cells[i] = d.cell(c, e, l, codes)
			}
			s.Rows = append(s.Rows, row)
		}
	}
	return s
}

// Excel's built-in "0.00" (number format 2), as in the file Luca accepted
// (#780), and the format of date cells.
const (
	moneyFormat = "0.00"
	dateFormat  = "dd.mm.yyyy"
)

// WriteSheet writes a sheet as an xlsx workbook.
func (d *driver) WriteSheet(s ae.Sheet) ([]byte, error) {
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	sheet := "Sheet1"
	if s.Name != "" && s.Name != sheet {
		if err := f.SetSheetName(sheet, s.Name); err != nil {
			return nil, err
		}
		sheet = s.Name
	}
	money, err := f.NewStyle(&excelize.Style{NumFmt: 2})
	if err != nil {
		return nil, err
	}
	dateFmt := dateFormat
	dateStyle, err := f.NewStyle(&excelize.Style{CustomNumFmt: &dateFmt})
	if err != nil {
		return nil, err
	}
	hr := max(s.HeaderRow, 1)
	for i, c := range s.Columns {
		ref, _ := excelize.CoordinatesToCellName(i+1, hr)
		if err := f.SetCellStr(sheet, ref, c.Header); err != nil {
			return nil, err
		}
	}
	for r, row := range s.Rows {
		for i, c := range row.Cells {
			if c == nil {
				continue
			}
			ref, _ := excelize.CoordinatesToCellName(i+1, hr+1+r)
			if err := putCell(f, sheet, ref, c, money, dateStyle); err != nil {
				return nil, err
			}
		}
	}
	buf, err := f.WriteToBuffer()
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// putCell writes one cell.
func putCell(f *excelize.File, sheet, ref string, c *ae.Cell, money, dateStyle int) error {
	switch c.Kind {
	case ae.CellNumber:
		v, err := decimal.NewFromString(c.Value)
		if err != nil {
			return fmt.Errorf("luca: cell %s: %w", ref, err)
		}
		if err := f.SetCellFloat(sheet, ref, v.InexactFloat64(), -1, 64); err != nil {
			return err
		}
		if c.Format == "" {
			// A quantity: Excel's general format.
			return nil
		}
		return f.SetCellStyle(sheet, ref, ref, money)
	case ae.CellDate:
		t, err := time.Parse(time.DateOnly, c.Value)
		if err != nil {
			return fmt.Errorf("luca: cell %s: %w", ref, err)
		}
		if err := f.SetCellValue(sheet, ref, t); err != nil {
			return err
		}
		return f.SetCellStyle(sheet, ref, ref, dateStyle)
	}
	return f.SetCellStr(sheet, ref, c.Value)
}

func textCell(v string) *ae.Cell {
	if v == "" {
		return nil
	}
	return &ae.Cell{Kind: ae.CellText, Value: v}
}

// cell is one column's value for a line (nil = empty).
func (d *driver) cell(c ae.Column, e ae.Entry, l ae.Line, codes map[string]string) *ae.Cell {
	switch c.Key {
	case "entry_no":
		return &ae.Cell{Kind: ae.CellText, Value: e.No}
	case "entry_date":
		return dateCell(c, e.Date)
	case "doc_date":
		if l.DocDate == nil {
			return nil
		}
		return dateCell(c, *l.DocDate)
	case "account":
		return &ae.Cell{Kind: ae.CellText, Value: l.Account}
	case "debit":
		return sideCell(c, l.Debit, l.Credit)
	case "credit":
		return sideCell(c, l.Credit, l.Debit)
	case "quantity":
		if l.Quantity == nil {
			return nil
		}
		return quantityCell(c, *l.Quantity)
	case "exchange_rate", "foreign_amount":
		v := map[string]*decimal.Decimal{"quantity": l.Quantity, "exchange_rate": l.ExchangeRate, "foreign_amount": l.ForeignAmount}[c.Key]
		if v == nil {
			return nil
		}
		return amountCell(c, *v)
	case "description_source":
		return textCell(sourceDescription(c.Pattern, firstNonEmpty(l.Description, e.Description), l.Source.ETTN))
	}
	return textCell(map[string]string{
		"description":       firstNonEmpty(l.Description, e.Description),
		"ettn":              l.Source.ETTN,
		"entry_description": e.Description,
		"entry_type":        d.t.EntryTypes[e.Type],
		// The office's Luca code of the document kind (FT, MK …), never
		// HAKAN's own value: Luca does not know "invoice_sales".
		"document_type": ae.LucaDocType(e.DocumentType, codes),
		"doc_no":        l.DocNo,
		"currency":      l.Currency,
		"source_id":     l.Source.ID,
		"tax_id":        l.TaxID,
	}[c.Key])
}

// dateCell is an Excel date cell (the day: dates carry no time), or text in
// Column.Format when the template asks for one (Go layout, e.g.
// "02.01.2006").
func dateCell(c ae.Column, t time.Time) *ae.Cell {
	if c.Format != "" {
		return &ae.Cell{Kind: ae.CellText, Value: t.Format(c.Format)}
	}
	return &ae.Cell{Kind: ae.CellDate, Value: t.Format(time.DateOnly), Format: dateFormat}
}

// sideCell is a line's Borç or Alacak. A numeric cell whose side is zero
// while the other side carries the amount stays empty, as in Luca's own fiş
// Excel: a "0,00" on every row read as "all amounts are zero" (#780).
func sideCell(c ae.Column, v, other decimal.Decimal) *ae.Cell {
	if c.Decimal == "" && v.IsZero() && !other.IsZero() {
		return nil
	}
	return amountCell(c, v)
}

// amountCell is a numeric cell, or text with the template's decimal
// separator when Column.Decimal is set.
func amountCell(c ae.Column, v decimal.Decimal) *ae.Cell {
	if c.Decimal != "" {
		return &ae.Cell{Kind: ae.CellText, Value: strings.Replace(v.StringFixed(2), ".", c.Decimal, 1)}
	}
	return &ae.Cell{Kind: ae.CellNumber, Value: v.String(), Format: moneyFormat}
}

// quantityCell is Miktar (#1160): a plain number with the decimals it has
// (2, 2.5, 0.125), not the money format; text with the template's decimal
// separator when Column.Decimal is set.
func quantityCell(c ae.Column, v decimal.Decimal) *ae.Cell {
	if c.Decimal != "" {
		return &ae.Cell{Kind: ae.CellText, Value: strings.Replace(v.String(), ".", c.Decimal, 1)}
	}
	return &ae.Cell{Kind: ae.CellNumber, Value: v.String()}
}

func fileName(period string, n, total int) string {
	base := "luca_fis"
	if period != "" {
		base += "_" + period
	}
	if total > 1 {
		return fmt.Sprintf("%s_%d.xlsx", base, n)
	}
	return base + ".xlsx"
}

// docTypes is the batch's Luca belge türü codes (defaults when unset).
func docTypes(b ae.Batch) map[string]string {
	if b.Settings.LucaDocTypes != nil {
		return b.Settings.LucaDocTypes
	}
	return ae.LucaDocTypes(nil)
}

// writesDocType: the template has a Belge Türü column.
func (d *driver) writesDocType() bool {
	for _, c := range d.t.Columns {
		if c.Key == "document_type" {
			return true
		}
	}
	return false
}

// sourceDescription fills a description_source pattern. Placeholders:
// {description}, {ettn}. A segment whose placeholder is empty is dropped
// with the literal text that leads it ("{description} ETTN:{ettn}" with no
// ETTN gives just the description). Empty pattern: "{description} ETTN:{ettn}".
func sourceDescription(pattern, description, ettn string) string {
	if pattern == "" {
		pattern = "{description} ETTN:{ettn}"
	}
	vals := map[string]string{"description": description, "ettn": ettn}
	var out strings.Builder
	rest := pattern
	for rest != "" {
		open := strings.Index(rest, "{")
		if open < 0 {
			out.WriteString(rest)
			break
		}
		end := strings.Index(rest[open:], "}")
		if end < 0 {
			out.WriteString(rest)
			break
		}
		lead, key := rest[:open], rest[open+1:open+end]
		rest = rest[open+end+1:]
		v, known := vals[key]
		if !known {
			out.WriteString(lead + "{" + key + "}")
			continue
		}
		if v == "" {
			continue
		}
		if out.Len() == 0 {
			lead = strings.TrimLeft(lead, " ")
		}
		out.WriteString(lead + v)
	}
	return strings.TrimSpace(out.String())
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
