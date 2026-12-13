package brandkit

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

func encodePNG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// Logos come in every shape an office exports: 16-bit, transparent,
// paletted with transparency, grayscale, CMYK JPEG. Each must draw, and a
// broken one must fall back to initials without failing the document.
func TestLetterheadLogos(t *testing.T) {
	rect := image.Rect(0, 0, 40, 20)

	nrgba64 := image.NewNRGBA64(rect)
	nrgba := image.NewNRGBA(rect)
	gray16 := image.NewGray16(rect)
	gray := image.NewGray(rect)
	for x := 0; x < 40; x++ {
		for y := 0; y < 20; y++ {
			nrgba64.Set(x, y, color.NRGBA64{R: 0xffff, A: uint16(x * 1600)})
			nrgba.Set(x, y, color.NRGBA{B: 200, A: uint8(x * 6)})
			gray16.Set(x, y, color.Gray16{Y: uint16(y * 3000)})
			gray.Set(x, y, color.Gray{Y: uint8(y * 10)})
		}
	}
	pal := image.NewPaletted(rect, color.Palette{color.NRGBA{}, color.NRGBA{R: 10, G: 20, B: 30, A: 255}})
	for x := 0; x < 20; x++ {
		pal.SetColorIndex(x, 5, 1)
	}
	cmyk := image.NewCMYK(rect)
	for x := 0; x < 40; x++ {
		cmyk.Set(x, 3, color.CMYK{C: 200, K: 20})
	}
	var jb bytes.Buffer
	if err := jpeg.Encode(&jb, cmyk, nil); err != nil {
		t.Fatal(err)
	}

	cases := map[string][]byte{
		"png 16-bit alpha":       encodePNG(t, nrgba64),
		"png 8-bit alpha":        encodePNG(t, nrgba),
		"png gray 16-bit":        encodePNG(t, gray16),
		"png gray":               encodePNG(t, gray),
		"png paletted with tRNS": encodePNG(t, pal),
		"jpeg":                   jb.Bytes(),
		"garbage":                []byte("not an image"),
	}
	b := Brand{Kit: Kit{PrimaryColor: "#1d4ed8"}, Name: "Test Ofis"}
	for name, logo := range cases {
		t.Run(name, func(t *testing.T) {
			l, err := NewLetterhead(b, logo)
			if err != nil {
				t.Fatalf("NewLetterhead: %v", err)
			}
			l.PDF.SetFont(Font, "", 10)
			l.PDF.CellFormat(0, 6, "İçerik ğüşöç", "", 1, "L", false, 0, "")
			var out bytes.Buffer
			if err := l.PDF.Output(&out); err != nil {
				t.Fatalf("Output: %v", err)
			}
			if out.Len() < 1000 {
				t.Fatalf("pdf too small: %d", out.Len())
			}
			if name != "garbage" && l.logo == "" {
				t.Fatalf("logo not drawn")
			}
		})
	}
}
