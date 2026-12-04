package gibqr

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"os/exec"
	"testing"

	"github.com/jung-kurt/gofpdf/v2"
	"github.com/makiuchi-d/gozxing"
	zxqr "github.com/makiuchi-d/gozxing/qrcode"
)

// Invented invoice (test tax ids, no real taxpayer).
const valid = `{"vkntckn":"1234567890","avkntckn":"11111111110","senaryo":"EARSIVFATURA","tip":"SATIS","tarih":"2026-11-05","no":"ABC2026000000001","ettn":"F47AC10B-58CC-4372-A567-0E02B2C3D479","parabirimi":"TRY","malhizmettoplam":"150.00","kdvmatrah(10)":"50.00","hesaplanankdv(10)":"5.00","kdvmatrah(20)":"100.00","hesaplanankdv(20)":"20.00","vergidahil":"175.00","odenecek":"175.00"}`

func check(t *testing.T, inv Invoice) {
	t.Helper()
	vat, ok := inv.VATTotal()
	if inv.SellerTaxID != "1234567890" || inv.BuyerTaxID != "11111111110" || inv.Number != "ABC2026000000001" ||
		inv.Date.Format("2006-01-02") != "2026-11-05" || inv.ETTN != "f47ac10b-58cc-4372-a567-0e02b2c3d479" || inv.Currency != "TRY" ||
		inv.Scenario != "EARSIVFATURA" || inv.Type != "SATIS" {
		t.Fatalf("header %+v", inv)
	}
	if inv.Payable == nil || inv.Payable.StringFixed(2) != "175.00" || inv.TaxInclusive == nil || !ok || vat.StringFixed(2) != "25.00" {
		t.Fatalf("amounts %+v vat %s", inv, vat)
	}
	if len(inv.Rates) != 2 || inv.Rates[0].Rate.String() != "10" || inv.Rates[1].Base.StringFixed(2) != "100.00" {
		t.Fatalf("rates %+v", inv.Rates)
	}
}

// The same invoice, as integrators write it when they do not follow the
// format exactly.
func TestParseTolerant(t *testing.T) {
	for name, text := range map[string]string{
		"valid": valid,
		"single quotes, comma decimals, trailing comma, no closing brace": `{'vkntckn':'1234567890','avkntckn':'11111111110','senaryo':'EARSIVFATURA','tip':'SATIS','tarih':'05.11.2026','no':'ABC2026000000001','ettn':'f47ac10b-58cc-4372-a567-0e02b2c3d479','parabirimi':'TL','malhizmettoplam':'150,00','kdvmatrah(10)':'50,00','hesaplanankdv(10)':'5,00','kdvmatrah(20)':'100,00','hesaplanankdv(20)':'20,00','vergidahil':'175,00','odenecek':'175,00',`,
		"bare keys and values": "{vkntckn:1234567890,avkntckn:11111111110,senaryo:EARSIVFATURA,tip:SATIS,tarih:2026-11-05,no:ABC2026000000001,ettn:f47ac10b-58cc-4372-a567-0e02b2c3d479,parabirimi:TRY,malhizmettoplam:150,00,kdvmatrah(10):50,00,hesaplanankdv(10):5,00,kdvmatrah(20):100,00,hesaplanankdv(20):20,00,vergidahil:175,00,odenecek:175,00}",
		"upper-case Turkish keys, percent sign, spaces, new lines": "{\n \"VKNTCKN\" : \"1234567890\",\n \"AVKNTCKN\" : \"11111111110\",\n \"SENARYO\":\"EARSIVFATURA\", \"TİP\":\"SATIS\", \"TARİH\":\"2026-11-05\", \"NO\":\"ABC2026000000001\", \"ETTN\":\"f47ac10b-58cc-4372-a567-0e02b2c3d479\", \"PARABİRİMİ\":\"TRY\",\n \"KDVMATRAH(%10)\":\"50.00\", \"HESAPLANANKDV(%10)\":\"5.00\", \"KDVMATRAH(%20.00)\":\"100.00\", \"HESAPLANANKDV(%20.00)\":\"20.00\", \"VERGİDAHİL\":\"175.00 TL\", \"ÖDENECEK\":\"175.00 TL\"}",
		"semicolons and a missing opening quote":                   `vkntckn":"1234567890";"avkntckn":"11111111110";"senaryo":"EARSIVFATURA";"tip":"SATIS";"tarih":"2026-11-05";"no":"ABC2026000000001";"ettn":"f47ac10b-58cc-4372-a567-0e02b2c3d479";"parabirimi":"TRY";"kdvmatrah(10)":"50.00";"hesaplanankdv(10)":"5.00";"kdvmatrah(20)":"100.00";"hesaplanankdv(20)":"20.00";"vergidahil":"175.00";"odenecek":"175.00"`,
		"numbers instead of strings, thousands":                    `{"vkntckn":1234567890,"avkntckn":11111111110,"senaryo":"EARSIVFATURA","tip":"SATIS","tarih":"2026-11-05T10:15:00","no":"ABC 2026 000000001","ettn":"f47ac10b-58cc-4372-a567-0e02b2c3d479","parabirimi":"TRY","kdvmatrah(10)":50.00,"hesaplanankdv(10)":5.00,"kdvmatrah(20)":100.00,"hesaplanankdv(20)":20.00,"vergidahil":175.00,"odenecek":175.00}`,
	} {
		t.Run(name, func(t *testing.T) {
			inv, ok := Parse(text)
			if !ok {
				t.Fatal("not read")
			}
			check(t, inv)
		})
	}
}

func TestParseRejectsOtherCodes(t *testing.T) {
	for _, text := range []string{
		"", "https://example.com/fatura?no=1&vkntckn=1234567890",
		"00020101021226330010TR.GOV.TCMB520400005303949540510.005802TR6304ABCD",
		"TR330006100519786457841326", `{"no":"ABC2026000000001","odenecek":"10.00"}`,
		`{"vkntckn":"1234567890","tarih":"2026-11-05","odenecek":"10.00"}`, "{{{::::,,,,", `"`, `:`, `a`, `a:`, "'a':'b",
	} {
		if inv, ok := Parse(text); ok {
			t.Errorf("%q read as %+v", text, inv)
		}
	}
	big := valid + string(make([]byte, maxContent))
	if _, ok := Parse(big); ok {
		t.Fatal("oversized text read")
	}
}

// Nothing is computed: a missing VAT stays missing.
func TestParseDoesNotDerive(t *testing.T) {
	inv, ok := Parse(`{"vkntckn":"1234567890","tarih":"2026-11-05","no":"A1","kdvmatrah(20)":"100.00","odenecek":"120.00"}`)
	if !ok || inv.Rates[0].VAT != nil || inv.TaxInclusive != nil || inv.Currency != "" {
		t.Fatalf("%v %+v", ok, inv)
	}
	if _, ok := inv.VATTotal(); ok {
		t.Fatal("VAT total without a VAT")
	}
}

func FuzzParse(f *testing.F) {
	f.Add(valid)
	f.Add(`{'a':`)
	f.Add("a(b")
	f.Fuzz(func(_ *testing.T, s string) { Parse(s) })
}

// page draws an A4 page at about 150 DPI with the codes on it.
func page(t *testing.T, size int, texts ...string) *image.RGBA {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 1240, 1754))
	draw.Draw(img, img.Bounds(), image.White, image.Point{}, draw.Src)
	for y := 400; y < 1500; y += 24 { // "text"
		draw.Draw(img, image.Rect(80, y, 900, y+9), &image.Uniform{C: color.Gray{Y: 40}}, image.Point{}, draw.Src)
	}
	for i, text := range texts {
		m, err := zxqr.NewQRCodeWriter().Encode(text, gozxing.BarcodeFormat_QR_CODE, size, size, nil)
		if err != nil {
			t.Fatal(err)
		}
		ox, oy := 80+i*(size+80), 40
		for y := 0; y < m.GetHeight(); y++ {
			for x := 0; x < m.GetWidth(); x++ {
				if m.Get(x, y) {
					img.Set(ox+x, oy+y, color.Black)
				}
			}
		}
	}
	return img
}

// The payment code next to the invoice code is skipped.
func TestFromImage(t *testing.T) {
	ctx := context.Background()
	img := page(t, 300, "https://example.com/ode", valid)
	inv, ok := FromImage(ctx, img)
	if !ok {
		t.Fatal("code not found")
	}
	check(t, inv)
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, &jpeg.Options{Quality: 60}); err != nil {
		t.Fatal(err)
	}
	if inv, ok = FromImageBytes(ctx, b.Bytes()); !ok {
		t.Fatal("code not found in the JPEG")
	}
	check(t, inv)
	if _, ok := FromImage(ctx, page(t, 300, "https://example.com/ode")); ok {
		t.Fatal("a payment code is not an invoice")
	}
	if _, ok := FromImage(ctx, page(t, 300)); ok {
		t.Fatal("no code")
	}
	if _, ok := FromImageBytes(ctx, []byte("not an image")); ok {
		t.Fatal("not an image")
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, ok := FromImage(cancelled, img); ok {
		t.Fatal("cancelled scan went on")
	}
}

func TestFromPDF(t *testing.T) {
	if _, err := exec.LookPath("pdftoppm"); err != nil {
		t.Skip("pdftoppm is not installed")
	}
	var b bytes.Buffer
	if err := png.Encode(&b, page(t, 300, valid)); err != nil {
		t.Fatal(err)
	}
	p := gofpdf.New("P", "mm", "A4", "")
	p.AddPage() // the code may be on the second page
	p.AddPage()
	p.RegisterImageOptionsReader("page", gofpdf.ImageOptions{ImageType: "PNG"}, &b)
	p.ImageOptions("page", 0, 0, 210, 297, false, gofpdf.ImageOptions{}, 0, "")
	var out bytes.Buffer
	if err := p.Output(&out); err != nil {
		t.Fatal(err)
	}
	inv, ok := FromPDF(context.Background(), out.Bytes())
	if !ok {
		t.Fatal("code not found")
	}
	check(t, inv)
	if _, ok := FromPDF(context.Background(), []byte("%PDF-broken")); ok {
		t.Fatal("broken PDF")
	}
}
