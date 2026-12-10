package luca

import (
	"bytes"
	"fmt"
	"strconv"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	ae "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/accountingexport"
)

// sheetBatch is a fake period: 53 vouchers (two files), lines with every
// optional value, an ETTN and a document date.
func sheetBatch() ae.Batch {
	docDay := time.Date(2026, 10, 3, 0, 0, 0, 0, time.UTC)
	qty, rate, foreign := d("3"), d("1.2345"), d("81.01")
	b := ae.Batch{Period: "2026-10"}
	for i := 1; i <= 53; i++ {
		no := strconv.Itoa(i)
		amt := fmt.Sprintf("%d.%02d", 100+i, i%100)
		e := entry(no, day.AddDate(0, 0, i%10), dr("770.01", amt), cr("320.01", amt))
		e.DocumentType = "invoice_purchase"
		e.Lines[0].LineNo, e.Lines[1].LineNo = 1, 2
		e.Lines[0].Description = "test gider " + no
		e.Lines[0].DocNo, e.Lines[0].DocDate = "TST2026"+no, &docDay
		e.Lines[1].TaxID = "TEST-VKN-" + no
		e.Lines[1].Source = ae.SourceRef{Kind: "invoice", ID: no, ETTN: "test-ettn-" + no}
		if i%5 == 0 {
			e.Lines[0].Quantity, e.Lines[0].Currency = &qty, "USD"
			e.Lines[0].ExchangeRate, e.Lines[0].ForeignAmount = &rate, &foreign
		}
		b.Entries = append(b.Entries, e)
	}
	return b
}

// TestSheetsMatchWrittenFiles: for every template, the sheets the Excel
// view shows and the xlsx files Export writes hold the same cells: same
// file names, header row, values, types and number formats.
func TestSheetsMatchWrittenFiles(t *testing.T) {
	for _, v := range Versions() {
		t.Run(v, func(t *testing.T) {
			drv, err := ae.Open(Name, ae.Config{Template: v})
			if err != nil {
				t.Fatal(err)
			}
			sd, ok := drv.(ae.SheetDriver)
			if !ok {
				t.Fatal("luca driver is not a SheetDriver")
			}
			b := sheetBatch()
			res, w := run(t, drv, b)
			sheets := sd.Sheets(b)
			if len(sheets) != 2 || len(res.Files) != 2 {
				t.Fatalf("sheets %d, files %d; want 2", len(sheets), len(res.Files))
			}
			for i, s := range sheets {
				if s.File != res.Files[i].Name || s.Entries != res.Files[i].Entries {
					t.Fatalf("sheet %d is %s/%d, file %s/%d", i, s.File, s.Entries, res.Files[i].Name, res.Files[i].Entries)
				}
				data, _ := w.File(s.File)
				compareSheet(t, s, data)
				// The shown sheet written again holds the same cells.
				again, err := sd.WriteSheet(s)
				if err != nil {
					t.Fatal(err)
				}
				compareSheet(t, s, again)
			}
			first := sheets[0].Rows[0]
			if first.EntryID != "id-1" || first.EntryNo != "1" || first.LineNo != 1 || sheets[0].Rows[1].LineNo != 2 {
				t.Fatalf("row source: %+v / %+v", first, sheets[0].Rows[1])
			}
		})
	}
}

func compareSheet(t *testing.T, s ae.Sheet, data []byte) {
	t.Helper()
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	name := f.GetSheetList()[0]
	if name != s.Name {
		t.Fatalf("sheet name %q, shown %q", name, s.Name)
	}
	got, err := f.GetRows(name, excelize.Options{RawCellValue: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != s.HeaderRow+len(s.Rows) {
		t.Fatalf("%s: %d rows in the file, %d header + %d shown", s.File, len(got), s.HeaderRow, len(s.Rows))
	}
	for i, c := range s.Columns {
		if h := cellAt(got[s.HeaderRow-1], i); h != c.Header {
			t.Fatalf("header %d: file %q, shown %q", i, h, c.Header)
		}
	}
	for r, row := range s.Rows {
		fileRow := got[s.HeaderRow+r]
		if n := len(fileRow); n > len(row.Cells) {
			t.Fatalf("row %d: file has %d cells, shown %d", r, n, len(row.Cells))
		}
		for i, c := range row.Cells {
			raw := cellAt(fileRow, i)
			ref, _ := excelize.CoordinatesToCellName(i+1, s.HeaderRow+1+r)
			if c == nil {
				if raw != "" {
					t.Fatalf("%s: file %q, shown empty", ref, raw)
				}
				continue
			}
			typ, err := f.GetCellType(name, ref)
			if err != nil {
				t.Fatal(err)
			}
			switch c.Kind {
			case ae.CellText:
				if raw != c.Value || (typ != excelize.CellTypeSharedString && typ != excelize.CellTypeInlineString) {
					t.Fatalf("%s: file %q (type %v), shown text %q", ref, raw, typ, c.Value)
				}
			case ae.CellNumber:
				want, _ := d(c.Value).Float64()
				gotF, err := strconv.ParseFloat(raw, 64)
				// Amounts carry 0.00 (format 2); Miktar is a plain number
				// (general, no format; #1160).
				wantFmt := 2
				if c.Format == "" {
					wantFmt = 0
				}
				if err != nil || gotF != want || numFmt(t, f, name, ref) != wantFmt {
					t.Fatalf("%s: file %q fmt %d, shown number %s", ref, raw, numFmt(t, f, name, ref), c.Value)
				}
			case ae.CellDate:
				serial, err := strconv.ParseFloat(raw, 64)
				if err != nil {
					t.Fatalf("%s: file %q is not a date serial", ref, raw)
				}
				day, err := excelize.ExcelDateToTime(serial, false)
				if err != nil || day.Format(time.DateOnly) != c.Value {
					t.Fatalf("%s: file %v, shown date %s", ref, day, c.Value)
				}
				st, _ := f.GetCellStyle(name, ref)
				style, _ := f.GetStyle(st)
				if style == nil || style.CustomNumFmt == nil || *style.CustomNumFmt != c.Format {
					t.Fatalf("%s: date format differs from %q", ref, c.Format)
				}
			default:
				t.Fatalf("%s: unknown kind %q", ref, c.Kind)
			}
		}
	}
}

func numFmt(t *testing.T, f *excelize.File, sheet, ref string) int {
	t.Helper()
	st, err := f.GetCellStyle(sheet, ref)
	if err != nil {
		t.Fatal(err)
	}
	style, err := f.GetStyle(st)
	if err != nil || style == nil {
		return -1
	}
	return style.NumFmt
}

// TestSheetsShowBlockedBatch: an unbalanced voucher blocks Export but the
// Excel view still shows it.
func TestSheetsShowBlockedBatch(t *testing.T) {
	drv, _ := ae.Open(Name, ae.Config{})
	b := ae.Batch{Period: "2026-10", Entries: []ae.Entry{entry("1", day, dr("770.01", "10"), cr("320.01", "9"))}}
	res, w := run(t, drv, b)
	if len(res.Files) != 0 || len(w.Names()) != 0 {
		t.Fatalf("blocked batch wrote %v", w.Names())
	}
	sheets := drv.(ae.SheetDriver).Sheets(b)
	if len(sheets) != 1 || len(sheets[0].Rows) != 2 || sheets[0].File != "luca_fis_2026-10.xlsx" {
		t.Fatalf("sheets: %+v", sheets)
	}
}
