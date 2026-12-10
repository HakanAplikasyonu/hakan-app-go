package usecase

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/extract"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/invoicecheck"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/catalog"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/engine"
	warningsrepo "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/repository"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/rules"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
)

// Fiş yapay zekâ kontrolleri (Oğuz'un geri bildirimi): warnings raised while
// a receipt is read. The taxpayer sees them in the mobile capture preview
// (View.Checks), the office as a badge on the expense (ExpenseView.Checks).
// Each is a data_warnings code, so the office turns it off in its warning
// settings like any other.
const (
	CodeBuyerMismatch      = "RECEIPT_BUYER_MISMATCH"
	CodePlateNotRegistered = "PLATE_NOT_REGISTERED"
	CodePlateUnreadable    = "PLATE_UNREADABLE"
	// CodeNoBuyer: the document is an invoice (e-Fatura, e-Arşiv or paper)
	// but no buyer was read from it.
	CodeNoBuyer = "RECEIPT_NO_BUYER"
	// CodeAlreadyInInvoices: the e-Fatura uploaded as an expense is already
	// among the taxpayer's incoming invoices (from the integrator); it must
	// not be booked a second time. Raised here at upload and again when the
	// invoice arrives later (invoicecheck.Recheck).
	CodeAlreadyInInvoices = invoicecheck.Code
	// BuyerProducer raises RECEIPT_BUYER_MISMATCH and RECEIPT_NO_BUYER.
	BuyerProducer = "control:receipt_buyer"
	// InvoicedProducer raises RECEIPT_ALREADY_IN_INVOICES.
	InvoicedProducer = invoicecheck.Producer
)

// ReceiptCheckCodes are the codes shown as a badge on an expense.
// OUT_OF_PERIOD is raised on a captured expense whose month was already
// closed (locked or its return filed) when it arrived.
// HIGH_AMOUNT and BLACKLISTED_PARTY are the office's review checks (#1167).
var ReceiptCheckCodes = []string{CodeBuyerMismatch, CodePlateNotRegistered, CodePlateUnreadable,
	CodeNoBuyer, CodeAlreadyInInvoices, rules.CodeOutOfPeriod, rules.CodeHighAmount, rules.CodeBlacklisted}

// BuyerMatch compares the buyer printed on a receipt with the taxpayer:
// "match", "mismatch" or "" (no buyer read, nothing to compare). The tax
// number decides when it was read; otherwise the name, which mismatches
// only when it shares no word with the taxpayer's title (company suffixes
// such as "LTD", "ŞTİ", "A.Ş." do not count).
func BuyerMatch(buyerTaxID, buyerName, taxID, title string) string {
	if buyerTaxID != "" {
		if strings.TrimSpace(taxID) == "" {
			return ""
		}
		if buyerTaxID == strings.TrimSpace(taxID) {
			return "match"
		}
		return "mismatch"
	}
	a, b := nameWords(buyerName), nameWords(title)
	if len(a) == 0 || len(b) == 0 {
		return ""
	}
	for w := range a {
		if b[w] {
			return "match"
		}
	}
	return "mismatch"
}

var companyWords = map[string]bool{
	"ltd": true, "sti": true, "a": true, "s": true, "as": true, "san": true, "tic": true, "ve": true,
	"limited": true, "sirketi": true, "anonim": true, "ticaret": true, "sanayi": true, "ins": true,
	"insaat": true, "ith": true, "ihr": true, "paz": true, "hiz": true, "hizmetleri": true, "ltdsti": true,
}

// nameWords are the meaningful words of a name, folded (ı→i, ş→s, …).
func nameWords(s string) map[string]bool {
	s = strings.NewReplacer("İ", "i", "I", "ı").Replace(s)
	s = strings.ToLower(s)
	s = strings.NewReplacer("ı", "i", "ğ", "g", "ü", "u", "ş", "s", "ö", "o", "ç", "c").Replace(s)
	out := map[string]bool{}
	for _, w := range strings.FieldsFunc(s, func(r rune) bool { return (r < 'a' || r > 'z') && (r < '0' || r > '9') }) {
		if len(w) >= 2 && !companyWords[w] {
			out[w] = true
		}
	}
	return out
}

// applyCheck records one producer's findings on an expense and reports
// whether the finding stays on (false when the office turned the code off).
func (s *Service) applyCheck(ctx context.Context, sc engagementctx.Scope, expenseID int64, period, producer string, owned []string, findings []engine.Finding) bool {
	if s.warnings == nil {
		return len(findings) > 0
	}
	id := expenseID
	shown := len(findings) > 0
	_ = database.BestEffort(ctx, "receipt_check_"+strings.TrimPrefix(producer, "control:"), func(ctx context.Context) error {
		rep, err := s.warnings.Apply(ctx, engine.Subject{OrganizationID: sc.OrganizationID, EngagementID: sc.ID, TaxpayerID: sc.TaxpayerID},
			producer, engine.Entity{Type: catalog.EntityExpense, ID: &id, Period: period}, owned, findings)
		if err == nil && rep.Disabled > 0 {
			shown = false
		}
		return err
	})
	return shown
}

// checkBuyer raises or resolves RECEIPT_BUYER_MISMATCH ("Bu belge sizin
// VKN'nize düzenlenmemiş") and, on an invoice without a buyer,
// RECEIPT_NO_BUYER. It returns the code shown ("" when none, or when the
// office turned it off).
func (s *Service) checkBuyer(ctx context.Context, sc engagementctx.Scope, expenseID int64, res extract.Result, period string) string {
	owned := []string{CodeBuyerMismatch, CodeNoBuyer}
	buyerID, buyerName := res.Get(extract.FieldBuyerTaxNumber), res.Get(extract.FieldBuyerName)
	if buyerID == "" && buyerName == "" {
		// A receipt need not name its buyer; an invoice must.
		kind := res.DocumentKind()
		if !extract.IsInvoiceKind(kind) {
			return ""
		}
		f := []engine.Finding{{Code: CodeNoBuyer, Params: map[string]any{"document_kind": kind}}}
		if s.applyCheck(ctx, sc, expenseID, period, BuyerProducer, owned, f) {
			return CodeNoBuyer
		}
		return ""
	}
	var tp db.Taxpayer
	if err := database.BestEffort(ctx, "receipt_buyer_taxpayer", func(ctx context.Context) error {
		var err error
		tp, err = s.q.GetTaxpayerByID(ctx, sc.TaxpayerID)
		return err
	}); err != nil {
		return ""
	}
	var findings []engine.Finding
	if BuyerMatch(buyerID, buyerName, tp.TaxID, tp.Title) == "mismatch" {
		findings = []engine.Finding{{Code: CodeBuyerMismatch, Params: map[string]any{"buyer_tax_number": buyerID, "buyer_name": buyerName}}}
	}
	if s.applyCheck(ctx, sc, expenseID, period, BuyerProducer, owned, findings) && findings != nil {
		return CodeBuyerMismatch
	}
	return ""
}

// checkInvoiced raises RECEIPT_ALREADY_IN_INVOICES when an e-Fatura (or an
// invoice whose e-document type was not read) uploaded as an expense is
// already among the taxpayer's incoming invoices: same ETTN, or same seller
// VKN / TCKN and invoice number. An e-Arşiv invoice does not come from the
// integrator and stays an expense. Returns the code shown, "" otherwise.
func (s *Service) checkInvoiced(ctx context.Context, sc engagementctx.Scope, expenseID int64, res extract.Result, period string) string {
	if k := res.DocumentKind(); k != extract.DocKindEFatura && k != extract.DocKindInvoice {
		return ""
	}
	p := db.FindIncomingInvoiceForReceiptParams{
		TaxpayerID: sc.TaxpayerID, Ettn: res.Get(extract.FieldETTN),
		SellerTaxID: res.Get(extract.FieldVendorTaxNumber), InvoiceNumber: res.Get(extract.FieldReceiptNumber),
	}
	if p.Ettn == "" && (p.SellerTaxID == "" || p.InvoiceNumber == "") {
		return ""
	}
	var inv db.FindIncomingInvoiceForReceiptRow
	found := false
	if err := database.BestEffort(ctx, "receipt_invoiced_check", func(ctx context.Context) error {
		r, err := s.q.FindIncomingInvoiceForReceipt(ctx, p)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		inv, found = r, true
		return nil
	}); err != nil || !found {
		return ""
	}
	f := []engine.Finding{invoicecheck.Finding(inv.Uuid, inv.InvoiceNumber, inv.Period)}
	if s.applyCheck(ctx, sc, expenseID, period, InvoicedProducer, []string{CodeAlreadyInInvoices}, f) {
		return CodeAlreadyInInvoices
	}
	return ""
}

// checkLate raises OUT_OF_PERIOD (warnings/rules.OutOfPeriod, the rule of
// late invoices) on a captured expense whose own month was closed (locked,
// or a return filed) before it arrived. The warning goes to the month it
// arrived in, where the accountant works; what to do with the document is
// decided in "Geçmiş dönem takibi" (latedocs). Returns the code shown.
func (s *Service) checkLate(ctx context.Context, sc engagementctx.Scope, expenseID int64, date time.Time, hasDate bool, now time.Time) string {
	if !hasDate {
		return ""
	}
	own := date.Format("2006-01")
	var closings []db.PeriodClosingsRow
	if err := database.BestEffort(ctx, "receipt_period_closing", func(ctx context.Context) error {
		var err error
		closings, err = s.q.PeriodClosings(ctx, db.PeriodClosingsParams{OrganizationID: sc.OrganizationID, EngagementID: sc.ID, Period: own})
		return err
	}); err != nil || len(closings) == 0 || !closings[0].ClosedAt.Valid {
		return ""
	}
	closed := closings[0].ClosedAt.Time
	in := rules.OutOfPeriodInput{
		InvoiceID: expenseID, EntityType: catalog.EntityExpense, IssueDate: date, ArrivedAt: now,
		RecordedPeriod: DocPeriod(time.Time{}, false, now), ClosedAt: &closed, CloseReason: closings[0].Reason,
	}
	outs, err := rules.OutOfPeriod{}.Check(in, nil)
	if err != nil || len(outs) != 1 || len(outs[0].Findings) == 0 {
		return ""
	}
	o := outs[0]
	if s.applyCheck(ctx, sc, expenseID, o.Entity.Period, rules.OutOfPeriod{}.Producer(), o.Owned, o.Findings) {
		return rules.CodeOutOfPeriod
	}
	return ""
}

// checkPlate raises or resolves PLATE_NOT_REGISTERED (05 §3.3, T8) and,
// on a fuel receipt whose plate could not be read, PLATE_UNREADABLE. It
// returns registered | not_registered | no_plate | unreadable | error and
// whether a warning is shown.
func (s *Service) checkPlate(ctx context.Context, sc engagementctx.Scope, expenseID int64, res extract.Result, date time.Time, hasDate bool, period string) (string, bool) {
	plate := res.Get(extract.FieldPlate)
	fuel := res.Kind == extract.KindFuel
	if plate == "" && !fuel {
		return "no_plate", false
	}
	// The check and its warning only add information: side effects in
	// savepoints, so a failure never aborts the upload (#311).
	var ok bool
	if plate != "" {
		if err := database.BestEffort(ctx, "receipt_plate_check", func(ctx context.Context) error {
			var err error
			ok, err = s.q.VehicleRegisteredOn(ctx, db.VehicleRegisteredOnParams{TaxpayerID: sc.TaxpayerID, Plate: plate, OnDate: plateDate(date, hasDate)})
			return err
		}); err != nil {
			return "error", false
		}
	}
	status, f := PlateFindings(plate, fuel, ok, res.Get(extract.FieldDate))
	shown := s.applyCheck(ctx, sc, expenseID, period, PlateProducer, PlateCodes, f)
	return status, shown && f != nil
}

// PlateCodes are the codes PlateProducer owns on an expense.
var PlateCodes = []string{CodePlateNotRegistered, CodePlateUnreadable}

// PlateFindings decides the plate check: the status (registered |
// not_registered | no_plate | unreadable) and the warning, nil when none.
// date is the receipt date (YYYY-MM-DD) shown with the warning.
func PlateFindings(plate string, fuel, registered bool, date string) (string, []engine.Finding) {
	switch {
	case plate == "" && fuel:
		return "unreadable", []engine.Finding{{Code: CodePlateUnreadable, Params: map[string]any{"date": date}}}
	case plate == "":
		return "no_plate", nil
	case registered:
		return "registered", nil
	}
	return "not_registered", []engine.Finding{{Code: CodePlateNotRegistered, Params: map[string]any{"plate": plate, "date": date}}}
}

func plateDate(date time.Time, hasDate bool) pgtype.Date {
	if !hasDate {
		return pgtype.Date{}
	}
	return pgtype.Date{Time: date, Valid: true}
}

// PlateRecheckQueries is the subset RecheckPlate reads and writes through.
type PlateRecheckQueries interface {
	GetExpense(ctx context.Context, arg db.GetExpenseParams) (db.Expense, error)
	VehicleRegisteredOn(ctx context.Context, arg db.VehicleRegisteredOnParams) (bool, error)
	warningsrepo.WarningQueries
	warningsrepo.ConfigQueries
}

// RecheckPlate runs the plate check again on a stored expense after the
// office corrected its plate (review queue): PLATE_NOT_REGISTERED or
// PLATE_UNREADABLE is raised for the plate as it is now, and resolved when
// it is fine. The registration is checked on the expense date, the warning
// kept on the expense's month. It returns the status (see PlateFindings).
func RecheckPlate(ctx context.Context, q PlateRecheckQueries, sub engine.Subject, expenseID int64) (string, error) {
	e, err := q.GetExpense(ctx, db.GetExpenseParams{TaxpayerID: sub.TaxpayerID, ID: expenseID})
	if err != nil {
		return "", err
	}
	plate := strings.TrimSpace(e.VehiclePlate.String)
	date := ""
	if e.ExpenseDate.Valid {
		date = e.ExpenseDate.Time.Format(time.DateOnly)
	}
	ok := false
	if plate != "" {
		if ok, err = q.VehicleRegisteredOn(ctx, db.VehicleRegisteredOnParams{TaxpayerID: sub.TaxpayerID, Plate: plate, OnDate: e.ExpenseDate}); err != nil {
			return "", err
		}
	}
	status, f := PlateFindings(plate, e.ReceiptType == "fuel_receipt", ok, date)
	id := expenseID
	eng := engine.New(warningsrepo.NewWarnings(q), warningsrepo.NewConfig(q))
	if _, err := eng.Apply(ctx, sub, PlateProducer, engine.Entity{Type: catalog.EntityExpense, ID: &id, Period: e.Period.String}, PlateCodes, f); err != nil {
		return "", err
	}
	return status, nil
}

// expenseChecks loads the open receipt-check codes of the given expenses.
func (s *Service) expenseChecks(ctx context.Context, sc engagementctx.Scope, ids []int64) map[int64][]string {
	out := map[int64][]string{}
	if len(ids) == 0 {
		return out
	}
	rows, err := s.q.ListExpenseReceiptChecks(ctx, db.ListExpenseReceiptChecksParams{
		OrganizationID: sc.OrganizationID, EngagementID: sc.ID, Ids: ids, Codes: ReceiptCheckCodes,
	})
	if err != nil {
		s.log.Warn("receipt_checks_list_failed", "error", err)
		return out
	}
	for _, r := range rows {
		if r.ExpenseID.Valid {
			out[r.ExpenseID.Int64] = r.Codes
		}
	}
	return out
}
