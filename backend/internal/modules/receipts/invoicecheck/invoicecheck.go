// Package invoicecheck owns RECEIPT_ALREADY_IN_INVOICES: an e-Fatura
// uploaded as an expense that is also among the taxpayer's incoming
// invoices must not be booked twice.
//
// The receipt upload checks it one way (receipts/usecase checkInvoiced:
// the expense arrives after the invoice); Recheck checks it the other way,
// when the invoice arrives after the expense (integrator sync, UBL upload,
// Excel import, an applied change request: every path that goes through
// invoices/repository.SaveInvoiceGuarded). Both raise the same warning with
// the same producer, so it is recorded once.
package invoicecheck

import (
	"context"
	"log/slog"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/catalog"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/engine"
	warningsrepo "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/repository"
)

const (
	// Code: the e-Fatura uploaded as an expense is already among the
	// taxpayer's incoming invoices.
	Code = "RECEIPT_ALREADY_IN_INVOICES"
	// Producer raises Code.
	Producer = "control:receipt_invoiced"
)

// Finding is the warning raised on the expense, pointing at the invoice.
func Finding(invoiceUUID uuid.UUID, invoiceNumber, invoicePeriod string) engine.Finding {
	return engine.Finding{Code: Code, Params: map[string]any{
		"invoice_uuid": invoiceUUID.String(), "invoice_number": invoiceNumber, "invoice_period": invoicePeriod,
	}}
}

// Queries is the subset Recheck reads and writes through.
type Queries interface {
	FindReceiptExpensesForInvoice(ctx context.Context, arg db.FindReceiptExpensesForInvoiceParams) ([]db.FindReceiptExpensesForInvoiceRow, error)
	warningsrepo.WarningQueries
	warningsrepo.ConfigQueries
}

// Recheck raises Code on the taxpayer's pending expenses captured as an
// e-Fatura (or an invoice of unknown type) that are the incoming invoice
// invoiceID: same ETTN, or same seller VKN / TCKN and invoice number. It is
// a side effect of saving the invoice: it runs in a savepoint on tx and a
// failure is only logged, the invoice is saved anyway. It returns the
// number of expenses flagged.
func Recheck(ctx context.Context, tx pgx.Tx, taxpayerID, invoiceID int64) int {
	if tx == nil || taxpayerID <= 0 || invoiceID <= 0 {
		return 0
	}
	sp, err := tx.Begin(ctx)
	if err != nil {
		slog.WarnContext(ctx, "side_effect_failed", "name", "receipt_invoiced_recheck", "error", err)
		return 0
	}
	n, err := apply(ctx, db.New(sp), taxpayerID, invoiceID)
	if err != nil {
		_ = sp.Rollback(ctx)
		slog.WarnContext(ctx, "side_effect_failed", "name", "receipt_invoiced_recheck", "error", err)
		return 0
	}
	if err := sp.Commit(ctx); err != nil {
		slog.WarnContext(ctx, "side_effect_failed", "name", "receipt_invoiced_recheck", "error", err)
		return 0
	}
	return n
}

func apply(ctx context.Context, q Queries, taxpayerID, invoiceID int64) (int, error) {
	rows, err := q.FindReceiptExpensesForInvoice(ctx, db.FindReceiptExpensesForInvoiceParams{TaxpayerID: taxpayerID, InvoiceID: invoiceID})
	if err != nil || len(rows) == 0 {
		return 0, err
	}
	eng := engine.New(warningsrepo.NewWarnings(q), warningsrepo.NewConfig(q))
	for _, r := range rows {
		id := r.ExpenseID
		if _, err := eng.Apply(ctx,
			engine.Subject{OrganizationID: r.OrganizationID, EngagementID: r.EngagementID, TaxpayerID: taxpayerID},
			Producer, engine.Entity{Type: catalog.EntityExpense, ID: &id, Period: r.ExpensePeriod},
			[]string{Code}, []engine.Finding{Finding(r.InvoiceUuid, r.InvoiceNumber, r.InvoicePeriod)}); err != nil {
			return 0, err
		}
	}
	return len(rows), nil
}
