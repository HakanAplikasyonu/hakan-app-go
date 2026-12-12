package brandkit

import (
	"bytes"
	"fmt"
	"image"
	_ "image/jpeg" // logo decoders
	"image/png"
	"strings"

	"github.com/jung-kurt/gofpdf/v2"
	_ "golang.org/x/image/webp" // logo decoder

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/ioengine"
)

// A4 letterhead geometry (mm).
const (
	PageW        = 210.0
	PageH        = 297.0
	Margin       = 20.0
	headerTop    = 16.0
	logoMaxH     = 18.0
	logoMaxW     = 46.0
	ruleY        = 42.0
	footerRuleY  = PageH - 24.0
	ContentTop   = 54.0
	ContentBottm = PageH - 30.0
)

// Font is the PDF font family (DejaVu: Turkish glyphs included). The
// office's web font choice does not apply to PDFs.
const Font = ioengine.PDFFontFamily

// Letterhead is a document on the office's letterhead: every page gets the
// header (logo, name, slogan, brand rule) and the footer (contact line,
// brand band). Draw the content between ContentTop and ContentBottm.
type Letterhead struct {
	PDF   *gofpdf.Fpdf
	brand Brand
	logo  string
	logoW float64
	logoH float64
}

// NewLetterhead starts a document; logo may be nil (the office's initials
// in a colored square instead).
func NewLetterhead(b Brand, logo []byte) (*Letterhead, error) {
	pdf := gofpdf.New("P", "mm", "A4", "")
	if err := ioengine.RegisterPDFFonts(pdf); err != nil {
		return nil, err
	}
	pdf.SetMargins(Margin, ContentTop, Margin)
	pdf.SetAutoPageBreak(true, PageH-ContentBottm)
	pdf.SetTitle(b.Name, true)
	pdf.SetAuthor(b.Name, true)
	pdf.SetCreator(b.Name, true)
	l := &Letterhead{PDF: pdf, brand: b}
	if len(logo) > 0 {
		if err := l.registerLogo(logo); err != nil {
			l.logo = "" // unreadable logo: initials
		}
	}
	pdf.SetHeaderFuncMode(l.header, true)
	pdf.SetFooterFunc(l.footer)
	pdf.AddPage()
	return l, pdf.Error()
}

func (l *Letterhead) registerLogo(data []byte) error {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return err
	}
	bounds := img.Bounds()
	w, h := float64(bounds.Dx()), float64(bounds.Dy())
	if w <= 0 || h <= 0 {
		return fmt.Errorf("brandkit: empty logo")
	}
	l.logoH = logoMaxH
	l.logoW = w / h * l.logoH
	if l.logoW > logoMaxW {
		l.logoW = logoMaxW
		l.logoH = h / w * l.logoW
	}
	l.PDF.RegisterImageOptionsReader("logo", gofpdf.ImageOptions{ImageType: "PNG"}, &buf)
	l.logo = "logo"
	return l.PDF.Error()
}

// SetColor sets the text color from #rrggbb.
func (l *Letterhead) SetColor(hex string) {
	r, g, b := RGB(hex)
	l.PDF.SetTextColor(r, g, b)
}

func (l *Letterhead) fill(hex string) {
	r, g, b := RGB(hex)
	l.PDF.SetFillColor(r, g, b)
}

func initials(name string) string {
	var out []rune
	for _, w := range strings.Fields(name) {
		r := []rune(w)
		if len(r) > 0 && len(out) < 2 {
			out = append(out, []rune(strings.ToUpper(string(r[0])))...)
		}
	}
	return string(out)
}

func (l *Letterhead) header() {
	pdf := l.PDF
	b := l.brand
	x := Margin
	if l.logo != "" {
		pdf.ImageOptions(l.logo, x, headerTop+(logoMaxH-l.logoH)/2, l.logoW, l.logoH, false,
			gofpdf.ImageOptions{ImageType: "PNG"}, 0, "")
		x += l.logoW + 6
	} else {
		l.fill(b.PrimaryColor)
		pdf.RoundedRect(x, headerTop, logoMaxH, logoMaxH, 3, "1234", "F")
		pdf.SetFont(Font, "B", 15)
		l.SetColor(Readable(b.PrimaryColor))
		pdf.SetXY(x, headerTop)
		pdf.CellFormat(logoMaxH, logoMaxH, initials(b.Name), "", 0, "CM", false, 0, "")
		x += logoMaxH + 6
	}
	w := PageW - Margin - x
	pdf.SetFont(Font, "B", 15)
	l.SetColor(b.PrimaryColor)
	nameY := headerTop + 3
	if b.Slogan == "" {
		nameY = headerTop + 6
	}
	pdf.SetXY(x, nameY)
	pdf.CellFormat(w, 7, b.Name, "", 2, "L", false, 0, "")
	if b.Slogan != "" {
		pdf.SetFont(Font, "", 9.5)
		pdf.SetTextColor(100, 106, 115)
		pdf.SetX(x)
		pdf.CellFormat(w, 5.5, b.Slogan, "", 2, "L", false, 0, "")
	}
	// Brand rule: a thin primary line with a short secondary accent.
	l.fill(b.PrimaryColor)
	pdf.Rect(Margin, ruleY, PageW-2*Margin, 0.6, "F")
	l.fill(b.SecondaryColor)
	pdf.Rect(Margin, ruleY-0.6, 28, 1.8, "F")
	pdf.SetXY(Margin, ContentTop)
	pdf.SetTextColor(17, 24, 39)
}

func (l *Letterhead) footer() {
	pdf := l.PDF
	b := l.brand
	pdf.SetDrawColor(229, 231, 235)
	pdf.SetLineWidth(0.2)
	pdf.Line(Margin, footerRuleY, PageW-Margin, footerRuleY)
	line := b.ContactLine
	if line == "" {
		line = b.Name
	}
	pdf.SetFont(Font, "", 8.5)
	pdf.SetTextColor(100, 106, 115)
	pdf.SetXY(Margin, footerRuleY+3)
	pdf.CellFormat(PageW-2*Margin, 5, line, "", 0, "C", false, 0, "")
	// Bottom band: primary with a secondary end.
	l.fill(b.PrimaryColor)
	pdf.Rect(0, PageH-5, PageW, 5, "F")
	l.fill(b.SecondaryColor)
	pdf.Rect(PageW-42, PageH-5, 42, 5, "F")
}

// Bytes finishes the document.
func (l *Letterhead) Bytes() ([]byte, error) {
	var buf bytes.Buffer
	if err := l.PDF.Output(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// BlankLetterhead is the office's empty A4 letterhead (antetli kağıt).
func BlankLetterhead(b Brand, logo []byte) ([]byte, error) {
	l, err := NewLetterhead(b, logo)
	if err != nil {
		return nil, err
	}
	return l.Bytes()
}
