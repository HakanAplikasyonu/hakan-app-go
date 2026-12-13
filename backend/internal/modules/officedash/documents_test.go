package officedash

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/storage"
)

func TestSniffAndPreviewable(t *testing.T) {
	jpeg := []byte("\xff\xd8\xff\xe0\x00\x10JFIF\x00")
	heic := []byte("\x00\x00\x00\x18ftypheic\x00\x00\x00\x00mif1heic")
	for _, c := range []struct {
		head []byte
		want string
	}{
		{jpeg, "image/jpeg"},
		{[]byte("\x89PNG\r\n\x1a\n\x00\x00"), "image/png"},
		{[]byte("GIF89a\x01\x00"), "image/gif"},
		{[]byte("%PDF-1.7\n"), "application/pdf"},
		{heic, "image/heic"},
		{[]byte("\xef\xbb\xbf<?xml version=\"1.0\"?><Invoice/>"), "application/xml"},
	} {
		if got := sniff(c.head); got != c.want {
			t.Errorf("sniff(%q) = %s, want %s", c.head[:4], got, c.want)
		}
	}
	for _, c := range []struct {
		ct   string
		mode docMode
		want string
		ok   bool
	}{
		{"image/JPG", docImage, "image/jpeg", true},
		{"image/heif", docImage, "image/heic", true},
		{"application/pdf", docImage, "application/pdf", false},
		{"application/pdf", docPDF, "application/pdf", true},
		{"text/xml; charset=utf-8", docPDF, "application/xml", false},
		{"text/xml; charset=utf-8", docXML, "application/xml", true},
		{"application/octet-stream", docXML, "application/octet-stream", false},
		{"", docXML, "", false},
	} {
		got, ok := previewable(c.ct, c.mode)
		if got != c.want || ok != c.ok {
			t.Errorf("previewable(%q, %d) = %s %v", c.ct, c.mode, got, ok)
		}
	}
}

type fakeDocQ struct {
	ClientQueries
	row      db.GetEngagementExpenseFileRow
	attached []db.SetSourceExpenseAttachmentParams
	upserts  []db.UpsertAttachmentParams
}

func (f *fakeDocQ) GetEngagementExpenseFile(context.Context, db.GetEngagementExpenseFileParams) (db.GetEngagementExpenseFileRow, error) {
	return f.row, nil
}

func (f *fakeDocQ) UpsertAttachment(_ context.Context, p db.UpsertAttachmentParams) (db.UpsertAttachmentRow, error) {
	f.upserts = append(f.upserts, p)
	return db.UpsertAttachmentRow{ID: 77}, nil
}

func (f *fakeDocQ) SetSourceExpenseAttachment(_ context.Context, p db.SetSourceExpenseAttachmentParams) (int64, error) {
	f.attached = append(f.attached, p)
	return 1, nil
}

type fakeSourceReceipts struct {
	img, media string
	err        error
	calls      int
}

func (f *fakeSourceReceipts) ExpenseReceipt(context.Context, int64, string) ([]byte, string, error) {
	f.calls++
	return []byte(f.img), f.media, f.err
}

type memUploads map[string][]byte

func (m memUploads) Upload(_ context.Context, f storage.File, path string) error {
	b, err := io.ReadAll(f.Body)
	m[path] = b
	return err
}

func getExpenseFile(h *ClientsHandler) (*httptest.ResponseRecorder, string) {
	r := httptest.NewRequest(http.MethodGet, "/x", nil)
	r.SetPathValue("expenseUuid", uuid.NewString())
	ctx := engagementctx.WithScope(r.Context(), engagementctx.Scope{ID: 7, OrganizationID: 3, TaxpayerID: 11})
	w := httptest.NewRecorder()
	h.ExpenseFile(w, r.WithContext(ctx))
	var env struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &env)
	return w, env.Error.Code
}

// An expense's document whatever its stored type says, and a 404 that says
// why there is none (#1167, "Seçilenleri aç").
func TestExpenseFileTypesAndReasons(t *testing.T) {
	jpeg := "\xff\xd8\xff\xe0\x00\x10JFIF\x00rest"
	store := fakeStore{"octet": []byte(jpeg), "zip": []byte("PK\x03\x04zip"), "kept": []byte(jpeg)}
	text := func(s string) pgtype.Text { return pgtype.Text{String: s, Valid: s != ""} }

	// An import's application/octet-stream that is a JPEG is shown as one.
	q := &fakeDocQ{row: db.GetEngagementExpenseFileRow{SourceSystem: "excel_import", CaptureMethod: "excel_import",
		StorageKey: text("octet"), ContentType: text("application/octet-stream")}}
	w, _ := getExpenseFile(&ClientsHandler{Q: q, Store: store})
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "image/jpeg" || w.Body.String() != jpeg {
		t.Fatalf("octet-stream jpeg: %d %s", w.Code, w.Header())
	}
	// A file no browser shows: 404 DOCUMENT_NOT_PREVIEWABLE.
	q.row.StorageKey, q.row.ContentType = text("zip"), text("")
	if w, code := getExpenseFile(&ClientsHandler{Q: q, Store: store}); w.Code != http.StatusNotFound || code != CodeNotPreviewable {
		t.Fatalf("zip: %d %s", w.Code, code)
	}
	// Typed in / Excel: 404 DOCUMENT_NONE.
	q.row.StorageKey, q.row.ContentType = pgtype.Text{}, pgtype.Text{}
	if w, code := getExpenseFile(&ClientsHandler{Q: q, Store: store}); w.Code != http.StatusNotFound || code != CodeNoDocument {
		t.Fatalf("no document: %d %s", w.Code, code)
	}

	// Easytrade expense with a receipt: fetched, served and kept.
	ocr := []byte(`{"receipt_read":{"key":"https://et.example/r/1.png","status":"read"}}`)
	q = &fakeDocQ{row: db.GetEngagementExpenseFileRow{ExpenseID: 5, SourceSystem: "easytrade", SourceID: "901", CaptureMethod: "api", OcrFields: ocr}}
	src := &fakeSourceReceipts{img: "\x89PNG\r\n\x1a\nimg", media: "image/png"}
	up := memUploads{}
	w, _ = getExpenseFile(&ClientsHandler{Q: q, Store: store, SourceReceipts: src, Uploads: up})
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "image/png" || w.Body.String() != src.img {
		t.Fatalf("easytrade receipt: %d %q", w.Code, w.Body)
	}
	if len(up) != 1 || len(q.upserts) != 1 || q.upserts[0].SourceUrl.String != "https://et.example/r/1.png" ||
		len(q.attached) != 1 || q.attached[0].ID != 5 || q.attached[0].AttachmentID.Int64 != 77 {
		t.Fatalf("kept: uploads %d upserts %+v attached %+v", len(up), q.upserts, q.attached)
	}
	// Kept and unchanged: served from storage, Easytrade not asked.
	q.row.StorageKey, q.row.ContentType, q.row.SourceUrl = text("kept"), text("image/jpeg"), text("https://et.example/r/1.png")
	if w, _ := getExpenseFile(&ClientsHandler{Q: q, Store: store, SourceReceipts: src}); w.Code != http.StatusOK || src.calls != 1 {
		t.Fatalf("kept receipt: %d, calls %d", w.Code, src.calls)
	}
	// The receipt changed at Easytrade: fetched again.
	q.row.OcrFields = []byte(`{"receipt_read":{"key":"https://et.example/r/2.png","status":"pending"}}`)
	if w, _ := getExpenseFile(&ClientsHandler{Q: q, Store: store, SourceReceipts: src}); w.Code != http.StatusOK || src.calls != 2 {
		t.Fatalf("changed receipt: %d, calls %d", w.Code, src.calls)
	}
	// Easytrade has no image, or cannot be asked now.
	q.row.StorageKey = pgtype.Text{}
	src.err = ErrSourceNoReceipt
	if w, code := getExpenseFile(&ClientsHandler{Q: q, Store: store, SourceReceipts: src}); w.Code != http.StatusNotFound || code != CodeNoDocument {
		t.Fatalf("no receipt at Easytrade: %d %s", w.Code, code)
	}
	src.err = errors.New("easytrade: request failed")
	if w, code := getExpenseFile(&ClientsHandler{Q: q, Store: store, SourceReceipts: src}); w.Code != http.StatusNotFound || code != CodeSourceUnavailable {
		t.Fatalf("Easytrade down: %d %s", w.Code, code)
	}
	if w, code := getExpenseFile(&ClientsHandler{Q: q, Store: store}); w.Code != http.StatusNotFound || code != CodeSourceUnavailable {
		t.Fatalf("no fetcher: %d %s", w.Code, code)
	}
}
