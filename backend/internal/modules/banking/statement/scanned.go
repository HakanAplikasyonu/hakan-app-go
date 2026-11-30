package statement

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"time"
)

// Scanned PDF statements (#780 madde 5): a PDF without a text layer is
// turned into page images with poppler's pdftoppm and read like a statement
// photo. The limits keep a large file from tying up the server.
const (
	// scanMaxPages: only the first pages are read; a longer scanned
	// statement is sent in parts or as Excel.
	scanMaxPages = 5
	// scanDPI is enough for printed digits and keeps a page image small
	// (A4 at 150 DPI: 1240×1754).
	scanDPI = 150
	// scanTimeout bounds the whole rasterization.
	scanTimeout = 30 * time.Second
	// scanMaxPageBytes drops a page image the AI provider would not take.
	scanMaxPageBytes = 5 << 20
)

// errNoRasterizer: pdftoppm is not installed (local development without
// poppler); the scanned PDF stays unread (ErrScannedPDF).
var errNoRasterizer = errors.New("statement: pdftoppm not found")

// pdftoppm is the binary name; tests point it elsewhere.
var pdftoppm = "pdftoppm"

// rasterizePDF renders the first scanMaxPages pages of a PDF as PNG images,
// in page order.
func rasterizePDF(ctx context.Context, data []byte) ([][]byte, error) {
	bin, err := exec.LookPath(pdftoppm)
	if err != nil {
		return nil, errNoRasterizer
	}
	dir, err := os.MkdirTemp("", "hakan-scan-*")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	in := filepath.Join(dir, "in.pdf")
	if err := os.WriteFile(in, data, 0o600); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, scanTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "-png", "-r", strconv.Itoa(scanDPI),
		"-f", "1", "-l", strconv.Itoa(scanMaxPages), in, filepath.Join(dir, "p"))
	if out, err := cmd.CombinedOutput(); err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("pdftoppm: timed out after %s", scanTimeout)
		}
		return nil, fmt.Errorf("pdftoppm: %v: %s", err, head(out, 200))
	}
	pages, err := filepath.Glob(filepath.Join(dir, "p-*.png"))
	if err != nil {
		return nil, err
	}
	// p-1.png … p-5.png (pdftoppm pads the number to the page count's width).
	sort.Strings(pages)
	if len(pages) > scanMaxPages {
		pages = pages[:scanMaxPages]
	}
	out := make([][]byte, 0, len(pages))
	for _, p := range pages {
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		if len(b) > scanMaxPageBytes {
			return nil, fmt.Errorf("page image %s is %d bytes", filepath.Base(p), len(b))
		}
		out = append(out, b)
	}
	if len(out) == 0 {
		return nil, errors.New("pdftoppm: no page image")
	}
	return out, nil
}

// readScanned reads a scanned statement PDF page by page with the photo
// reader. The pages' tables are joined (the header row of the later pages
// is dropped) and go through the same running-balance check as a photo:
// a misread amount stops the import. Any failure before that check keeps
// the file unread (ErrScannedPDF): it goes to the office as before.
func (im *Importer) readScanned(ctx context.Context, req Request, tpls []Template) ([]Statement, error) {
	if im.photo == nil {
		return nil, ErrScannedPDF
	}
	ai, err := im.columnAI(ctx, req.OrganizationID)
	if err != nil {
		return nil, err
	}
	if im.ai != nil && ai == nil {
		return nil, ErrScannedPDF
	}
	pages, err := rasterizePDF(ctx, req.Data)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrScannedPDF, err)
	}
	var rows [][]string
	for i, img := range pages {
		// The image goes through the AI module's image redaction
		// (AI_IMAGE_REDACTION) like a statement photo.
		t, err := im.photo.ReadTable(ctx, PhotoRequest{OrganizationID: req.OrganizationID, TaxpayerID: req.TaxpayerID, MediaType: "image/png", Data: img})
		if err != nil {
			return nil, fmt.Errorf("%w: page %d: %v", ErrScannedPDF, i+1, err)
		}
		rows = joinPages(rows, t)
	}
	st, err := statementFromRows(rows, "pdf", tpls)
	if err != nil {
		return nil, err
	}
	return []Statement{st}, nil
}

// joinPages appends a page's table to the rows read so far; every page
// starts with its header row, kept only for the first page.
func joinPages(rows, page [][]string) [][]string {
	if len(rows) == 0 {
		return page
	}
	if len(page) > 0 {
		page = page[1:]
	}
	return append(rows, page...)
}
