package doctasks

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"

	receiptsusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/usecase"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/dbtx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
)

// fakeReader stands in for the receipts use case: like CaptureKeyedAsync it
// answers a known client key with its capture and otherwise records a
// capture in status "processing" (the background read is not run here).
type fakeReader struct {
	mu    sync.Mutex
	calls []readCall
	fail  error
}

type readCall struct{ hint, key, name string }

func (f *fakeReader) CaptureKeyedAsync(ctx context.Context, sc engagementctx.Scope, userID int64, fileName string, data []byte, kindHint, clientKey string) (receiptsusecase.View, error) {
	f.mu.Lock()
	f.calls = append(f.calls, readCall{hint: kindHint, key: clientKey, name: fileName})
	f.mu.Unlock()
	if f.fail != nil {
		return receiptsusecase.View{}, f.fail
	}
	tx, ok := dbtx.Tx(ctx)
	if !ok {
		return receiptsusecase.View{}, errors.New("fake reader: no transaction")
	}
	var v receiptsusecase.View
	var kind *string
	err := tx.QueryRow(ctx, `SELECT uuid, status, kind FROM receipt_captures WHERE taxpayer_id = $1 AND client_key = $2`,
		sc.TaxpayerID, clientKey).Scan(&v.UUID, &v.Status, &kind)
	if err == nil {
		v.Kind, v.Replayed = kind, true
		return v, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return v, err
	}
	sum := sha256.Sum256(data)
	var k any
	if kindHint != "" {
		k = kindHint
	}
	err = tx.QueryRow(ctx, `
		INSERT INTO receipt_captures (organization_id, engagement_id, taxpayer_id, attachment_id, media_type, kind, status, client_key)
		SELECT $1, $2, $3, a.id, 'image/jpeg', $4, 'processing', $5
		FROM attachments a WHERE a.taxpayer_id = $3 AND a.sha256 = $6
		RETURNING uuid, status, kind`,
		sc.OrganizationID, sc.ID, sc.TaxpayerID, k, clientKey, hex.EncodeToString(sum[:])).Scan(&v.UUID, &v.Status, &kind)
	v.Kind = kind
	return v, err
}

func (f *fakeReader) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

// TestDocumentRequestPhotoIsRead (aday 6): a photo sent to a document
// request goes to the receipt read as a WhatsApp photo does; the read shows
// on the upload, the same file is read once, and a PDF is only kept.
func TestDocumentRequestPhotoIsRead(t *testing.T) {
	w := setupWorld(t)
	ctx := context.Background()
	reader := &fakeReader{}
	w.svc.WithReceipts(reader)

	zTask, err := w.svc.CreateRequest(ctx, w.scope, 0, RequestInput{Title: "Ekim Z raporu", DueDays: 5})
	if err != nil {
		t.Fatal(err)
	}
	photo := []byte("\xff\xd8\xff\xe0 z raporu fotoğrafı")
	res, err := w.svc.Upload(ctx, w.taxpayerID, zTask.UUID, w.member, "z.jpg", photo)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(photo)
	key := receiptKey(w.scope.ID, hex.EncodeToString(sum[:]))
	if reader.count() != 1 || reader.calls[0].hint != "z_report" || reader.calls[0].key != key {
		t.Fatalf("read calls = %+v, want one z_report read with key %s", reader.calls, key)
	}
	if res.Upload.ReceiptUUID == nil || res.Upload.ReceiptStatus == nil || *res.Upload.ReceiptStatus != "processing" {
		t.Fatalf("upload read = %v %v", res.Upload.ReceiptUUID, res.Upload.ReceiptStatus)
	}
	first := *res.Upload.ReceiptUUID

	// The read is tied to the request: the office's task view shows it.
	got, err := w.svc.Get(ctx, w.scope, zTask.UUID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Uploads) != 1 || got.Uploads[0].ReceiptUUID == nil || *got.Uploads[0].ReceiptUUID != first ||
		got.Uploads[0].ReceiptKind == nil || *got.Uploads[0].ReceiptKind != "z_report" {
		t.Fatalf("office uploads = %+v", got.Uploads)
	}

	// The same photo to another request: no second read.
	other, err := w.svc.CreateRequest(ctx, w.scope, 0, RequestInput{Title: "Market fişi", DueDays: 5})
	if err != nil {
		t.Fatal(err)
	}
	res2, err := w.svc.OfficeUpload(ctx, w.scope, other.UUID, 0, "z.jpg", photo)
	if err != nil {
		t.Fatal(err)
	}
	if res2.Upload.ReceiptUUID == nil || *res2.Upload.ReceiptUUID != first {
		t.Fatalf("same file read again: %v, want %s", res2.Upload.ReceiptUUID, first)
	}
	var captures int
	if err := w.d.Pool.QueryRow(ctx, `SELECT count(*) FROM receipt_captures WHERE taxpayer_id = $1`, w.taxpayerID).Scan(&captures); err != nil {
		t.Fatal(err)
	}
	if captures != 1 {
		t.Fatalf("captures = %d, want 1", captures)
	}

	// A new photo to a plain request: the read decides the kind.
	if _, err := w.svc.Upload(ctx, w.taxpayerID, other.UUID, w.member, "fis.jpg", []byte("\xff\xd8\xff\xe0 market fişi")); err != nil {
		t.Fatal(err)
	}
	if last := reader.calls[len(reader.calls)-1]; last.hint != "" {
		t.Fatalf("plain request hint = %q, want auto", last.hint)
	}

	// A PDF is kept, not read.
	before := reader.count()
	pdf, err := w.svc.Upload(ctx, w.taxpayerID, other.UUID, w.member, "fatura.pdf", []byte("%PDF-1.4 fatura"))
	if err != nil {
		t.Fatal(err)
	}
	if reader.count() != before || pdf.Upload.ReceiptUUID != nil {
		t.Fatalf("pdf was read: calls %d → %d", before, reader.count())
	}
}

// TestDocumentRequestReadFailureKeepsUpload: a read that cannot start
// leaves the upload in place, without a read.
func TestDocumentRequestReadFailureKeepsUpload(t *testing.T) {
	w := setupWorld(t)
	ctx := context.Background()
	w.svc.WithReceipts(&fakeReader{fail: errors.New("ai unavailable")})
	task, err := w.svc.CreateRequest(ctx, w.scope, 0, RequestInput{Title: "Akaryakıt fişi", DueDays: 5})
	if err != nil {
		t.Fatal(err)
	}
	res, err := w.svc.Upload(ctx, w.taxpayerID, task.UUID, w.member, "fis.jpg", []byte("\xff\xd8\xff\xe0 fiş"))
	if err != nil {
		t.Fatal(err)
	}
	if res.Upload.ReceiptUUID != nil || len(res.Task.Uploads) != 1 || res.Task.Status != StatusSubmitted {
		t.Fatalf("upload = %+v, task status %s", res.Upload, res.Task.Status)
	}
}

func TestReceiptKindHint(t *testing.T) {
	for title, want := range map[string]string{
		"Ekim Z raporu":         "z_report",
		"Z RAPORU – Kasım":      "z_report",
		"z-raporu fotoğrafı":    "z_report",
		"Günlük Z raporları":    "z_report",
		"Market fişi":           "",
		"Kira faturası":         "",
		"Vergi levhası":         "",
		"Kaza raporu (sigorta)": "",
		"Kiraz raporu":          "",
	} {
		if got := receiptKindHint(title); got != want {
			t.Errorf("receiptKindHint(%q) = %q, want %q", title, got, want)
		}
	}
}

func TestReadsAsReceipt(t *testing.T) {
	cases := []struct {
		name                  string
		taskKind              string
		bank                  bool
		fileKind, contentType string
		size                  int
		want                  bool
	}{
		{"request photo", KindDocumentRequest, false, "image", "image/jpeg", 100, true},
		{"bank movement receipt", KindDocumentRequest, true, "image", "image/jpeg", 100, false},
		{"bank task", "undocumented_payment", true, "image", "image/png", 100, false},
		{"pdf", KindDocumentRequest, false, "pdf", "application/pdf", 100, false},
		{"heic", KindDocumentRequest, false, "image", "image/heic", 100, false},
		{"too large", KindDocumentRequest, false, "image", "image/jpeg", receiptsusecase.MaxImageBytes + 1, false},
	}
	for _, c := range cases {
		if got := readsAsReceipt(c.taskKind, c.bank, c.fileKind, c.contentType, c.size); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestReceiptKey(t *testing.T) {
	k := receiptKey(42, "ab")
	if k != "doctask:42:ab" {
		t.Fatalf("key = %q", k)
	}
	if len(receiptKey(1<<62, string(make([]byte, 64)))) > receiptsusecase.MaxClientKey {
		t.Fatal("key longer than the receipt client key limit")
	}
}
