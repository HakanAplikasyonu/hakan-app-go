// Package pdfguard bounds what reading an uploaded PDF may unpack.
//
// The PDF text reader (github.com/ledongthuc/pdf) inflates page content and
// font maps without a limit, so a small upload with highly compressed
// streams (a "PDF bomb") could make the server read gigabytes of text into
// memory. Check measures, through the same reader and with a budget, every
// stream that text extraction of the first pages will read: the page
// contents (once per page, as extraction does) and the fonts' ToUnicode
// maps (once per object). A PDF over the budget is refused before any text
// is extracted.
package pdfguard

import (
	"errors"
	"fmt"
	"io"
	"reflect"

	"github.com/ledongthuc/pdf"
)

// Limits. A long bank statement unpacks to a few megabytes of page content.
const (
	// MaxPages is the largest page count that is read.
	MaxPages = 2000
	// MaxUnpacked caps the unpacked page content and font maps together.
	MaxUnpacked int64 = 48 << 20
	// MaxFontMap caps one font's ToUnicode map.
	MaxFontMap int64 = 2 << 20
)

// ErrTooLarge: the PDF has too many pages or unpacks to more than allowed.
var ErrTooLarge = errors.New("pdfguard: the PDF is too large to read")

// Check measures pages 1..pages of r (at most the PDF's own page count).
// It returns ErrTooLarge over a limit, another error when a stream cannot
// be read at all, and nil otherwise.
func Check(r *pdf.Reader, pages int) error {
	return check(r, pages, limits{pages: MaxPages, total: MaxUnpacked, font: MaxFontMap})
}

type limits struct {
	pages       int
	total, font int64
}

func check(r *pdf.Reader, pages int, lim limits) (err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("pdfguard: unreadable stream: %v", p)
		}
	}()
	n := r.NumPage()
	if n > lim.pages {
		return ErrTooLarge
	}
	if pages > n {
		pages = n
	}
	left := lim.total
	seenFonts := map[[2]uint64]bool{}
	for i := 1; i <= pages; i++ {
		p := r.Page(i)
		if p.V.IsNull() {
			continue
		}
		c := p.V.Key("Contents")
		switch c.Kind() {
		case pdf.Stream:
			if left, err = drain(c, left, left); err != nil {
				return err
			}
		case pdf.Array:
			for j := 0; j < c.Len(); j++ {
				if s := c.Index(j); s.Kind() == pdf.Stream {
					if left, err = drain(s, left, left); err != nil {
						return err
					}
				}
			}
		}
		fonts := p.Resources().Key("Font")
		for _, name := range fonts.Keys() {
			tu := fonts.Key(name).Key("ToUnicode")
			if tu.Kind() != pdf.Stream {
				continue
			}
			id, ok := objectID(tu)
			if ok && seenFonts[id] {
				continue
			}
			if ok {
				seenFonts[id] = true
			}
			if left, err = drain(tu, min(left, lim.font), left); err != nil {
				return err
			}
		}
	}
	return nil
}

// drain reads stream s up to max bytes and returns left minus what it read;
// ErrTooLarge when the stream has more than max. A stream that fails
// half-way (bad compressed data) is not a size problem: what was read
// counts, the reader's own error handling deals with the rest.
func drain(s pdf.Value, max, left int64) (int64, error) {
	rc := s.Reader()
	defer func() { _ = rc.Close() }()
	n, _ := io.Copy(io.Discard, io.LimitReader(rc, max+1))
	if n > max {
		return 0, ErrTooLarge
	}
	return left - n, nil
}

// objectID is the indirect object number of v (streams are always
// indirect), read from the reader's unexported pointer.
func objectID(v pdf.Value) ([2]uint64, bool) {
	ptr := reflect.ValueOf(v).FieldByName("ptr")
	if !ptr.IsValid() || ptr.Kind() != reflect.Struct || ptr.NumField() < 2 {
		return [2]uint64{}, false
	}
	id, gen := ptr.Field(0), ptr.Field(1)
	if !id.CanUint() || !gen.CanUint() {
		return [2]uint64{}, false
	}
	return [2]uint64{id.Uint(), gen.Uint()}, true
}
