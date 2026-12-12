// Package sources holds what every pre-accounting source adapter shares
// (02 §2–3): the mapped batch, the writer into the common model and the
// import report. Adapters live in subpackages (parasut, easytrade …).
package sources

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/model"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/repository"
	periodsrepository "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/periods/repository"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/zcheck"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/secrets"
)

// Expense is a source program's expense record (01 §4.10).
type Expense struct {
	SourceID     string
	Date         time.Time
	Period       string
	Amount       decimal.Decimal // KDV dahil
	TaxAmount    decimal.Decimal
	TaxRate      *decimal.Decimal
	Currency     string
	Description  string
	ReceiptType  string // expenses.receipt_type; empty → other
	VendorName   string
	VendorTaxID  string
	VehiclePlate string
	// PaymentMethod is expenses.payment_method (cash, bank_transfer,
	// credit_card, check, promissory_note, credit); empty → NULL.
	PaymentMethod string
	ReceiptNumber string
	// VatLines is the per-rate breakdown the program sent (#780): matrah
	// and KDV per rate. Empty → "kırılım yok"; a breakdown is never derived
	// from the total VAT.
	VatLines []ExpenseVatLine
	// ReceiptKey identifies the expense's receipt image (scheme, host and
	// path of its URL, without the expiring signature); empty = no image.
	// An image is read for its VAT rate lines once (#780, receipt_read.go).
	ReceiptKey string
	Raw        map[string]any
	Hash       string
}

// ExpenseVatLine is one VAT rate of an expense (expense_vat_lines).
type ExpenseVatLine struct {
	Rate decimal.Decimal
	Base decimal.Decimal // KDV hariç
	Tax  decimal.Decimal
}

// FinancialTransaction is a collection, payment or other money movement
// (01 §4.9). Names and values are Easytrade's.
type FinancialTransaction struct {
	SourceID            string
	Date                time.Time
	DueDate             *time.Time
	Period              string
	TransactionType     string
	TransactionFlow     string
	Direction           string // in, out, unknown
	PaymentMethodType   string // cash, bank_transfer, credit_card, check, promissory_note, credit, unknown
	Amount              decimal.Decimal
	Currency            string
	ExchangeRate        *decimal.Decimal
	AmountTRY           decimal.Decimal
	Description         string
	ReferenceDocumentNo string
	Status              string
	CustomerSourceID    string
	CustomerName        string
	CustomerTaxNumber   string
	CashBoxSourceID     string
	CashBoxName         string
	CashBoxType         string
	// ReferenceableType Invoice links the movement to the portal invoice
	// with source_id ReferenceableID (matching input).
	ReferenceableType string
	ReferenceableID   string
	Raw               map[string]any
	Hash              string
}

// ZReport is one fiscal day-end report (01 §4.7), written to retail_sales.
type ZReport struct {
	SourceID        string
	Date            time.Time
	Period          string
	ZReportNumber   string
	OKCSerialNumber string
	Subtotal        decimal.Decimal
	Tax             decimal.Decimal
	Total           decimal.Decimal
	Currency        string
	Raw             map[string]any // payments and VAT breakdown stay here
	Hash            string
}

// Excluded counts what was read but not written, by reason.
type Excluded map[string]int

// Batch is one window's mapped records.
type Batch struct {
	Invoices              []model.Invoice
	Expenses              []Expense
	FinancialTransactions []FinancialTransaction
	ZReports              []ZReport
	Excluded              Excluded
	// InvoiceWarnings are the "kontrol et" flags of an invoice by its
	// SourceID: a field the source did not give is left empty, never
	// guessed, and flagged (data_warnings, like the e-invoice channel).
	InvoiceWarnings map[string][]model.Warning
}

// Warn adds the flags of the invoice with sourceID.
func (b *Batch) Warn(sourceID string, ws ...model.Warning) {
	if len(ws) == 0 {
		return
	}
	if b.InvoiceWarnings == nil {
		b.InvoiceWarnings = map[string][]model.Warning{}
	}
	b.InvoiceWarnings[sourceID] = append(b.InvoiceWarnings[sourceID], ws...)
}

// raiseWarnings records an invoice's flags for the office that serves the
// taxpayer, in a savepoint: a flag that cannot be written (no active
// office, a disabled rule) never fails the import.
func raiseWarnings(ctx context.Context, tx pgx.Tx, taxpayerID int64, sourceSystem string, inv model.Invoice, saved repository.SaveResult, ws []model.Warning) {
	if len(ws) == 0 || !saved.Written || saved.Excluded {
		return
	}
	sp, err := tx.Begin(ctx)
	if err != nil {
		return
	}
	q := db.New(sp)
	eng, err := q.GetActiveEngagementForTaxpayer(ctx, taxpayerID)
	if err != nil {
		_ = sp.Rollback(ctx)
		return
	}
	for _, w := range ws {
		setting, err := q.ResolveWarningSetting(ctx, db.ResolveWarningSettingParams{
			Fallback: model.Severity(w.Code), Code: w.Code, OrganizationID: eng.OrganizationID,
			EngagementID: pgtype.Int8{Int64: eng.ID, Valid: true},
		})
		if err != nil {
			_ = sp.Rollback(ctx)
			return
		}
		if !setting.Enabled {
			continue
		}
		entityID := saved.InvoiceID
		if w.EntityType == model.EntityInvoiceItem {
			if id, ok := saved.ItemIDs[w.LineNo]; ok {
				entityID = id
			}
		}
		params := map[string]any{}
		for k, v := range w.Params {
			params[k] = v
		}
		if w.LineNo > 0 {
			params["line_no"] = w.LineNo
		}
		raw, _ := json.Marshal(params)
		if _, err := q.UpsertOpenDataWarning(ctx, db.UpsertOpenDataWarningParams{
			OrganizationID: eng.OrganizationID, EngagementID: eng.ID, TaxpayerID: taxpayerID,
			Period: repository.Text(inv.Period), EntityType: w.EntityType, EntityID: pgtype.Int8{Int64: entityID, Valid: true},
			Code: w.Code, Severity: setting.Severity, Params: raw, Producer: "source:" + sourceSystem,
		}); err != nil {
			_ = sp.Rollback(ctx)
			return
		}
	}
	_ = sp.Commit(ctx)
}

// Report counts one import (02 §11: counts and totals equal the source).
type Report struct {
	InvoicesCreated  int `json:"invoices_created"`
	InvoicesExisting int `json:"invoices_existing"`
	// InvoicesHeld: invoices of a locked period. Nothing was written; each
	// waits in a change request the office decides (02 §3.4, #1053).
	InvoicesHeld      int `json:"invoices_held,omitempty"`
	ExpensesCreated   int `json:"expenses_created"`
	ExpensesUpdated   int `json:"expenses_updated"`
	ExpensesUnchanged int `json:"expenses_unchanged"`
	// ExpensesHeld, FinancialHeld, ZReportsHeld: records of a locked period
	// that were not written; each waits in a change request (#1130).
	ExpensesHeld       int `json:"expenses_held,omitempty"`
	PossibleDuplicates int `json:"possible_duplicates"`
	// Financial transactions and Z reports (issue #385); sources without
	// them leave the counts out.
	FinancialCreated   int      `json:"financial_created,omitempty"`
	FinancialUpdated   int      `json:"financial_updated,omitempty"`
	FinancialUnchanged int      `json:"financial_unchanged,omitempty"`
	ZReportsCreated    int      `json:"z_reports_created,omitempty"`
	ZReportsUpdated    int      `json:"z_reports_updated,omitempty"`
	ZReportsUnchanged  int      `json:"z_reports_unchanged,omitempty"`
	FinancialHeld      int      `json:"financial_held,omitempty"`
	ZReportsHeld       int      `json:"z_reports_held,omitempty"`
	Excluded           Excluded `json:"excluded"`
}

// Add sums r into rep.
func (rep *Report) Add(r Report) {
	rep.InvoicesCreated += r.InvoicesCreated
	rep.InvoicesExisting += r.InvoicesExisting
	rep.InvoicesHeld += r.InvoicesHeld
	rep.ExpensesCreated += r.ExpensesCreated
	rep.ExpensesUpdated += r.ExpensesUpdated
	rep.ExpensesUnchanged += r.ExpensesUnchanged
	rep.ExpensesHeld += r.ExpensesHeld
	rep.FinancialHeld += r.FinancialHeld
	rep.ZReportsHeld += r.ZReportsHeld
	rep.PossibleDuplicates += r.PossibleDuplicates
	rep.FinancialCreated += r.FinancialCreated
	rep.FinancialUpdated += r.FinancialUpdated
	rep.FinancialUnchanged += r.FinancialUnchanged
	rep.ZReportsCreated += r.ZReportsCreated
	rep.ZReportsUpdated += r.ZReportsUpdated
	rep.ZReportsUnchanged += r.ZReportsUnchanged
	if rep.Excluded == nil {
		rep.Excluded = Excluded{}
	}
	for k, v := range r.Excluded {
		rep.Excluded[k] += v
	}
}

func date(t *time.Time) pgtype.Date {
	if t == nil {
		return pgtype.Date{}
	}
	return pgtype.Date{Time: *t, Valid: true}
}

// ExcludedLockedRejected counts invoices (and expenses, Z reports,
// financial transactions, #1130) of a locked period whose change request the
// office already rejected: a sync reading them again writes nothing and
// opens no new request (#1053).
const ExcludedLockedRejected = "locked_period_rejected"

// Write stores a batch in one transaction: invoices through the common
// duplicate rules (01 §6), expenses by their source key. A record of a
// locked period is not written: it becomes a change request (02 §3.4, #1053
// invoices, #1130 expenses, Z reports and financial transactions) and is
// counted in the report's *Held. The Z reports written go through the
// receipt flow's Z checks (receipts/zcheck).
func Write(ctx context.Context, pool *pgxpool.Pool, taxpayerID int64, sourceSystem string, b Batch) (Report, error) {
	rep := Report{Excluded: b.Excluded}
	if rep.Excluded == nil {
		rep.Excluded = Excluded{}
	}
	// Syncs read the same window again and again: rejected content stays rejected.
	guard := periodsrepository.NewRecurringGuard()
	err := database.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		for _, inv := range b.Invoices {
			res, err := repository.SaveInvoiceGuarded(ctx, tx, taxpayerID, inv, 0, guard)
			if err != nil {
				return err
			}
			switch {
			case res.Outcome == repository.OutcomeHeld && res.ChangeRequestUUID == uuid.Nil:
				rep.Excluded[ExcludedLockedRejected]++
				continue
			case res.Outcome == repository.OutcomeHeld:
				rep.InvoicesHeld++
				continue
			case res.Duplicate():
				rep.InvoicesExisting++
			default:
				rep.InvoicesCreated++
			}
			raiseWarnings(ctx, tx, taxpayerID, sourceSystem, inv, res, b.InvoiceWarnings[inv.SourceID])
			rep.PossibleDuplicates += len(res.PossibleDuplicates)
		}
		q := db.New(tx)
		for _, e := range b.Expenses {
			raw, err := json.Marshal(e.Raw)
			if err != nil {
				return err
			}
			if raw, err = secrets.SealField(secrets.PurposeExpenseRawPayload, raw); err != nil {
				return err
			}
			rec := e
			rec.Raw = nil
			h := heldRecord[Expense]{SourceSystem: sourceSystem, Record: rec, SealedRaw: raw}
			c, err := expenseChange(ctx, q, taxpayerID, h, e)
			if err != nil {
				return err
			}
			var inserted bool
			out, err := guard.WriteRecord(ctx, tx, c, func(tx pgx.Tx) (bool, error) {
				var changed bool
				var err error
				inserted, changed, err = writeExpense(ctx, db.New(tx), taxpayerID, h)
				return changed, err
			})
			if err != nil {
				return err
			}
			recordResult(&rep, out, inserted, &rep.ExpensesCreated, &rep.ExpensesUpdated, &rep.ExpensesUnchanged, &rep.ExpensesHeld)
		}
		for _, f := range b.FinancialTransactions {
			raw, err := json.Marshal(f.Raw)
			if err != nil {
				return err
			}
			if raw, err = secrets.SealField(secrets.PurposeFinancialTxRawPayload, raw); err != nil {
				return err
			}
			rec := f
			rec.Raw = nil
			h := heldRecord[FinancialTransaction]{SourceSystem: sourceSystem, Record: rec, SealedRaw: raw}
			c, err := financialChange(ctx, q, taxpayerID, h, f)
			if err != nil {
				return err
			}
			var inserted bool
			out, err := guard.WriteRecord(ctx, tx, c, func(tx pgx.Tx) (bool, error) {
				var changed bool
				var err error
				inserted, changed, err = writeFinancial(ctx, db.New(tx), taxpayerID, h)
				return changed, err
			})
			if err != nil {
				return err
			}
			recordResult(&rep, out, inserted, &rep.FinancialCreated, &rep.FinancialUpdated, &rep.FinancialUnchanged, &rep.FinancialHeld)
		}
		var zOKCs []string
		for _, z := range b.ZReports {
			raw, err := json.Marshal(z.Raw)
			if err != nil {
				return err
			}
			if raw, err = secrets.SealField(secrets.PurposeRetailSaleRawPayload, raw); err != nil {
				return err
			}
			rec := z
			rec.Raw = nil
			h := heldRecord[ZReport]{SourceSystem: sourceSystem, Record: rec, SealedRaw: raw}
			c, err := zReportChange(ctx, q, taxpayerID, h, z)
			if err != nil {
				return err
			}
			var inserted bool
			out, err := guard.WriteRecord(ctx, tx, c, func(tx pgx.Tx) (bool, error) {
				var changed bool
				var err error
				inserted, changed, err = writeZReport(ctx, db.New(tx), taxpayerID, h)
				return changed, err
			})
			if err != nil {
				return err
			}
			recordResult(&rep, out, inserted, &rep.ZReportsCreated, &rep.ZReportsUpdated, &rep.ZReportsUnchanged, &rep.ZReportsHeld)
			if out.Written {
				zOKCs = append(zOKCs, z.OKCSerialNumber)
			}
		}
		// The checks a Z report gets wherever it comes from (#1167):
		// continuity of its ÖKC, high amount and kuruş farkı.
		zcheck.Recheck(ctx, tx, taxpayerID, zOKCs)
		return nil
	})
	return rep, err
}

// expenseReceiptState updates the expense's receipt read state (#780) and
// returns the VAT lines to write: the lines read from the same receipt
// before, else the program's.
func expenseReceiptState(ctx context.Context, q *db.Queries, taxpayerID, expenseID int64, e Expense) ([]ExpenseVatLine, error) {
	cur, err := q.GetExpenseOcrFields(ctx, db.GetExpenseOcrFieldsParams{TaxpayerID: taxpayerID, ID: expenseID})
	if err != nil {
		return nil, err
	}
	prev, has := ParseReceiptRead(cur)
	next, lines := NextReceiptRead(prev, has, e)
	if next != nil && next.Status == ReceiptRead {
		if err := SetReadVatTotals(ctx, q, taxpayerID, expenseID, lines); err != nil {
			return nil, err
		}
	}
	switch {
	case next == nil && !has:
		return lines, nil
	case next == nil:
		err = q.SetExpenseOcrFields(ctx, db.SetExpenseOcrFieldsParams{TaxpayerID: taxpayerID, ID: expenseID})
	default:
		err = q.SetExpenseOcrFields(ctx, db.SetExpenseOcrFieldsParams{OcrFields: next.OcrFields(), TaxpayerID: taxpayerID, ID: expenseID})
	}
	return lines, err
}

// replaceExpenseVatLines writes the expense's per-rate breakdown anew (a
// changed record may have changed rates). No lines → none stored.
func replaceExpenseVatLines(ctx context.Context, q *db.Queries, taxpayerID, expenseID int64, lines []ExpenseVatLine) error {
	if err := q.DeleteExpenseVatLines(ctx, db.DeleteExpenseVatLinesParams{TaxpayerID: taxpayerID, ExpenseID: expenseID}); err != nil {
		return err
	}
	rows := ExpenseVatRows(lines)
	if len(rows) == 0 {
		return nil
	}
	raw, err := json.Marshal(rows)
	if err != nil {
		return err
	}
	_, err = q.InsertExpenseVatLines(ctx, db.InsertExpenseVatLinesParams{TaxpayerID: taxpayerID, ExpenseID: expenseID, Rows: raw})
	return err
}

// ExpenseVatRows is the jsonb row set InsertExpenseVatLines takes. Lines of
// the same rate are summed; a negative amount is left out.
func ExpenseVatRows(lines []ExpenseVatLine) []map[string]string {
	by := map[string]*ExpenseVatLine{}
	var keys []string
	for _, l := range lines {
		if l.Rate.IsNegative() || l.Base.IsNegative() || l.Tax.IsNegative() {
			continue
		}
		k := l.Rate.String()
		if cur, ok := by[k]; ok {
			cur.Base, cur.Tax = cur.Base.Add(l.Base), cur.Tax.Add(l.Tax)
			continue
		}
		c := l
		by[k] = &c
		keys = append(keys, k)
	}
	out := make([]map[string]string, 0, len(keys))
	for _, k := range keys {
		l := by[k]
		out = append(out, map[string]string{"tax_rate": l.Rate.String(), "tax_base": l.Base.String(), "tax_amount": l.Tax.String()})
	}
	return out
}

// ReplaceExpenseVatLines is replaceExpenseVatLines for adapters (the
// receipt reader of #780 writes the lines it read).
func ReplaceExpenseVatLines(ctx context.Context, q *db.Queries, taxpayerID, expenseID int64, lines []ExpenseVatLine) error {
	return replaceExpenseVatLines(ctx, q, taxpayerID, expenseID, lines)
}

// SetReadVatTotals makes the expense's VAT total that of the rate lines
// read from its receipt (#780): KDV = Σ, matrah = tutar − KDV, the single
// rate only when there is one line.
func SetReadVatTotals(ctx context.Context, q *db.Queries, taxpayerID, expenseID int64, lines []ExpenseVatLine) error {
	tax := decimal.Zero
	for _, l := range lines {
		tax = tax.Add(l.Tax)
	}
	var rate *decimal.Decimal
	if len(lines) == 1 {
		rate = &lines[0].Rate
	}
	return q.SetExpenseVatTotals(ctx, db.SetExpenseVatTotalsParams{
		TaxAmount: repository.Num(tax), TaxRate: repository.NumPtr(rate), TaxpayerID: taxpayerID, ID: expenseID,
	})
}
