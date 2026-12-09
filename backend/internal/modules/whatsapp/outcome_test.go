package whatsapp

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/doctasks"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/foreigninvoices"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/extract"
	receiptsusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/usecase"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
)

func TestClassify(t *testing.T) {
	for _, c := range []struct {
		err       error
		code, key string
	}{
		{errUnsupportedFile, CodeUnsupportedFile, "unsupported_file"},
		{fmt.Errorf("read: %w", extract.ErrAIUnavailable), "AI_UNAVAILABLE", "ai_unavailable"},
		{receiptsusecase.ErrPeriodLocked, "PERIOD_LOCKED", "period_locked"},
		{fmt.Errorf("%w: image must be 1 byte to 10 MB", receiptsusecase.ErrInvalid), "VALIDATION_ERROR", "invalid_file"},
		{doctasks.ErrClosed, "TASK_CLOSED", "task_closed"},
		{doctasks.ErrNotFound, "TASK_NOT_FOUND", "task_not_found"},
		{doctasks.ErrTooLarge, CodeUnsupportedFile, "unsupported_file"},
		{foreigninvoices.ErrDisabled, "FOREIGN_INVOICES_OFF", "foreign_invoices_off"},
		{fmt.Errorf("%w: storage", errNotConfigured), "SERVICE_UNAVAILABLE", "unavailable"},
		{context.DeadlineExceeded, "TIMEOUT", "timeout"},
		{errors.New("boom"), CodeProcessingFailed, "processing_failed"},
	} {
		code, key := classify(c.err)
		if code != c.code || key != c.key {
			t.Errorf("classify(%v) = %s/%s, want %s/%s", c.err, code, key, c.code, c.key)
		}
		// The keys fit the column checks (chk_whatsapp_captures_error_len).
		if len(code) > 64 || len(key) > 64 {
			t.Errorf("%s/%s too long", code, key)
		}
	}
}

func TestInspect(t *testing.T) {
	pdf := inspect("fatura", []byte("%PDF-1.4\n% x\n"))
	if !pdf.known || pdf.kind != "pdf" || pdf.name != "fatura.pdf" || len(pdf.sha) != 64 {
		t.Fatalf("pdf = %+v", pdf)
	}
	heic := inspect("IMG_1.HEIC", []byte("\x00\x00\x00\x18ftypheic\x00\x00\x00\x00mif1heic"))
	if !heic.known || heic.contentType != "image/heic" || heic.name != "IMG_1.HEIC" {
		t.Fatalf("heic = %+v", heic)
	}
	// Not a photo or a PDF: still kept (as a source file), never dropped.
	txt := inspect("notlar.docx", []byte("PK not really a zip"))
	if txt.known || txt.kind != "source_file" || txt.contentType != "application/octet-stream" || txt.name != "notlar.docx" {
		t.Fatalf("unknown = %+v", txt)
	}
}

func TestProcessUnknownFileFails(t *testing.T) {
	s := &Service{}
	_, err := s.process(context.Background(), scopeForTest(), 1, TargetDocument, inspect("x.bin", []byte("plain")), nil, false)
	if !errors.Is(err, errUnsupportedFile) {
		t.Fatalf("err = %v, want errUnsupportedFile", err)
	}
	// A HEIC receipt photo needs storage to be kept: without it the
	// processing fails (and run then reports the original error).
	_, err = s.process(context.Background(), scopeForTest(), 1, TargetExpense,
		inspect("z.heic", []byte("\x00\x00\x00\x18ftypheic\x00\x00\x00\x00mif1heic")), nil, false)
	if !errors.Is(err, errNotConfigured) {
		t.Fatalf("heic without storage: %v", err)
	}
	// A PDF expense goes to the receipt read (here not configured), not
	// refused as IMAGE_REQUIRED.
	_, err = s.process(context.Background(), scopeForTest(), 1, TargetExpense, inspect("f.pdf", []byte("%PDF-1.4\n")), nil, false)
	if !errors.Is(err, errNotConfigured) {
		t.Fatalf("pdf expense: %v", err)
	}
}

func TestNeedsAttention(t *testing.T) {
	for _, c := range []struct {
		status, target   string
		hasTask, handled bool
		want             bool
	}{
		{StatusSaved, TargetDocument, false, false, true},
		{StatusSaved, TargetDocument, true, false, false},
		{StatusSaved, TargetDocument, false, true, false},
		{StatusSaved, TargetExpense, false, false, false},
		{StatusFailed, TargetExpense, false, false, true},
		{StatusManual, TargetIncome, false, false, true},
		{StatusFailed, TargetForeignInvoice, false, true, false},
	} {
		if got := NeedsAttention(c.status, c.target, c.hasTask, c.handled); got != c.want {
			t.Errorf("NeedsAttention(%+v) = %v", c, got)
		}
	}
}

func TestCaptureViewActions(t *testing.T) {
	receipt := pgtype.UUID{Bytes: uuid.New(), Valid: true}
	task := pgtype.UUID{Bytes: uuid.New(), Valid: true}
	text := func(s string) pgtype.Text { return pgtype.Text{String: s, Valid: true} }
	for _, c := range []struct {
		name                     string
		row                      db.ListWhatsAppCapturesRow
		attention, retry, moveOK bool
	}{
		{"unfiled document", db.ListWhatsAppCapturesRow{Target: TargetDocument, Status: StatusSaved, HasFile: true}, true, false, true},
		{"document on a task", db.ListWhatsAppCapturesRow{Target: TargetDocument, Status: StatusSaved, HasFile: true, TaskUuid: task}, false, false, false},
		{"failed expense", db.ListWhatsAppCapturesRow{Target: TargetExpense, Status: StatusFailed, HasFile: true,
			ErrorCode: text("AI_UNAVAILABLE"), ErrorKey: text("ai_unavailable")}, true, true, true},
		{"manual heic", db.ListWhatsAppCapturesRow{Target: TargetIncome, Status: StatusManual, HasFile: true,
			ErrorCode: text(CodeNeedsManualEntry), ErrorKey: text("heic_manual")}, true, false, true},
		{"draft receipt", db.ListWhatsAppCapturesRow{Target: TargetExpense, Status: StatusSaved, HasFile: true,
			ReceiptUuid: receipt, ReceiptStatus: text("draft")}, false, false, false},
		{"rejected receipt", db.ListWhatsAppCapturesRow{Target: TargetExpense, Status: StatusSaved, HasFile: true,
			ReceiptUuid: receipt, ReceiptStatus: text("rejected")}, false, false, true},
		{"foreign invoice draft", db.ListWhatsAppCapturesRow{Target: TargetForeignInvoice, Status: StatusSaved, HasFile: true}, false, false, false},
		{"legacy row without a file", db.ListWhatsAppCapturesRow{Target: TargetDocument}, true, false, false},
	} {
		v := captureView(c.row)
		if v.NeedsAttention != c.attention || v.CanRetry != c.retry || v.CanMove != c.moveOK {
			t.Errorf("%s: attention=%v retry=%v move=%v", c.name, v.NeedsAttention, v.CanRetry, v.CanMove)
		}
		if v.Status == "" {
			t.Errorf("%s: empty status", c.name)
		}
	}
	v := captureView(db.ListWhatsAppCapturesRow{Target: TargetExpense, Status: StatusFailed, ErrorCode: text("X"), ErrorKey: text("y"), Attempts: 2})
	if v.ErrorCode == nil || *v.ErrorCode != "X" || v.ErrorKey == nil || *v.ErrorKey != "y" || v.Attempts != 2 {
		t.Fatalf("error fields = %+v", v)
	}
}

func scopeForTest() engagementctx.Scope {
	return engagementctx.Scope{ID: 3, UUID: uuid.New(), OrganizationID: 1, TaxpayerID: 2, TaxpayerUUID: uuid.New()}
}

func TestSavepointWithoutTransactionRunsOnce(t *testing.T) {
	n := 0
	err := savepoint(context.Background(), func(context.Context) error { n++; return errors.New("x") })
	if err == nil || n != 1 {
		t.Fatalf("n=%d err=%v", n, err)
	}
}
