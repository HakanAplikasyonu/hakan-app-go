package extract

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/draw"
	_ "image/gif" // decoder registration
	"image/jpeg"
	_ "image/png" // decoder registration

	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp" // decoder registration
)

// Image preparation before the read (Oğuz'un şikâyeti: "görseli okumuyor").
// The stored photo is never changed; only the copy sent to the reader is:
//
//   - EXIF orientation is applied. Go's decoders ignore it, so a phone photo
//     that is rotated only by its EXIF tag reached the OCR pass of the
//     redaction (and the model) sideways: the OCR found no text to black out
//     and the model read a rotated receipt.
//   - The long edge is kept between MinLongEdge and MaxLongEdge: a 12 MP
//     photo is scaled down (the provider's image size limit), a small one is
//     scaled up (at most MaxUpscale times) so small digits stay readable.
//   - A washed-out photo (thermal paper, dim light) gets a linear contrast
//     stretch; a photo that already has contrast is left as it is.
//
// A photo that cannot be decoded is sent as it came.

// Long edge bounds of the prepared image, in pixels.
const (
	MinLongEdge = 2000
	MaxLongEdge = 3000
	// MaxUpscale bounds the enlargement of a small photo.
	MaxUpscale = 2.5
)

// maxPreparedBytes keeps the prepared JPEG under the provider's image limit.
const maxPreparedBytes = 4 << 20

// maxPreparePixels bounds decoded images (as the redaction does).
const maxPreparePixels = 50_000_000

// Prepared is the image sent to the reader.
type Prepared struct {
	MediaType string
	Data      []byte
	// Orientation is the EXIF orientation applied (1 = none).
	Orientation int
	Width       int
	Height      int
	// Stretched: the contrast was stretched.
	Stretched bool
}

// PrepareImage returns the copy of a photo the reader gets. ok is false
// when the photo could not be decoded; the original is returned then.
func PrepareImage(mediaType string, data []byte) (Prepared, bool) {
	orig := Prepared{MediaType: mediaType, Data: data, Orientation: 1}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width*cfg.Height > maxPreparePixels {
		return orig, false
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return orig, false
	}
	img := image.NewRGBA(image.Rect(0, 0, src.Bounds().Dx(), src.Bounds().Dy()))
	draw.Draw(img, img.Bounds(), src, src.Bounds().Min, draw.Src)

	o := 1
	if mediaType == "image/jpeg" {
		o = exifOrientation(data)
	}
	img = orient(img, o)
	img = scaleLongEdge(img)
	stretched := stretchContrast(img)

	out, err := encodeJPEG(img)
	if err != nil {
		return orig, false
	}
	b := img.Bounds()
	return Prepared{MediaType: "image/jpeg", Data: out, Orientation: o, Width: b.Dx(), Height: b.Dy(), Stretched: stretched}, true
}

// encodeJPEG encodes at the best quality that stays under maxPreparedBytes.
func encodeJPEG(img image.Image) ([]byte, error) {
	var out bytes.Buffer
	for _, q := range []int{92, 85, 75, 65} {
		out.Reset()
		if err := jpeg.Encode(&out, img, &jpeg.Options{Quality: q}); err != nil {
			return nil, err
		}
		if out.Len() <= maxPreparedBytes {
			break
		}
	}
	return out.Bytes(), nil
}

// exifOrientation reads the EXIF orientation tag (0x0112) of a JPEG; 1 when
// there is none or it cannot be read.
func exifOrientation(data []byte) int {
	if len(data) < 4 || data[0] != 0xFF || data[1] != 0xD8 {
		return 1
	}
	i := 2
	for i+4 <= len(data) {
		if data[i] != 0xFF {
			return 1
		}
		marker := data[i+1]
		if marker == 0xD8 || (marker >= 0xD0 && marker <= 0xD7) || marker == 0x01 {
			i += 2
			continue
		}
		if marker == 0xDA || marker == 0xD9 { // start of scan / end: no more metadata
			return 1
		}
		size := int(binary.BigEndian.Uint16(data[i+2 : i+4]))
		if size < 2 || i+2+size > len(data) {
			return 1
		}
		seg := data[i+4 : i+2+size]
		if marker == 0xE1 && len(seg) > 6 && string(seg[:6]) == "Exif\x00\x00" {
			if o := tiffOrientation(seg[6:]); o >= 1 && o <= 8 {
				return o
			}
			return 1
		}
		i += 2 + size
	}
	return 1
}

// tiffOrientation reads the orientation from IFD0 of a TIFF header.
func tiffOrientation(t []byte) int {
	if len(t) < 8 {
		return 0
	}
	var bo binary.ByteOrder
	switch string(t[:2]) {
	case "II":
		bo = binary.LittleEndian
	case "MM":
		bo = binary.BigEndian
	default:
		return 0
	}
	off := int(bo.Uint32(t[4:8])) //nolint:gosec // uint32 fits int on the 64-bit servers; bounds checked below
	if off < 8 || off+2 > len(t) {
		return 0
	}
	n := int(bo.Uint16(t[off : off+2]))
	for k := 0; k < n; k++ {
		e := off + 2 + k*12
		if e+12 > len(t) {
			return 0
		}
		if bo.Uint16(t[e:e+2]) == 0x0112 {
			return int(bo.Uint16(t[e+8 : e+10]))
		}
	}
	return 0
}

// orient applies an EXIF orientation (1–8) to img.
func orient(img *image.RGBA, o int) *image.RGBA {
	if o <= 1 || o > 8 {
		return img
	}
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	ow, oh := w, h
	if o >= 5 {
		ow, oh = h, w
	}
	out := image.NewRGBA(image.Rect(0, 0, ow, oh))
	for y := 0; y < oh; y++ {
		for x := 0; x < ow; x++ {
			var sx, sy int
			switch o {
			case 2: // mirrored
				sx, sy = w-1-x, y
			case 3: // upside down
				sx, sy = w-1-x, h-1-y
			case 4: // mirrored vertically
				sx, sy = x, h-1-y
			case 5: // transposed
				sx, sy = y, x
			case 6: // rotate 90° clockwise to view
				sx, sy = y, h-1-x
			case 7: // transversed
				sx, sy = w-1-y, h-1-x
			case 8: // rotate 90° counter-clockwise to view
				sx, sy = w-1-y, x
			}
			si := img.PixOffset(sx, sy)
			di := out.PixOffset(x, y)
			copy(out.Pix[di:di+4], img.Pix[si:si+4])
		}
	}
	return out
}

// targetLongEdge is the long edge a photo with long edge l is scaled to.
func targetLongEdge(l int) int {
	switch {
	case l > MaxLongEdge:
		return MaxLongEdge
	case l < MinLongEdge:
		up := int(float64(l) * MaxUpscale)
		if up > MinLongEdge {
			return MinLongEdge
		}
		return up
	}
	return l
}

func scaleLongEdge(img *image.RGBA) *image.RGBA {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	l := max(w, h)
	t := targetLongEdge(l)
	if t == l || l == 0 {
		return img
	}
	nw, nh := max(1, w*t/l), max(1, h*t/l)
	out := image.NewRGBA(image.Rect(0, 0, nw, nh))
	xdraw.CatmullRom.Scale(out, out.Bounds(), img, img.Bounds(), xdraw.Src, nil)
	return out
}

// stretchContrast stretches the 1st–99th percentile of the luminance to the
// full range when the photo is washed out. It reports whether it changed
// the image.
func stretchContrast(img *image.RGBA) bool {
	var hist [256]int
	pix := img.Pix
	n := 0
	for i := 0; i+3 < len(pix); i += 4 {
		// Rec. 601 luma, integer.
		y := (299*int(pix[i]) + 587*int(pix[i+1]) + 114*int(pix[i+2])) / 1000
		hist[y]++
		n++
	}
	if n == 0 {
		return false
	}
	lo, hi := percentile(&hist, n, 0.01), percentile(&hist, n, 0.99)
	// Enough contrast already, or too flat to stretch without making noise.
	if hi-lo >= 200 || hi-lo < 24 {
		return false
	}
	var lut [256]uint8
	for v := 0; v < 256; v++ {
		s := (v - lo) * 255 / (hi - lo)
		lut[v] = uint8(min(255, max(0, s))) //nolint:gosec // clamped to 0–255
	}
	for i := 0; i+3 < len(pix); i += 4 {
		pix[i], pix[i+1], pix[i+2] = lut[pix[i]], lut[pix[i+1]], lut[pix[i+2]]
	}
	return true
}

func percentile(hist *[256]int, n int, p float64) int {
	limit := int(float64(n) * p)
	acc := 0
	for v, c := range hist {
		acc += c
		if acc > limit {
			return v
		}
	}
	return 255
}
