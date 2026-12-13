package xlsxsafe

import (
	"archive/zip"
	"bytes"
	"testing"

	"github.com/xuri/excelize/v2"
)

func workbook(t *testing.T) []byte {
	t.Helper()
	f := excelize.NewFile()
	if err := f.SetCellStr("Sheet1", "A1", "tarih"); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// bomb returns a small zip whose one part unzips to n bytes.
func bomb(t *testing.T, base []byte, part string, n int) []byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(base), int64(len(base)))
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range zr.File {
		w, err := zw.Create(f.Name)
		if err != nil {
			t.Fatal(err)
		}
		rc, _ := f.Open()
		var b bytes.Buffer
		_, _ = b.ReadFrom(rc)
		_ = rc.Close()
		_, _ = w.Write(b.Bytes())
	}
	w, err := zw.Create(part)
	if err != nil {
		t.Fatal(err)
	}
	chunk := bytes.Repeat([]byte(" "), 1<<16)
	for written := 0; written < n; written += len(chunk) {
		_, _ = w.Write(chunk)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestOpenReadsNormalWorkbook(t *testing.T) {
	f, err := Open(workbook(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if v, _ := f.GetCellValue("Sheet1", "A1"); v != "tarih" {
		t.Fatalf("A1 = %q", v)
	}
}

// A workbook that unzips past the limit is refused before anything is
// unzipped, whether the oversized part is a worksheet (temp file) or any
// other part (memory).
func TestOpenRefusesDecompressionBomb(t *testing.T) {
	const limit = 4 << 20
	for _, part := range []string{"xl/worksheets/sheet9.xml", "xl/padding.xml"} {
		data := bomb(t, workbook(t), part, 2*limit)
		if len(data) > limit/8 {
			t.Fatalf("bomb is not small: %d bytes", len(data))
		}
		if _, err := open(data, limit, 1<<20); err == nil {
			t.Fatalf("%s: bomb opened", part)
		}
	}
	if MaxInMemoryPart > MaxUnzipped || MaxUnzipped > 1<<30 {
		t.Fatal("limits out of range")
	}
}
