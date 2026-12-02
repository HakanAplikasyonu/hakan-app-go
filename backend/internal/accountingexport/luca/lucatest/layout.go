// Package lucatest checks a HAKAN Luca fiş Excel against the layout of a
// file Luca accepted (#780, Oğuz's "elle düzeltilmiş" import). Only the
// structure of that file is kept here, never its firm, tax id or amounts:
//
//   - one header row, the 15 Luca columns in this order, text cells;
//   - Fiş No, Hesap Kodu, Evrak No, Belge Türü: text cells (a number would
//     lose leading zeros and dots: "100.01" → 100.01);
//   - Fiş Tarihi / Evrak Tarihi: date cells (numbers with a dd.mm.yyyy
//     format), not text;
//   - Borç / Alacak: number cells with two decimals; on each row exactly
//     one side carries the amount and the other cell is empty (a "0,00"
//     there read as "every amount is zero");
//   - no formula, no merged cell, nothing right of the 15 columns and no
//     total row: every data row is a line of a fiş with its account;
//   - every fiş is balanced.
//
// HAKAN adds what that file left empty: every row carries an Evrak No and a
// Belge Türü (without them the fiş lands among Luca's "e-Defter uyumsuz
// fişler", hata 20042).
package lucatest

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/shopspring/decimal"
	"github.com/xuri/excelize/v2"
)

// Header is Luca's fiş Excel header row, column by column.
var Header = []string{"Fiş No", "Fiş Tarihi", "Fiş Açıklama", "Hesap Kodu", "Evrak No", "Evrak Tarihi", "Detay Açıklama",
	"Borç", "Alacak", "Miktar", "Belge Türü", "Para Birimi", "Kur", "Döviz Tutar", "TC/Vergi No"}

const (
	colNo, colDate, colAccount, colDocNo, colDocDate = 0, 1, 3, 4, 5
	colDebit, colCredit, colQty, colDocType          = 7, 8, 9, 10
	colRate, colForeign                              = 12, 13
)

type cell struct {
	ref    string
	typ    excelize.CellType
	raw    string
	fmt    string // number format code ("" = General)
	builtn int
}

// Problems lists every way data differs from the accepted layout; nil when
// it matches. err is only for a file that does not open.
func Problems(data []byte) ([]string, error) {
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	sheet := f.GetSheetName(0)
	var out []string
	add := func(format string, a ...any) { out = append(out, fmt.Sprintf(format, a...)) }
	if m, _ := f.GetMergeCells(sheet); len(m) > 0 {
		add("merged cells %d", len(m))
	}
	rows, err := f.GetRows(sheet, excelize.Options{RawCellValue: true})
	if err != nil {
		return nil, err
	}
	if len(rows) < 2 {
		return append(out, fmt.Sprintf("no data rows (%d rows)", len(rows))), nil
	}
	get := func(col, row int) cell {
		ref, _ := excelize.CoordinatesToCellName(col+1, row+1)
		c := cell{ref: ref}
		c.typ, _ = f.GetCellType(sheet, ref)
		c.raw, _ = f.GetCellValue(sheet, ref, excelize.Options{RawCellValue: true})
		if fx, _ := f.GetCellFormula(sheet, ref); fx != "" {
			add("%s: formula %q", ref, fx)
		}
		if id, err := f.GetCellStyle(sheet, ref); err == nil && id != 0 {
			if st, err := f.GetStyle(id); err == nil {
				c.builtn = st.NumFmt
				if st.CustomNumFmt != nil {
					c.fmt = *st.CustomNumFmt
				}
			}
		}
		return c
	}
	text := func(c cell) bool {
		return c.typ == excelize.CellTypeSharedString || c.typ == excelize.CellTypeInlineString
	}
	number := func(c cell) bool {
		if c.typ != excelize.CellTypeNumber && c.typ != excelize.CellTypeUnset {
			return false
		}
		_, err := decimal.NewFromString(c.raw)
		return err == nil
	}
	for i, h := range Header {
		c := get(i, 0)
		if c.raw != h || !text(c) {
			add("header %s = %q (text %v), want %q", c.ref, c.raw, text(c), h)
		}
	}
	for r := range rows[0] {
		if r >= len(Header) && rows[0][r] != "" {
			add("header has an extra column %d", r+1)
		}
	}
	sums := map[string][2]decimal.Decimal{}
	var order []string
	last := ""
	for r := 1; r < len(rows); r++ {
		if len(rows[r]) > len(Header) {
			for c := len(Header); c < len(rows[r]); c++ {
				if rows[r][c] != "" {
					add("row %d: value right of the Luca columns (column %d)", r+1, c+1)
				}
			}
		}
		for _, col := range []int{colNo, colAccount, colDocNo, colDocType} {
			if c := get(col, r); c.raw == "" || !text(c) {
				add("%s (%s): want non-empty text, got %q", c.ref, Header[col], c.raw)
			}
		}
		for _, col := range []int{colDate, colDocDate} {
			if c := get(col, r); c.raw != "" && (!number(c) || !dateFormat(c)) {
				add("%s (%s): want a date cell (dd.mm.yyyy), got %q fmt %d/%q", c.ref, Header[col], c.raw, c.builtn, c.fmt)
			}
		}
		if get(colDate, r).raw == "" {
			add("row %d: no Fiş Tarihi", r+1)
		}
		var side [2]decimal.Decimal
		set := 0
		for i, col := range []int{colDebit, colCredit} {
			c := get(col, r)
			if c.raw == "" {
				continue
			}
			set++
			if !number(c) || !moneyFormat(c) {
				add("%s (%s): want a number with two decimals, got %q fmt %d/%q", c.ref, Header[col], c.raw, c.builtn, c.fmt)
				continue
			}
			side[i] = decimal.RequireFromString(c.raw)
			if !side[i].IsPositive() {
				add("%s (%s): amount %s, want > 0 (the empty side stays empty)", c.ref, Header[col], c.raw)
			}
		}
		if set != 1 {
			add("row %d: %d of Borç / Alacak set, want exactly one", r+1, set)
		}
		for _, col := range []int{colQty, colRate, colForeign} {
			if c := get(col, r); c.raw != "" && !number(c) {
				add("%s (%s): want a number, got %q", c.ref, Header[col], c.raw)
			}
		}
		no := get(colNo, r).raw
		if no != last {
			if _, seen := sums[no]; seen {
				add("row %d: fiş %s is split (its rows are not together)", r+1, no)
			}
			order = append(order, no)
			last = no
		}
		s := sums[no]
		sums[no] = [2]decimal.Decimal{s[0].Add(side[0]), s[1].Add(side[1])}
	}
	for _, no := range order {
		if s := sums[no]; !s[0].Equal(s[1]) {
			add("fiş %s: Borç %s ≠ Alacak %s", no, s[0].StringFixed(2), s[1].StringFixed(2))
		}
	}
	return out, nil
}

// dateFormat: built-in date formats 14–22 or a custom day.month.year code.
func dateFormat(c cell) bool {
	if c.fmt == "" {
		return c.builtn >= 14 && c.builtn <= 22
	}
	code := strings.ReplaceAll(strings.ToLower(c.fmt), `\`, "")
	return strings.Contains(code, "dd.mm.yyyy")
}

// moneyFormat: two decimals ("0.00", "#,##0.00": built-in 2 and 4, or the
// same as a custom code).
func moneyFormat(c cell) bool {
	if c.fmt == "" {
		return c.builtn == 2 || c.builtn == 4
	}
	return strings.HasSuffix(strings.Split(c.fmt, ";")[0], "0.00")
}
