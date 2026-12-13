package officedash

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/sources"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/storage"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/pkg/response"
)

// Document answers of the month screen (#1167, "Seçilenleri aç"): a 404
// says why there is nothing to show, so the screen can say what to do
// instead of a bare "belge yok".
const (
	// CodeNoDocument: the record came without a document (typed in, Excel
	// import, a pre-accounting program that sent no receipt).
	CodeNoDocument = "DOCUMENT_NONE"
	// CodeNotPreviewable: there is a file, but not one a browser shows
	// (details: the file's type).
	CodeNotPreviewable = "DOCUMENT_NOT_PREVIEWABLE"
	// CodeSourceUnavailable: the pre-accounting program's receipt could not
	// be fetched now (connection inactive, program not answering).
	CodeSourceUnavailable = "DOCUMENT_SOURCE_UNAVAILABLE"
)

// SourceReceipts fetches a pre-accounting program's receipt image
// (easytrade.Service.ExpenseReceipt).
type SourceReceipts interface {
	ExpenseReceipt(ctx context.Context, taxpayerID int64, sourceID string) ([]byte, string, error)
}

// Uploader stores an object (storage.Driver).
type Uploader interface {
	Upload(ctx context.Context, file storage.File, path string) error
}

// ErrSourceNoReceipt is what SourceReceipts answers when the program has
// no receipt for the expense (the composition root maps
// easytrade.ErrNoReceipt to it, so this package does not import the
// adapter).
var ErrSourceNoReceipt = errors.New("officedash: source has no receipt")

// easytradeSystem is the source_system of Easytrade expenses.
const easytradeSystem = "easytrade"

// docMode is what a file route may show.
type docMode int

const (
	docImage docMode = iota // receipt photos
	docPDF                  // images and PDF
	docXML                  // images, PDF and an e-document's XML (expense)
)

// previewable is the normalised content type and whether the mode shows it.
func previewable(ct string, mode docMode) (string, bool) {
	ct = strings.ToLower(strings.TrimSpace(ct))
	if i := strings.IndexByte(ct, ';'); i >= 0 {
		ct = strings.TrimSpace(ct[:i])
	}
	switch ct {
	case "image/jpg", "image/pjpeg":
		ct = "image/jpeg"
	case "image/heif":
		ct = "image/heic"
	case "text/xml":
		ct = "application/xml"
	}
	switch ct {
	case "image/jpeg", "image/png", "image/webp", "image/gif", "image/heic":
		return ct, true
	case "application/pdf":
		return ct, mode >= docPDF
	case "application/xml":
		return ct, mode >= docXML
	}
	return ct, false
}

// sniff is the content type of a file's first bytes: the browser types
// (http.DetectContentType), HEIC/HEIF (ISO BMFF "ftyp" brand) and XML.
func sniff(head []byte) string {
	if len(head) >= 12 && string(head[4:8]) == "ftyp" {
		switch string(head[8:12]) {
		case "heic", "heix", "hevc", "hevx", "heim", "heis", "mif1", "msf1":
			return "image/heic"
		}
	}
	ct := http.DetectContentType(head)
	if strings.HasPrefix(ct, "text/plain") || strings.HasPrefix(ct, "text/xml") {
		t := bytes.TrimLeft(head, "\xef\xbb\xbf \t\r\n")
		if bytes.HasPrefix(t, []byte("<?xml")) || bytes.Contains(t, []byte("<Invoice")) {
			return "application/xml"
		}
	}
	return ct
}

// ExpenseFile: GET /v1/tenant/engagements/{engagementUuid}/expenses/{expenseUuid}/file.
// The expense's document (#1167, the month screen): the photo it was read
// from (the expense's own file, else its capture's), an e-document's XML,
// or the receipt a pre-accounting program has for it (fetched once and
// kept). 404 with a code says why there is none.
func (h *ClientsHandler) ExpenseFile(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	e := engagementctx.Must(ctx)
	id, err := uuid.Parse(r.PathValue("expenseUuid"))
	if err != nil {
		response.BadRequest(w, r, response.CodeValidationError, "expenseUuid is invalid")
		return
	}
	row, err := h.Q.GetEngagementExpenseFile(ctx, db.GetEngagementExpenseFileParams{OrganizationID: e.OrganizationID, EngagementID: e.ID, TaxpayerID: e.TaxpayerID, ExpenseUuid: id})
	if errors.Is(err, pgx.ErrNoRows) {
		response.NotFound(w, r, "Expense not found")
		return
	}
	if err != nil {
		response.InternalErr(w, r, err, "Could not load the document")
		return
	}
	// A program's receipt: fetched when none is kept or the program's
	// receipt changed since (another key than the kept one's).
	key := ""
	if row.SourceSystem == easytradeSystem && row.CaptureMethod == "api" {
		if st, ok := sources.ParseReceiptRead(row.OcrFields); ok {
			key = st.Key
		}
	}
	kept := row.StorageKey.Valid && row.StorageKey.String != ""
	if key != "" && (!kept || (row.SourceUrl.Valid && row.SourceUrl.String != key)) {
		h.sourceReceipt(w, r, e, row, key)
		return
	}
	if !kept {
		response.Error(w, r, http.StatusNotFound, CodeNoDocument, "the expense came without a document")
		return
	}
	h.serveFile(w, r, row.StorageKey.String, row.ContentType.String, docXML)
}

// sourceReceipt fetches the program's receipt, keeps it as the expense's
// document (best effort) and serves it.
func (h *ClientsHandler) sourceReceipt(w http.ResponseWriter, r *http.Request, e engagementctx.Scope, row db.GetEngagementExpenseFileRow, key string) {
	ctx := r.Context()
	if h.SourceReceipts == nil {
		response.Error(w, r, http.StatusNotFound, CodeSourceUnavailable, "the program's receipt cannot be fetched here")
		return
	}
	img, media, err := h.SourceReceipts.ExpenseReceipt(ctx, e.TaxpayerID, row.SourceID)
	switch {
	case errors.Is(err, ErrSourceNoReceipt):
		response.Error(w, r, http.StatusNotFound, CodeNoDocument, "the program has no receipt image for the expense")
		return
	case err != nil:
		response.RecordFailure(w, err)
		response.Error(w, r, http.StatusNotFound, CodeSourceUnavailable, "the program's receipt could not be fetched now")
		return
	}
	ct, ok := previewable(media, docImage)
	if !ok {
		response.Error(w, r, http.StatusNotFound, CodeNotPreviewable, "the program's receipt is "+ct)
		return
	}
	h.keepSourceReceipt(ctx, e.TaxpayerID, row, key, img, ct)
	writeFileHeaders(w, ct, int64(len(img)))
	_, _ = w.Write(img)
}

// keepSourceReceipt stores the image and links it to the expense; a
// failure only means it is fetched again next time.
func (h *ClientsHandler) keepSourceReceipt(ctx context.Context, taxpayerID int64, row db.GetEngagementExpenseFileRow, key string, img []byte, ct string) {
	if h.Uploads == nil {
		return
	}
	sum := sha256.Sum256(img)
	sha := hex.EncodeToString(sum[:])
	ext := map[string]string{"image/jpeg": ".jpg", "image/png": ".png", "image/webp": ".webp", "image/gif": ".gif", "image/heic": ".heic"}[ct]
	path := fmt.Sprintf("receipts/%d/%s%s", taxpayerID, sha, ext)
	if err := h.Uploads.Upload(ctx, storage.File{Body: bytes.NewReader(img), Size: int64(len(img)), ContentType: ct, Filename: "fis" + ext}, path); err != nil {
		return
	}
	att, err := h.Q.UpsertAttachment(ctx, db.UpsertAttachmentParams{
		TaxpayerID: taxpayerID, Kind: "image", StorageKey: path, Sha256: sha, SizeBytes: int64(len(img)),
		ContentType: pgtype.Text{String: ct, Valid: true}, FileName: pgtype.Text{String: "fis" + ext, Valid: true},
		SourceUrl: pgtype.Text{String: key, Valid: true},
	})
	if err != nil {
		return
	}
	_, _ = h.Q.SetSourceExpenseAttachment(ctx, db.SetSourceExpenseAttachmentParams{
		AttachmentID: pgtype.Int8{Int64: att.ID, Valid: true}, TaxpayerID: taxpayerID, ID: row.ExpenseID, SourceSystem: row.SourceSystem,
	})
}

// serveFile streams a stored file the mode may show, with the preview
// headers. A stored type the mode does not show (an import's
// application/octet-stream, an empty type) is checked against the file's
// first bytes; a file no browser shows is 404 DOCUMENT_NOT_PREVIEWABLE.
func (h *ClientsHandler) serveFile(w http.ResponseWriter, r *http.Request, key, contentType string, mode docMode) {
	ctx := r.Context()
	if h.Store == nil {
		response.InternalErr(w, r, errors.New("officedash: storage is not configured"), "Could not load the image")
		return
	}
	ct, ok := previewable(contentType, mode)
	rc, size, err := h.Store.Download(ctx, key)
	if err != nil {
		response.InternalErr(w, r, err, "Could not load the image")
		return
	}
	defer func() { _ = rc.Close() }()
	body := bufio.NewReaderSize(rc, 512)
	if !ok {
		head, _ := body.Peek(512)
		ct, ok = previewable(sniff(head), mode)
		if !ok {
			response.Error(w, r, http.StatusNotFound, CodeNotPreviewable, "the document is "+ct)
			return
		}
	}
	writeFileHeaders(w, ct, size)
	_, _ = io.Copy(w, body)
}

func writeFileHeaders(w http.ResponseWriter, ct string, size int64) {
	w.Header().Set("Content-Type", ct)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, max-age=300")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	if size > 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
	}
}
