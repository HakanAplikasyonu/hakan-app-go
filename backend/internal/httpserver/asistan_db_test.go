package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/asistan"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rls"
)

// HAKAN Asistan (#1167) on the real stack: files dropped into the chat go
// to the same intakes as a manual upload, with the caller's permissions
// and RLS; a user without receipt write cannot route a receipt.

func (e *authzEnv) asistanUpload(t *testing.T, token, name string, data []byte, fields map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for k, v := range fields {
		_ = mw.WriteField(k, v)
	}
	fw, _ := mw.CreateFormFile("file", name)
	_, _ = fw.Write(data)
	_ = mw.Close()
	req := httptest.NewRequest(http.MethodPost, "/v1/tenant/asistan/files", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-Organization", "demo-smmm")
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return rec
}

func asistanCards(t *testing.T, rec *httptest.ResponseRecorder) []asistan.FileCard {
	t.Helper()
	if rec.Code != http.StatusCreated {
		t.Fatalf("upload = %d: %s", rec.Code, rec.Body)
	}
	var out struct {
		Data asistan.UploadResult `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out.Data.Items
}

func (e *authzEnv) count(t *testing.T, q string, args ...any) int {
	t.Helper()
	var n int
	if err := rls.System(context.Background(), e.d.Pool, "test: asistan count", func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx, q, args...).Scan(&n)
	}); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestAsistanRoutesFilesIntoIntakes(t *testing.T) {
	e := newAuthzEnv(t)
	atlas := e.param(t, "engagementUuid", "")
	batch := map[string]string{"batch": "db-test"}

	// UBL e-invoice: the taxpayer is read from the VKN in the file.
	ubl, err := os.ReadFile(filepath.Join(e.backend, "internal", "demo", "ubl", "atlas-01-temel-satis.xml"))
	if err != nil {
		t.Fatal(err)
	}
	// A new ETTN: the demo office already holds the seeded invoice.
	ubl = bytes.ReplaceAll(ubl, []byte("349D1B09-0E30-5F7B-9DA5-18F15F4029C2"), []byte(strings.ToUpper(uuid.NewString())))
	cards := asistanCards(t, e.asistanUpload(t, e.ownerTok, "fatura.xml", ubl, batch))
	if len(cards) != 1 || cards[0].Kind != "e_invoice" || cards[0].State != asistan.FileImported ||
		cards[0].EngagementUUID == nil || cards[0].EngagementUUID.String() != atlas {
		t.Fatalf("UBL card = %+v", cards)
	}
	if cards[0].Link == nil || cards[0].Link.Screen == "" {
		t.Fatalf("UBL card has no link: %+v", cards[0])
	}

	// The same file again: duplicate, not imported twice.
	again := asistanCards(t, e.asistanUpload(t, e.ownerTok, "fatura-kopya.xml", ubl, batch))
	if len(again) != 1 || again[0].State != asistan.FileDuplicate {
		t.Fatalf("duplicate card = %+v", again)
	}

	// MT940 bank statement: no VKN inside, the chat's taxpayer is used. The
	// statement's account is Atlas's bank account (as in the demo office).
	const iban = "TR760001000519786457841326"
	if err := rls.System(context.Background(), e.d.Pool, "test: asistan bank account", func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO cash_boxes (taxpayer_id, type, name, iban, currency)
			SELECT taxpayer_id, 'bank_account', 'Ziraat TL', $2::text, 'TRY' FROM engagements WHERE uuid = $1::uuid
			AND NOT EXISTS (SELECT 1 FROM cash_boxes cb JOIN engagements en ON en.taxpayer_id = cb.taxpayer_id
				WHERE en.uuid = $1::uuid AND cb.iban = $2::text)`, atlas, iban)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	ref := strings.ToUpper(uuid.NewString()[:8])
	sta := ":20:ASISTANDB\n:25:TR760001000519786457841326\n:60F:C250301TRY1000,00\n" +
		":61:2503050305C250,00NTRFNONREF//A" + ref + "\n:86:EFT GELEN ASISTAN " + ref + "\n:62F:C250305TRY1250,00\n"
	cards = asistanCards(t, e.asistanUpload(t, e.ownerTok, "ekstre.sta", []byte(sta),
		map[string]string{"batch": "db-test", "engagement_uuid": atlas}))
	if len(cards) != 1 || cards[0].Kind != "bank_statement" || cards[0].State != asistan.FileImported ||
		cards[0].Detail == nil || cards[0].Detail.BankStatus == "" {
		t.Fatalf("bank card = %+v", cards)
	}

	// An unknown file asks what it is.
	cards = asistanCards(t, e.asistanUpload(t, e.ownerTok, "not.txt", []byte("merhaba, bu bir not\n"), batch))
	if len(cards) != 1 || cards[0].State != asistan.FileNeedsMatch || cards[0].Question == nil || cards[0].Question.Code != asistan.AskKind {
		t.Fatalf("unknown card = %+v", cards)
	}

	// The batch summary counts what landed.
	req := httptest.NewRequest(http.MethodPost, "/v1/tenant/asistan/batches/db-test/close", nil)
	req.Header.Set("Authorization", "Bearer "+e.ownerTok)
	req.Header.Set("X-Organization", "demo-smmm")
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), "e-Fatura") || !strings.Contains(rec.Body.String(), "tanınmadı") {
		t.Fatalf("summary = %d %s", rec.Code, rec.Body)
	}
}

func TestAsistanReceiptNeedsReceiptWrite(t *testing.T) {
	e := newAuthzEnv(t)
	atlas := e.param(t, "engagementUuid", "")
	before := e.count(t, `SELECT count(*) FROM receipt_captures WHERE organization_id = $1`, e.orgID)
	png := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR asistan reader")
	cards := asistanCards(t, e.asistanUpload(t, e.readerTok, "masraf-fisi.png", png,
		map[string]string{"engagement_uuid": atlas, "kind": "expense_receipt"}))
	if len(cards) != 1 || cards[0].State != asistan.FileNeedsMatch || cards[0].Kind != "receipt" {
		t.Fatalf("reader receipt card = %+v", cards)
	}
	if after := e.count(t, `SELECT count(*) FROM receipt_captures WHERE organization_id = $1`, e.orgID); after != before {
		t.Fatalf("a reader routed a receipt: captures %d → %d", before, after)
	}
	// The reader's chat is their own: the owner does not see it.
	req := httptest.NewRequest(http.MethodGet, "/v1/tenant/asistan/messages", nil)
	req.Header.Set("Authorization", "Bearer "+e.ownerTok)
	req.Header.Set("X-Organization", "demo-smmm")
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "masraf-fisi.png") {
		t.Fatalf("owner sees the reader's chat: %d %s", rec.Code, rec.Body)
	}
}
