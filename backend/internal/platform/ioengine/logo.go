package ioengine

import (
	"bytes"
	"fmt"
	"image"
	"image/draw"
	_ "image/jpeg" // logo decoders
	"image/png"

	"github.com/jung-kurt/gofpdf/v2"
	_ "golang.org/x/image/webp" // logo decoder
)

// LogoMaxSide caps a logo's width and height in pixels.
const LogoMaxSide = 4096

// PDFLogoPNG turns an uploaded logo (PNG, JPEG or WEBP, any depth) into an
// 8-bit PNG that gofpdf can draw, and returns its pixel size. gofpdf reads
// neither WEBP nor 16-bit PNG, and png.Encode writes 16-bit for JPEG
// (YCbCr, CMYK) and 16-bit sources, so the image is drawn into 8-bit NRGBA
// first. The result is tried on a scratch document: a failure there would
// otherwise stick to the real document and fail the whole PDF.
func PDFLogoPNG(data []byte) ([]byte, int, int, error) {
	// A small file can declare a huge canvas (decompression bomb): check
	// the size before decoding.
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, 0, 0, err
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > LogoMaxSide || cfg.Height > LogoMaxSide {
		return nil, 0, 0, fmt.Errorf("ioengine: logo %dx%d too large", cfg.Width, cfg.Height)
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, 0, 0, err
	}
	b := img.Bounds()
	if b.Dx() <= 0 || b.Dy() <= 0 {
		return nil, 0, 0, fmt.Errorf("ioengine: empty logo")
	}
	flat := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(flat, flat.Bounds(), img, b.Min, draw.Src)
	var buf bytes.Buffer
	if err := png.Encode(&buf, flat); err != nil {
		return nil, 0, 0, err
	}
	probe := gofpdf.New("P", "mm", "A4", "")
	probe.RegisterImageOptionsReader("logo", gofpdf.ImageOptions{ImageType: "PNG"}, bytes.NewReader(buf.Bytes()))
	if err := probe.Error(); err != nil {
		return nil, 0, 0, err
	}
	return buf.Bytes(), b.Dx(), b.Dy(), nil
}
