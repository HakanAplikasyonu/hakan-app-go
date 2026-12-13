package ioengine

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

func TestPDFLogoPNG(t *testing.T) {
	rect := image.Rect(0, 0, 30, 10)
	deep := image.NewNRGBA64(rect)
	deep.Set(1, 1, color.NRGBA64{R: 0xffff, A: 0x8000})
	var p bytes.Buffer
	if err := png.Encode(&p, deep); err != nil {
		t.Fatal(err)
	}
	var j bytes.Buffer
	if err := jpeg.Encode(&j, image.NewRGBA(rect), nil); err != nil {
		t.Fatal(err)
	}
	for name, in := range map[string][]byte{"png16": p.Bytes(), "jpeg": j.Bytes()} {
		out, w, h, err := PDFLogoPNG(in)
		if err != nil || len(out) == 0 || w != 30 || h != 10 {
			t.Fatalf("%s: %v %d %dx%d", name, err, len(out), w, h)
		}
	}
	huge := image.NewGray(image.Rect(0, 0, LogoMaxSide+1, 1))
	var hb bytes.Buffer
	if err := png.Encode(&hb, huge); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := PDFLogoPNG(hb.Bytes()); err == nil {
		t.Fatal("oversized logo accepted")
	}
	if _, _, _, err := PDFLogoPNG([]byte("x")); err == nil {
		t.Fatal("garbage accepted")
	}
}

func TestLetterheadPDFSurvivesLogo(t *testing.T) {
	rect := image.Rect(0, 0, 30, 10)
	var j bytes.Buffer
	if err := jpeg.Encode(&j, image.NewRGBA(rect), nil); err != nil {
		t.Fatal(err)
	}
	for name, logo := range map[string][]byte{"jpeg": j.Bytes(), "garbage": []byte("x")} {
		lh := &Letterhead{CompanyName: "Test Ofis", LogoBytes: logo, LogoMIME: "image/webp"}
		ds := Dataset{Columns: []Column{{Key: "a", LabelKey: "a"}}, Rows: []map[string]any{{"a": "ğüş"}}}
		if _, err := EncodePDF(ds, "tr", lh, "Rapor"); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
}
