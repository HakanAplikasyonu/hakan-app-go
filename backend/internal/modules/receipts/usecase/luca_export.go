package usecase

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	ae "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/accountingexport"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/accountingexport/luca"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/accountrules/engine"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/journals"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/posting"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/periodq"
)

// NoBreakdownNote marks the single VAT line of an expense without a VAT
// breakdown in the Luca file (#780): the VAT is not split by a guessed rate.
const NoBreakdownNote = "(KDV kırılımı yok, oranı kontrol edin)"

// GroupAccountNote marks a line written on a group account (191 with rate
// sub-accounts, none for this rate): Luca does not take a group account, the
// office opens the rate's sub-account in the plan (or picks one) first.
const GroupAccountNote = "(grup hesabı: bu KDV oranı için hesap planında alt hesap açın)"

// ErrNothingToExport: the period has no expense with a date, an amount and
// an account.
var ErrNothingToExport = errors.New("receipts: no expense to export in this period")

// LucaFile is the Luca fiş file of a period's expenses (#780).
type LucaFile struct {
	Name        string
	ContentType string
	Data        []byte
	// Exported expenses; NoBreakdown of them went out with one VAT line;
	// Skipped had no date, amount or account; AlreadyExported were left out
	// because they already went to Luca (not re-included).
	Exported, NoBreakdown, Skipped, AlreadyExported int
	// NotInPlan were left out: an account is not in the active plan or is a
	// group account (the journal export's rule, #780); PlanAccounts lists
	// those accounts.
	NotInPlan    int
	PlanAccounts []string
	// EDefterIncomplete vouchers lack Evrak No, Evrak Tarihi or the office's
	// Luca belge türü code (#780); they are written, Luca lists them among
	// "E-Defter uyumsuz fişler".
	EDefterIncomplete int
	// Export names this export in expense_export_documents.
	Export uuid.UUID
	// Report names the expenses behind the counts: which stayed out and
	// why. It is also set when the export ends with ErrNothingToExport.
	Report LucaReport
	// Needs: the accounts the expenses post on that Luca's chart does not
	// have (LucaExportInput.Chart), parents first.
	Needs []ae.ChartNeed
	// entryFiles: expense uuid → file it went into.
	entryFiles map[string]string
}

// Why an expense is left out of the Luca file (LucaRow.Reason). The plan
// reasons are accountingexport's (ACCOUNT_NOT_IN_TARGET_PLAN,
// ACCOUNT_IS_GROUP), the double export guard's DOCUMENT_ALREADY_EXPORTED.
const (
	LucaSkipNoDate     = "NO_DATE"
	LucaSkipNoAmount   = "NO_AMOUNT"
	LucaSkipNoAccount  = "NO_ACCOUNT"
	LucaSkipUnbalanced = "UNBALANCED"
)

// LucaRow is one expense of the report.
type LucaRow struct {
	// DocumentNo is the receipt number, else the vendor's name.
	DocumentNo string
	Date       string // YYYY-MM-DD, "" when unknown
	Reason     string
	Account    string
	// ExportedAt (RFC 3339): when an already exported expense last went.
	ExportedAt string
}

// LucaReport says which expenses did not go into the file and why.
type LucaReport struct {
	// Skipped: no date, amount or account, lines that do not balance, an
	// account the plan refuses.
	Skipped []LucaRow
	// AlreadyExported: left out by the double export guard.
	AlreadyExported []LucaRow
	// Check: written, but an account is not in the plan (the office
	// setting only warns).
	Check []LucaRow
	// PlanUnknown: no account plan is loaded for the taxpayer, the
	// accounts were not checked against it.
	PlanUnknown bool
}

// WithLucaPlanKnown lets the report say when the accounts could not be
// checked because no account plan is loaded (LucaReport.PlanUnknown).
func (s *Service) WithLucaPlanKnown(k ae.PlanKnown) *Service { s.lucaPlanKnown = k; return s }

func lucaRow(no, vendor string, date time.Time, reason, account string) LucaRow {
	if no = strings.TrimSpace(no); no == "" {
		no = strings.TrimSpace(vendor)
		if r := []rune(no); len(r) > 60 {
			no = string(r[:60])
		}
	}
	row := LucaRow{DocumentNo: no, Reason: reason, Account: account}
	if !date.IsZero() {
		row.Date = date.Format(time.DateOnly)
	}
	return row
}

func (x lucaExpense) row(reason, account string) LucaRow {
	return lucaRow(x.ReceiptNumber, x.VendorName, x.Date, reason, account)
}

// LucaPlanGate is the journal export's pre-export account check (#319,
// journals.PlanGate). No plan loaded: no issues.
type LucaPlanGate func(ctx context.Context, scope engagementctx.Scope, driver string, entries []ae.Entry, block bool) ([]ae.Issue, error)

// WithLucaPlanGate applies the plan check to the expenses' Luca file
// (#780): an expense with a refused account stays out of the file, as in
// the journal export and the list files.
func (s *Service) WithLucaPlanGate(g LucaPlanGate) *Service { s.lucaGate = g; return s }

// LucaExportInput is one "Luca'ya aktar" request (#780).
type LucaExportInput struct {
	Period string `json:"period"`
	// ConfirmDocuments are document keys ("exp:<uuid>") of expenses that
	// already went to Luca and go again in this export ("yeniden dahil
	// et"), like the journal export's confirm_documents.
	ConfirmDocuments []string `json:"confirm_documents,omitempty"`
	// IncludeExported re-includes every already exported expense of the
	// period in this export.
	IncludeExported bool `json:"include_exported,omitempty"`
	// AllowMissingDocType writes the file although some vouchers have no
	// Luca belge türü code (the accountant saw the warning).
	AllowMissingDocType bool `json:"allow_missing_doc_type,omitempty"`
	// DryRun runs the export up to the file: the counts and LucaFile.Report
	// say what would go and what would not, nothing is written or recorded
	// (the transfer pre-check counts with it, so its numbers are the file's).
	DryRun bool `json:"-"`
	// Chart is Luca's own chart of accounts, read by the helper in this
	// transfer (nil: not read); see lucalists.Input.Chart.
	Chart *ae.Chart `json:"-"`
}

// lucaExpense is one expense ready for the Luca fiş: accounts resolved.
type lucaExpense struct {
	uuid       uuid.UUID
	ID         string // expense uuid
	Date       time.Time
	Total, Tax decimal.Decimal
	// TaxRate is the single rate read from the receipt (expenses.tax_rate)
	// when it has no per-rate breakdown; nil = rate unknown.
	TaxRate *decimal.Decimal
	// ReceiptType is expenses.receipt_type (e-Defter belge türü, #780).
	ReceiptType    string
	Deductible     bool
	ExpenseAccount string
	VATAccount     string
	PaymentAccount string
	VendorName     string
	VendorTaxID    string
	ReceiptNumber  string
	CategoryName   string
	VatLines       []VatLine
	// KKEGShare / KKEGAccount: binek otomobil's KKEG share (#780).
	KKEGShare   decimal.Decimal
	KKEGAccount string
	KKEGVAT     bool
	// BaseAccounts / VATAccounts / DescriptionFormat: the taxpayer's
	// receipt account settings (#1167), as the approval's journal draft.
	BaseAccounts      posting.RateAccounts
	VATAccounts       posting.RateAccounts
	DescriptionFormat string
}

// lucaEntries turns expenses into Luca vouchers with the same lines as the
// approval's journal draft (posting.ExpenseEntry): expense net on debit,
// one 191 line per VAT rate, the payment account on credit. An expense
// without a breakdown keeps one 191 line marked NoBreakdownNote (never split
// by a guessed rate). Fiş No runs 1…n in date order.
//
// An expense without a breakdown whose single rate was read (TaxRate, a
// fuel receipt / one-rate receipt from the phone or WhatsApp) is booked on
// that rate's 191 sub-account like the approval's journal draft, not
// marked: the rate is read, not guessed.
//
// An expense whose lines cannot be built (VAT over the total, unbalanced)
// is left out and counted in skipped.
func lucaEntries(xs []lucaExpense, plan []engine.PlanAccount) (out []ae.Entry, noBreakdown, skipped int) {
	out, noBreakdown, bad := lucaEntriesOf(xs, plan)
	return out, noBreakdown, len(bad)
}

// lucaEntriesOf is lucaEntries with the left-out expenses themselves.
func lucaEntriesOf(xs []lucaExpense, plan []engine.PlanAccount) (out []ae.Entry, noBreakdown int, bad []lucaExpense) {
	sort.SliceStable(xs, func(i, j int) bool {
		if !xs[i].Date.Equal(xs[j].Date) {
			return xs[i].Date.Before(xs[j].Date)
		}
		return xs[i].ReceiptNumber < xs[j].ReceiptNumber
	})
	out = make([]ae.Entry, 0, len(xs))
	for _, x := range xs {
		in := posting.ExpenseInput{
			SourceID: "expense:" + x.ID, Date: x.Date, Total: x.Total, Tax: x.Tax, TaxRate: x.TaxRate, Deductible: x.Deductible,
			ExpenseAccount: x.ExpenseAccount, VATAccount: x.VATAccount, PaymentAccount: x.PaymentAccount,
			VendorName: x.VendorName, ReceiptNumber: x.ReceiptNumber, CategoryName: x.CategoryName, Plan: plan,
			KKEGShare: x.KKEGShare, KKEGAccount: x.KKEGAccount, KKEGVAT: x.KKEGVAT, ReceiptType: x.ReceiptType,
			BaseAccounts: x.BaseAccounts, VATAccounts: x.VATAccounts, DescriptionFormat: x.DescriptionFormat,
		}
		in.VatLines = bookableRates(x.VatLines, x.Tax)
		noRate := len(in.VatLines) == 0 && x.TaxRate == nil
		if noRate {
			in.NoBreakdownNote = NoBreakdownNote
		}
		e, err := posting.ExpenseEntry(in)
		if err != nil || !e.Balanced() {
			bad = append(bad, x)
			continue
		}
		if noRate {
			noBreakdown++
		}
		d := x.Date
		// Luca refuses an empty Evrak No (20042): a receipt whose number
		// was not read gets a stable one from the expense id.
		docNo := strings.TrimSpace(x.ReceiptNumber)
		if docNo == "" {
			docNo = ae.FallbackDocNo("MSF", x.ID)
		}
		entry := ae.Entry{ID: x.ID, No: strconv.Itoa(len(out) + 1), Date: x.Date, Type: ae.EntryMahsup,
			Description: e.Description, DocumentType: e.DocumentType}
		// Luca takes TC/Vergi No only on a fiş with a KDV account (191).
		taxID := ""
		for _, l := range e.Lines {
			if strings.HasPrefix(l.Account, "191") || strings.HasPrefix(l.Account, "391") {
				taxID = x.VendorTaxID
				break
			}
		}
		for _, l := range e.Lines {
			if groupAccount(l.Account, plan) && !strings.Contains(l.Description, NoBreakdownNote) {
				l.Description = strings.TrimSpace(l.Description + " " + GroupAccountNote)
			}
			entry.Lines = append(entry.Lines, ae.Line{Account: l.Account, Description: l.Description, Debit: l.Debit,
				Credit: l.Credit, DocNo: docNo, DocDate: &d, TaxID: taxID,
				Source: ae.SourceRef{Kind: posting.SourceKind, ID: l.SourceID}})
		}
		out = append(out, entry)
	}
	return out, noBreakdown, bad
}

// lucaFile writes the vouchers with the Luca driver's default (verified)
// fiş template — the same header row as the journal export. More than one
// file (Luca: at most 50 vouchers per upload) comes as a zip.
func lucaFile(period string, entries []ae.Entry, codes map[string]string) (LucaFile, error) {
	drv, err := ae.Open(luca.Name, ae.Config{})
	if err != nil {
		return LucaFile{}, err
	}
	mw := ae.NewMemoryWriter()
	res, err := drv.Export(context.Background(), ae.Batch{Period: period, Entries: entries, Settings: ae.Settings{LucaDocTypes: codes}}, mw)
	if err != nil {
		return LucaFile{}, err
	}
	if ae.HasBlocker(res.Issues) {
		return LucaFile{}, fmt.Errorf("%w: the Luca file cannot be written (%s)", ErrInvalid, res.Issues[0].Code)
	}
	files := map[string]string{}
	for id, f := range res.EntryFiles {
		files[id] = "masraf_" + f
	}
	if len(res.Files) == 1 {
		data, _ := mw.File(res.Files[0].Name)
		return LucaFile{Name: "masraf_" + res.Files[0].Name, ContentType: luca.ContentType, Data: data, entryFiles: files}, nil
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range res.Files {
		data, _ := mw.File(f.Name)
		w, err := zw.Create("masraf_" + f.Name)
		if err != nil {
			return LucaFile{}, err
		}
		if _, err := w.Write(data); err != nil {
			return LucaFile{}, err
		}
	}
	if err := zw.Close(); err != nil {
		return LucaFile{}, err
	}
	name := "masraf_luca_fis"
	if period != "" {
		name += "_" + period
	}
	return LucaFile{Name: name + ".zip", ContentType: "application/zip", Data: buf.Bytes(), entryFiles: files}, nil
}

// ExportExpensesLuca writes the period's expenses (pending and approved,
// not rejected) as a Luca fiş file (#780). The account is the office's
// choice, else the suggestion shown on the screen; the VAT goes to the
// plan's 191 sub-account of each rate. İşletme defteri / serbest meslek has
// no account codes: ErrInvalid.
func (s *Service) ExportExpensesLuca(ctx context.Context, sc engagementctx.Scope, userID int64, in LucaExportInput) (LucaFile, error) {
	period := strings.TrimSpace(in.Period)
	if !periodq.Valid(period) {
		return LucaFile{}, fmt.Errorf("%w: period must be YYYY-MM", ErrInvalid)
	}
	single, err := singleEntry(ctx, s.q, sc)
	if err != nil {
		return LucaFile{}, err
	}
	if single {
		return LucaFile{}, fmt.Errorf("%w: this ledger has no account codes", ErrInvalid)
	}
	var items []ExpenseView
	for _, st := range []string{"approved", "pending"} {
		page, err := s.Expenses(ctx, sc, ExpenseFilter{Period: period, Status: st, Limit: exportLimit})
		if err != nil {
			return LucaFile{}, err
		}
		items = append(items, page.Items...)
	}
	sg, err := s.suggester(ctx, sc)
	if err != nil {
		return LucaFile{}, err
	}
	var xs []lucaExpense
	skipped := 0
	var rep LucaReport
	// Binek otomobil KKEG oranı ve KDV tercihi ofis ayarından (#780).
	org, err := s.q.GetOrganizationByID(ctx, sc.OrganizationID)
	if err != nil {
		return LucaFile{}, fmt.Errorf("office settings: %w", err)
	}
	kkegShare, kkegVAT := posting.PassengerCarRule(org.Settings)
	// Mükellef fiş hesap ayarları (#1167).
	st, err := receiptAccounts(ctx, s.q, sc)
	if err != nil {
		return LucaFile{}, err
	}
	for _, v := range items {
		e, err := s.q.GetExpenseByUUID(ctx, db.GetExpenseByUUIDParams{TaxpayerID: sc.TaxpayerID, Uuid: v.UUID})
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return LucaFile{}, err
		}
		if !e.ExpenseDate.Valid || !dec(e.Amount).IsPositive() || v.AccountCode == nil || *v.AccountCode == "" {
			skipped++
			reason := LucaSkipNoAccount
			switch {
			case !e.ExpenseDate.Valid:
				reason = LucaSkipNoDate
			case !dec(e.Amount).IsPositive():
				reason = LucaSkipNoAmount
			}
			rep.Skipped = append(rep.Skipped, lucaRow(e.ReceiptNumber.String, e.VendorName.String, e.ExpenseDate.Time, reason, ""))
			continue
		}
		cat, _ := posting.Find(sg.cats, deref(v.CategoryCode))
		pay, err := s.paymentAccount(ctx, s.q, sc, e, sg.plan, st)
		if err != nil {
			return LucaFile{}, err
		}
		x := lucaExpense{
			uuid: e.Uuid, ID: e.Uuid.String(), Date: e.ExpenseDate.Time, Total: dec(e.Amount), Tax: dec(e.TaxAmount),
			TaxRate: decPtr(e.TaxRate), Deductible: e.IsDeductible != "no" && cat.Deductible != "no", ExpenseAccount: *v.AccountCode,
			VATAccount: cat.VATAccountCode, PaymentAccount: pay, VendorName: e.VendorName.String,
			VendorTaxID: e.VendorTaxNumber.String, ReceiptNumber: e.ReceiptNumber.String, CategoryName: cat.Name,
			VatLines: v.VatLines, ReceiptType: e.ReceiptType,
			VATAccounts: st.ExpenseVAT, DescriptionFormat: st.DescriptionFormat,
		}
		if v.AccountSource != nil && autoAccount(*v.AccountSource) {
			x.BaseAccounts = st.ExpenseBase
		}
		car, err := passengerCar(ctx, s.q, sc.TaxpayerID, e)
		if err != nil {
			return LucaFile{}, err
		}
		if car {
			x.KKEGShare, x.KKEGVAT = kkegShare, kkegVAT
			x.KKEGAccount = posting.KKEGAccountFor(x.ExpenseAccount, sg.cats, sg.plan)
		}
		xs = append(xs, x)
	}
	// Çift aktarım koruması (#780, faturalardaki #466 gibi): daha önce
	// Luca'ya gitmiş masraf, bu çıktı için yeniden dahil edilmedikçe girmez.
	keys := make([]string, 0, len(xs))
	for _, x := range xs {
		keys = append(keys, x.key())
	}
	prior, err := s.liveExports(ctx, sc, keys)
	if err != nil {
		return LucaFile{}, err
	}
	xs, confirmed, leftOut := guardExpensesLeft(xs, prior, in.ConfirmDocuments, in.IncludeExported)
	already := len(leftOut)
	for _, x := range leftOut {
		r := x.row(ae.IssueDocumentAlreadyExported, "")
		if m, ok := prior[x.key()]; ok && !m.At.IsZero() {
			r.ExportedAt = m.At.UTC().Format(time.RFC3339)
		}
		rep.AlreadyExported = append(rep.AlreadyExported, r)
	}
	entries, noBreakdown, badXs := lucaEntriesOf(xs, sg.plan)
	bad := len(badXs)
	for _, x := range badXs {
		rep.Skipped = append(rep.Skipped, x.row(LucaSkipUnbalanced, ""))
	}
	byID := map[string]lucaExpense{}
	for _, x := range xs {
		byID[x.ID] = x
	}
	notOpen := 0
	var plan ae.PlanCheck
	var needs []ae.ChartNeed
	if in.Chart != nil && len(entries) > 0 {
		// Luca's own chart first (lucalists.Service.Export does the same).
		cr := in.Chart.Apply(entries, in.DryRun)
		needs = cr.Needs
		ctx = ae.WithJudgedAccounts(ctx, cr.Judged)
		all := entries
		chartPlan := ae.ApplyPlanIssues(entries, cr.Issues)
		entries = chartPlan.Kept
		rep.Skipped, rep.Check = planRows(rep.Skipped, rep.Check, all, chartPlan, byID)
		notOpen += len(chartPlan.Dropped)
	}
	if s.lucaGate != nil && len(entries) > 0 {
		issues, err := s.lucaGate(ctx, sc, luca.Name, entries, true)
		if err != nil {
			return LucaFile{}, err
		}
		all := entries
		plan = ae.ApplyPlanIssues(entries, issues)
		entries = plan.Kept
		rep.Skipped, rep.Check = planRows(rep.Skipped, rep.Check, all, plan, byID)
		if s.lucaPlanKnown != nil {
			known, err := s.lucaPlanKnown(ctx, sc, luca.Name)
			if err != nil {
				return LucaFile{}, err
			}
			rep.PlanUnknown = !known
		}
	}
	counts := func(f LucaFile) LucaFile {
		f.Exported, f.NoBreakdown, f.Skipped, f.AlreadyExported = len(entries), noBreakdown, skipped+bad, already
		f.NotInPlan, f.PlanAccounts = len(plan.Dropped)+notOpen, planAccounts(plan.Dropped)
		f.Report, f.Needs = rep, needs
		return f
	}
	if len(entries) == 0 {
		// Every expense already went to Luca (a second download of the
		// period): say so with the date, not "no expense" (#780).
		var at time.Time
		for _, m := range prior {
			if m.At.After(at) {
				at = m.At
			}
		}
		return counts(LucaFile{}), ae.NothingToExport(ErrNothingToExport, already, at)
	}
	codes := ae.LucaDocTypes(org.Settings)
	if err := ae.CheckLucaDocTypes(entries, codes, in.AllowMissingDocType || in.DryRun); err != nil {
		return LucaFile{}, err
	}
	if in.DryRun {
		return counts(LucaFile{}), nil
	}
	// Günlük gruplama (#1167): the file may put several expenses in one
	// fiş; the trail below still records every expense with its file.
	grouped, members := groupLucaEntries(entries, st.GroupDays, st.MaxLines)
	f, err := lucaFile(period, grouped, codes)
	if err != nil {
		return LucaFile{}, err
	}
	for id, ids := range members {
		for _, m := range ids {
			if file, ok := f.entryFiles[id]; ok {
				f.entryFiles[m] = file
			}
		}
	}
	f.EDefterIncomplete = len(ae.EDefterIssues(entries, codes))
	f = counts(f)
	f.Export = uuid.New()
	tx, err := database.Begin(ctx, s.pool)
	if err != nil {
		return LucaFile{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := s.q.WithTx(tx)
	for _, e := range entries {
		x := byID[e.ID]
		codes := []string{}
		if confirmed[x.key()] {
			codes = []string{ae.IssueDocumentAlreadyExported}
		}
		file := f.entryFiles[e.ID]
		if file == "" {
			file = f.Name
		}
		if err := q.InsertExpenseExportDocument(ctx, db.InsertExpenseExportDocumentParams{
			OrganizationID: sc.OrganizationID, EngagementID: sc.ID, ExportUuid: f.Export, Driver: luca.Name, Period: period,
			FileName: file, DocumentKey: x.key(), ExpenseUuid: x.uuid, DocumentNo: text(x.ReceiptNumber),
			DocumentDate: pgtype.Date{Time: x.Date, Valid: true}, ConfirmedCodes: codes, ExportedBy: optID(userID),
		}); err != nil {
			return LucaFile{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return LucaFile{}, err
	}
	return f, nil
}

// groupAccount reports whether the plan has sub-accounts under code (a
// group account Luca does not take).
func groupAccount(code string, plan []engine.PlanAccount) bool {
	for _, a := range plan {
		if a.IsLeaf && strings.HasPrefix(a.Code, code+".") {
			return true
		}
	}
	return false
}

// bookableRates are the breakdown's rates when their VAT adds up to the
// expense's VAT (a photo receipt may leave an unread rate out: then the
// expense is booked as one VAT line, like one without a breakdown).
func bookableRates(lines []VatLine, tax decimal.Decimal) []posting.VatRate {
	sum := decimal.Zero
	out := make([]posting.VatRate, 0, len(lines))
	for _, l := range lines {
		sum = sum.Add(l.Tax)
		out = append(out, posting.VatRate{Rate: l.Rate, Tax: l.Tax, Base: l.Base})
	}
	if len(out) == 0 || sum.Sub(tax).Abs().GreaterThan(decimal.New(1, -2)) {
		return nil
	}
	return out
}

func (x lucaExpense) key() string { return journals.ExpenseDocumentKey(x.uuid) }

// guardExpenses leaves out the expenses already exported (prior holds their
// document keys) unless this export re-includes them (confirm or all). It
// returns the expenses that go, the re-included keys and how many stayed
// out.
func guardExpenses(xs []lucaExpense, prior map[string]ExportMark, confirm []string, all bool) ([]lucaExpense, map[string]bool, int) {
	out, confirmed, left := guardExpensesLeft(xs, prior, confirm, all)
	return out, confirmed, len(left)
}

// guardExpensesLeft is guardExpenses with the left-out expenses themselves.
func guardExpensesLeft(xs []lucaExpense, prior map[string]ExportMark, confirm []string, all bool) ([]lucaExpense, map[string]bool, []lucaExpense) {
	ok := map[string]bool{}
	for _, c := range confirm {
		ok[strings.ToLower(strings.TrimSpace(c))] = true
	}
	out := xs[:0:0]
	confirmed := map[string]bool{}
	var left []lucaExpense
	for _, x := range xs {
		k := x.key()
		if _, done := prior[k]; done {
			if !all && !ok[k] {
				left = append(left, x)
				continue
			}
			confirmed[k] = true
		}
		out = append(out, x)
	}
	return out, confirmed, left
}

// ExportMark is the latest live export of an expense to Luca (#780): the
// journal export or the Masraflar screen's Luca file.
type ExportMark struct {
	At   time.Time `json:"exported_at"`
	File string    `json:"file_name"`
}

// liveExports returns the latest live Luca export per document key.
func (s *Service) liveExports(ctx context.Context, sc engagementctx.Scope, keys []string) (map[string]ExportMark, error) {
	out := map[string]ExportMark{}
	if len(keys) == 0 {
		return out, nil
	}
	rows, err := s.q.ListLiveDocumentExports(ctx, db.ListLiveDocumentExportsParams{
		OrganizationID: sc.OrganizationID, EngagementID: sc.ID, Driver: luca.Name, DocumentKeys: keys,
	})
	if err != nil {
		return nil, err
	}
	for _, r := range rows { // oldest first: the latest wins
		out[r.DocumentKey] = ExportMark{At: r.CreatedAt.Time, File: r.FileName}
	}
	return out, nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// planRows adds the plan check's rows: an expense left out for a group
// account or an account missing from the plan (one row per reason), and a
// kept one whose account the plan does not have (the setting only warns).
func planRows(skipped, check []LucaRow, entries []ae.Entry, plan ae.PlanCheck, byID map[string]lucaExpense) ([]LucaRow, []LucaRow) {
	for _, e := range entries {
		x := byID[e.ID]
		if _, ok := plan.Dropped[e.ID]; ok {
			group, notOpen, rest := plan.DroppedBy(e.ID)
			if len(group) > 0 {
				skipped = append(skipped, x.row(ae.IssueAccountIsGroup, strings.Join(group, ", ")))
			}
			if len(notOpen) > 0 {
				skipped = append(skipped, x.row(ae.IssueAccountNotOpen, strings.Join(notOpen, ", ")))
			}
			if len(rest) > 0 || len(group)+len(notOpen) == 0 {
				skipped = append(skipped, x.row(planNotInPlan, strings.Join(rest, ", ")))
			}
			continue
		}
		if accs, ok := plan.Warned[e.ID]; ok {
			check = append(check, x.row(planNotInPlan, strings.Join(accs, ", ")))
		}
	}
	return skipped, check
}

// planNotInPlan is the plan gate's issue code (accountplan.CodeNotInPlan).
const planNotInPlan = "ACCOUNT_NOT_IN_TARGET_PLAN"

// planAccounts lists the refused accounts once each, sorted.
func planAccounts(dropped map[string][]string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, accs := range dropped {
		for _, a := range accs {
			if !seen[a] {
				seen[a] = true
				out = append(out, a)
			}
		}
	}
	sort.Strings(out)
	return out
}
