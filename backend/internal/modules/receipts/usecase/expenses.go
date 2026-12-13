package usecase

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/accountingexport"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/accountrules/engine"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/journals"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/extract"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/posting"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/sources"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/dbtx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/ledger"
)

// Posting target types (receipt_postings.target_type).
const (
	TargetExpense    = "expense"
	TargetRetailSale = "retail_sale"
)

// JournalWriter creates journal drafts (*journals.Service).
type JournalWriter interface {
	CreateDraft(ctx context.Context, scope engagementctx.Scope, actorID int64, in journals.DraftInput) (journals.Draft, error)
}

// WithJournals sets where approved receipts become journal drafts (#384).
// Nil: approval only changes the status.
func (s *Service) WithJournals(j JournalWriter) *Service { s.journals = j; return s }

// JournalRef is the draft an approved receipt produced.
type JournalRef struct {
	UUID    uuid.UUID `json:"uuid"`
	EntryNo int32     `json:"entry_no"`
	Status  string    `json:"status"`
}

// ExpenseView is one expense in the office panel.
type ExpenseView struct {
	UUID               uuid.UUID        `json:"uuid"`
	Date               *string          `json:"expense_date"`
	Period             *string          `json:"period"`
	Amount             *decimal.Decimal `json:"amount"`
	TaxAmount          *decimal.Decimal `json:"tax_amount"`
	TaxRate            *decimal.Decimal `json:"tax_rate"`
	TaxExclusiveAmount *decimal.Decimal `json:"tax_exclusive_amount"`
	Currency           string           `json:"currency"`
	Description        string           `json:"description"`
	ReceiptType        string           `json:"receipt_type"`
	// DocumentKind is what the document is (e_fatura | e_arsiv | invoice |
	// receipt), from the UBL ProfileID, the GİB QR code or the model's read,
	// else from the receipt type; nil when unknown.
	DocumentKind      *string          `json:"document_kind"`
	VendorName        *string          `json:"vendor_name"`
	VendorTaxNumber   *string          `json:"vendor_tax_number"`
	ReceiptNumber     *string          `json:"receipt_number"`
	VehiclePlate      *string          `json:"vehicle_plate"`
	PaymentMethod     *string          `json:"payment_method"`
	SourceSystem      string           `json:"source_system"`
	CaptureMethod     string           `json:"capture_method"`
	ApprovalStatus    string           `json:"approval_status"`
	OCRConfidence     *decimal.Decimal `json:"ocr_confidence"`
	HasAttachment     bool             `json:"has_attachment"`
	CategoryCode      *string          `json:"category_code"`
	CategoryName      *string          `json:"category_name"`
	AccountCode       *string          `json:"account_code"`
	AccountSource     *string          `json:"account_source"`
	AccountConfidence *decimal.Decimal `json:"account_confidence"`
	// Suggested: category and account are a proposal, nobody chose them yet.
	Suggested bool `json:"suggested"`
	// VatLines is the per-rate breakdown read from the receipt (#780).
	VatLines []VatLine `json:"vat_lines"`
	// ReceiptRead: the VAT rate lines of a pre-accounting program's expense
	// read from its receipt image (#780): pending, read ("fişten okundu"),
	// mismatch / unreadable ("fiş okunamadı / tutmadı", the program's single
	// rate kept); nil without a receipt image.
	ReceiptRead *string `json:"receipt_read"`
	// ReviewFields are the fields to check ("kontrol et", #780): not read,
	// unreadable or read with low confidence. Empty once decided.
	ReviewFields []string `json:"review_fields"`
	// ReadChecks are the field checks a pending photo / imported expense
	// fails on its current values (extract/legal.go): READ_TAX_ID_INVALID,
	// READ_VAT_RATE_NOT_LEGAL, READ_DATE_IN_FUTURE. A correction clears it.
	ReadChecks []string `json:"read_checks"`
	// Checks are the open receipt-check warnings (Fiş yapay zekâ
	// kontrolleri), shown as a badge on the approval screen.
	Checks  []string    `json:"checks"`
	Journal *JournalRef `json:"journal"`
	// ExportedAt / ExportedFile: the latest live export of the expense to
	// Luca (#780), by the journal export or the Luca file of the Masraflar
	// screen; a second Luca file leaves it out unless re-included.
	ExportedAt   *time.Time `json:"exported_at"`
	ExportedFile *string    `json:"exported_file"`
	ApprovedAt   *time.Time `json:"approved_at"`
	CreatedAt    time.Time  `json:"created_at"`
}

// ExpenseFilter narrows the list.
type ExpenseFilter struct {
	Period   string
	Status   string // pending | approved | rejected
	Category string // code, or "-" for none
	Q        string
	Limit    int32
	Offset   int32
}

// ExpensePage is one page with totals over the whole filter.
type ExpensePage struct {
	Items     []ExpenseView   `json:"items"`
	Total     int64           `json:"total"`
	Pending   int64           `json:"pending"`
	Amount    decimal.Decimal `json:"amount"`
	TaxAmount decimal.Decimal `json:"tax_amount"`
	Limit     int32           `json:"limit"`
	Offset    int32           `json:"offset"`
}

var statuses = map[string]bool{"": true, "pending": true, "approved": true, "rejected": true}

// Expenses lists the taxpayer's expenses with the office's category and
// account (or the suggestion when none is chosen yet).
func (s *Service) Expenses(ctx context.Context, sc engagementctx.Scope, f ExpenseFilter) (ExpensePage, error) {
	if !statuses[f.Status] {
		return ExpensePage{}, fmt.Errorf("%w: status", ErrInvalid)
	}
	p := db.ListEngagementExpensesParams{
		OrganizationID: sc.OrganizationID, EngagementID: sc.ID, TaxpayerID: sc.TaxpayerID,
		Period: text(f.Period), Status: text(f.Status), Category: text(f.Category), Q: text(strings.TrimSpace(f.Q)),
		Lim: f.Limit, Off: f.Offset,
	}
	rows, err := s.q.ListEngagementExpenses(ctx, p)
	if err != nil {
		return ExpensePage{}, err
	}
	sum, err := s.q.SummarizeEngagementExpenses(ctx, db.SummarizeEngagementExpensesParams{
		OrganizationID: p.OrganizationID, EngagementID: p.EngagementID, TaxpayerID: p.TaxpayerID,
		Period: p.Period, Status: p.Status, Category: p.Category, Q: p.Q,
	})
	if err != nil {
		return ExpensePage{}, err
	}
	sg, err := s.suggester(ctx, sc)
	if err != nil {
		return ExpensePage{}, err
	}
	out := ExpensePage{Items: make([]ExpenseView, 0, len(rows)), Total: sum.Total, Pending: sum.Pending,
		Amount: dec(sum.Amount), TaxAmount: dec(sum.TaxAmount), Limit: f.Limit, Offset: f.Offset}
	ids := make([]int64, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ID)
	}
	lines, err := s.expenseVatLines(ctx, sc.TaxpayerID, ids)
	if err != nil {
		return ExpensePage{}, err
	}
	keys := make([]string, 0, len(rows))
	for _, r := range rows {
		keys = append(keys, journals.ExpenseDocumentKey(r.Uuid))
	}
	marks, err := s.liveExports(ctx, sc, keys)
	if err != nil {
		return ExpensePage{}, err
	}
	checks := s.expenseChecks(ctx, sc, ids)
	for _, r := range rows {
		v := sg.view(ctx, r)
		v.VatLines = nonNilLines(lines[r.ID])
		v.ReceiptRead = receiptRead(r)
		v.ReviewFields = expenseReviewFields(r, lines[r.ID])
		v.ReadChecks = expenseReadChecks(r, lines[r.ID])
		v.Checks = nonNilCodes(checks[r.ID])
		v.setExportMark(marks)
		out.Items = append(out.Items, v)
	}
	return out, nil
}

// setExportMark fills ExportedAt / ExportedFile from the live exports.
func (v *ExpenseView) setExportMark(marks map[string]ExportMark) {
	if m, ok := marks[journals.ExpenseDocumentKey(v.UUID)]; ok {
		at, file := m.At, m.File
		v.ExportedAt, v.ExportedFile = &at, &file
	}
}

// expenseVatLines loads the breakdown of the given expenses.
func (s *Service) expenseVatLines(ctx context.Context, taxpayerID int64, ids []int64) (map[int64][]VatLine, error) {
	out := map[int64][]VatLine{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.q.ListExpenseVatLines(ctx, db.ListExpenseVatLinesParams{TaxpayerID: taxpayerID, Ids: ids})
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.ExpenseID] = append(out[r.ExpenseID], VatLine{Rate: dec(r.TaxRate), Base: dec(r.TaxBase), Tax: dec(r.TaxAmount)})
	}
	return out, nil
}

// receiptRead is the receipt read status of a source expense (#780).
func receiptRead(r db.ListEngagementExpensesRow) *string {
	if r.CaptureMethod != "api" {
		return nil
	}
	st, ok := sources.ParseReceiptRead(r.OcrFields)
	if !ok {
		return nil
	}
	return &st.Status
}

func nonNilLines(l []VatLine) []VatLine {
	if l == nil {
		return []VatLine{}
	}
	return l
}

// expenseReviewFields flags what the office should check on a pending
// photo expense (#780).
func expenseReviewFields(r db.ListEngagementExpensesRow, lines []VatLine) []string {
	if r.ApprovalStatus != "pending" || (r.CaptureMethod != "ocr" && r.CaptureMethod != "api") {
		return []string{}
	}
	cur := expenseCurrent(r, lines)
	if r.CaptureMethod == "api" {
		// From a pre-accounting program (Easytrade …): what the program did
		// not send stays empty and is flagged, never guessed (#780).
		return sourceReviewFields(cur)
	}
	out := extract.ReviewFields(extract.KindExpense, extract.Stored(r.OcrFields), cur)
	if out == nil {
		return []string{}
	}
	return out
}

// expenseCurrent is the expense's present value per read field ("" =
// empty), compared with the stored OCR answer.
func expenseCurrent(r db.ListEngagementExpensesRow, lines []VatLine) map[string]string {
	cur := map[string]string{
		extract.FieldVendorTaxNumber: r.VendorTaxNumber.String, extract.FieldVendorName: r.VendorName.String,
		extract.FieldReceiptNumber: r.ReceiptNumber.String, extract.FieldPlate: r.VehiclePlate.String,
		extract.FieldPaymentMethod: r.PaymentMethod.String,
		extract.FieldTotal:         numText(r.Amount), extract.FieldTax: numText(r.TaxAmount), extract.FieldTaxRate: numText(r.TaxRate),
	}
	if r.ExpenseDate.Valid {
		cur[extract.FieldDate] = r.ExpenseDate.Time.Format(time.DateOnly)
	} else {
		cur[extract.FieldDate] = ""
	}
	for _, l := range lines {
		cur["vat_"+l.Rate.String()+"_tax"] = l.Tax.String()
	}
	if len(lines) > 1 {
		// Several rates (read from the receipt, #780): no single rate.
		cur[extract.FieldTaxRate] = "*"
	}
	return cur
}

// expenseReadChecks runs the field checks (vendor VKN / TCKN, VAT rate in
// force on the receipt's date, date after today) on a pending photo or
// imported expense's current values.
func expenseReadChecks(r db.ListEngagementExpensesRow, lines []VatLine) []string {
	out := []string{}
	if r.ApprovalStatus != "pending" || (r.CaptureMethod != "ocr" && r.CaptureMethod != "api") {
		return out
	}
	f := extract.Facts{VendorTaxID: r.VendorTaxNumber.String}
	if r.ExpenseDate.Valid {
		d := r.ExpenseDate.Time
		f.Date = &d
	}
	if r.TaxRate.Valid && r.TaxRate.Int != nil {
		rate := dec(r.TaxRate)
		f.Rate = &rate
	}
	for _, l := range lines {
		f.Rates = append(f.Rates, l.Rate)
	}
	return append(out, extract.CheckCodes(extract.FieldChecks(extract.KindExpense, f))...)
}

// sourceRequired are the fields an imported expense needs for the VAT
// return and the BA/BS list.
var sourceRequired = []string{extract.FieldDate, extract.FieldVendorTaxNumber, extract.FieldVendorName,
	extract.FieldReceiptNumber, extract.FieldTotal, extract.FieldTaxRate}

// sourceReviewFields lists the required fields an imported expense lacks.
func sourceReviewFields(cur map[string]string) []string {
	out := []string{}
	for _, f := range sourceRequired {
		if cur[f] == "" {
			out = append(out, f)
		}
	}
	return out
}

func numText(n pgtype.Numeric) string {
	if !n.Valid || n.Int == nil {
		return ""
	}
	return dec(n).String()
}

// Expense returns one expense.
func (s *Service) Expense(ctx context.Context, sc engagementctx.Scope, id uuid.UUID) (ExpenseView, error) {
	r, err := s.expenseRow(ctx, sc, id)
	if err != nil {
		return ExpenseView{}, err
	}
	sg, err := s.suggester(ctx, sc)
	if err != nil {
		return ExpenseView{}, err
	}
	lines, err := s.expenseVatLines(ctx, sc.TaxpayerID, []int64{r.ID})
	if err != nil {
		return ExpenseView{}, err
	}
	v := sg.view(ctx, r)
	v.VatLines = nonNilLines(lines[r.ID])
	v.ReceiptRead = receiptRead(r)
	v.ReviewFields = expenseReviewFields(r, lines[r.ID])
	v.ReadChecks = expenseReadChecks(r, lines[r.ID])
	v.Checks = nonNilCodes(s.expenseChecks(ctx, sc, []int64{r.ID})[r.ID])
	marks, err := s.liveExports(ctx, sc, []string{journals.ExpenseDocumentKey(r.Uuid)})
	if err != nil {
		return ExpenseView{}, err
	}
	v.setExportMark(marks)
	return v, nil
}

func (s *Service) expenseRow(ctx context.Context, sc engagementctx.Scope, id uuid.UUID) (db.ListEngagementExpensesRow, error) {
	e, err := s.q.GetExpenseByUUID(ctx, db.GetExpenseByUUIDParams{TaxpayerID: sc.TaxpayerID, Uuid: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return db.ListEngagementExpensesRow{}, ErrNotFound
	}
	if err != nil {
		return db.ListEngagementExpensesRow{}, err
	}
	r := expenseToRow(e)
	if p, err := s.q.GetReceiptPosting(ctx, db.GetReceiptPostingParams{OrganizationID: sc.OrganizationID, EngagementID: sc.ID, TargetType: TargetExpense, TargetID: e.ID}); err == nil {
		r.CategoryCode, r.AccountCode, r.AccountSource, r.AccountConfidence = p.CategoryCode, p.AccountCode, p.AccountSource, p.Confidence
		if p.JournalDraftID.Valid {
			if j, err := s.q.GetJournalDraftByID(ctx, db.GetJournalDraftByIDParams{OrganizationID: sc.OrganizationID, EngagementID: sc.ID, ID: p.JournalDraftID.Int64}); err == nil {
				r.JournalUuid = pgtype.UUID{Bytes: j.Uuid, Valid: true}
				r.JournalEntryNo = pgtype.Int4{Int32: j.EntryNo, Valid: true}
				r.JournalStatus = pgtype.Text{String: j.Status, Valid: true}
			}
		}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return db.ListEngagementExpensesRow{}, err
	}
	return r, nil
}

func expenseToRow(e db.Expense) db.ListEngagementExpensesRow {
	return db.ListEngagementExpensesRow{
		ID: e.ID, Uuid: e.Uuid, SourceSystem: e.SourceSystem, CaptureMethod: e.CaptureMethod, ExpenseDate: e.ExpenseDate,
		Period: e.Period, Amount: e.Amount, Currency: e.Currency, TaxRate: e.TaxRate, TaxExclusiveAmount: e.TaxExclusiveAmount,
		TaxAmount: e.TaxAmount, Description: e.Description, ReceiptType: e.ReceiptType, VendorTaxNumber: e.VendorTaxNumber,
		VendorName: e.VendorName, ReceiptNumber: e.ReceiptNumber, VehiclePlate: e.VehiclePlate, PaymentMethod: e.PaymentMethod,
		IsDeductible: e.IsDeductible, ApprovalStatus: e.ApprovalStatus, OcrConfidence: e.OcrConfidence,
		AttachmentID: e.AttachmentID, ApprovedAt: e.ApprovedAt, CreatedAt: e.CreatedAt, OcrFields: e.OcrFields,
	}
}

// suggester holds what the suggestions of one engagement need.
type suggester struct {
	s    *Service
	sc   engagementctx.Scope
	cats []posting.Category
	plan []engine.PlanAccount
	mem  map[string]*posting.Memory
	// tp is the taxpayer memory (#780), loaded on first use.
	tp       *posting.TaxpayerMemory
	tpLoaded bool
	// fuel is the office's fuel station list (#1167); pick the categories
	// with its keywords on the fuel category, used only to pick one.
	fuel posting.FuelVendors
	pick []posting.Category
}

func (s *Service) suggester(ctx context.Context, sc engagementctx.Scope) (*suggester, error) {
	cats, err := s.categories(ctx, sc.OrganizationID, sc.ID)
	if err != nil {
		return nil, err
	}
	plan, err := s.plan(ctx, sc, "770", "760", "780", "689", "191", "100", "102", "108", "309", "320", "600", "391")
	if err != nil {
		return nil, err
	}
	org, err := s.q.GetOrganizationByID(ctx, sc.OrganizationID)
	if err != nil {
		return nil, fmt.Errorf("office settings: %w", err)
	}
	fuel := posting.FuelVendorsFrom(org.Settings)
	return &suggester{s: s, sc: sc, cats: cats, plan: plan, mem: map[string]*posting.Memory{},
		fuel: fuel, pick: posting.WithFuelKeywords(cats, fuel.Extra)}, nil
}

// memory returns the vendor memory for vkn (cached per request).
func (g *suggester) memory(ctx context.Context, vkn string, exclude int64) *posting.Memory {
	if vkn == "" {
		return nil
	}
	if m, ok := g.mem[vkn]; ok {
		return m
	}
	var m *posting.Memory
	if r, err := g.s.q.VendorExpenseMemory(ctx, db.VendorExpenseMemoryParams{
		OrganizationID: g.sc.OrganizationID, EngagementID: g.sc.ID, TaxpayerID: g.sc.TaxpayerID,
		VendorTaxNumber: text(vkn), ExcludeID: exclude,
	}); err == nil && r.AccountCode.Valid {
		m = &posting.Memory{CategoryCode: r.CategoryCode.String, AccountCode: r.AccountCode.String}
	}
	// Kabul edilmiş fiş kuralı (#780) satıcının son hesabından önce gelir.
	if code, err := g.s.q.AcceptedReceiptRule(ctx, db.AcceptedReceiptRuleParams{
		OrganizationID: g.sc.OrganizationID, EngagementID: g.sc.ID, VendorTaxNumber: vkn,
	}); err == nil && code != "" {
		cat := ""
		if m != nil {
			cat = m.CategoryCode
		}
		m = &posting.Memory{CategoryCode: cat, AccountCode: code, Rule: true}
	}
	g.mem[vkn] = m
	return m
}

// taxpayerMemory returns the taxpayer's approved expense history: the last
// account overall and the last per category (cached per request).
func (g *suggester) taxpayerMemory(ctx context.Context, exclude int64) *posting.TaxpayerMemory {
	if g.tpLoaded {
		return g.tp
	}
	g.tpLoaded = true
	tp := &posting.TaxpayerMemory{ByCategory: map[string]string{}}
	if r, err := g.s.q.TaxpayerExpenseMemory(ctx, db.TaxpayerExpenseMemoryParams{
		OrganizationID: g.sc.OrganizationID, EngagementID: g.sc.ID, TaxpayerID: g.sc.TaxpayerID, ExcludeID: exclude,
	}); err == nil && r.AccountCode.Valid {
		tp.Last = &posting.Memory{CategoryCode: r.CategoryCode.String, AccountCode: r.AccountCode.String}
	}
	if rows, err := g.s.q.TaxpayerExpenseCategoryMemory(ctx, db.TaxpayerExpenseCategoryMemoryParams{
		OrganizationID: g.sc.OrganizationID, EngagementID: g.sc.ID, TaxpayerID: g.sc.TaxpayerID, ExcludeID: exclude,
	}); err == nil {
		for _, r := range rows {
			tp.ByCategory[r.CategoryCode.String] = r.AccountCode.String
		}
	}
	if tp.Last == nil && len(tp.ByCategory) == 0 {
		tp = nil
	}
	g.tp = tp
	return g.tp
}

func (g *suggester) suggest(ctx context.Context, r db.ListEngagementExpensesRow) (posting.Suggestion, bool) {
	vendor := g.memory(ctx, r.VendorTaxNumber.String, r.ID)
	var tp *posting.TaxpayerMemory
	if vendor == nil {
		tp = g.taxpayerMemory(ctx, r.ID)
	}
	receiptType := r.ReceiptType
	// A VKN on the office's fuel station list is a fuel receipt (#1167).
	if r.VendorTaxNumber.Valid && len(g.fuel.TaxIDs) > 0 && g.fuel.Match("", r.VendorTaxNumber.String) {
		receiptType = extract.KindFuel
	}
	return posting.SuggestWith(g.pick, receiptType, r.VendorName.String, r.Description, vendor, tp, g.plan)
}

func (g *suggester) view(ctx context.Context, r db.ListEngagementExpensesRow) ExpenseView {
	v := ExpenseView{
		UUID: r.Uuid, Period: str(r.Period), Amount: decPtr(r.Amount), TaxAmount: decPtr(r.TaxAmount), TaxRate: decPtr(r.TaxRate),
		TaxExclusiveAmount: decPtr(r.TaxExclusiveAmount), Currency: r.Currency, Description: r.Description,
		ReceiptType: r.ReceiptType, VendorName: str(r.VendorName), VendorTaxNumber: str(r.VendorTaxNumber),
		ReceiptNumber: str(r.ReceiptNumber), VehiclePlate: str(r.VehiclePlate), PaymentMethod: str(r.PaymentMethod),
		SourceSystem: r.SourceSystem, CaptureMethod: r.CaptureMethod, ApprovalStatus: r.ApprovalStatus,
		OCRConfidence: decPtr(r.OcrConfidence), HasAttachment: r.AttachmentID.Valid,
		CategoryCode: str(r.CategoryCode), AccountCode: str(r.AccountCode), AccountSource: str(r.AccountSource),
		AccountConfidence: decPtr(r.AccountConfidence), CreatedAt: r.CreatedAt.Time,
	}
	if r.ExpenseDate.Valid {
		d := r.ExpenseDate.Time.Format(time.DateOnly)
		v.Date = &d
	}
	if k := extract.StoredDocumentKind(extract.Stored(r.OcrFields), r.ReceiptType); k != "" {
		v.DocumentKind = &k
	}
	if r.ApprovedAt.Valid {
		t := r.ApprovedAt.Time
		v.ApprovedAt = &t
	}
	if r.JournalUuid.Valid {
		v.Journal = &JournalRef{UUID: r.JournalUuid.Bytes, EntryNo: r.JournalEntryNo.Int32, Status: r.JournalStatus.String}
	}
	if v.AccountCode == nil && r.ApprovalStatus == "pending" {
		if sug, ok := g.suggest(ctx, r); ok {
			v.Suggested = true
			v.CategoryCode, v.AccountCode, v.AccountSource = &sug.CategoryCode, &sug.AccountCode, &sug.Source
			c := sug.Confidence
			v.AccountConfidence = &c
		}
	}
	if v.CategoryCode != nil {
		for _, c := range g.cats {
			if c.Code == *v.CategoryCode {
				n := c.Name
				v.CategoryName = &n
			}
		}
	}
	return v
}

// PostingInput is the office's choice for an expense.
type PostingInput struct {
	CategoryCode *string `json:"category_code"`
	AccountCode  *string `json:"account_code"`
}

var accountRe = regexp.MustCompile(`^[0-9]{3}(\.[0-9A-Za-zÇĞİÖŞÜçğıöşü]+)*$`)

// SetExpensePosting stores the category and / or account of a pending
// expense. A category without an account takes the category's account
// (matched to the plan); a typed account is "manual". An expense of a locked
// period is refused (*PeriodLockedError, #1130).
//
// An approved expense whose journal is still a draft takes a new account too
// (#1167, the month screen's code box): the posting and the draft's expense
// lines (the debit lines on the old account) change together; the category
// stays. An approved expense that has no journal at all and did not go to
// Luca with the Masraflar screen's file takes a new account the same way
// (only the posting changes; nothing was booked). An approved expense with
// an approved / exported journal, or one already sent to Luca, is refused
// (ErrState): the journal's approval is taken back first.
func (s *Service) SetExpensePosting(ctx context.Context, sc engagementctx.Scope, id uuid.UUID, userID int64, in PostingInput) (ExpenseView, error) {
	r, err := s.expenseRow(ctx, sc, id)
	if err != nil {
		return ExpenseView{}, err
	}
	approvedDraft := r.ApprovalStatus == "approved" && r.JournalUuid.Valid && r.JournalStatus.String == "draft"
	approvedUnbooked := false
	if r.ApprovalStatus == "approved" && !r.JournalUuid.Valid {
		marks, err := s.liveExports(ctx, sc, []string{journals.ExpenseDocumentKey(r.Uuid)})
		if err != nil {
			return ExpenseView{}, err
		}
		approvedUnbooked = len(marks) == 0
	}
	if r.ApprovalStatus != "pending" && !approvedDraft && !approvedUnbooked {
		return ExpenseView{}, ErrState
	}
	if (approvedDraft || approvedUnbooked) && (in.AccountCode == nil || in.CategoryCode != nil) {
		return ExpenseView{}, ErrState
	}
	sg, err := s.suggester(ctx, sc)
	if err != nil {
		return ExpenseView{}, err
	}
	cat, account, source := r.CategoryCode.String, r.AccountCode.String, r.AccountSource.String
	conf := dec(r.AccountConfidence)
	if in.CategoryCode != nil {
		c, ok := posting.Find(sg.cats, strings.TrimSpace(*in.CategoryCode))
		if !ok {
			return ExpenseView{}, fmt.Errorf("%w: unknown category %q", ErrInvalid, *in.CategoryCode)
		}
		sug := posting.ForCategory(c, sg.plan)
		cat, account, source, conf = c.Code, sug.AccountCode, sug.Source, sug.Confidence
	}
	if in.AccountCode != nil {
		a := strings.TrimSpace(*in.AccountCode)
		if !accountRe.MatchString(a) {
			return ExpenseView{}, fmt.Errorf("%w: account_code must look like 770 or 770.01.001", ErrInvalid)
		}
		account, source, conf = a, posting.SourceManual, posting.ManualConfidence()
	}
	if cat == "" && account == "" {
		return ExpenseView{}, fmt.Errorf("%w: category_code or account_code is required", ErrInvalid)
	}
	tx, err := database.Begin(ctx, s.pool)
	if err != nil {
		return ExpenseView{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := checkOpenPeriods(ctx, tx, sc.TaxpayerID, r.Period.String); err != nil {
		return ExpenseView{}, err
	}
	q := s.q.WithTx(tx)
	p, err := q.UpsertReceiptPosting(ctx, db.UpsertReceiptPostingParams{
		OrganizationID: sc.OrganizationID, EngagementID: sc.ID, TaxpayerID: sc.TaxpayerID, TargetType: TargetExpense, TargetID: r.ID,
		CategoryCode: text(cat), AccountCode: text(account), AccountSource: text(source), Confidence: optNum(conf, account != ""),
		DecidedBy: optID(userID),
	})
	if err != nil {
		return ExpenseView{}, err
	}
	if approvedDraft && p.JournalDraftID.Valid {
		if err := retargetExpenseLines(ctx, q, sc, p.JournalDraftID.Int64, r.AccountCode.String, account); err != nil {
			return ExpenseView{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return ExpenseView{}, err
	}
	return s.Expense(ctx, sc, id)
}

// retargetExpenseLines moves the expense lines of an approved expense's
// draft to the new account: the debit lines on the old account; when none
// is on it (the account came from the taxpayer's rate settings), the debit
// lines that are neither VAT (191) nor KKEG (689). Only a draft changes
// (the query checks); no line to change is ErrState.
func retargetExpenseLines(ctx context.Context, q *db.Queries, sc engagementctx.Scope, draftID int64, oldAccount, account string) error {
	if oldAccount == account {
		return nil
	}
	lines, err := q.ListJournalDraftLines(ctx, db.ListJournalDraftLinesParams{
		OrganizationID: sc.OrganizationID, EngagementID: sc.ID, JournalDraftID: draftID,
	})
	if err != nil {
		return err
	}
	var on, other []int32
	for _, l := range lines {
		if !dec(l.Debit).IsPositive() {
			continue
		}
		switch {
		case oldAccount != "" && l.AccountCode == oldAccount:
			on = append(on, l.LineNo)
		case !strings.HasPrefix(l.AccountCode, "191") && !strings.HasPrefix(l.AccountCode, "689"):
			other = append(other, l.LineNo)
		}
	}
	if len(on) == 0 {
		on = other
	}
	if len(on) == 0 {
		return ErrState
	}
	for _, no := range on {
		n, err := q.SetJournalDraftLineAccount(ctx, db.SetJournalDraftLineAccountParams{
			OrganizationID: sc.OrganizationID, EngagementID: sc.ID, AccountCode: account, DraftID: draftID, LineNo: no,
		})
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrState
		}
	}
	return nil
}

// ErrIncomplete: the expense cannot be booked (no date or amount).
var ErrIncomplete = errors.New("receipts: the record needs a date and an amount before approval")

// DecideExpense approves or rejects a pending expense from the office's
// expense list. Approval fixes the category and account (the suggestion
// when none was chosen) and creates the journal draft.
func (s *Service) DecideExpense(ctx context.Context, sc engagementctx.Scope, id uuid.UUID, userID int64, approve bool) (ExpenseView, error) {
	return s.DecideExpenseWithReason(ctx, sc, id, userID, approve, Rejection{})
}

// DecideExpenseWithReason is DecideExpense with the office's reason for a
// rejection (#780); it reaches the expense's capture when the mükellef sent one.
func (s *Service) DecideExpenseWithReason(ctx context.Context, sc engagementctx.Scope, id uuid.UUID, userID int64, approve bool, rej Rejection) (ExpenseView, error) {
	rej, err := decisionReason(approve, rej)
	if err != nil {
		return ExpenseView{}, err
	}
	e, err := s.q.GetExpenseByUUID(ctx, db.GetExpenseByUUIDParams{TaxpayerID: sc.TaxpayerID, Uuid: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return ExpenseView{}, ErrNotFound
	}
	if err != nil {
		return ExpenseView{}, err
	}
	if e.ApprovalStatus != "pending" {
		return ExpenseView{}, ErrState
	}
	if approve && (!e.ExpenseDate.Valid || !dec(e.Amount).IsPositive()) {
		return ExpenseView{}, ErrIncomplete
	}
	tx, err := database.Begin(ctx, s.pool)
	if err != nil {
		return ExpenseView{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	tctx := dbtx.WithTx(ctx, tx)
	q := s.q.WithTx(tx)
	// The office's decision changes a locked period too (#1130): refused
	// like an edit (409 PERIOD_LOCKED); bulk approval skips such records.
	if err := checkOpenPeriods(ctx, tx, sc.TaxpayerID, e.Period.String); err != nil {
		return ExpenseView{}, err
	}
	status := "rejected"
	if approve {
		status = "approved"
	}
	row, err := q.SetExpenseApprovalByID(tctx, db.SetExpenseApprovalByIDParams{ApprovalStatus: status, ApprovedBy: optID(userID), TaxpayerID: sc.TaxpayerID, ID: e.ID})
	if errors.Is(err, pgx.ErrNoRows) {
		return ExpenseView{}, ErrState
	}
	if err != nil {
		return ExpenseView{}, err
	}
	if err := q.SetCaptureStatusForExpense(tctx, db.SetCaptureStatusForExpenseParams{
		Status:         map[bool]string{true: StatusApproved, false: StatusRejected}[approve],
		OrganizationID: sc.OrganizationID, EngagementID: sc.ID, TaxpayerID: sc.TaxpayerID, ExpenseID: pgtype.Int8{Int64: e.ID, Valid: true},
		RejectReasonCode: rej.dbCode(), RejectReasonText: rej.dbText(),
	}); err != nil {
		return ExpenseView{}, err
	}
	if approve {
		if err := s.postExpense(tctx, q, sc, row, userID); err != nil {
			return ExpenseView{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return ExpenseView{}, err
	}
	s.syncExpenseApproval(ctx, sc, row)
	s.notifyDecision(ctx, sc, byExpense(e.ID), approve, rej)
	return s.Expense(ctx, sc, id)
}

// postExpense fixes the posting of an approved expense and creates its
// journal draft (when a journal writer is set and the expense has a date
// and an amount). It runs in the approval's transaction (ctx carries it).
func (s *Service) postExpense(ctx context.Context, q *db.Queries, sc engagementctx.Scope, e db.Expense, userID int64) error {
	sg, err := s.suggester(ctx, sc)
	if err != nil {
		return err
	}
	r := expenseToRow(e)
	// İşletme defteri / serbest meslek (#780): kategori gider türünü verir;
	// hesap kodu ve yevmiye taslağı yok.
	single, err := singleEntry(ctx, q, sc)
	if err != nil {
		return err
	}
	p, err := q.GetReceiptPosting(ctx, db.GetReceiptPostingParams{OrganizationID: sc.OrganizationID, EngagementID: sc.ID, TargetType: TargetExpense, TargetID: e.ID})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		sug, ok := sg.suggest(ctx, r)
		if !ok {
			return fmt.Errorf("%w: no expense category is active", ErrInvalid)
		}
		account := text(sug.AccountCode)
		if single {
			account = pgtype.Text{}
		}
		p, err = q.UpsertReceiptPosting(ctx, db.UpsertReceiptPostingParams{
			OrganizationID: sc.OrganizationID, EngagementID: sc.ID, TaxpayerID: sc.TaxpayerID, TargetType: TargetExpense, TargetID: e.ID,
			CategoryCode: text(sug.CategoryCode), AccountCode: account, AccountSource: text(sug.Source),
			Confidence: optNum(sug.Confidence, true), DecidedBy: optID(userID),
		})
		if err != nil {
			return err
		}
	case err != nil:
		return err
	}
	if single {
		return nil
	}
	if !p.AccountCode.Valid {
		// A category was chosen without a resolvable account.
		c, ok := posting.Find(sg.cats, p.CategoryCode.String)
		if !ok {
			return fmt.Errorf("%w: the expense has no account code", ErrInvalid)
		}
		p.AccountCode = text(posting.ForCategory(c, sg.plan).AccountCode)
	}
	if s.journals == nil || !e.ExpenseDate.Valid || !dec(e.Amount).IsPositive() {
		return nil
	}
	cat, _ := posting.Find(sg.cats, p.CategoryCode.String)
	deductible := e.IsDeductible != "no" && cat.Deductible != "no"
	vatAccount := cat.VATAccountCode
	// Mükellef fiş hesap ayarları (#1167): kasa / kredi kartı, oran bazında
	// matrah ve KDV hesabı, fiş açıklaması.
	st, err := receiptAccounts(ctx, q, sc)
	if err != nil {
		return err
	}
	payment, err := s.paymentAccount(ctx, q, sc, e, sg.plan, st)
	if err != nil {
		return err
	}
	var baseAccounts posting.RateAccounts
	if autoAccount(p.AccountSource.String) {
		baseAccounts = st.ExpenseBase
	}
	// KDV oran kırılımı (#780): her oran kendi 191 alt hesabına.
	vl, err := q.ListExpenseVatLines(ctx, db.ListExpenseVatLinesParams{TaxpayerID: sc.TaxpayerID, Ids: []int64{e.ID}})
	if err != nil {
		return err
	}
	lines := make([]VatLine, 0, len(vl))
	for _, l := range vl {
		lines = append(lines, VatLine{Rate: dec(l.TaxRate), Base: dec(l.TaxBase), Tax: dec(l.TaxAmount)})
	}
	rates := bookableRates(lines, dec(e.TaxAmount))
	// Binek otomobil (#780): plakası listede binek işaretli fişin giderinin
	// %30'u KKEG satırına.
	var kkegShare decimal.Decimal
	kkegAccount := ""
	car, err := passengerCar(ctx, q, sc.TaxpayerID, e)
	if err != nil {
		return err
	}
	kkegVAT := false
	if car {
		org, err := q.GetOrganizationByID(ctx, sc.OrganizationID)
		if err != nil {
			return fmt.Errorf("office settings: %w", err)
		}
		kkegShare, kkegVAT = posting.PassengerCarRule(org.Settings)
		kkegAccount = posting.KKEGAccountFor(p.AccountCode.String, sg.cats, sg.plan)
	}
	entry, err := posting.ExpenseEntry(posting.ExpenseInput{
		SourceID: "expense:" + e.Uuid.String(), Date: e.ExpenseDate.Time, Total: dec(e.Amount), Tax: dec(e.TaxAmount),
		TaxRate: decPtr(e.TaxRate), Deductible: deductible, ExpenseAccount: p.AccountCode.String, VATAccount: vatAccount,
		PaymentAccount: payment, VendorName: e.VendorName.String, ReceiptNumber: e.ReceiptNumber.String,
		CategoryName: cat.Name, Confidence: dec(p.Confidence), Plan: sg.plan, VatLines: rates,
		KKEGShare: kkegShare, KKEGAccount: kkegAccount, KKEGVAT: kkegVAT, ReceiptType: e.ReceiptType,
		BaseAccounts: baseAccounts, VATAccounts: st.ExpenseVAT, DescriptionFormat: st.DescriptionFormat,
		Tolerance: RoundingTolerance(ctx, q, sc),
	})
	if err != nil {
		return fmt.Errorf("%w: %v", ErrIncomplete, err)
	}
	return s.writeJournal(ctx, q, sc, userID, TargetExpense, e.ID, entry, map[string]any{
		"source": "receipt", "target_type": TargetExpense, "expense_uuid": e.Uuid.String(),
		"category_code": p.CategoryCode.String, "account_source": p.AccountSource.String, "passenger_car": car,
	})
}

// paymentAccount is the credit account of an expense: the payment method's
// main account matched to the plan; on credit (320) the vendor's cari from
// the counterparty memory when known. The taxpayer's cash / credit card
// account (#1167) wins when set.
func (s *Service) paymentAccount(ctx context.Context, q *db.Queries, sc engagementctx.Scope, e db.Expense, plan []engine.PlanAccount, st posting.AccountSettings) (string, error) {
	if acc := st.PaymentAccount(e.PaymentMethod.String); acc != "" {
		return acc, nil
	}
	main, hint := posting.PaymentMain(e.PaymentMethod.String)
	if main == "320" && e.VendorTaxNumber.Valid {
		c, err := q.GetCounterpartyAccount(ctx, db.GetCounterpartyAccountParams{
			OrganizationID: sc.OrganizationID, EngagementID: sc.ID, CounterpartyTaxID: e.VendorTaxNumber.String, MainCode: "320",
		})
		if err == nil {
			return c.AccountCode, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return "", err
		}
		if pr := engine.ProposeCounterparty("320", e.VendorName.String, plan); pr.Existing {
			return pr.AccountCode, nil
		}
	}
	if main != "320" {
		// Mizan hafızası (#780 madde 14): the payment leaf the office used
		// last (ör. 102.02 Garanti, 309.01 şirket kartı).
		code, err := learnedLeaf(ctx, q, sc, "expense:", main, "", plan)
		if err != nil {
			return "", err
		}
		if code != "" {
			return code, nil
		}
	}
	return posting.ResolveLeaf(main, hint, plan).Code, nil
}

// learnedLeaf is the leaf under main of the last receipt journal line
// (prefix "expense:" or "retail_sale:"), of the ÖKC first when okc is
// set; "" when there is none or the plan does not need it.
func learnedLeaf(ctx context.Context, q *db.Queries, sc engagementctx.Scope, prefix, main, okc string, plan []engine.PlanAccount) (string, error) {
	try := []string{""}
	if okc != "" {
		try = []string{okc, ""}
	}
	for _, o := range try {
		code, err := q.LastReceiptLineAccount(ctx, db.LastReceiptLineAccountParams{
			OrganizationID: sc.OrganizationID, EngagementID: sc.ID, SourcePrefix: prefix, MainCode: main, OkcSerial: o,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return "", err
		}
		if posting.LearnedLeaf(code, main, plan) {
			return code, nil
		}
	}
	return "", nil
}

// writeJournal creates the draft and links it to the posting.
func (s *Service) writeJournal(ctx context.Context, q *db.Queries, sc engagementctx.Scope, userID int64, target string, targetID int64, entry posting.Entry, origin map[string]any) error {
	if !entry.Balanced() {
		return fmt.Errorf("%w: the entry does not balance", ErrInvalid)
	}
	in := journals.DraftInput{Type: accountingexport.EntryMahsup, Date: entry.Date, Description: entry.Description,
		DocumentType: entry.DocumentType, Origin: origin}
	for _, l := range entry.Lines {
		c := l.Confidence
		li := journals.LineInput{Account: l.Account, Description: l.Description, Debit: l.Debit, Credit: l.Credit,
			DocumentNo: entry.DocumentNo, SourceKind: posting.SourceKind, SourceID: l.SourceID}
		if !c.IsZero() {
			li.Confidence = &c
		}
		d := entry.Date
		li.DocumentDate = &d
		in.Lines = append(in.Lines, li)
	}
	d, err := s.journals.CreateDraft(ctx, sc, userID, in)
	if err != nil {
		return fmt.Errorf("receipts: journal draft: %w", err)
	}
	jid, err := q.GetJournalDraftIDByUUID(ctx, db.GetJournalDraftIDByUUIDParams{OrganizationID: sc.OrganizationID, EngagementID: sc.ID, Uuid: d.UUID})
	if err != nil {
		return err
	}
	return q.SetReceiptPostingJournal(ctx, db.SetReceiptPostingJournalParams{
		JournalDraftID: pgtype.Int8{Int64: jid, Valid: true}, OrganizationID: sc.OrganizationID, EngagementID: sc.ID,
		TargetType: target, TargetID: targetID,
	})
}

// plan loads the taxpayer's active plan accounts under the given main codes.
func (s *Service) plan(ctx context.Context, sc engagementctx.Scope, mains ...string) ([]engine.PlanAccount, error) {
	target, err := s.q.ActiveAccountPlanTarget(ctx, db.ActiveAccountPlanTargetParams{OrganizationID: sc.OrganizationID, EngagementID: sc.ID})
	if err != nil {
		return nil, err
	}
	rows, err := s.q.ListPlanAccountsForMains(ctx, db.ListPlanAccountsForMainsParams{
		OrganizationID: sc.OrganizationID, EngagementID: sc.ID, Target: target, Mains: mains,
	})
	if err != nil {
		return nil, err
	}
	out := make([]engine.PlanAccount, 0, len(rows))
	for _, r := range rows {
		out = append(out, engine.PlanAccount{Code: r.Code, Name: r.Name, IsLeaf: r.IsLeaf})
	}
	return out, nil
}

func str(t pgtype.Text) *string {
	if !t.Valid {
		return nil
	}
	v := t.String
	return &v
}

func dec(n pgtype.Numeric) decimal.Decimal {
	if !n.Valid || n.Int == nil {
		return decimal.Zero
	}
	return decimal.NewFromBigInt(n.Int, n.Exp)
}

func decPtr(n pgtype.Numeric) *decimal.Decimal {
	if !n.Valid || n.Int == nil {
		return nil
	}
	d := decimal.NewFromBigInt(n.Int, n.Exp)
	return &d
}

// singleEntry reports whether the engagement keeps an işletme defteri or
// serbest meslek kazanç defteri (#780): no account postings, no journal.
func singleEntry(ctx context.Context, q *db.Queries, sc engagementctx.Scope) (bool, error) {
	t, err := ledger.Of(ctx, q, sc.OrganizationID, sc.ID)
	if err != nil {
		return false, err
	}
	return ledger.SingleEntry(t), nil
}

func nonNilCodes(c []string) []string {
	if c == nil {
		return []string{}
	}
	return c
}
