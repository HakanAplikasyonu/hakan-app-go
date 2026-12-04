package statement

import (
	"context"
	"fmt"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/pdfraster"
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

// pdftoppm is the binary name; tests point it elsewhere.
var pdftoppm = pdfraster.DefaultBin

// rasterizePDF renders the first scanMaxPages pages of a PDF as PNG images,
// in page order. Without poppler (local development) the scanned PDF stays
// unread (ErrScannedPDF).
func rasterizePDF(ctx context.Context, data []byte) ([][]byte, error) {
	return pdfraster.Pages(ctx, data, pdfraster.Options{
		Bin: pdftoppm, MaxPages: scanMaxPages, DPI: scanDPI, Timeout: scanTimeout, MaxPageBytes: scanMaxPageBytes,
	})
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
