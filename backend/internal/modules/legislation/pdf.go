package legislation

import (
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/brandkit"
)

var trMonths = [...]string{"Ocak", "Şubat", "Mart", "Nisan", "Mayıs", "Haziran", "Temmuz", "Ağustos", "Eylül",
	"Ekim", "Kasım", "Aralık"}

// TurkishDate is "11 Aralık 2026" for a YYYY-MM-DD day.
func TurkishDate(iso string) string {
	d, err := time.Parse("2006-01-02", iso)
	if err != nil {
		return iso
	}
	return fmt.Sprintf("%d %s %d", d.Day(), trMonths[d.Month()-1], d.Year())
}

// KindLabel is "Tebliğler" for "TEBLİĞLER".
func KindLabel(kind string) string {
	k := strings.ToLowerSpecial(unicode.TurkishCase, strings.TrimSpace(kind))
	if k == "" {
		return "Mevzuat"
	}
	r := []rune(k)
	return strings.ToUpperSpecial(unicode.TurkishCase, string(r[0])) + string(r[1:])
}

// Text colors of the post PDF (RGB): ink for the title, body for the
// note, muted for meta lines.
var (
	inkRGB   = [3]int{17, 24, 39}
	bodyRGB  = [3]int{38, 45, 56}
	mutedRGB = [3]int{100, 106, 115}
)

// paragraphs splits the office's note at blank lines (a single line
// break stays inside its paragraph).
func paragraphs(note string) []string {
	var out []string
	for _, p := range strings.Split(strings.ReplaceAll(note, "\r\n", "\n"), "\n\n") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// PostPDF is the post on the office's letterhead (A4): a kind pill and the
// gazette date, the office's title, its note in paragraphs, a source box
// with the regulation's name and links (the full text; publicURL, when
// given, the post's public page) and a short disclaimer. The footer has
// the office's contact line and page numbers.
func PostPDF(b brandkit.Brand, logo []byte, p Post, publicURL string) ([]byte, error) {
	l, err := brandkit.NewLetterhead(b, logo)
	if err != nil {
		return nil, err
	}
	l.PageNumbers = true
	pdf := l.PDF
	setText := func(c [3]int) { pdf.SetTextColor(c[0], c[1], c[2]) }
	w := brandkit.PageW - 2*brandkit.Margin
	x := brandkit.Margin
	pr, pg, pb := brandkit.RGB(b.PrimaryColor)
	sr, sg, sb := brandkit.RGB(b.SecondaryColor)

	// Eyebrow: what the document is, and when the office prepared it.
	y := brandkit.ContentTop
	pdf.SetFont(brandkit.Font, "B", 8)
	l.SetColor(b.PrimaryColor)
	pdf.SetXY(x, y)
	pdf.CellFormat(w/2, 5, "MÜŞTERİ BİLGİLENDİRME NOTU", "", 0, "L", false, 0, "")
	if !p.CreatedAt.IsZero() {
		pdf.SetFont(brandkit.Font, "", 8.5)
		setText(mutedRGB)
		pdf.CellFormat(w/2, 5, TurkishDate(p.CreatedAt.In(Istanbul).Format("2006-01-02")), "", 0, "R", false, 0, "")
	}
	y += 9

	// Kind pill in the secondary color, the gazette date beside it.
	label := strings.ToUpperSpecial(unicode.TurkishCase, KindLabel(p.Item.Kind))
	pdf.SetFont(brandkit.Font, "B", 7.5)
	pw := pdf.GetStringWidth(label) + 7
	pdf.SetFillColor(sr, sg, sb)
	pdf.RoundedRect(x, y, pw, 5.6, 2.8, "1234", "F")
	l.SetColor(brandkit.Readable(b.SecondaryColor))
	pdf.SetXY(x, y)
	pdf.CellFormat(pw, 5.6, label, "", 0, "CM", false, 0, "")
	meta := "Resmî Gazete · " + TurkishDate(p.Item.IssueDate)
	if p.Item.Repeated {
		meta += " · mükerrer sayı"
	}
	pdf.SetFont(brandkit.Font, "", 9)
	setText(mutedRGB)
	pdf.SetXY(x+pw+3, y)
	pdf.CellFormat(w-pw-3, 5.6, meta, "", 1, "LM", false, 0, "")

	// Title.
	pdf.SetXY(x, y+9.5)
	pdf.SetFont(brandkit.Font, "B", 19)
	setText(inkRGB)
	pdf.MultiCell(w, 8.6, p.Title, "", "L", false)

	// A short brand rule under the title.
	pdf.Ln(3.5)
	pdf.SetFillColor(pr, pg, pb)
	pdf.Rect(x, pdf.GetY(), 18, 0.9, "F")
	pdf.Ln(7.5)

	// The office's note, paragraph by paragraph (flows over pages); the
	// first one is the lead, a size larger.
	if paras := paragraphs(p.Note); len(paras) > 0 {
		setText(bodyRGB)
		for i, para := range paras {
			size, lh := 11.0, 6.1
			if i == 0 && len(paras) > 1 {
				size, lh = 12.5, 6.9
				setText(inkRGB)
			} else {
				setText(bodyRGB)
			}
			if i > 0 {
				pdf.Ln(3.4)
			}
			pdf.SetFont(brandkit.Font, "", size)
			pdf.SetX(x)
			pdf.MultiCell(w, lh, para, "", "L", false)
		}
		pdf.Ln(7)
	}

	// Source box: the regulation's name and the links, kept on one page.
	pdf.SetFont(brandkit.Font, "", 9.5)
	inner := w - 12
	titleLines := pdf.SplitText(p.Item.Title, inner)
	h := 6 + 4.5 + 1.5 + float64(len(titleLines))*5 + 3 + 5.5 + 5
	if publicURL != "" {
		h += 5.5
	}
	if pdf.GetY()+h > brandkit.ContentBottm {
		pdf.AddPage()
	}
	top := pdf.GetY()
	pdf.SetFillColor(246, 247, 249)
	pdf.RoundedRect(x, top, w, h, 2.5, "1234", "F")
	pdf.SetFillColor(pr, pg, pb)
	pdf.Rect(x, top+3, 1.2, h-6, "F")
	pdf.SetXY(x+6, top+6)
	pdf.SetFont(brandkit.Font, "B", 7.5)
	l.SetColor(b.PrimaryColor)
	pdf.CellFormat(inner, 4.5, "KAYNAK DÜZENLEME", "", 2, "L", false, 0, "")
	pdf.Ln(1.5)
	pdf.SetFont(brandkit.Font, "", 9.5)
	setText(inkRGB)
	for _, ln := range titleLines {
		pdf.SetX(x + 6)
		pdf.CellFormat(inner, 5, ln, "", 2, "L", false, 0, "")
	}
	pdf.Ln(3)
	link := func(caption, url string) {
		pdf.SetX(x + 6)
		pdf.SetFont(brandkit.Font, "B", 8.5)
		setText(mutedRGB)
		cw := pdf.GetStringWidth(caption) + 2
		pdf.CellFormat(cw, 5.5, caption, "", 0, "L", false, 0, "")
		pdf.SetFont(brandkit.Font, "", 8.5)
		l.SetColor(b.PrimaryColor)
		pdf.CellFormat(inner-cw, 5.5, brandkit.FitText(pdf, url, inner-cw), "", 2, "L", false, 0, url)
	}
	link("Tam metin:", p.Item.URL)
	if publicURL != "" {
		link("Çevrimiçi okuyun:", publicURL)
	}
	pdf.SetY(top + h + 6)

	// Disclaimer.
	pdf.SetX(x)
	pdf.SetFont(brandkit.Font, "", 8)
	setText(mutedRGB)
	pdf.MultiCell(w, 4.2, "Bu not genel bilgilendirme amaçlıdır. Düzenlemenin işletmenize etkisini "+
		"birlikte değerlendirmek için "+b.Name+" ile görüşebilirsiniz.", "", "L", false)
	return l.Bytes()
}
