package ublmap

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"

	"github.com/ledongthuc/pdf"
)

// ErrPDFWithoutUBL: the PDF has no UBL document attached to it.
var ErrPDFWithoutUBL = fmt.Errorf("%w: pdf without an embedded UBL document", ErrNotUBL)

// Limits of the search for attached files in one PDF.
const (
	pdfMaxFiles = 20
	pdfMaxPages = 50
	pdfMaxNodes = 500 // name tree nodes
)

// pdfItems returns the UBL documents attached to a PDF (some integrators put
// the invoice XML, or a ZIP of it, inside the printed image). Attachments of
// another kind are ignored.
func pdfItems(name string, data []byte, lim Limits, total *int64, depth int) ([]Item, error) {
	if int64(len(data)) > lim.MaxTotalBytes {
		return nil, ErrTooLarge
	}
	if depth > 1 {
		return nil, fmt.Errorf("%w: nested archive", ErrUnknownPayload)
	}
	var out []Item
	for _, f := range pdfFiles(data, lim.MaxFileBytes) {
		if k := Sniff(f); k != PayloadXML && k != PayloadZIP {
			continue
		}
		items, err := extract(name, f, lim, total, depth+1)
		if errors.Is(err, ErrTooLarge) && *total > lim.MaxTotalBytes {
			return nil, err
		}
		if err != nil {
			continue // an XML that is not UBL-TR (e.g. another standard's data)
		}
		for _, it := range items {
			if it.Err == nil {
				out = append(out, it)
			}
		}
	}
	if len(out) == 0 {
		return nil, ErrPDFWithoutUBL
	}
	return out, nil
}

// pdfFiles returns the contents of a PDF's attached files: the document's
// EmbeddedFiles name tree, its associated files (PDF/A-3 "AF") and the
// attachment annotations of the pages. The same content is returned once.
func pdfFiles(data []byte, maxBytes int64) (out [][]byte) {
	defer func() {
		// The PDF reader panics on some malformed files; what was read until
		// then is still usable.
		_ = recover()
	}()
	r, err := pdf.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil
	}
	seen := map[[32]byte]bool{}
	add := func(spec pdf.Value) {
		if len(out) >= pdfMaxFiles {
			return
		}
		b := pdfFile(spec, maxBytes)
		if sum := sha256.Sum256(b); len(b) > 0 && !seen[sum] {
			seen[sum] = true
			out = append(out, b)
		}
	}
	root := r.Trailer().Key("Root")
	nodes := []pdf.Value{root.Key("Names").Key("EmbeddedFiles")}
	for n := 0; n < len(nodes) && n < pdfMaxNodes; n++ {
		names, kids := nodes[n].Key("Names"), nodes[n].Key("Kids")
		for i := 1; i < names.Len(); i += 2 {
			add(names.Index(i))
		}
		for i := 0; i < kids.Len() && len(nodes) < pdfMaxNodes; i++ {
			nodes = append(nodes, kids.Index(i))
		}
	}
	af := root.Key("AF")
	for i := 0; i < af.Len(); i++ {
		add(af.Index(i))
	}
	for p := 1; p <= r.NumPage() && p <= pdfMaxPages; p++ {
		annots := r.Page(p).V.Key("Annots")
		for i := 0; i < annots.Len(); i++ {
			if a := annots.Index(i); a.Key("Subtype").Name() == "FileAttachment" {
				add(a.Key("FS"))
			}
		}
	}
	return out
}

// pdfFile reads one file specification's content; nil when it has none, is
// larger than max or uses a filter the reader does not know.
func pdfFile(spec pdf.Value, maxBytes int64) (out []byte) {
	defer func() {
		if r := recover(); r != nil {
			out = nil
		}
	}()
	ef := spec.Key("EF")
	for _, k := range []string{"F", "UF"} {
		s := ef.Key(k)
		if s.Kind() != pdf.Stream {
			continue
		}
		rc := s.Reader()
		b, err := io.ReadAll(io.LimitReader(rc, maxBytes+1))
		_ = rc.Close()
		if err == nil && int64(len(b)) <= maxBytes {
			return b
		}
	}
	return nil
}
