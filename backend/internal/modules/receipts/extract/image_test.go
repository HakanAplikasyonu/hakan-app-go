package extract

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

// exifJPEG returns a JPEG of img with an EXIF APP1 segment carrying the
// orientation tag (as a phone writes it), in the given byte order.
func exifJPEG(t *testing.T, img image.Image, orientation uint16, bo binary.ByteOrder) []byte {
	t.Helper()
	var plain bytes.Buffer
	if err := jpeg.Encode(&plain, img, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	tiff := make([]byte, 8+2+12+4)
	if bo == binary.LittleEndian {
		copy(tiff, "II")
	} else {
		copy(tiff, "MM")
	}
	bo.PutUint16(tiff[2:], 42)
	bo.PutUint32(tiff[4:], 8)
	bo.PutUint16(tiff[8:], 1)       // one entry
	bo.PutUint16(tiff[10:], 0x0112) // orientation
	bo.PutUint16(tiff[12:], 3)      // SHORT
	bo.PutUint32(tiff[14:], 1)
	bo.PutUint16(tiff[18:], orientation)
	payload := append([]byte("Exif\x00\x00"), tiff...)
	seg := []byte{0xFF, 0xE1, 0, 0}
	binary.BigEndian.PutUint16(seg[2:], uint16(len(payload)+2)) //nolint:gosec // test payload is tiny
	seg = append(seg, payload...)
	data := plain.Bytes()
	out := append([]byte{}, data[:2]...)
	out = append(out, seg...)
	return append(out, data[2:]...)
}

// portrait is a w×h image: red top-left quarter, the rest white.
func portrait(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := color.RGBA{255, 255, 255, 255}
			if x < w/4 && y < h/4 {
				c = color.RGBA{255, 0, 0, 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

func TestExifOrientation(t *testing.T) {
	img := portrait(16, 8)
	for _, bo := range []binary.ByteOrder{binary.LittleEndian, binary.BigEndian} {
		for o := uint16(1); o <= 8; o++ {
			if got := exifOrientation(exifJPEG(t, img, o, bo)); got != int(o) {
				t.Errorf("%v orientation %d read as %d", bo, o, got)
			}
		}
	}
	var plain bytes.Buffer
	_ = jpeg.Encode(&plain, img, nil)
	for name, data := range map[string][]byte{"no exif": plain.Bytes(), "not jpeg": []byte("JPEGDATA"), "empty": nil} {
		if got := exifOrientation(data); got != 1 {
			t.Errorf("%s: %d", name, got)
		}
	}
}

func TestOrient(t *testing.T) {
	// 4×2 with a marker pixel at (0,0).
	img := image.NewRGBA(image.Rect(0, 0, 4, 2))
	img.SetRGBA(0, 0, color.RGBA{255, 0, 0, 255})
	cases := []struct {
		o          int
		w, h, x, y int // size after, marker position after
	}{
		{1, 4, 2, 0, 0},
		{2, 4, 2, 3, 0},
		{3, 4, 2, 3, 1},
		{4, 4, 2, 0, 1},
		{5, 2, 4, 0, 0},
		{6, 2, 4, 1, 0},
		{7, 2, 4, 1, 3},
		{8, 2, 4, 0, 3},
	}
	for _, c := range cases {
		out := orient(img, c.o)
		if out.Bounds().Dx() != c.w || out.Bounds().Dy() != c.h {
			t.Errorf("orientation %d: size %v", c.o, out.Bounds())
			continue
		}
		if r := out.RGBAAt(c.x, c.y).R; r != 255 {
			t.Errorf("orientation %d: marker not at (%d,%d)", c.o, c.x, c.y)
		}
	}
}

func TestTargetLongEdge(t *testing.T) {
	for in, want := range map[int]int{4032: MaxLongEdge, 3000: 3000, 2500: 2500, 2000: 2000, 1600: MinLongEdge, 600: 1500} {
		if got := targetLongEdge(in); got != want {
			t.Errorf("%d -> %d, want %d", in, got, want)
		}
	}
}

func TestPrepareImageRotatesAndScales(t *testing.T) {
	// A sideways phone photo: stored 1200×800 landscape, EXIF says rotate 90°.
	data := exifJPEG(t, portrait(1200, 800), 6, binary.LittleEndian)
	p, ok := PrepareImage("image/jpeg", data)
	if !ok || p.MediaType != "image/jpeg" || p.Orientation != 6 {
		t.Fatalf("prepare: ok=%v %+v", ok, p.Orientation)
	}
	// Upright (portrait) and scaled up to the minimum long edge.
	if p.Width != 1333 || p.Height != MinLongEdge {
		t.Fatalf("size %dx%d", p.Width, p.Height)
	}
	got, err := jpeg.Decode(bytes.NewReader(p.Data))
	if err != nil || got.Bounds().Dx() != p.Width {
		t.Fatalf("decode: %v", err)
	}
	// The red corner was top-left in the stored pixels; rotated clockwise it is top-right.
	if r, g, _, _ := got.At(p.Width-20, 20).RGBA(); r>>8 < 200 || g>>8 > 80 {
		t.Fatalf("not rotated: top-right is %d/%d", r>>8, g>>8)
	}

	// A large PNG is scaled down to the maximum long edge, as JPEG.
	var big bytes.Buffer
	if err := png.Encode(&big, portrait(4000, 3000)); err != nil {
		t.Fatal(err)
	}
	p, ok = PrepareImage("image/png", big.Bytes())
	if !ok || p.Width != MaxLongEdge || p.Height != 2250 || p.MediaType != "image/jpeg" || p.Orientation != 1 {
		t.Fatalf("big: ok=%v %dx%d %s", ok, p.Width, p.Height, p.MediaType)
	}

	// Not an image: sent as it came.
	p, ok = PrepareImage("image/jpeg", []byte("JPEGDATA"))
	if ok || string(p.Data) != "JPEGDATA" || p.MediaType != "image/jpeg" {
		t.Fatalf("undecodable: %v %q", ok, p.Data)
	}
}

func TestStretchContrast(t *testing.T) {
	// Washed out: grey text (100) on light grey paper (180).
	img := image.NewRGBA(image.Rect(0, 0, 100, 100))
	for y := 0; y < 100; y++ {
		for x := 0; x < 100; x++ {
			v := uint8(180)
			if x%10 == 0 {
				v = 100
			}
			img.SetRGBA(x, y, color.RGBA{v, v, v, 255})
		}
	}
	if !stretchContrast(img) {
		t.Fatal("washed-out photo not stretched")
	}
	if dark, light := img.RGBAAt(0, 0).R, img.RGBAAt(5, 0).R; dark != 0 || light != 255 {
		t.Fatalf("stretched to %d/%d", dark, light)
	}
	// Black text on white paper is left alone.
	sharp := image.NewRGBA(image.Rect(0, 0, 10, 10))
	for i := range sharp.Pix {
		sharp.Pix[i] = 255
	}
	sharp.SetRGBA(0, 0, color.RGBA{0, 0, 0, 255})
	sharp.SetRGBA(1, 0, color.RGBA{0, 0, 0, 255})
	if stretchContrast(sharp) {
		t.Fatal("contrasty photo stretched")
	}
}
