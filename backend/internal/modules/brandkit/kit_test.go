package brandkit

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func TestNormalize(t *testing.T) {
	accent := " #ABCDEF "
	k := Kit{PrimaryColor: " #1F4E79", SecondaryColor: "#e0a526", AccentColor: &accent, Slogan: "  Güvenilir mali müşavirlik ",
		Phone: "0212 555 00 00", Email: "info@ornek.example", Website: "www.ornek.example/", Address: "Örnek Mah. 1. Sok. No: 1\nİstanbul"}
	if err := k.Normalize(); err != nil {
		t.Fatal(err)
	}
	if k.PrimaryColor != "#1f4e79" || *k.AccentColor != "#abcdef" || k.Font != DefaultFont || k.Slogan != "Güvenilir mali müşavirlik" ||
		k.Website != "https://www.ornek.example" {
		t.Fatalf("normalized: %+v", k)
	}
	if got := k.ContactLine(); got != "0212 555 00 00 · info@ornek.example · www.ornek.example · Örnek Mah. 1. Sok. No: 1, İstanbul" {
		t.Fatalf("contact line %q", got)
	}
	empty := ""
	k.AccentColor = &empty
	if err := k.Normalize(); err != nil || k.AccentColor != nil {
		t.Fatalf("empty accent: %v %v", k.AccentColor, err)
	}

	bad := []Kit{
		{PrimaryColor: "kırmızı", SecondaryColor: "#000000"},
		{PrimaryColor: "#000000", SecondaryColor: "#000000", Font: "comic"},
		{PrimaryColor: "#000000", SecondaryColor: "#000000", Phone: "ara beni"},
		{PrimaryColor: "#000000", SecondaryColor: "#000000", Email: "yok"},
		{PrimaryColor: "#000000", SecondaryColor: "#000000", Website: "javascript:alert(1)"},
		{PrimaryColor: "#000000", SecondaryColor: "#000000", Slogan: "<script>"},
		{PrimaryColor: "#000000", SecondaryColor: "#000000", Website: "ftp://ornek.example"},
	}
	for i, b := range bad {
		if err := b.Normalize(); !errors.Is(err, ErrInvalid) {
			t.Errorf("bad %d: %v", i, err)
		}
	}
}

func TestReadable(t *testing.T) {
	if Readable("#ffffff") != "#111827" || Readable("#1f4e79") != "#ffffff" || Readable("#e0a526") != "#111827" {
		t.Fatal("readable text color")
	}
}

func logoPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 120, 40))
	for x := 0; x < 120; x++ {
		for y := 0; y < 40; y++ {
			img.Set(x, y, color.RGBA{R: 31, G: 78, B: 121, A: 255})
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// Antetli kağıt: logolu, logosuz (baş harfler) ve bozuk logolu çizilir;
// Türkçe karakterler gömülü DejaVu ile.
func TestBlankLetterhead(t *testing.T) {
	b := Brand{Kit: Default(), Name: "Örnek Şirin Güneş Mali Müşavirlik", ContactLine: "0212 555 00 00 · İstanbul"}
	b.Slogan = "Işığınız, çözüm ortağınız"
	for name, logo := range map[string][]byte{"logo": logoPNG(t), "initials": nil, "broken": []byte("not an image")} {
		pdf, err := BlankLetterhead(b, logo)
		if err != nil || !bytes.HasPrefix(pdf, []byte("%PDF-")) || len(pdf) < 1000 {
			t.Fatalf("%s: %d bytes, %v", name, len(pdf), err)
		}
	}
	if initials("örnek şirin güneş") != "ÖŞ" {
		t.Fatalf("initials %q", initials("örnek şirin güneş"))
	}
}

func TestSlugOK(t *testing.T) {
	for s, want := range map[string]bool{"demo-smmm": true, "ofis1": true, "": false, "Demo": false, "a/b": false, "a b": false} {
		if SlugOK(s) != want {
			t.Errorf("SlugOK(%q) != %v", s, want)
		}
	}
}
