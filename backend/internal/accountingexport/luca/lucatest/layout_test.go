package lucatest

import (
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"
)

// accepted builds a file shaped like the one Luca accepted (Oğuz's hand
// corrected Z report import): its cell types and formats, made-up values.
// change edits a data row before the file is written.
func accepted(t *testing.T, change func(f *excelize.File)) []byte {
	t.Helper()
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	money, _ := f.NewStyle(&excelize.Style{NumFmt: 2})
	dateFmt := `dd\.mm\.yyyy`
	date, _ := f.NewStyle(&excelize.Style{CustomNumFmt: &dateFmt})
	for i, h := range Header {
		ref, _ := excelize.CoordinatesToCellName(i+1, 1)
		_ = f.SetCellStr("Sheet1", ref, h)
	}
	day := time.Date(2026, 10, 9, 0, 0, 0, 0, time.UTC)
	lines := []struct {
		account       string
		debit, credit float64
	}{{"100.01", 700, 0}, {"108.01", 400, 0}, {"600.01", 0, 916.67}, {"391.01", 0, 183.33}}
	for i, l := range lines {
		r := i + 2
		ref := func(col string) string { return col + string(rune('0'+r)) }
		_ = f.SetCellStr("Sheet1", ref("A"), "1")
		for _, c := range []string{"B", "F"} {
			_ = f.SetCellValue("Sheet1", ref(c), day)
			_ = f.SetCellStyle("Sheet1", ref(c), ref(c), date)
		}
		_ = f.SetCellStr("Sheet1", ref("C"), "Z RAPORU 09.10.2026")
		_ = f.SetCellStr("Sheet1", ref("D"), l.account)
		_ = f.SetCellStr("Sheet1", ref("E"), "Z-0042")
		_ = f.SetCellStr("Sheet1", ref("G"), "Örnek açıklama")
		_ = f.SetCellStr("Sheet1", ref("K"), "ZR")
		for c, v := range map[string]float64{"H": l.debit, "I": l.credit} {
			if v != 0 {
				_ = f.SetCellFloat("Sheet1", ref(c), v, 2, 64)
				_ = f.SetCellStyle("Sheet1", ref(c), ref(c), money)
			}
		}
	}
	if change != nil {
		change(f)
	}
	buf, err := f.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestAcceptedLayoutPasses(t *testing.T) {
	p, err := Problems(accepted(t, nil))
	if err != nil || len(p) != 0 {
		t.Fatalf("accepted layout: %v %v", err, p)
	}
}

// Each of Oğuz's complaints and each way a cell can drift from what Luca
// read is caught.
func TestLayoutProblems(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(f *excelize.File)
		want   string
	}{
		{"zero on the empty side", func(f *excelize.File) { _ = f.SetCellFloat("Sheet1", "I2", 0, 2, 64) }, "I2 (Alacak)"},
		{"both sides", func(f *excelize.File) { _ = f.SetCellFloat("Sheet1", "I2", 5, 2, 64) }, "row 2: 2 of Borç / Alacak set"},
		{"amount as text", func(f *excelize.File) { _ = f.SetCellStr("Sheet1", "H3", "400,00") }, "H3 (Borç): want a number"},
		{"amount without decimals", func(f *excelize.File) { _ = f.SetCellStyle("Sheet1", "H3", "H3", 0) }, "H3 (Borç): want a number with two decimals"},
		{"date as text", func(f *excelize.File) { _ = f.SetCellStr("Sheet1", "B2", "09.10.2026") }, "B2 (Fiş Tarihi): want a date cell"},
		{"account as number", func(f *excelize.File) { _ = f.SetCellFloat("Sheet1", "D2", 100.01, 2, 64) }, "D2 (Hesap Kodu): want non-empty text"},
		{"no belge türü", func(f *excelize.File) { _ = f.SetCellStr("Sheet1", "K4", "") }, "K4 (Belge Türü)"},
		{"no evrak no", func(f *excelize.File) { _ = f.SetCellStr("Sheet1", "E5", "") }, "E5 (Evrak No)"},
		{"total row", func(f *excelize.File) {
			_ = f.SetCellFloat("Sheet1", "H6", 1100, 2, 64)
			_ = f.SetCellFloat("Sheet1", "I6", 1100, 2, 64)
		}, "A6 (Fiş No): want non-empty text"},
		{"formula", func(f *excelize.File) { _ = f.SetCellFormula("Sheet1", "H2", "SUM(H3:H3)") }, "H2: formula"},
		{"unbalanced", func(f *excelize.File) { _ = f.SetCellFloat("Sheet1", "H2", 699, 2, 64) }, "fiş 1: Borç 1099.00 ≠ Alacak 1100.00"},
		{"extra column", func(f *excelize.File) { _ = f.SetCellStr("Sheet1", "P2", "x") }, "value right of the Luca columns"},
		{"header order", func(f *excelize.File) { _ = f.SetCellStr("Sheet1", "H1", "Alacak") }, `header H1 = "Alacak"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, err := Problems(accepted(t, tc.change))
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(strings.Join(p, "\n"), tc.want) {
				t.Fatalf("want %q in %q", tc.want, p)
			}
		})
	}
}
