package deneme

import (
	"archive/zip"
	"bytes"
	"fmt"
	"strings"

	"github.com/shopspring/decimal"
	"github.com/xuri/excelize/v2"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/sheet"
)

func (g *gen) files() error {
	p := g.p
	zipped, err := p.invoiceZip()
	if err != nil {
		return err
	}
	p.Files = append(p.Files, File{Name: FileInvoicesZip, Data: zipped})
	for _, inv := range p.Invoices {
		p.Files = append(p.Files, File{Name: InvoiceDir + "/" + inv.FileName, Data: UBL(inv, p.Own)})
	}
	exp, err := sheet.Write("Masraflar", sheet.ExpenseColumns, p.expenseRows())
	if err != nil {
		return fmt.Errorf("deneme: expenses: %w", err)
	}
	p.Files = append(p.Files, File{Name: FileExpenses, Data: exp})
	z, err := sheet.Write("Z raporları", sheet.ZColumns, p.zRows())
	if err != nil {
		return fmt.Errorf("deneme: z reports: %w", err)
	}
	p.Files = append(p.Files, File{Name: FileZReports, Data: z})
	bank, err := p.bankSheet()
	if err != nil {
		return fmt.Errorf("deneme: bank: %w", err)
	}
	p.Files = append(p.Files, File{Name: FileBank, Data: bank})
	p.Files = append(p.Files, File{Name: FileReadme, Data: []byte(p.Readme())})
	return nil
}

// invoiceZip packs every invoice XML; the entries carry a fixed time so the
// same seed gives the same bytes.
func (p *Package) invoiceZip() ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, inv := range p.Invoices {
		f, err := zw.CreateHeader(&zip.FileHeader{Name: inv.FileName, Method: zip.Deflate, Modified: p.First})
		if err != nil {
			return nil, err
		}
		if _, err := f.Write(UBL(inv, p.Own)); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func (p *Package) expenseRows() []sheet.Row {
	rows := make([]sheet.Row, 0, len(p.Expenses))
	for _, e := range p.Expenses {
		r := sheet.Row{
			"date": e.Date.Format("02.01.2006"), "vendor_name": e.Vendor.Name, "vendor_tax_number": e.Vendor.VKN,
			"receipt_number": e.No, "description": e.Desc, "category": e.Category, "tax_rate": fmt.Sprint(e.Rate),
			"tax_amount": amt(e.VAT), "total": amt(e.Total), "payment_method": e.Payment,
		}
		if e.Plate != "" {
			r["vehicle_plate"] = e.Plate
		}
		rows = append(rows, r)
	}
	return rows
}

func (p *Package) zRows() []sheet.Row {
	rows := make([]sheet.Row, 0, len(p.ZReports))
	for _, z := range p.ZReports {
		r := sheet.Row{
			"date": z.Date.Format("02.01.2006"), "okc": p.OKC, "z_number": fmt.Sprint(z.No), "receipt_count": fmt.Sprint(z.Receipts),
			"cash": amt(z.Cash), "card": amt(z.Card), "tax_amount": amt(z.TaxTotal()), "total": amt(z.Total),
		}
		for _, rate := range ZRateOrder {
			if b, ok := z.Base[rate]; ok {
				r[fmt.Sprintf("base_%d", rate)], r[fmt.Sprintf("vat_%d", rate)] = amt(b), amt(z.VAT[rate])
			}
		}
		rows = append(rows, r)
	}
	return rows
}

// BankHeader is the movement table header: the Halkbank "hesap ekstresi"
// layout HAKAN knows as a built-in template (statement.builtinTemplates).
var BankHeader = []string{"İşlem Tarihi", "Valör", "Açıklama", "Borç", "Alacak", "Bakiye", "Referans"}

// bankSheet writes the statement: a title block with the IBAN (the importer
// finds the account there), the movement table, a closing balance line.
func (p *Package) bankSheet() ([]byte, error) {
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	const sh = "Hesap Hareketleri"
	if err := f.SetSheetName(f.GetSheetName(0), sh); err != nil {
		return nil, err
	}
	money, err := f.NewStyle(&excelize.Style{NumFmt: 4}) // #,##0.00
	if err != nil {
		return nil, err
	}
	bold, err := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}})
	if err != nil {
		return nil, err
	}
	row := 1
	put := func(col int, v any, style int) {
		cell, _ := excelize.CoordinatesToCellName(col, row)
		_ = f.SetCellValue(sh, cell, v)
		if style != 0 {
			_ = f.SetCellStyle(sh, cell, cell, style)
		}
	}
	num := func(d decimal.Decimal) float64 { v, _ := d.Float64(); return v }
	put(1, "HESAP EKSTRESİ (DENEME VERİSİ)", bold)
	row++
	for _, kv := range [][2]string{
		{"Hesap Sahibi", p.Own.Name},
		{"IBAN", spacedIBAN(p.IBAN)},
		{"Para Birimi", "TRY"},
		{"Dönem", p.First.Format("02.01.2006") + " - " + p.Last.Format("02.01.2006")},
	} {
		put(1, kv[0], bold)
		put(2, kv[1], 0)
		row++
	}
	put(1, "Devreden Bakiye", bold)
	put(2, num(p.Opening), money)
	row += 2
	for i, h := range BankHeader {
		put(i+1, h, bold)
	}
	for _, l := range p.Bank {
		row++
		put(1, l.Date.Format("02.01.2006"), 0)
		put(2, l.Date.Format("02.01.2006"), 0)
		put(3, l.Desc, 0)
		if l.Out {
			put(4, num(l.Amount), money)
		} else {
			put(5, num(l.Amount), money)
		}
		put(6, num(l.Balance), money)
		put(7, l.Ref, 0)
	}
	row += 2
	put(1, "Dönem Sonu Bakiye", bold)
	put(6, num(p.Closing), money)
	for i, w := range []float64{18, 12, 90, 14, 14, 16, 14} {
		col, _ := excelize.ColumnNumberToName(i + 1)
		_ = f.SetColWidth(sh, col, col, w)
	}
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func spacedIBAN(iban string) string {
	var parts []string
	for i := 0; i < len(iban); i += 4 {
		parts = append(parts, iban[i:min(i+4, len(iban))])
	}
	return strings.Join(parts, " ")
}
