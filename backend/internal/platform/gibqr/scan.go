package gibqr

import (
	"bytes"
	"context"
	"image"
	_ "image/jpeg" // decoder registration
	_ "image/png"  // decoder registration
	"time"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/multi/qrcode"
	xdraw "golang.org/x/image/draw"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/pdfraster"
)

// Limits of a scan: an invoice without a code must not keep a worker busy.
const (
	scanMaxPixels = 50_000_000
	scanMaxPages  = 3
	// scanDPI: the code is at least 2×2 cm on the page, ~60–80 modules a
	// side; 200 DPI gives two or more pixels per module.
	scanDPI          = 200
	scanPDFTimeout   = 20 * time.Second
	scanMaxPageBytes = 20 << 20
)

// scanEdges are the long edges an image is tried at. The small copy finds a
// clear code quickly and smooths camera noise, the large one keeps a small
// code readable.
var scanEdges = []int{1400, 2600}

// FromImage looks for the invoice code on a decoded photo or page.
func FromImage(ctx context.Context, img image.Image) (Invoice, bool) {
	b := img.Bounds()
	long := max(b.Dx(), b.Dy())
	if long == 0 || b.Dx()*b.Dy() > scanMaxPixels {
		return Invoice{}, false
	}
	for i, edge := range scanEdges {
		if ctx.Err() != nil {
			return Invoice{}, false
		}
		if long <= edge {
			edge = long
		}
		if inv, ok := scan(gray(img, edge, long)); ok {
			return inv, true
		}
		if edge == long && i < len(scanEdges) {
			break // the image is no larger than this copy
		}
	}
	return Invoice{}, false
}

// FromImageBytes is FromImage for an encoded photo.
func FromImageBytes(ctx context.Context, data []byte) (Invoice, bool) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > scanMaxPixels/cfg.Height {
		return Invoice{}, false
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return Invoice{}, false
	}
	return FromImage(ctx, img)
}

// FromPDF looks for the invoice code on the first pages of a PDF. Without
// poppler, or when the pages cannot be drawn, there is no code.
func FromPDF(ctx context.Context, data []byte) (Invoice, bool) {
	pages, err := pdfraster.Pages(ctx, data, pdfraster.Options{
		MaxPages: scanMaxPages, DPI: scanDPI, Timeout: scanPDFTimeout, MaxPageBytes: scanMaxPageBytes,
	})
	if err != nil {
		return Invoice{}, false
	}
	for _, p := range pages {
		if inv, ok := FromImageBytes(ctx, p); ok {
			return inv, true
		}
	}
	return Invoice{}, false
}

func gray(img image.Image, edge, long int) *image.Gray {
	b := img.Bounds()
	w, h := max(1, b.Dx()*edge/long), max(1, b.Dy()*edge/long)
	out := image.NewGray(image.Rect(0, 0, w, h))
	xdraw.Draw(out, out.Bounds(), image.White, image.Point{}, xdraw.Src)
	if w == b.Dx() && h == b.Dy() {
		xdraw.Draw(out, out.Bounds(), img, b.Min, xdraw.Over)
	} else {
		xdraw.ApproxBiLinear.Scale(out, out.Bounds(), img, b, xdraw.Over, nil)
	}
	return out
}

// scan decodes every QR code on the image (a page often has a payment or web
// address code too) and returns the first that is an invoice.
func scan(img *image.Gray) (inv Invoice, ok bool) {
	defer func() {
		// The decoder indexes into what it finds; a damaged code must not
		// stop the read.
		if r := recover(); r != nil {
			inv, ok = Invoice{}, false
		}
	}()
	bmp, err := gozxing.NewBinaryBitmap(gozxing.NewHybridBinarizer(gozxing.NewLuminanceSourceFromImage(img)))
	if err != nil {
		return Invoice{}, false
	}
	res, err := qrcode.NewQRCodeMultiReader().DecodeMultiple(bmp, map[gozxing.DecodeHintType]interface{}{
		gozxing.DecodeHintType_TRY_HARDER: true,
	})
	if err != nil {
		return Invoice{}, false
	}
	for _, r := range res {
		if inv, ok := Parse(r.GetText()); ok {
			return inv, true
		}
	}
	return Invoice{}, false
}
