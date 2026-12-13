package pdfguard

import (
	"bytes"
	"compress/zlib"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/ledongthuc/pdf"
)

func deflate(b []byte) []byte {
	var buf bytes.Buffer
	zw := zlib.NewWriter(&buf)
	_, _ = zw.Write(b)
	_ = zw.Close()
	return buf.Bytes()
}

// build writes a PDF with pages pages that all share one content stream
// and one font whose ToUnicode map is tounicode.
func build(pages int, content, tounicode []byte) []byte {
	var objs []string
	kids := make([]string, pages)
	for i := range kids {
		kids[i] = fmt.Sprintf("%d 0 R", 6+i)
	}
	objs = append(objs,
		"<< /Type /Catalog /Pages 2 0 R >>",
		fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), pages),
	)
	c := deflate(content)
	objs = append(objs, fmt.Sprintf("<< /Length %d /Filter /FlateDecode >>\nstream\n%s\nendstream", len(c), c))
	objs = append(objs, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /ToUnicode 5 0 R >>")
	t := deflate(tounicode)
	objs = append(objs, fmt.Sprintf("<< /Length %d /Filter /FlateDecode >>\nstream\n%s\nendstream", len(t), t))
	for range pages {
		objs = append(objs, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Resources << /Font << /F1 4 0 R >> >> /Contents 3 0 R >>")
	}
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n")
	offs := make([]int, len(objs))
	for i, o := range objs {
		offs[i] = b.Len()
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	x := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objs)+1)
	for _, o := range offs {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objs)+1, x)
	return b.Bytes()
}

const cmap = "/CIDInit /ProcSet findresource begin 12 dict begin begincmap 1 begincodespacerange <00> <FF> endcodespacerange endcmap end end"

func open(t *testing.T, data []byte) *pdf.Reader {
	t.Helper()
	r, err := pdf.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

var small = limits{pages: 50, total: 1 << 20, font: 256 << 10}

func TestCheckAcceptsNormalPDF(t *testing.T) {
	r := open(t, build(3, []byte("BT /F1 12 Tf 10 10 Td (Hesap ekstresi) Tj ET"), []byte(cmap)))
	if err := check(r, 3, small); err != nil {
		t.Fatal(err)
	}
	if err := Check(r, 3); err != nil {
		t.Fatal(err)
	}
}

// One small page whose content unpacks past the budget.
func TestCheckRefusesContentBomb(t *testing.T) {
	bomb := bytes.Repeat([]byte(" "), 4<<20)
	data := build(1, bomb, []byte(cmap))
	if len(data) > 64<<10 {
		t.Fatalf("bomb is not small: %d", len(data))
	}
	if err := check(open(t, data), 1, small); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("got %v", err)
	}
}

// Many pages reusing one stream are read once per page by extraction, so
// they count once per page.
func TestCheckCountsSharedContentPerPage(t *testing.T) {
	data := build(40, bytes.Repeat([]byte(" "), 64<<10), []byte(cmap))
	if err := check(open(t, data), 40, small); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("got %v", err)
	}
	if err := check(open(t, data), 10, small); err != nil {
		t.Fatalf("10 pages: %v", err)
	}
}

func TestCheckRefusesFontMapBomb(t *testing.T) {
	data := build(1, []byte("BT /F1 12 Tf (a) Tj ET"), append([]byte(cmap), bytes.Repeat([]byte(" "), 1<<20)...))
	if err := check(open(t, data), 1, small); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("got %v", err)
	}
}

// The shared font map is measured once, not once per page.
func TestCheckCountsSharedFontOnce(t *testing.T) {
	data := build(20, []byte("BT /F1 12 Tf (a) Tj ET"), append([]byte(cmap), bytes.Repeat([]byte(" "), 200<<10)...))
	if err := check(open(t, data), 20, small); err != nil {
		t.Fatalf("got %v", err)
	}
}

func TestCheckRefusesTooManyPages(t *testing.T) {
	data := build(60, []byte("BT ET"), []byte(cmap))
	if err := check(open(t, data), 1, small); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("got %v", err)
	}
}
