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

// PostPDF is the post on the office's letterhead (A4): kind, title, date,
// the office's note and the link to the full text; publicURL (optional)
// points to the post's public page.
func PostPDF(b brandkit.Brand, logo []byte, p Post, publicURL string) ([]byte, error) {
	l, err := brandkit.NewLetterhead(b, logo)
	if err != nil {
		return nil, err
	}
	pdf := l.PDF
	w := brandkit.PageW - 2*brandkit.Margin
	x := brandkit.Margin

	// Kind pill, in the secondary color.
	label := strings.ToUpperSpecial(unicode.TurkishCase, KindLabel(p.Item.Kind))
	pdf.SetFont(brandkit.Font, "B", 8)
	pw := pdf.GetStringWidth(label) + 8
	r, g, bl := brandkit.RGB(b.SecondaryColor)
	pdf.SetFillColor(r, g, bl)
	pdf.RoundedRect(x, brandkit.ContentTop, pw, 6, 3, "1234", "F")
	l.SetColor(brandkit.Readable(b.SecondaryColor))
	pdf.SetXY(x, brandkit.ContentTop)
	pdf.CellFormat(pw, 6, label, "", 1, "CM", false, 0, "")

	// Title.
	pdf.SetXY(x, brandkit.ContentTop+11)
	pdf.SetFont(brandkit.Font, "B", 19)
	pdf.SetTextColor(17, 24, 39)
	pdf.MultiCell(w, 8.6, p.Title, "", "L", false)

	// Date line.
	pdf.Ln(2)
	pdf.SetFont(brandkit.Font, "", 10)
	pdf.SetTextColor(100, 106, 115)
	meta := "Resmî Gazete · " + TurkishDate(p.Item.IssueDate)
	if p.Item.Repeated {
		meta += " (mükerrer)"
	}
	pdf.CellFormat(w, 6, meta, "", 1, "L", false, 0, "")

	// The office's note: a soft panel with a brand edge.
	if note := strings.TrimSpace(p.Note); note != "" {
		pdf.Ln(6)
		pdf.SetFont(brandkit.Font, "", 11.5)
		lines := pdf.SplitText(note, w-14)
		h := float64(len(lines))*6.4 + 12
		top := pdf.GetY()
		pdf.SetTextColor(31, 41, 55)
		if top+h <= brandkit.ContentBottm {
			pdf.SetFillColor(246, 247, 249)
			pdf.Rect(x, top, w, h, "F")
			pdf.SetFillColor(r, g, bl)
			pdf.Rect(x, top, 1.6, h, "F")
			pdf.SetXY(x+8, top+6)
			pdf.MultiCell(w-14, 6.4, note, "", "L", false)
			pdf.SetY(top + h)
		} else {
			// A note longer than the page flows over pages without a panel.
			pdf.SetX(x)
			pdf.MultiCell(w, 6.4, note, "", "L", false)
		}
	}

	// The original.
	pdf.Ln(8)
	pdf.SetFont(brandkit.Font, "B", 9.5)
	pdf.SetTextColor(55, 65, 81)
	pdf.CellFormat(w, 5.5, "Düzenlemenin adı", "", 1, "L", false, 0, "")
	pdf.SetFont(brandkit.Font, "", 9.5)
	pdf.MultiCell(w, 5.2, p.Item.Title, "", "L", false)
	pdf.Ln(2)
	pdf.SetFont(brandkit.Font, "B", 9.5)
	pdf.CellFormat(w, 5.5, "Tam metin", "", 1, "L", false, 0, "")
	pdf.SetFont(brandkit.Font, "", 9.5)
	l.SetColor(b.PrimaryColor)
	pdf.CellFormat(w, 5.5, p.Item.URL, "", 1, "L", false, 0, p.Item.URL)
	if publicURL != "" {
		pdf.Ln(2)
		pdf.SetFont(brandkit.Font, "B", 9.5)
		pdf.SetTextColor(55, 65, 81)
		pdf.CellFormat(w, 5.5, "Çevrimiçi okuyun", "", 1, "L", false, 0, "")
		pdf.SetFont(brandkit.Font, "", 9.5)
		l.SetColor(b.PrimaryColor)
		pdf.CellFormat(w, 5.5, publicURL, "", 1, "L", false, 0, publicURL)
	}
	return l.Bytes()
}
