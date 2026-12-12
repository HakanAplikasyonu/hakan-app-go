package sources

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/repository"
	periodsrepository "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/periods/repository"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/zcheck"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/engine"
)

// Appliers of the change requests a sync opens for expenses, Z reports and
// financial transactions of a locked period (#1130); periods/repository
// runs them when the office applies a request.
const (
	ApplierExpense              = "sources.expense"
	ApplierZReport              = "sources.z_report"
	ApplierFinancialTransaction = "sources.financial_transaction"
)

// HeldAppliers are the writes of held source records.
func HeldAppliers() map[string]periodsrepository.RecordApplier {
	return map[string]periodsrepository.RecordApplier{
		ApplierExpense:              applyHeldExpense,
		ApplierZReport:              applyHeldZReport,
		ApplierFinancialTransaction: applyHeldFinancial,
	}
}

// heldRecord is a source record as the change request keeps it: the mapped
// record without its raw payload, which stays sealed (#168) in SealedRaw.
type heldRecord[T any] struct {
	SourceSystem string `json:"source_system"`
	Record       T      `json:"record"`
	SealedRaw    []byte `json:"sealed_raw"`
}

// contentHash is the record's source hash, else the hash of the mapped
// record (its raw payload included, before sealing).
func contentHash(hash string, record any) string {
	if hash != "" {
		return hash
	}
	b, err := json.Marshal(record)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// recordResult counts one guarded write into created / updated / unchanged /
// held; a held record the office already rejected counts as excluded.
func recordResult(rep *Report, out periodsrepository.RecordResult, inserted bool, created, updated, unchanged, held *int) {
	switch {
	case out.Held && out.ChangeRequestUUID == uuid.Nil:
		rep.Excluded[ExcludedLockedRejected]++
	case out.Held:
		*held++
	case out.Written && inserted:
		*created++
	case out.Written:
		*updated++
	default:
		*unchanged++
	}
}

func optText(v pgtype.Text) string {
	if !v.Valid {
		return ""
	}
	return v.String
}

// writeExpense upserts one source expense and its VAT lines; changed is
// false when the stored content is the same.
func writeExpense(ctx context.Context, q *db.Queries, taxpayerID int64, h heldRecord[Expense]) (inserted, changed bool, err error) {
	e := h.Record
	rt := e.ReceiptType
	if rt == "" {
		rt = "other"
	}
	row, err := q.UpsertSourceExpense(ctx, db.UpsertSourceExpenseParams{
		TaxpayerID: taxpayerID, SourceSystem: h.SourceSystem, SourceID: e.SourceID,
		ExpenseDate: pgtype.Date{Time: e.Date, Valid: true}, Period: repository.Text(e.Period),
		Amount: repository.Num(e.Amount), Currency: e.Currency, TaxRate: repository.NumPtr(e.TaxRate),
		TaxExclusiveAmount: repository.Num(e.Amount.Sub(e.TaxAmount)), TaxAmount: repository.Num(e.TaxAmount),
		Description: e.Description, ReceiptType: rt, VendorTaxNumber: repository.Text(e.VendorTaxID),
		VendorName: repository.Text(e.VendorName), VehiclePlate: repository.Text(e.VehiclePlate),
		PaymentMethod: repository.Text(e.PaymentMethod), ReceiptNumber: repository.Text(e.ReceiptNumber),
		RawPayload: h.SealedRaw, ContentHash: repository.Text(e.Hash),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, false, nil
	}
	if err != nil {
		return false, false, err
	}
	lines, err := expenseReceiptState(ctx, q, taxpayerID, row.ID, e)
	if err != nil {
		return false, false, err
	}
	if err := replaceExpenseVatLines(ctx, q, taxpayerID, row.ID, lines); err != nil {
		return false, false, err
	}
	return row.Inserted, true, nil
}

// expenseChange is the guarded write of a source expense: its new month
// and, when it exists, its current one.
func expenseChange(ctx context.Context, q *db.Queries, taxpayerID int64, h heldRecord[Expense], raw any) (periodsrepository.RecordChange, error) {
	e := h.Record
	c := periodsrepository.RecordChange{
		TaxpayerID: taxpayerID, EntityType: periodsrepository.EntityExpense, Periods: []string{e.Period},
		Applier: ApplierExpense, Content: h, Hash: contentHash(e.Hash, raw),
		Diff: periodsrepository.Diff{
			Source: periodsrepository.DiffSource{System: h.SourceSystem, CaptureMethod: "api"},
			Fields: map[string]periodsrepository.FieldDelta{
				"expense_date": {New: e.Date.Format("2006-01-02")}, "amount": {New: e.Amount.String()},
				"tax_amount": {New: e.TaxAmount.String()}, "vendor_name": {New: e.VendorName}, "description": {New: e.Description},
			},
			Summary: periodsrepository.DiffSummary{InvoiceNumber: e.ReceiptNumber, Counterparty: e.VendorName,
				PayableAmount: e.Amount.String(), Currency: e.Currency},
		},
	}
	cur, err := q.GetSourceExpensePeriod(ctx, db.GetSourceExpensePeriodParams{TaxpayerID: taxpayerID, SourceSystem: h.SourceSystem, SourceID: e.SourceID})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return c, err
	default:
		id := cur.ID
		c.EntityID, c.OldHash = &id, optText(cur.ContentHash)
		c.Periods = append([]string{optText(cur.Period)}, c.Periods...)
	}
	return c, nil
}

func applyHeldExpense(ctx context.Context, tx pgx.Tx, cr db.ChangeRequest, content json.RawMessage) (bool, error) {
	var h heldRecord[Expense]
	if err := json.Unmarshal(content, &h); err != nil {
		return false, fmt.Errorf("held expense: %w", err)
	}
	_, changed, err := writeExpense(ctx, db.New(tx), cr.TaxpayerID, h)
	return changed, err
}

// writeZReport upserts one source Z report.
func writeZReport(ctx context.Context, q *db.Queries, taxpayerID int64, h heldRecord[ZReport]) (inserted, changed bool, err error) {
	z := h.Record
	cur := z.Currency
	if cur == "" {
		cur = "TRY"
	}
	row, err := q.UpsertSourceZReport(ctx, db.UpsertSourceZReportParams{
		TaxpayerID: taxpayerID, SourceSystem: h.SourceSystem, SourceID: z.SourceID,
		SaleDate: pgtype.Date{Time: z.Date, Valid: true}, Period: repository.Text(z.Period),
		ZReportNumber: repository.Text(z.ZReportNumber), OkcSerialNumber: repository.Text(z.OKCSerialNumber),
		SubtotalAmount: repository.Num(z.Subtotal), TaxAmount: repository.Num(z.Tax), TotalAmount: repository.Num(z.Total),
		Currency: cur, RawPayload: h.SealedRaw, ContentHash: repository.Text(z.Hash),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, false, nil
	}
	if err != nil {
		return false, false, err
	}
	return row.Inserted, true, nil
}

func zReportChange(ctx context.Context, q *db.Queries, taxpayerID int64, h heldRecord[ZReport], raw any) (periodsrepository.RecordChange, error) {
	z := h.Record
	c := periodsrepository.RecordChange{
		TaxpayerID: taxpayerID, EntityType: periodsrepository.EntityRetailSale, Periods: []string{z.Period},
		Applier: ApplierZReport, Content: h, Hash: contentHash(z.Hash, raw),
		Diff: periodsrepository.Diff{
			Source: periodsrepository.DiffSource{System: h.SourceSystem, CaptureMethod: "api"},
			Fields: map[string]periodsrepository.FieldDelta{
				"sale_date": {New: z.Date.Format("2006-01-02")}, "total_amount": {New: z.Total.String()},
				"tax_amount": {New: z.Tax.String()}, "z_report_number": {New: z.ZReportNumber}, "okc_serial_number": {New: z.OKCSerialNumber},
			},
			Summary: periodsrepository.DiffSummary{InvoiceNumber: z.ZReportNumber, PayableAmount: z.Total.String(), Currency: z.Currency},
		},
	}
	cur, err := q.GetSourceZReportPeriod(ctx, db.GetSourceZReportPeriodParams{TaxpayerID: taxpayerID, SourceSystem: h.SourceSystem, SourceID: z.SourceID})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return c, err
	default:
		id := cur.ID
		c.EntityID, c.OldHash = &id, optText(cur.ContentHash)
		c.Periods = append([]string{optText(cur.Period)}, c.Periods...)
	}
	return c, nil
}

func applyHeldZReport(ctx context.Context, tx pgx.Tx, cr db.ChangeRequest, content json.RawMessage) (bool, error) {
	var h heldRecord[ZReport]
	if err := json.Unmarshal(content, &h); err != nil {
		return false, fmt.Errorf("held z report: %w", err)
	}
	_, changed, err := writeZReport(ctx, db.New(tx), cr.TaxpayerID, h)
	if err != nil || !changed {
		return changed, err
	}
	// The Z checks of the receipt flow (#1167), for the office that applied it.
	zcheck.RecheckFor(ctx, tx, engine.Subject{OrganizationID: cr.OrganizationID, EngagementID: cr.EngagementID, TaxpayerID: cr.TaxpayerID},
		[]string{h.Record.OKCSerialNumber})
	return true, nil
}

// writeFinancial upserts one source financial transaction.
func writeFinancial(ctx context.Context, q *db.Queries, taxpayerID int64, h heldRecord[FinancialTransaction]) (inserted, changed bool, err error) {
	f := h.Record
	cur := f.Currency
	if cur == "" {
		cur = "TRY"
	}
	row, err := q.UpsertSourceFinancialTransaction(ctx, db.UpsertSourceFinancialTransactionParams{
		TaxpayerID: taxpayerID, SourceSystem: h.SourceSystem, SourceID: f.SourceID,
		TransactionDate: pgtype.Date{Time: f.Date, Valid: true}, DueDate: date(f.DueDate), Period: f.Period,
		TransactionType: f.TransactionType, TransactionFlow: f.TransactionFlow, Direction: f.Direction,
		PaymentMethodType: f.PaymentMethodType, Amount: repository.Num(f.Amount), Currency: cur,
		ExchangeRate: repository.NumPtr(f.ExchangeRate), AmountTry: repository.Num(f.AmountTRY),
		Description: f.Description, ReferenceDocumentNo: repository.Text(f.ReferenceDocumentNo), Status: f.Status,
		CustomerSourceID: repository.Text(f.CustomerSourceID), CustomerName: repository.Text(f.CustomerName),
		CustomerTaxNumber: repository.Text(f.CustomerTaxNumber), CashBoxSourceID: repository.Text(f.CashBoxSourceID),
		CashBoxName: repository.Text(f.CashBoxName), CashBoxType: repository.Text(f.CashBoxType),
		ReferenceableType: repository.Text(f.ReferenceableType), ReferenceableID: repository.Text(f.ReferenceableID),
		RawPayload: h.SealedRaw, ContentHash: repository.Text(f.Hash),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, false, nil
	}
	if err != nil {
		return false, false, err
	}
	return row.Inserted, true, nil
}

func financialChange(ctx context.Context, q *db.Queries, taxpayerID int64, h heldRecord[FinancialTransaction], raw any) (periodsrepository.RecordChange, error) {
	f := h.Record
	c := periodsrepository.RecordChange{
		TaxpayerID: taxpayerID, EntityType: periodsrepository.EntityFinancialTransaction, Periods: []string{f.Period},
		Applier: ApplierFinancialTransaction, Content: h, Hash: contentHash(f.Hash, raw),
		Diff: periodsrepository.Diff{
			Source: periodsrepository.DiffSource{System: h.SourceSystem, CaptureMethod: "api"},
			Fields: map[string]periodsrepository.FieldDelta{
				"transaction_date": {New: f.Date.Format("2006-01-02")}, "amount": {New: f.Amount.String()},
				"direction": {New: f.Direction}, "transaction_type": {New: f.TransactionType}, "customer_name": {New: f.CustomerName},
			},
			Summary: periodsrepository.DiffSummary{InvoiceNumber: f.ReferenceDocumentNo, Direction: f.Direction,
				Counterparty: f.CustomerName, PayableAmount: f.Amount.String(), Currency: f.Currency},
		},
	}
	cur, err := q.GetSourceFinancialTransactionPeriod(ctx, db.GetSourceFinancialTransactionPeriodParams{TaxpayerID: taxpayerID, SourceSystem: h.SourceSystem, SourceID: f.SourceID})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return c, err
	default:
		id := cur.ID
		c.EntityID, c.OldHash = &id, optText(cur.ContentHash)
		c.Periods = append([]string{cur.Period}, c.Periods...)
		if f.Hash != "" && c.OldHash == f.Hash {
			// Same content: only the derived invoice link can change; that is
			// no change to the locked month.
			c.Periods = nil
		}
	}
	return c, nil
}

func applyHeldFinancial(ctx context.Context, tx pgx.Tx, cr db.ChangeRequest, content json.RawMessage) (bool, error) {
	var h heldRecord[FinancialTransaction]
	if err := json.Unmarshal(content, &h); err != nil {
		return false, fmt.Errorf("held financial transaction: %w", err)
	}
	_, changed, err := writeFinancial(ctx, db.New(tx), cr.TaxpayerID, h)
	return changed, err
}
