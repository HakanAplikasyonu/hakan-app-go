package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	periodsrepository "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/periods/repository"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/engine"
	warningsrepo "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/repository"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/dbtx"
)

// Appliers of the change requests the Excel import opens for rows of a
// locked period (#1130); periods/repository runs them when the office
// applies a request.
const (
	ApplierExcelExpense    = "receipts.excel_expense"
	ApplierExcelRetailSale = "receipts.excel_retail_sale"
)

// HeldAppliers are the writes of held expense and Z report rows.
func HeldAppliers() map[string]periodsrepository.RecordApplier {
	return map[string]periodsrepository.RecordApplier{
		ApplierExcelExpense:    applyHeldExpense,
		ApplierExcelRetailSale: applyHeldRetailSale,
	}
}

// LockedRowsError: a guarded import has rows of a locked period and was not
// confirmed (#1130). Nothing was written.
type LockedRowsError struct {
	// Rows is how many rows wait for the confirmation.
	Rows int
	// Periods are the locked periods (YYYY-MM), sorted.
	Periods []string
}

func (e *LockedRowsError) Error() string {
	return fmt.Sprintf("receipts: %d rows belong to a locked period (%s); confirm to send them to change requests",
		e.Rows, strings.Join(e.Periods, ", "))
}

// lockedRows is the locked-period rule of a guarded import; nil writes as
// before (the office's own sheet upload).
type lockedRows struct {
	confirm bool
	periods map[string]bool
}

func (l *lockedRows) write(ctx context.Context, tx pgx.Tx, c periodsrepository.RecordChange, write func(pgx.Tx) (bool, error)) (periodsrepository.RecordResult, error) {
	if l == nil {
		ok, err := write(tx)
		return periodsrepository.RecordResult{Written: ok}, err
	}
	return periodsrepository.NewGuard().WriteRecord(ctx, tx, c, write)
}

func (l *lockedRows) count(res *ImportResult, period string) {
	res.Held++
	if l.periods == nil {
		l.periods = map[string]bool{}
	}
	l.periods[period] = true
}

// stop fills the held periods and refuses an unconfirmed import with held
// rows (the caller's rollback takes back every write).
func (l *lockedRows) stop(res *ImportResult) error {
	if l == nil || res.Held == 0 {
		return nil
	}
	for p := range l.periods {
		res.HeldPeriods = append(res.HeldPeriods, p)
	}
	sort.Strings(res.HeldPeriods)
	if !l.confirm {
		return &LockedRowsError{Rows: res.Held, Periods: res.HeldPeriods}
	}
	return nil
}

// heldExpense is an Excel expense row: what InsertImportedExpense, its VAT
// line and its posting choice write. It is also the change request content.
type heldExpense struct {
	Params  db.InsertImportedExpenseParams `json:"params"`
	Posting *db.UpsertReceiptPostingParams `json:"posting,omitempty"`
	UserID  int64                          `json:"user_id,omitempty"`
}

// writeImportedExpense writes one Excel expense row; false when the module's
// duplicate rules skip it.
func writeImportedExpense(ctx context.Context, q *db.Queries, h heldExpense) (db.Expense, bool, error) {
	p := h.Params
	e, err := q.InsertImportedExpense(ctx, p)
	if errors.Is(err, pgx.ErrNoRows) {
		return db.Expense{}, false, nil
	}
	if err != nil {
		return db.Expense{}, false, err
	}
	// KDV kırılımı (#780): satırın açık tek oranı tek oranlı kırılımdır;
	// oran yoksa satır yazılmaz ("kırılım yok").
	if p.TaxRate.Valid && p.TaxAmount.Valid && p.TaxExclusiveAmount.Valid {
		if err := insertVatLines(ctx, q, p.TaxpayerID, e.ID, []VatLine{{Rate: dec(p.TaxRate), Base: dec(p.TaxExclusiveAmount), Tax: dec(p.TaxAmount)}}); err != nil {
			return db.Expense{}, false, err
		}
	}
	if h.Posting != nil {
		post := *h.Posting
		post.TargetID, post.DecidedBy = e.ID, optID(h.UserID)
		if _, err := q.UpsertReceiptPosting(ctx, post); err != nil {
			return db.Expense{}, false, err
		}
	}
	return e, true, nil
}

func expenseChange(h heldExpense) periodsrepository.RecordChange {
	p := h.Params
	fields := map[string]periodsrepository.FieldDelta{
		"expense_date": {New: dateText(p.ExpenseDate)},
		"amount":       {New: dec(p.Amount).String()},
	}
	for k, v := range map[string]pgtype.Text{"vendor_name": p.VendorName, "vendor_tax_number": p.VendorTaxNumber, "receipt_number": p.ReceiptNumber} {
		if v.Valid && v.String != "" {
			fields[k] = periodsrepository.FieldDelta{New: v.String}
		}
	}
	if p.TaxAmount.Valid {
		fields["tax_amount"] = periodsrepository.FieldDelta{New: dec(p.TaxAmount).String()}
	}
	if p.Description != "" {
		fields["description"] = periodsrepository.FieldDelta{New: p.Description}
	}
	return periodsrepository.RecordChange{
		TaxpayerID: p.TaxpayerID, EntityType: periodsrepository.EntityExpense, Periods: []string{p.Period.String},
		Applier: ApplierExcelExpense, Content: h, Hash: p.ContentHash.String,
		Diff: periodsrepository.Diff{
			Source: periodsrepository.DiffSource{System: "excel_import", CaptureMethod: "excel_import"}, Fields: fields,
			Summary: periodsrepository.DiffSummary{InvoiceNumber: p.ReceiptNumber.String, Counterparty: p.VendorName.String,
				PayableAmount: dec(p.Amount).String(), Currency: "TRY"},
		},
	}
}

// applyHeldExpense writes a held Excel expense row (the office applied it).
func applyHeldExpense(ctx context.Context, tx pgx.Tx, cr db.ChangeRequest, content json.RawMessage) (bool, error) {
	var h heldExpense
	if err := json.Unmarshal(content, &h); err != nil {
		return false, fmt.Errorf("held expense: %w", err)
	}
	if h.Params.TaxpayerID != cr.TaxpayerID || (h.Posting != nil && (h.Posting.TaxpayerID != cr.TaxpayerID ||
		h.Posting.OrganizationID != cr.OrganizationID || h.Posting.EngagementID != cr.EngagementID)) {
		return false, errors.New("held expense: content belongs to another taxpayer")
	}
	e, ok, err := writeImportedExpense(ctx, db.New(tx), h)
	if err != nil || !ok {
		return ok, err
	}
	// The import's post-commit work (UNAPPROVED_EXPENSE), best effort.
	afterApply(ctx, tx, cr, "receipt_expense_approval_warning", func(ctx context.Context, _ *db.Queries, w WarningEngine, subj engine.Subject) error {
		return applyExpenseApproval(ctx, w, subj, e)
	})
	return true, nil
}

// afterApply runs the best-effort work the normal write path does after its
// commit (warning sync, ÖKC continuity) for a record the office applied from
// a change request (#1130). It runs in the decision's transaction, in a
// savepoint: a failure is logged and rolled back and never fails the apply.
func afterApply(ctx context.Context, tx pgx.Tx, cr db.ChangeRequest, name string, fn func(ctx context.Context, q *db.Queries, w WarningEngine, subj engine.Subject) error) {
	subj := engine.Subject{OrganizationID: cr.OrganizationID, EngagementID: cr.EngagementID, TaxpayerID: cr.TaxpayerID}
	_ = database.BestEffort(dbtx.WithTx(ctx, tx), name, func(ctx context.Context) error {
		sp, ok := dbtx.Tx(ctx)
		if !ok {
			return errors.New("no transaction")
		}
		q := db.New(sp)
		return fn(ctx, q, engine.New(warningsrepo.NewWarnings(q), warningsrepo.NewConfig(q)), subj)
	})
}

// heldRetailSale is an Excel Z report row with its VAT breakdown.
type heldRetailSale struct {
	Params   db.InsertImportedRetailSaleParams `json:"params"`
	VatLines []VatLine                         `json:"vat_lines,omitempty"`
}

// writeImportedRetailSale writes one Excel Z report row; false when the
// module's duplicate rules skip it.
func writeImportedRetailSale(ctx context.Context, q *db.Queries, h heldRetailSale) (db.RetailSale, bool, error) {
	row, err := q.InsertImportedRetailSale(ctx, h.Params)
	if errors.Is(err, pgx.ErrNoRows) {
		return db.RetailSale{}, false, nil
	}
	if err != nil {
		return db.RetailSale{}, false, err
	}
	if err := replaceVatLines(ctx, q, h.Params.TaxpayerID, row.ID, h.VatLines); err != nil {
		return db.RetailSale{}, false, err
	}
	return row, true, nil
}

func retailSaleChange(h heldRetailSale) periodsrepository.RecordChange {
	p := h.Params
	fields := map[string]periodsrepository.FieldDelta{
		"sale_date":    {New: dateText(p.SaleDate)},
		"total_amount": {New: dec(p.TotalAmount).String()},
	}
	for k, v := range map[string]pgtype.Text{"z_report_number": p.ZReportNumber, "okc_serial_number": p.OkcSerialNumber} {
		if v.Valid && v.String != "" {
			fields[k] = periodsrepository.FieldDelta{New: v.String}
		}
	}
	if p.TaxAmount.Valid {
		fields["tax_amount"] = periodsrepository.FieldDelta{New: dec(p.TaxAmount).String()}
	}
	return periodsrepository.RecordChange{
		TaxpayerID: p.TaxpayerID, EntityType: periodsrepository.EntityRetailSale, Periods: []string{p.Period.String},
		Applier: ApplierExcelRetailSale, Content: h, Hash: p.ContentHash.String,
		Diff: periodsrepository.Diff{
			Source: periodsrepository.DiffSource{System: "excel_import", CaptureMethod: "excel_import"}, Fields: fields,
			Summary: periodsrepository.DiffSummary{InvoiceNumber: p.ZReportNumber.String, PayableAmount: dec(p.TotalAmount).String(), Currency: "TRY"},
		},
	}
}

// applyHeldRetailSale writes a held Excel Z report row (the office applied
// it) and runs the import's ÖKC continuity check for its device.
func applyHeldRetailSale(ctx context.Context, tx pgx.Tx, cr db.ChangeRequest, content json.RawMessage) (bool, error) {
	var h heldRetailSale
	if err := json.Unmarshal(content, &h); err != nil {
		return false, fmt.Errorf("held z report: %w", err)
	}
	if h.Params.TaxpayerID != cr.TaxpayerID {
		return false, errors.New("held z report: content belongs to another taxpayer")
	}
	_, ok, err := writeImportedRetailSale(ctx, db.New(tx), h)
	if err != nil || !ok {
		return ok, err
	}
	// Continuity and the review checks (#1167: high amount, kuruş farkı).
	okc := strings.TrimSpace(h.Params.OkcSerialNumber.String)
	afterApply(ctx, tx, cr, "receipt_z_continuity", func(ctx context.Context, q *db.Queries, w WarningEngine, subj engine.Subject) error {
		_, err := checkZDevice(ctx, q, w, subj, okc)
		return err
	})
	return true, nil
}

func dateText(d pgtype.Date) string {
	if !d.Valid {
		return ""
	}
	return d.Time.Format("2006-01-02")
}
