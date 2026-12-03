package gateway

// Luca'nın "Excel Liste" raporları için küçük okuyucu: ilk sayfanın hücreleri
// metin olarak. Formül hücresinin yalnız kayıtlı değeri alınır.

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"strconv"
	"strings"
)

// maxXLSXPart açılmış bir parçanın üst sınırı (zip bombası koruması).
const maxXLSXPart = 256 << 20

var errXLSX = errors.New("xlsx okunamadı")

func copyTo(w io.Writer, r io.Reader) (int64, error) {
	return io.Copy(w, io.LimitReader(r, maxXLSXPart))
}

func readXLSX(b []byte) ([][]string, error) {
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return nil, errXLSX
	}
	var shared []string
	var sheet *zip.File
	for _, f := range z.File {
		switch {
		case f.Name == "xl/sharedStrings.xml":
			if shared, err = sharedStrings(f); err != nil {
				return nil, err
			}
		case strings.HasPrefix(f.Name, "xl/worksheets/") && strings.HasSuffix(f.Name, ".xml"):
			if sheet == nil || f.Name < sheet.Name {
				sheet = f
			}
		}
	}
	if sheet == nil {
		return nil, errXLSX
	}
	return sheetRows(sheet, shared)
}

func openPart(f *zip.File) (io.ReadCloser, error) {
	if f.UncompressedSize64 > maxXLSXPart {
		return nil, errXLSX
	}
	return f.Open()
}

type richText struct {
	T string `xml:"t"`
	R []struct {
		T string `xml:"t"`
	} `xml:"r"`
}

func (r richText) String() string {
	var b strings.Builder
	b.WriteString(r.T)
	for _, x := range r.R {
		b.WriteString(x.T)
	}
	return b.String()
}

func sharedStrings(f *zip.File) ([]string, error) {
	rc, err := openPart(f)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	var out []string
	d := xml.NewDecoder(io.LimitReader(rc, maxXLSXPart))
	for {
		tok, err := d.Token()
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return nil, errXLSX
		}
		if s, ok := tok.(xml.StartElement); ok && s.Name.Local == "si" {
			var t richText
			if err := d.DecodeElement(&t, &s); err != nil {
				return nil, errXLSX
			}
			out = append(out, t.String())
		}
	}
}

func sheetRows(f *zip.File, shared []string) ([][]string, error) {
	rc, err := openPart(f)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	var out [][]string
	d := xml.NewDecoder(io.LimitReader(rc, maxXLSXPart))
	for {
		tok, err := d.Token()
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return nil, errXLSX
		}
		s, ok := tok.(xml.StartElement)
		if !ok || s.Name.Local != "row" {
			continue
		}
		var row struct {
			C []struct {
				Ref    string   `xml:"r,attr"`
				Type   string   `xml:"t,attr"`
				V      string   `xml:"v"`
				Inline richText `xml:"is"`
			} `xml:"c"`
		}
		if err := d.DecodeElement(&row, &s); err != nil {
			return nil, errXLSX
		}
		var cells []string
		for i, c := range row.C {
			col := i
			if n := column(c.Ref); n >= 0 {
				col = n
			}
			if col > 16383 {
				return nil, errXLSX
			}
			for len(cells) <= col {
				cells = append(cells, "")
			}
			v := c.V
			switch c.Type {
			case "s":
				n, err := strconv.Atoi(strings.TrimSpace(v))
				if err != nil || n < 0 || n >= len(shared) {
					return nil, errXLSX
				}
				v = shared[n]
			case "inlineStr":
				v = c.Inline.String()
			}
			cells[col] = v
		}
		out = append(out, cells)
	}
}

// column "AB12" → 27; başvuru yoksa -1.
func column(ref string) int {
	n := 0
	for _, r := range ref {
		if r < 'A' || r > 'Z' {
			break
		}
		n = n*26 + int(r-'A') + 1
	}
	return n - 1
}
