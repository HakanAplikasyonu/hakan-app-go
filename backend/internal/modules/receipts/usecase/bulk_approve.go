package usecase

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/extract"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/posting"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/dbtx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
)

// Toplu onay (#780, aday 9): "temiz olanları toplu onayla". Fiş / Z raporu
// onayı tek tek yapılır ve otomatik onay yoktur; bu dosya da otomatik onay
// eklemez. Müşavir önizlemeyi görür (kaç belge, toplam tutar, kaç belge hangi
// nedenle dışarıda kaldı) ve kendisi onaylar. Onay tek işlemdedir (ya hepsi
// ya hiçbiri) ve receipt_bulk_approvals'a yazılır; geri alma yevmiye onayı
// geri alma desenini izler (gerekçe zorunlu, aktarılmış / onaylanmış fiş ya da
// kilitli dönem geri alınmaz).

// Bulk approval defaults.
const (
	// DefaultBulkThreshold is today's "kontrol et" line (extract.ReviewBelow).
	DefaultBulkThreshold = "0.80"
	// MaxBulkThreshold is the strictest office threshold.
	MaxBulkThreshold = "0.99"
	// MaxBulkItems caps one bulk approval.
	MaxBulkItems = 1000
	// bulkGroupSample is how many documents a reason group lists.
	bulkGroupSample = 10
)

// Reasons a pending document stays out of a bulk approval.
const (
	SkipPeriodLocked  = "period_locked"
	SkipOpenWarning   = "open_warning"
	SkipDuplicate     = "possible_duplicate"
	SkipNeedsReview   = "needs_review"
	SkipLowConfidence = "low_confidence"
	SkipAccount       = "account_unclear"
	SkipFutureDate    = "future_date"
	SkipIncomplete    = "incomplete"
)

// SkipReasons is every reason, in the order the preview lists them.
var SkipReasons = []string{SkipPeriodLocked, SkipOpenWarning, SkipDuplicate, SkipNeedsReview,
	SkipLowConfidence, SkipAccount, SkipFutureDate, SkipIncomplete}

// bulkIgnoredWarnings are codes that only say the document waits for a
// decision; every other open warning keeps it out (new codes included).
var bulkIgnoredWarnings = []string{"UNAPPROVED_EXPENSE"}

// Bulk approval errors.
var (
	// ErrBulkOff: the office turned the bulk approval off.
	ErrBulkOff = errors.New("receipts: bulk approval is turned off for this office")
	// ErrBulkStale: a chosen document is no longer clean (changed since the
	// preview); nothing was approved.
	ErrBulkStale = errors.New("receipts: the documents changed since the preview")
	// ErrBulkFailed: one document could not be approved; nothing was.
	ErrBulkFailed = errors.New("receipts: a document could not be approved")
	// ErrUndoBlocked: the bulk approval cannot be taken back.
	ErrUndoBlocked = errors.New("receipts: the bulk approval cannot be undone")
	// ErrUndoReason: undo needs a reason.
	ErrUndoReason = errors.New("receipts: a reason is required to undo the approval")
)

var periodRe = regexp.MustCompile(`^[0-9]{4}-(0[1-9]|1[0-2])$`)

// BulkSettings is the office's bulk approval setting.
type BulkSettings struct {
	Enabled   bool            `json:"enabled"`
	Threshold decimal.Decimal `json:"confidence_threshold"`
	UpdatedAt *time.Time      `json:"updated_at,omitempty"`
}

// BulkSettingsInput changes the setting; nil keeps the value.
type BulkSettingsInput struct {
	Enabled   *bool            `json:"enabled"`
	Threshold *decimal.Decimal `json:"confidence_threshold"`
}

// BulkSettings returns the office's setting; without a row it is on with
// the 0,80 threshold.
func (s *Service) BulkSettings(ctx context.Context, orgID int64) (BulkSettings, error) {
	row, err := s.q.GetReceiptBulkApproveSettings(ctx, orgID)
	if errors.Is(err, pgx.ErrNoRows) {
		return BulkSettings{Enabled: true, Threshold: decimal.RequireFromString(DefaultBulkThreshold)}, nil
	}
	if err != nil {
		return BulkSettings{}, fmt.Errorf("receipt bulk approve settings: %w", err)
	}
	return bulkSettingsOf(row), nil
}

// SaveBulkSettings stores the office's setting. The threshold is 0,80–0,99
// with at most two decimals.
func (s *Service) SaveBulkSettings(ctx context.Context, orgID, actorID int64, in BulkSettingsInput) (BulkSettings, error) {
	cur, err := s.BulkSettings(ctx, orgID)
	if err != nil {
		return BulkSettings{}, err
	}
	if in.Enabled != nil {
		cur.Enabled = *in.Enabled
	}
	if in.Threshold != nil {
		if err := CheckBulkThreshold(*in.Threshold); err != nil {
			return BulkSettings{}, err
		}
		cur.Threshold = *in.Threshold
	}
	row, err := s.q.UpsertReceiptBulkApproveSettings(ctx, db.UpsertReceiptBulkApproveSettingsParams{
		OrganizationID: orgID, Enabled: cur.Enabled, ConfidenceThreshold: toNumeric(cur.Threshold), UpdatedBy: optID(actorID),
	})
	if err != nil {
		return BulkSettings{}, fmt.Errorf("save receipt bulk approve settings: %w", err)
	}
	return bulkSettingsOf(row), nil
}

// CheckBulkThreshold validates an office threshold.
func CheckBulkThreshold(t decimal.Decimal) error {
	lo, hi := decimal.RequireFromString(DefaultBulkThreshold), decimal.RequireFromString(MaxBulkThreshold)
	if t.LessThan(lo) || t.GreaterThan(hi) {
		return fmt.Errorf("%w: confidence_threshold must be between %s and %s", ErrInvalid, lo, hi)
	}
	if !t.Equal(t.Truncate(2)) {
		return fmt.Errorf("%w: confidence_threshold has at most two decimals", ErrInvalid)
	}
	return nil
}

func bulkSettingsOf(row db.ReceiptBulkApproveSetting) BulkSettings {
	out := BulkSettings{Enabled: row.Enabled, Threshold: dec(row.ConfidenceThreshold)}
	if row.UpdatedAt.Valid {
		t := row.UpdatedAt.Time
		out.UpdatedAt = &t
	}
	return out
}

// BulkDocument is one document of a preview.
type BulkDocument struct {
	UUID     uuid.UUID       `json:"uuid"`
	Date     *string         `json:"date"`
	Label    string          `json:"label"`
	Amount   decimal.Decimal `json:"amount"`
	Currency string          `json:"currency"`
	// Reasons are why it stays out (empty for a clean document).
	Reasons []string `json:"reasons"`
	// Warnings are its open warning codes (reason open_warning).
	Warnings []string `json:"warnings"`
}

// BulkGroup is one reason with the documents it keeps out.
type BulkGroup struct {
	Reason string `json:"reason"`
	Count  int    `json:"count"`
	// Documents is a sample (at most 10) of the documents.
	Documents []BulkDocument `json:"documents"`
	// WarningCodes are the open warning codes of the group (open_warning).
	WarningCodes []string `json:"warning_codes"`
}

// BulkPreview is what a bulk approval would do: the clean documents and
// their total, and why the rest stay out (a document with several reasons
// is counted in each group, once in Excluded).
type BulkPreview struct {
	Kind      string          `json:"kind"`
	Period    string          `json:"period"`
	Enabled   bool            `json:"enabled"`
	Threshold decimal.Decimal `json:"confidence_threshold"`
	Count     int             `json:"count"`
	Total     decimal.Decimal `json:"total_amount"`
	Documents []BulkDocument  `json:"documents"`
	Excluded  int             `json:"excluded"`
	Groups    []BulkGroup     `json:"groups"`
}

// BulkApproveInput is the documents of a preview the office approves.
type BulkApproveInput struct {
	Period    string      `json:"period"`
	Documents []uuid.UUID `json:"documents"`
}

// BulkApproval is one bulk approval (the audit record).
type BulkApproval struct {
	UUID       uuid.UUID       `json:"uuid"`
	Kind       string          `json:"kind"`
	Period     string          `json:"period"`
	Count      int             `json:"count"`
	Total      decimal.Decimal `json:"total_amount"`
	Threshold  decimal.Decimal `json:"confidence_threshold"`
	ApprovedAt time.Time       `json:"approved_at"`
	UndoneAt   *time.Time      `json:"undone_at"`
	UndoReason *string         `json:"undo_reason"`
}

// cleanInput is what decides whether one pending document is clean.
type cleanInput struct {
	HasDate      bool
	Date         time.Time
	Today        time.Time
	AmountOK     bool
	Review       []string // fields to check / failed read checks
	Low          []string // fields read under the office threshold
	Warnings     []string // open warning codes
	Duplicate    bool
	PeriodLocked bool
	AccountOK    bool
}

// cleanReasons lists why a document stays out of a bulk approval, in
// SkipReasons order; empty means clean.
func cleanReasons(c cleanInput) []string {
	out := []string{}
	if c.PeriodLocked {
		out = append(out, SkipPeriodLocked)
	}
	if len(c.Warnings) > 0 {
		out = append(out, SkipOpenWarning)
	}
	if c.Duplicate {
		out = append(out, SkipDuplicate)
	}
	if len(c.Review) > 0 {
		out = append(out, SkipNeedsReview)
	}
	if len(c.Low) > 0 {
		out = append(out, SkipLowConfidence)
	}
	if !c.AccountOK {
		out = append(out, SkipAccount)
	}
	if c.HasDate && c.Date.After(c.Today) {
		out = append(out, SkipFutureDate)
	}
	if !c.HasDate || !c.AmountOK {
		out = append(out, SkipIncomplete)
	}
	return out
}

// lowConfidenceFields lists the read fields under the office threshold
// that nobody corrected or confirmed since (the same rules as
// extract.ReviewFields, with the office's threshold).
func lowConfidenceFields(fields map[string]extract.Value, current map[string]string, threshold float64) []string {
	var out []string
	check := slices.Concat(extract.Fields, extract.VatFields, extract.ZFields)
	seen := map[string]bool{}
	for _, f := range check {
		if seen[f] {
			continue
		}
		seen[f] = true
		v, ok := fields[f]
		if !ok || v.Raw == "" || v.Reviewed {
			continue
		}
		if cur, tracked := current[f]; tracked && v.Valid && cur != "" && !sameAmount(cur, v.Value) {
			continue // corrected since
		}
		if v.Confidence < threshold {
			out = append(out, f)
		}
	}
	return out
}

func sameAmount(a, b string) bool {
	if a == b {
		return true
	}
	da, errA := decimal.NewFromString(a)
	db, errB := decimal.NewFromString(b)
	return errA == nil && errB == nil && da.Equal(db)
}

// istanbul is the office's day for "gelecek tarih".
var istanbul = func() *time.Location {
	if l, err := time.LoadLocation("Europe/Istanbul"); err == nil {
		return l
	}
	return time.FixedZone("TRT", 3*60*60)
}()

func todayIn() time.Time {
	n := time.Now().In(istanbul)
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC)
}

// candidate is one pending document with its verdict.
type candidate struct {
	id  int64
	doc BulkDocument
}

func checkKind(kind string) error {
	if kind != TargetExpense && kind != TargetRetailSale {
		return fmt.Errorf("%w: kind must be expense or retail_sale", ErrInvalid)
	}
	return nil
}

func checkPeriod(period string) error {
	if !periodRe.MatchString(period) {
		return fmt.Errorf("%w: period must be YYYY-MM", ErrInvalid)
	}
	return nil
}

// PreviewBulkApprove shows what "temiz olanları toplu onayla" would approve
// in the period. It changes nothing.
func (s *Service) PreviewBulkApprove(ctx context.Context, sc engagementctx.Scope, kind, period string) (BulkPreview, error) {
	if err := checkKind(kind); err != nil {
		return BulkPreview{}, err
	}
	if err := checkPeriod(period); err != nil {
		return BulkPreview{}, err
	}
	st, err := s.BulkSettings(ctx, sc.OrganizationID)
	if err != nil {
		return BulkPreview{}, err
	}
	out := BulkPreview{Kind: kind, Period: period, Enabled: st.Enabled, Threshold: st.Threshold,
		Total: decimal.Zero, Documents: []BulkDocument{}, Groups: []BulkGroup{}}
	if !st.Enabled {
		return out, nil
	}
	cands, err := s.bulkCandidates(ctx, sc, kind, period, st.Threshold)
	if err != nil {
		return BulkPreview{}, err
	}
	groups := map[string]*BulkGroup{}
	for _, c := range cands {
		if len(c.doc.Reasons) == 0 {
			out.Count++
			out.Total = out.Total.Add(c.doc.Amount)
			out.Documents = append(out.Documents, c.doc)
			continue
		}
		out.Excluded++
		for _, r := range c.doc.Reasons {
			g, ok := groups[r]
			if !ok {
				g = &BulkGroup{Reason: r, Documents: []BulkDocument{}, WarningCodes: []string{}}
				groups[r] = g
			}
			g.Count++
			if len(g.Documents) < bulkGroupSample {
				g.Documents = append(g.Documents, c.doc)
			}
			if r == SkipOpenWarning {
				for _, w := range c.doc.Warnings {
					if !slices.Contains(g.WarningCodes, w) {
						g.WarningCodes = append(g.WarningCodes, w)
					}
				}
			}
		}
	}
	for _, r := range SkipReasons {
		if g, ok := groups[r]; ok {
			sort.Strings(g.WarningCodes)
			out.Groups = append(out.Groups, *g)
		}
	}
	return out, nil
}

// bulkCandidates evaluates every pending document of the period.
func (s *Service) bulkCandidates(ctx context.Context, sc engagementctx.Scope, kind, period string, threshold decimal.Decimal) ([]candidate, error) {
	locked := false
	if _, err := s.q.GetPeriodLock(ctx, db.GetPeriodLockParams{OrganizationID: sc.OrganizationID, EngagementID: sc.ID, Period: period}); err == nil {
		locked = true
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	single, err := singleEntry(ctx, s.q, sc)
	if err != nil {
		return nil, err
	}
	th, _ := threshold.Float64()
	base := cleanInput{Today: todayIn(), PeriodLocked: locked}
	if kind == TargetExpense {
		return s.expenseCandidates(ctx, sc, period, th, threshold, single, base)
	}
	return s.retailCandidates(ctx, sc, period, th, single, base)
}

func (s *Service) openWarnings(ctx context.Context, sc engagementctx.Scope, entity string, ids []int64) (map[int64][]string, error) {
	out := map[int64][]string{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.q.ListOpenWarningsForEntities(ctx, db.ListOpenWarningsForEntitiesParams{
		OrganizationID: sc.OrganizationID, EngagementID: sc.ID, EntityType: entity, Ids: ids, Ignore: bulkIgnoredWarnings,
	})
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.EntityID] = r.Codes
	}
	return out, nil
}

func idSet(ids []int64) map[int64]bool {
	out := make(map[int64]bool, len(ids))
	for _, id := range ids {
		out[id] = true
	}
	return out
}

func (s *Service) expenseCandidates(ctx context.Context, sc engagementctx.Scope, period string, th float64, threshold decimal.Decimal, single bool, base cleanInput) ([]candidate, error) {
	rows, err := s.q.ListEngagementExpenses(ctx, db.ListEngagementExpensesParams{
		OrganizationID: sc.OrganizationID, EngagementID: sc.ID, TaxpayerID: sc.TaxpayerID,
		Period: text(period), Status: text("pending"), Lim: MaxBulkItems, Off: 0,
	})
	if err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ID)
	}
	lines, err := s.expenseVatLines(ctx, sc.TaxpayerID, ids)
	if err != nil {
		return nil, err
	}
	warns, err := s.openWarnings(ctx, sc, TargetExpense, ids)
	if err != nil {
		return nil, err
	}
	dups, err := s.q.ListPossibleDuplicateExpenses(ctx, db.ListPossibleDuplicateExpensesParams{TaxpayerID: sc.TaxpayerID, Ids: ids})
	if err != nil {
		return nil, err
	}
	dup := idSet(dups)
	sg, err := s.suggester(ctx, sc)
	if err != nil {
		return nil, err
	}
	out := make([]candidate, 0, len(rows))
	for _, r := range rows {
		c := base
		c.HasDate, c.AmountOK = r.ExpenseDate.Valid, dec(r.Amount).IsPositive()
		if r.ExpenseDate.Valid {
			c.Date = r.ExpenseDate.Time
		}
		c.Review = slices.Concat(expenseReviewFields(r, lines[r.ID]), expenseReadChecks(r, lines[r.ID]))
		if r.CaptureMethod == "ocr" {
			c.Low = lowConfidenceFields(extract.Stored(r.OcrFields), expenseCurrent(r, lines[r.ID]), th)
		}
		c.Warnings = warns[r.ID]
		c.Duplicate = dup[r.ID]
		c.AccountOK = expenseAccountOK(ctx, sg, r, threshold, single)
		doc := BulkDocument{UUID: r.Uuid, Label: expenseLabel(r), Amount: dec(r.Amount), Currency: r.Currency,
			Reasons: cleanReasons(c), Warnings: nonNilCodes(c.Warnings)}
		if r.ExpenseDate.Valid {
			d := r.ExpenseDate.Time.Format(time.DateOnly)
			doc.Date = &d
		}
		out = append(out, candidate{id: r.ID, doc: doc})
	}
	return out, nil
}

// expenseAccountOK: the office chose the category / account, or the
// suggestion is a specific category (not "genel") whose account was found
// with at least the office threshold (vendor memory, the plan). İşletme
// defteri needs only the category.
func expenseAccountOK(ctx context.Context, sg *suggester, r db.ListEngagementExpensesRow, threshold decimal.Decimal, single bool) bool {
	if r.AccountCode.Valid && r.AccountCode.String != "" {
		return true
	}
	if r.CategoryCode.Valid && r.CategoryCode.String != "" {
		_, ok := posting.Find(sg.cats, r.CategoryCode.String)
		return ok
	}
	sug, ok := sg.suggest(ctx, r)
	if !ok || sug.CategoryCode == "" || sug.CategoryCode == posting.FallbackCategory {
		return false
	}
	return single || (sug.AccountCode != "" && !sug.Confidence.LessThan(threshold))
}

func expenseLabel(r db.ListEngagementExpensesRow) string {
	for _, s := range []string{r.VendorName.String, r.Description, r.ReceiptNumber.String} {
		if t := strings.TrimSpace(s); t != "" {
			return t
		}
	}
	return ""
}

func (s *Service) retailCandidates(ctx context.Context, sc engagementctx.Scope, period string, th float64, single bool, base cleanInput) ([]candidate, error) {
	rows, err := s.q.ListEngagementRetailSales(ctx, db.ListEngagementRetailSalesParams{
		OrganizationID: sc.OrganizationID, EngagementID: sc.ID, TaxpayerID: sc.TaxpayerID,
		Period: text(period), Status: text("pending"), Lim: MaxBulkItems, Off: 0,
	})
	if err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ID)
	}
	lines, err := s.vatLines(ctx, sc.TaxpayerID, ids)
	if err != nil {
		return nil, err
	}
	warns, err := s.openWarnings(ctx, sc, TargetRetailSale, ids)
	if err != nil {
		return nil, err
	}
	dups, err := s.q.ListPossibleDuplicateRetailSales(ctx, db.ListPossibleDuplicateRetailSalesParams{TaxpayerID: sc.TaxpayerID, Ids: ids})
	if err != nil {
		return nil, err
	}
	dup := idSet(dups)
	accounts, err := s.zAccounts(ctx, sc, single)
	if err != nil {
		return nil, err
	}
	out := make([]candidate, 0, len(rows))
	tol := *RoundingTolerance(ctx, s.q, sc)
	for _, r := range rows {
		v := retailView(r, lines[r.ID], tol)
		c := base
		c.HasDate, c.AmountOK = r.SaleDate.Valid, dec(r.TotalAmount).IsPositive()
		if r.SaleDate.Valid {
			c.Date = r.SaleDate.Time
		}
		c.Review = slices.Concat(v.ReviewFields, v.ReadChecks)
		if v.BreakdownMismatch {
			c.Review = append(c.Review, "breakdown")
		}
		if r.CaptureMethod == "ocr" {
			c.Low = lowConfidenceFields(extract.Stored(r.OcrFields), retailCurrent(r, lines[r.ID]), th)
		}
		c.Warnings = warns[r.ID]
		c.Duplicate = dup[r.ID]
		c.AccountOK = accounts(r, lines[r.ID])
		doc := BulkDocument{UUID: r.Uuid, Label: retailLabel(r), Amount: dec(r.TotalAmount), Currency: r.Currency,
			Reasons: cleanReasons(c), Warnings: nonNilCodes(c.Warnings)}
		if r.SaleDate.Valid {
			d := r.SaleDate.Time.Format(time.DateOnly)
			doc.Date = &d
		}
		out = append(out, candidate{id: r.ID, doc: doc})
	}
	return out, nil
}

// zAccounts reports whether a Z report's sales entry can be built (100 /
// 108 – 600 – 391 found in the plan, the breakdown adds up): the same
// posting.ZEntry the approval runs. İşletme defteri has no entry.
func (s *Service) zAccounts(ctx context.Context, sc engagementctx.Scope, single bool) (func(db.ListEngagementRetailSalesRow, []VatLine) bool, error) {
	if single {
		return func(db.ListEngagementRetailSalesRow, []VatLine) bool { return true }, nil
	}
	plan, err := s.plan(ctx, sc, "100", "108", "600", "391")
	if err != nil {
		return nil, err
	}
	tol := RoundingTolerance(ctx, s.q, sc)
	return func(r db.ListEngagementRetailSalesRow, lines []VatLine) bool {
		if !r.SaleDate.Valid || !dec(r.TotalAmount).IsPositive() {
			return true // reported as incomplete
		}
		in := posting.ZInput{SourceID: "retail_sale:" + r.Uuid.String(), Date: r.SaleDate.Time, ZNumber: r.ZReportNumber.String,
			OKC: r.OkcSerialNumber.String, Total: dec(r.TotalAmount), Tax: dec(r.TaxAmount), Cash: decPtr(r.CashAmount),
			Card: decPtr(r.CardAmount), Plan: plan, Tolerance: tol}
		for _, l := range lines {
			in.Lines = append(in.Lines, posting.ZVatLine{Rate: l.Rate, Base: l.Base, Tax: l.Tax})
		}
		e, err := posting.ZEntry(in)
		return err == nil && e.Balanced()
	}, nil
}

func retailLabel(r db.ListEngagementRetailSalesRow) string {
	parts := []string{}
	if r.OkcSerialNumber.Valid && r.OkcSerialNumber.String != "" {
		parts = append(parts, r.OkcSerialNumber.String)
	}
	if r.ZReportNumber.Valid && r.ZReportNumber.String != "" {
		parts = append(parts, "Z "+r.ZReportNumber.String)
	}
	return strings.Join(parts, " · ")
}

// BulkApprove approves the chosen clean documents of a preview in one
// transaction: all of them or none. A document that is no longer clean
// (changed since the preview) refuses the whole request (ErrBulkStale); a
// document whose approval fails rolls every approval back (ErrBulkFailed).
// The bulk approval is recorded with who, how many, the total and the
// threshold.
func (s *Service) BulkApprove(ctx context.Context, sc engagementctx.Scope, kind string, userID int64, in BulkApproveInput) (BulkApproval, error) {
	if err := checkKind(kind); err != nil {
		return BulkApproval{}, err
	}
	if err := checkPeriod(in.Period); err != nil {
		return BulkApproval{}, err
	}
	if len(in.Documents) == 0 {
		return BulkApproval{}, fmt.Errorf("%w: documents is required", ErrInvalid)
	}
	if len(in.Documents) > MaxBulkItems {
		return BulkApproval{}, fmt.Errorf("%w: at most %d documents", ErrInvalid, MaxBulkItems)
	}
	st, err := s.BulkSettings(ctx, sc.OrganizationID)
	if err != nil {
		return BulkApproval{}, err
	}
	if !st.Enabled {
		return BulkApproval{}, ErrBulkOff
	}
	cands, err := s.bulkCandidates(ctx, sc, kind, in.Period, st.Threshold)
	if err != nil {
		return BulkApproval{}, err
	}
	byUUID := make(map[uuid.UUID]candidate, len(cands))
	for _, c := range cands {
		byUUID[c.doc.UUID] = c
	}
	chosen := make([]candidate, 0, len(in.Documents))
	seen := map[uuid.UUID]bool{}
	for _, id := range in.Documents {
		if seen[id] {
			return BulkApproval{}, fmt.Errorf("%w: document %s is given twice", ErrInvalid, id)
		}
		seen[id] = true
		c, ok := byUUID[id]
		if !ok || len(c.doc.Reasons) > 0 {
			return BulkApproval{}, fmt.Errorf("%w: document %s is not clean any more", ErrBulkStale, id)
		}
		chosen = append(chosen, c)
	}
	tx, err := database.Begin(ctx, s.pool)
	if err != nil {
		return BulkApproval{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	tctx := dbtx.WithTx(ctx, tx)
	q := s.q.WithTx(tx)
	total := decimal.Zero
	ids := make([]int64, 0, len(chosen))
	var approved []db.Expense
	for _, c := range chosen {
		if kind == TargetExpense {
			e, err := s.approveExpenseIn(tctx, q, sc, c.id, userID)
			if err != nil {
				return BulkApproval{}, fmt.Errorf("%w: %s: %v", ErrBulkFailed, c.doc.Label, err)
			}
			approved = append(approved, e)
		} else if err := s.approveRetailIn(tctx, q, sc, c.id, userID); err != nil {
			return BulkApproval{}, fmt.Errorf("%w: %s: %v", ErrBulkFailed, c.doc.Label, err)
		}
		total = total.Add(c.doc.Amount)
		ids = append(ids, c.id)
	}
	row, err := q.InsertReceiptBulkApproval(tctx, db.InsertReceiptBulkApprovalParams{
		OrganizationID: sc.OrganizationID, EngagementID: sc.ID, TaxpayerID: sc.TaxpayerID, TargetType: kind,
		Period: in.Period, ConfidenceThreshold: toNumeric(st.Threshold), ItemCount: int32(len(ids)), // #nosec G115 -- at most MaxBulkItems
		TotalAmount: toNumeric(total), TargetIds: ids, ApprovedBy: optID(userID),
	})
	if err != nil {
		return BulkApproval{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return BulkApproval{}, err
	}
	for _, e := range approved {
		s.syncExpenseApproval(ctx, sc, e)
	}
	for _, id := range ids {
		if kind == TargetExpense {
			s.notifyDecision(ctx, sc, byExpense(id), true, Rejection{})
		} else {
			s.notifyDecision(ctx, sc, byRetailSale(id), true, Rejection{})
		}
	}
	return bulkApprovalOf(row), nil
}

// approveExpenseIn is the approval of one pending expense in the caller's
// transaction (DecideExpenseWithReason's steps).
func (s *Service) approveExpenseIn(ctx context.Context, q *db.Queries, sc engagementctx.Scope, id, userID int64) (db.Expense, error) {
	row, err := q.SetExpenseApprovalByID(ctx, db.SetExpenseApprovalByIDParams{ApprovalStatus: "approved", ApprovedBy: optID(userID), TaxpayerID: sc.TaxpayerID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return db.Expense{}, ErrState
	}
	if err != nil {
		return db.Expense{}, err
	}
	if err := q.SetCaptureStatusForExpense(ctx, db.SetCaptureStatusForExpenseParams{
		Status: StatusApproved, OrganizationID: sc.OrganizationID, EngagementID: sc.ID, TaxpayerID: sc.TaxpayerID,
		ExpenseID: pgtype.Int8{Int64: id, Valid: true},
	}); err != nil {
		return db.Expense{}, err
	}
	if err := s.postExpense(ctx, q, sc, row, userID); err != nil {
		return db.Expense{}, err
	}
	return row, nil
}

// approveRetailIn is the approval of one pending Z report in the caller's
// transaction (DecideRetailSaleWithReason's steps).
func (s *Service) approveRetailIn(ctx context.Context, q *db.Queries, sc engagementctx.Scope, id, userID int64) error {
	row, err := q.SetRetailSaleApproval(ctx, db.SetRetailSaleApprovalParams{ApprovalStatus: "approved", ApprovedBy: optID(userID), TaxpayerID: sc.TaxpayerID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrState
	}
	if err != nil {
		return err
	}
	if err := q.SetCaptureStatusForRetailSale(ctx, db.SetCaptureStatusForRetailSaleParams{
		Status: StatusApproved, OrganizationID: sc.OrganizationID, EngagementID: sc.ID, TaxpayerID: sc.TaxpayerID,
		RetailSaleID: pgtype.Int8{Int64: id, Valid: true},
	}); err != nil {
		return err
	}
	return s.postRetailSale(ctx, q, sc, row, userID)
}

func bulkApprovalOf(r db.ReceiptBulkApproval) BulkApproval {
	out := BulkApproval{UUID: r.Uuid, Kind: r.TargetType, Period: r.Period, Count: int(r.ItemCount),
		Total: dec(r.TotalAmount), Threshold: dec(r.ConfidenceThreshold), ApprovedAt: r.CreatedAt.Time,
		UndoReason: str(r.UndoReason)}
	if r.UndoneAt.Valid {
		t := r.UndoneAt.Time
		out.UndoneAt = &t
	}
	return out
}

// BulkApprovals lists the latest bulk approvals of the period (newest first);
// an empty kind lists expenses and Z reports together.
func (s *Service) BulkApprovals(ctx context.Context, sc engagementctx.Scope, kind, period string) ([]BulkApproval, error) {
	var target pgtype.Text
	if kind != "" {
		if err := checkKind(kind); err != nil {
			return nil, err
		}
		target = pgtype.Text{String: kind, Valid: true}
	}
	if err := checkPeriod(period); err != nil {
		return nil, err
	}
	rows, err := s.q.ListReceiptBulkApprovals(ctx, db.ListReceiptBulkApprovalsParams{
		OrganizationID: sc.OrganizationID, EngagementID: sc.ID, TargetType: target, Period: period, Lim: 5,
	})
	if err != nil {
		return nil, err
	}
	out := make([]BulkApproval, 0, len(rows))
	for _, r := range rows {
		out = append(out, bulkApprovalOf(r))
	}
	return out, nil
}

// UndoBulkApproval takes a bulk approval back (the journal approval revert
// pattern, #566): a reason is required; every document waits for approval
// again and its journal draft is removed. It is refused, and nothing
// changes, when the period is locked, a journal draft was approved or
// exported (take that back on the Yevmiye screen first) or a document is no
// longer approved. Who, when and why stay on the record.
func (s *Service) UndoBulkApproval(ctx context.Context, sc engagementctx.Scope, id uuid.UUID, userID int64, reason string) (BulkApproval, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return BulkApproval{}, ErrUndoReason
	}
	if len([]rune(reason)) > MaxRejectReasonRunes {
		return BulkApproval{}, fmt.Errorf("%w: reason is longer than %d characters", ErrInvalid, MaxRejectReasonRunes)
	}
	b, err := s.q.GetReceiptBulkApproval(ctx, db.GetReceiptBulkApprovalParams{OrganizationID: sc.OrganizationID, EngagementID: sc.ID, Uuid: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return BulkApproval{}, ErrNotFound
	}
	if err != nil {
		return BulkApproval{}, err
	}
	if b.UndoneAt.Valid {
		return BulkApproval{}, fmt.Errorf("%w: the bulk approval was already undone", ErrState)
	}
	if _, err := s.q.GetPeriodLock(ctx, db.GetPeriodLockParams{OrganizationID: sc.OrganizationID, EngagementID: sc.ID, Period: b.Period}); err == nil {
		return BulkApproval{}, fmt.Errorf("%w: period %s is locked", ErrUndoBlocked, b.Period)
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return BulkApproval{}, err
	}
	journals, err := s.q.ListBulkApprovalJournals(ctx, db.ListBulkApprovalJournalsParams{
		OrganizationID: sc.OrganizationID, EngagementID: sc.ID, TargetType: b.TargetType, TargetIds: b.TargetIds,
	})
	if err != nil {
		return BulkApproval{}, err
	}
	if blocked := blockedJournals(journals); len(blocked) > 0 {
		return BulkApproval{}, fmt.Errorf("%w: journal entries %s are approved or exported", ErrUndoBlocked, strings.Join(blocked, ", "))
	}
	tx, err := database.Begin(ctx, s.pool)
	if err != nil {
		return BulkApproval{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	tctx := dbtx.WithTx(ctx, tx)
	q := s.q.WithTx(tx)
	var n int64
	if b.TargetType == TargetExpense {
		n, err = q.RevertExpenseApprovals(tctx, db.RevertExpenseApprovalsParams{TaxpayerID: sc.TaxpayerID, Ids: b.TargetIds})
	} else {
		n, err = q.RevertRetailSaleApprovals(tctx, db.RevertRetailSaleApprovalsParams{TaxpayerID: sc.TaxpayerID, Ids: b.TargetIds})
	}
	if err != nil {
		return BulkApproval{}, err
	}
	if n != int64(len(b.TargetIds)) {
		return BulkApproval{}, fmt.Errorf("%w: %d of %d documents are no longer approved", ErrUndoBlocked, int64(len(b.TargetIds))-n, len(b.TargetIds))
	}
	deleted, err := q.DeleteBulkApprovalJournalDrafts(tctx, db.DeleteBulkApprovalJournalDraftsParams{
		OrganizationID: sc.OrganizationID, EngagementID: sc.ID, TargetType: b.TargetType, TargetIds: b.TargetIds,
	})
	if err != nil {
		return BulkApproval{}, err
	}
	if deleted != int64(len(journals)) {
		return BulkApproval{}, fmt.Errorf("%w: a journal entry changed meanwhile", ErrUndoBlocked)
	}
	if b.TargetType == TargetExpense {
		err = q.RevertCaptureStatusForExpenses(tctx, db.RevertCaptureStatusForExpensesParams{
			OrganizationID: sc.OrganizationID, EngagementID: sc.ID, TaxpayerID: sc.TaxpayerID, Ids: b.TargetIds})
	} else {
		err = q.RevertCaptureStatusForRetailSales(tctx, db.RevertCaptureStatusForRetailSalesParams{
			OrganizationID: sc.OrganizationID, EngagementID: sc.ID, TaxpayerID: sc.TaxpayerID, Ids: b.TargetIds})
	}
	if err != nil {
		return BulkApproval{}, err
	}
	marked, err := q.MarkReceiptBulkApprovalUndone(tctx, db.MarkReceiptBulkApprovalUndoneParams{
		UndoneBy: optID(userID), UndoReason: text(reason), OrganizationID: sc.OrganizationID, EngagementID: sc.ID, ID: b.ID,
	})
	if err != nil {
		return BulkApproval{}, err
	}
	if marked == 0 {
		return BulkApproval{}, fmt.Errorf("%w: the bulk approval was already undone", ErrState)
	}
	if err := tx.Commit(ctx); err != nil {
		return BulkApproval{}, err
	}
	if b.TargetType == TargetExpense {
		for _, eid := range b.TargetIds {
			s.syncExpenseApprovalByID(ctx, sc, eid)
		}
	}
	b, err = s.q.GetReceiptBulkApproval(ctx, db.GetReceiptBulkApprovalParams{OrganizationID: sc.OrganizationID, EngagementID: sc.ID, Uuid: id})
	if err != nil {
		return BulkApproval{}, err
	}
	return bulkApprovalOf(b), nil
}

// blockedJournals lists the journal entries ("#12") an undo must not
// touch: approved, exported or sent to the program.
func blockedJournals(rows []db.ListBulkApprovalJournalsRow) []string {
	var out []string
	for _, j := range rows {
		if j.Status != "draft" || j.Exported {
			out = append(out, fmt.Sprintf("#%d", j.EntryNo))
		}
	}
	return out
}
