package taxpayerportal

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/ai/provider"
	aiusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/ai/usecase"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/extract"
	receiptsusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/usecase"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/secrets"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/storage"
)

// stageAI answers the two read stages: the transcript, then the fields.
type stageAI struct {
	mu       sync.Mutex
	text     string
	fields   string
	purposes []string
}

func (a *stageAI) Enabled() bool { return true }
func (a *stageAI) Complete(_ context.Context, c aiusecase.Call) (aiusecase.Result, error) {
	a.mu.Lock()
	a.purposes = append(a.purposes, c.Purpose)
	a.mu.Unlock()
	out := a.fields
	if c.Purpose == extract.PurposeText {
		out = a.text
	}
	return aiusecase.Result{Model: "claude-test", Message: provider.Message{Role: provider.RoleAssistant, Content: []provider.Block{provider.TextBlock(out)}}}, nil
}

// An invented Z report (no real taxpayer data) whose %20 VAT and card
// amount were misread: 120,00 incl. VAT cannot hold 25,00 VAT, and
// cash + card is not the total.
const (
	zTranscript = "Z RAPORU\nZ NO 0123\nTARİH 14.10.2026\n%1 101,00 KDV 1,00\n%20 120,00 KDV 25,00\nTOPLAM 221,00"
	zMisread    = `{"kind":"z_report","kind_confidence":0.95,"fields":{
"date":{"value":"14.10.2026","confidence":0.96},"z_report_number":{"value":"0123","confidence":0.95},
"okc_serial_number":{"value":"ZZ00000001","confidence":0.95},
"total_amount":{"value":"221,00","confidence":0.95},"tax_amount":{"value":"26,00","confidence":0.94},
"cash_amount":{"value":"100,00","confidence":0.93},"card_amount":{"value":"100,00","confidence":0.93},
"cancel_amount":{"value":"5,00","confidence":0.9},
"vat_1_total":{"value":"101,00","confidence":0.95},"vat_1_tax":{"value":"1,00","confidence":0.95},
"vat_20_total":{"value":"120,00","confidence":0.95},"vat_20_tax":{"value":"25,00","confidence":0.95}}}`
)

// Uçtan uca (Oğuz: "doğru yansımıyor"): mobil Z raporu yüklenir, önce
// metne çevrilir, sonra alanlar okunur. Tutarlar birbirini tutmuyor:
// kayıt sessizce yazılmaz; ilgili alanlar "kontrol edilmeli" işaretlenir,
// mobilin izlediği GET okuma kontrollerini döner, döküm taslağın mühürlü
// ham yükünde saklanır, iptal tutarı okunur.
func TestTaxpayerZReportTwoStageReadWithChecks(t *testing.T) {
	e := setup(t)
	ai := &stageAI{text: zTranscript, fields: zMisread}
	rev := &recReviewer{}
	svc := receiptsusecase.New(e.d.Pool, storage.NewMemory(), extract.New(ai), rev, nil, nil)
	e.h.WithReceipts(svc)

	var b bytes.Buffer
	mw := multipart.NewWriter(&b)
	fw, _ := mw.CreateFormFile("image", "z.png")
	_, _ = fw.Write(append([]byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"), []byte("z-iki-asama")...))
	_ = mw.WriteField("kind", "z_report")
	_ = mw.Close()
	rec := e.do(t, "POST", "/v1/taxpayer/receipts", e.tpA, &b, mw.FormDataContentType())
	if rec.Code != http.StatusAccepted {
		t.Fatalf("upload = %d %s", rec.Code, rec.Body)
	}
	var accepted struct {
		UUID   string `json:"uuid"`
		Status string `json:"status"`
	}
	decode(t, rec, &accepted)
	if accepted.Status != "processing" {
		t.Fatalf("accepted = %+v", accepted)
	}
	waitReads(t, svc)
	if !slices.Equal(ai.purposes, []string{extract.PurposeText, extract.PurposeFields}) {
		t.Fatalf("read stages = %v", ai.purposes)
	}

	rec = e.do(t, "GET", "/v1/taxpayer/receipts/"+accepted.UUID, e.tpA, nil, "")
	var out struct {
		Status     string                   `json:"status"`
		Kind       string                   `json:"kind"`
		Fields     map[string]extract.Value `json:"fields"`
		ReadChecks []string                 `json:"read_checks"`
		InReview   []string                 `json:"in_review"`
		Draft      struct {
			Type string `json:"type"`
		} `json:"draft"`
	}
	decode(t, rec, &out)
	if out.Status != "draft" || out.Kind != extract.KindZReport || out.Draft.Type != "retail_sale" {
		t.Fatalf("capture = %+v", out)
	}
	wantChecks := []string{extract.CheckVatRate, extract.CheckPayment}
	if !slices.Equal(out.ReadChecks, wantChecks) {
		t.Fatalf("read checks = %v, want %v", out.ReadChecks, wantChecks)
	}
	for _, f := range []string{"vat_20_tax", extract.FieldCashAmount, extract.FieldCardAmount} {
		if !out.Fields[f].Inconsistent {
			t.Errorf("%s not marked inconsistent: %+v", f, out.Fields[f])
		}
	}
	if out.Fields[extract.FieldTotal].Inconsistent || out.Fields[extract.FieldCancelAmount].Value != "5.00" {
		t.Fatalf("fields = %+v", out.Fields)
	}

	// The record: the read values as read, the transcript sealed with them.
	ctx := context.Background()
	var total, card string
	var ocrFields, raw []byte
	if err := e.d.Pool.QueryRow(ctx, `SELECT s.total_amount::text, s.card_amount::text, s.ocr_fields, s.raw_payload
FROM receipt_captures c JOIN retail_sales s ON s.id = c.retail_sale_id AND s.taxpayer_id = c.taxpayer_id
WHERE c.uuid = $1`, accepted.UUID).Scan(&total, &card, &ocrFields, &raw); err != nil {
		t.Fatal(err)
	}
	if total != "221.0000" || card != "100.0000" {
		t.Fatalf("Z raporu = %s %s", total, card)
	}
	if stored := extract.Stored(ocrFields); !stored["vat_20_tax"].Inconsistent || !slices.Contains(
		extract.ReviewFields(extract.KindZReport, stored, nil), "vat_20_tax") {
		t.Fatalf("stored fields not flagged: %s", ocrFields)
	}
	plain, err := secrets.OpenField(secrets.PurposeRetailSaleRawPayload, raw)
	if err != nil {
		t.Fatal(err)
	}
	var payload struct {
		OCRText string `json:"ocr_text"`
	}
	if err := json.Unmarshal(plain, &payload); err != nil || !strings.Contains(payload.OCRText, "Z NO 0123") {
		t.Fatalf("raw payload %s: %v", plain, err)
	}
	if strings.Contains(string(ocrFields), "Z NO 0123") {
		t.Fatal("transcript stored in the clear")
	}
	var lines int
	if err := e.d.Pool.QueryRow(ctx, `SELECT count(*) FROM retail_sale_vat_lines l JOIN receipt_captures c ON c.retail_sale_id = l.retail_sale_id
WHERE c.uuid = $1`, accepted.UUID).Scan(&lines); err != nil || lines != 2 {
		t.Fatalf("vat lines = %d %v", lines, err)
	}
}
