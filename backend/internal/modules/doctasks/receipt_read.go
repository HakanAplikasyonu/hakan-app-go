package doctasks

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/extract"
	receiptsusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/usecase"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/dbtx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rls"
)

// ReceiptReader is the receipts use case subset a document request's photo
// is read with: the WhatsApp extension's capture (#780). The photo is
// stored as a capture in status "processing" and read in the background;
// the read decides the kind (masraf fişi, akaryakıt fişi, fatura as an
// expense receipt, Z raporu) unless a hint names it.
type ReceiptReader interface {
	CaptureKeyedAsync(ctx context.Context, sc engagementctx.Scope, userID int64, fileName string, data []byte, kindHint, clientKey string) (receiptsusecase.View, error)
}

// WithReceipts reads the photos sent to document requests like WhatsApp
// receipts. Without it the photos are only kept.
func (s *Service) WithReceipts(r ReceiptReader) *Service {
	s.receipts = r
	return s
}

// receiptKeyPrefix starts the client key of a document request's read;
// ListDocumentTaskUploads finds the read by the same key.
const receiptKeyPrefix = "doctask:"

// receiptKey is the capture's client key: one read per file and engagement
// however often the file is sent (to one request or several), so the same
// file never goes to the AI read twice.
func receiptKey(engagementID int64, sha string) string {
	return receiptKeyPrefix + strconv.FormatInt(engagementID, 10) + ":" + sha
}

// readsAsReceipt: only a photo answering a document request the office
// opened is read. A bank movement's receipt is matched to the movement
// instead; a PDF, a HEIC photo (as on WhatsApp) or a statement file is
// kept as it is, and so is a photo over the receipt read's size limit.
func readsAsReceipt(taskKind string, bankTask bool, fileKind, contentType string, size int) bool {
	return taskKind == KindDocumentRequest && !bankTask && fileKind == "image" &&
		contentType != "image/heic" && size > 0 && size <= receiptsusecase.MaxImageBytes
}

// receiptKindHint picks the document kind as the WhatsApp extension does
// with its target: a request for a Z raporu is read as a Z report (the
// extension's "Z raporu olarak kaydet"); anything else lets the read
// decide between an expense receipt, a fuel receipt and a Z report (the
// extension's "Gider olarak kaydet").
func receiptKindHint(title string) string {
	t := strings.ToLower(strings.ReplaceAll(title, "İ", "i"))
	t = strings.NewReplacer("-", " ", "_", " ", ".", " ").Replace(t)
	t = " " + strings.Join(strings.Fields(t), " ")
	for _, w := range []string{" z rapor", " zrapor", " z report"} {
		if strings.Contains(t, w) {
			return extract.KindZReport
		}
	}
	return ""
}

// readReceipt starts the receipt read of a document request's photo, as
// the request's office (rls.ForOffice: a mükellef upload runs in the
// taxpayer scope), in its own savepoint so a failed start keeps the upload.
// The background read starts once the capture is committed.
func (s *Service) readReceipt(ctx context.Context, sc engagementctx.Scope, userID int64, title, fileName, sha string, data []byte) (receiptsusecase.View, bool) {
	if s.receipts == nil {
		return receiptsusecase.View{}, false
	}
	parent := ctx
	ctx, hooks := dbtx.WithCommitHooks(ctx)
	var v receiptsusecase.View
	err := rls.ForOffice(ctx, sc.OrganizationID, sc.TaxpayerID, func(ctx context.Context) error {
		tx, err := database.Begin(ctx, s.db)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback(ctx) }()
		v, err = s.receipts.CaptureKeyedAsync(dbtx.WithTx(ctx, tx), sc, userID, fileName, data,
			receiptKindHint(title), receiptKey(sc.ID, sha))
		if err != nil {
			return fmt.Errorf("doctasks: receipt read: %w", err)
		}
		return tx.Commit(ctx)
	})
	if err != nil {
		s.log.Warn("doctasks_receipt_read_failed", "error", err, "engagement_id", sc.ID)
		return receiptsusecase.View{}, false
	}
	// Inside the request's transaction the read waits for its commit;
	// otherwise the capture is committed already.
	if _, inTx := dbtx.Tx(parent); !inTx || !dbtx.AfterCommit(parent, hooks.Run) {
		hooks.Run(context.WithoutCancel(parent))
	}
	return v, true
}
