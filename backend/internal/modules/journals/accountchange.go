package journals

// Hesap kodu değişiklik önerisi (#1154, yapay zekâ iş parçacıkları dilim 1):
// "bu dönemin masraf fişlerinde 770 ile başlayan satırları şu koda al" gibi
// bir isteğin değişiklik kümesi. Akış: öneri (süzgece uyan taslak satırlar,
// önce / sonra; hiçbir şey değişmez) → kullanıcının onayı → tek işlemde
// uygulama → en son uygulanan önerinin geri alınması. Yalnız taslak fiş
// satırları değişir; onaylı ya da aktarılmış fişe, kilitli döneme dokunulmaz.
// Luca'ya hiçbir şey gitmez.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/repository"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/periodq"
)

// Account change statuses (chk_journal_account_changes_status).
const (
	AccountChangeProposed = "proposed"
	AccountChangeApplied  = "applied"
	AccountChangeUndone   = "undone"
)

// Account change warnings.
const (
	// WarnPlanMissing: the taxpayer has no account plan loaded, so the
	// target code could not be checked.
	WarnPlanMissing = "plan_missing"
)

// maxAccountChangeList bounds the list of recent proposals.
const maxAccountChangeList = 20

// Errors of the account change flow.
var (
	// ErrNoMatchingLines: no draft line matches the filter.
	ErrNoMatchingLines = errors.New("journals: no draft line matches the filter")
	// ErrTooManyLines: more lines match than one change may hold.
	ErrTooManyLines = errors.New("journals: too many lines match; narrow the filter")
	// ErrAccountNotInPlan: the target code is not in the taxpayer's plan.
	ErrAccountNotInPlan = errors.New("journals: the target account is not in the account plan")
	// ErrAccountIsParent: the target code has sub accounts.
	ErrAccountIsParent = errors.New("journals: the target account has sub accounts")
	// ErrChangeState: the proposal was already applied or undone.
	ErrChangeState = errors.New("journals: the change is not in a state that allows this")
	// ErrChangeNotLatest: only the latest applied change can be undone.
	ErrChangeNotLatest = errors.New("journals: only the latest applied change can be undone")
	// ErrPeriodLocked: the period is locked.
	ErrPeriodLocked = errors.New("journals: the period is locked")
	// ErrPrefixRequired: a proposal needs the start of the current account
	// code, so balancing lines (cash, bank, VAT) are never swept along.
	ErrPrefixRequired = errors.New("journals: account_prefix is required")
)

// prefixRe: an account code prefix ("770", "770.0", "153.01.").
var prefixRe = regexp.MustCompile(`^[0-9][0-9A-Za-z.]*$`)

// AccountChangeFilter selects the draft lines of a change.
type AccountChangeFilter struct {
	Period string `json:"period"`
	// Kind: one of PreviewKinds (expense = masraf fişi …); "" = all.
	Kind string `json:"kind,omitempty"`
	// AccountPrefix: the line's current code starts with it ("770").
	// Required: without it a text that matches a voucher would take every
	// line of it, the balancing cash, bank and VAT lines too.
	AccountPrefix string `json:"account_prefix,omitempty"`
	// Text: the line's description contains it, or the voucher's
	// description does (the latter only together with AccountPrefix, which
	// keeps the voucher's other lines out).
	Text string `json:"text,omitempty"`
}

// AccountChangeInput is a proposal request.
type AccountChangeInput struct {
	AccountChangeFilter
	TargetAccount string `json:"target_account"`
	// Request: where a Co-pilot proposal came from (set by the server only,
	// never read from a request body).
	Request *AccountChangeRequest `json:"-"`
}

// Sources of a proposal's request.
const (
	// RequestSourceCopilot: the AI filled the filter from the user's
	// sentence with the propose_account_change tool (#1154, slice 2).
	RequestSourceCopilot = "copilot"
)

// AccountChangeRequest is what the user asked for, kept with the proposal
// so the audit shows who asked what: the sentence, the tool and the
// arguments the model called it with.
type AccountChangeRequest struct {
	Source   string          `json:"source"`
	Sentence string          `json:"sentence"`
	Tool     string          `json:"tool,omitempty"`
	Args     json.RawMessage `json:"args,omitempty"`
}

// AccountChangeLine is one line of a change: before and after.
type AccountChangeLine struct {
	DraftUUID   uuid.UUID       `json:"draft_uuid"`
	EntryNo     int32           `json:"entry_no"`
	EntryDate   *time.Time      `json:"entry_date,omitempty"`
	Kind        string          `json:"kind"`
	LineNo      int32           `json:"line_no"`
	Description string          `json:"description"`
	Debit       decimal.Decimal `json:"debit"`
	Credit      decimal.Decimal `json:"credit"`
	Before      string          `json:"before"`
	BeforeName  string          `json:"before_name,omitempty"`
	After       string          `json:"after"`
	// Applied: the line changed when the proposal was applied.
	Applied bool `json:"applied"`
	// draftID is stored with the line (never shown).
	DraftID int64 `json:"draft_id,omitempty"`
}

// AccountChange is the API view of a proposal.
type AccountChange struct {
	UUID          uuid.UUID           `json:"uuid"`
	Period        string              `json:"period"`
	Filter        AccountChangeFilter `json:"filter"`
	TargetAccount string              `json:"target_account"`
	TargetName    string              `json:"target_name,omitempty"`
	Status        string              `json:"status"`
	LineCount     int                 `json:"line_count"`
	// SkippedCount: matching lines of approved or exported vouchers (left
	// out: they do not change).
	SkippedCount int        `json:"skipped_count"`
	AppliedCount int        `json:"applied_count"`
	UndoneCount  int        `json:"undone_count"`
	Warnings     []string   `json:"warnings"`
	CreatedAt    time.Time  `json:"created_at"`
	AppliedAt    *time.Time `json:"applied_at,omitempty"`
	UndoneAt     *time.Time `json:"undone_at,omitempty"`
	// Undoable: the latest applied change of the taxpayer.
	Undoable bool `json:"undoable"`
	// Request: the sentence a Co-pilot proposal came from (nil when the
	// filter was filled by hand).
	Request *AccountChangeRequest `json:"request,omitempty"`
	// Lines: only in a single change's view.
	Lines []AccountChangeLine `json:"lines,omitempty"`
}

// foldTR lowers s the Turkish way (İ → i, I → ı) for "contains" matching.
func foldTR(s string) string {
	return strings.ToLowerSpecial(unicode.TurkishCase, strings.TrimSpace(s))
}

// normalize checks and trims a proposal request.
func (in *AccountChangeInput) normalize() error {
	in.Period = strings.TrimSpace(in.Period)
	in.Kind = strings.TrimSpace(in.Kind)
	in.AccountPrefix = strings.TrimSpace(in.AccountPrefix)
	in.Text = strings.TrimSpace(in.Text)
	in.TargetAccount = strings.TrimSpace(in.TargetAccount)
	if !periodq.Valid(in.Period) {
		return fmt.Errorf("%w: period must be YYYY-MM", ErrInvalid)
	}
	if in.Kind != "" {
		ok := false
		for _, k := range PreviewKinds {
			ok = ok || k == in.Kind
		}
		if !ok {
			return fmt.Errorf("%w: unknown kind", ErrInvalid)
		}
	}
	if in.AccountPrefix == "" {
		return ErrPrefixRequired
	}
	if len(in.AccountPrefix) > 64 || !prefixRe.MatchString(in.AccountPrefix) {
		return fmt.Errorf("%w: account_prefix must be the start of an account code (e.g. 770)", ErrInvalid)
	}
	if utf8.RuneCountInString(in.Text) > 100 {
		return fmt.Errorf("%w: text is at most 100 characters", ErrInvalid)
	}
	if len(in.TargetAccount) > 64 || !accountCodeRe.MatchString(in.TargetAccount) {
		return fmt.Errorf("%w: target_account must be a dotted account code (e.g. 770.01)", ErrInvalid)
	}
	return nil
}

// matchAccountChange picks the lines of a change: lines of the given
// vouchers that match the filter and are not on the target code yet.
// Lines of vouchers that are not drafts any more are counted, not taken.
// Without an account prefix nothing matches (normalize refuses it first):
// a change never sweeps a voucher's balancing lines. The text matches the
// line's description, or the voucher's description of a line whose code
// has the prefix.
func matchAccountChange(drafts []db.JournalDraft, lines map[int64][]db.JournalDraftLine, in AccountChangeInput) (out []AccountChangeLine, skipped int) {
	if in.AccountPrefix == "" {
		return nil, 0
	}
	text := foldTR(in.Text)
	for _, d := range drafts {
		kind := previewKind(d.DocumentType.String, d.Origin)
		if in.Kind != "" && kind != in.Kind {
			continue
		}
		draftText := foldTR(d.Description)
		for _, l := range lines[d.ID] {
			if l.AccountCode == in.TargetAccount {
				continue
			}
			if !strings.HasPrefix(l.AccountCode, in.AccountPrefix) {
				continue
			}
			if text != "" && !strings.Contains(foldTR(l.Description), text) && !strings.Contains(draftText, text) {
				continue
			}
			if d.Status != "draft" {
				skipped++
				continue
			}
			row := AccountChangeLine{
				DraftUUID: d.Uuid, DraftID: d.ID, EntryNo: d.EntryNo, Kind: kind, LineNo: l.LineNo,
				Description: l.Description, Debit: repository.Dec(l.Debit), Credit: repository.Dec(l.Credit),
				Before: l.AccountCode, After: in.TargetAccount,
			}
			if row.Description == "" {
				row.Description = d.Description
			}
			if d.EntryDate.Valid {
				t := d.EntryDate.Time
				row.EntryDate = &t
			}
			out = append(out, row)
		}
	}
	return out, skipped
}

// checkTarget checks the target code against the taxpayer's account plan.
func (s *Service) checkTarget(ctx context.Context, q *db.Queries, scope engagementctx.Scope, code string) ([]string, error) {
	t, err := q.JournalAccountChangeTarget(ctx, db.JournalAccountChangeTargetParams{
		OrganizationID: scope.OrganizationID, EngagementID: scope.ID, Code: code,
	})
	if err != nil {
		return nil, err
	}
	switch {
	case !t.HasPlan:
		return []string{WarnPlanMissing}, nil
	case !t.InPlan:
		return nil, ErrAccountNotInPlan
	case !t.IsLeaf:
		return nil, ErrAccountIsParent
	}
	return []string{}, nil
}

// CheckAccountTarget checks a target code against the taxpayer's account
// plan: ErrAccountNotInPlan, ErrAccountIsParent, or the warnings
// (WarnPlanMissing when no plan is loaded).
func (s *Service) CheckAccountTarget(ctx context.Context, scope engagementctx.Scope, code string) ([]string, error) {
	return s.checkTarget(ctx, s.q, scope, strings.TrimSpace(code))
}

// PlanAccount is an account of the taxpayer's plan.
type PlanAccount struct {
	Code string `json:"code"`
	Name string `json:"name"`
	// Leaf: no sub accounts (a voucher line may use it).
	Leaf bool `json:"leaf"`
}

// maxPlanSearch bounds an account plan search.
const maxPlanSearch = 50

// SearchAccountPlan finds accounts of the taxpayer's plan whose code starts
// with q or whose name contains it (Turkish case folding); leafOnly keeps
// the accounts a line may use. An empty q finds nothing.
func (s *Service) SearchAccountPlan(ctx context.Context, scope engagementctx.Scope, q string, leafOnly bool, limit int32) ([]PlanAccount, error) {
	q = strings.NewReplacer("%", "", "_", "", "\\", "").Replace(foldTR(q))
	if q == "" {
		return []PlanAccount{}, nil
	}
	if limit <= 0 || limit > maxPlanSearch {
		limit = maxPlanSearch
	}
	rows, err := s.q.SearchJournalAccountPlan(ctx, db.SearchJournalAccountPlanParams{
		OrganizationID: scope.OrganizationID, EngagementID: scope.ID, Q: q, LeafOnly: leafOnly, Lim: limit,
	})
	if err != nil {
		return nil, err
	}
	out := make([]PlanAccount, 0, len(rows))
	for _, r := range rows {
		out = append(out, PlanAccount{Code: r.Code, Name: r.Name, Leaf: r.IsLeaf})
	}
	return out, nil
}

// ProposeAccountChange builds and records a proposal; nothing changes.
func (s *Service) ProposeAccountChange(ctx context.Context, scope engagementctx.Scope, actorID int64, in AccountChangeInput) (AccountChange, error) {
	if err := in.normalize(); err != nil {
		return AccountChange{}, err
	}
	warnings, err := s.checkTarget(ctx, s.q, scope, in.TargetAccount)
	if err != nil {
		return AccountChange{}, err
	}
	org, eng := scope.OrganizationID, scope.ID
	drafts, err := s.q.ListJournalPreviewDrafts(ctx, db.ListJournalPreviewDraftsParams{
		OrganizationID: org, EngagementID: eng, Period: in.Period, Lim: previewMaxDrafts,
	})
	if err != nil {
		return AccountChange{}, err
	}
	lines := map[int64][]db.JournalDraftLine{}
	if len(drafts) > 0 {
		ids := make([]int64, 0, len(drafts))
		for _, d := range drafts {
			ids = append(ids, d.ID)
		}
		rows, err := s.q.ListJournalPreviewLines(ctx, db.ListJournalPreviewLinesParams{OrganizationID: org, EngagementID: eng, DraftIds: ids})
		if err != nil {
			return AccountChange{}, err
		}
		for _, l := range rows {
			lines[l.JournalDraftID] = append(lines[l.JournalDraftID], l)
		}
	}
	matched, skipped := matchAccountChange(drafts, lines, in)
	if len(matched) == 0 {
		return AccountChange{}, ErrNoMatchingLines
	}
	if len(matched) > MaxLineAccountChanges {
		return AccountChange{}, fmt.Errorf("%w (%d lines, at most %d)", ErrTooManyLines, len(matched), MaxLineAccountChanges)
	}
	codes := []string{in.TargetAccount}
	seen := map[string]bool{in.TargetAccount: true}
	for _, l := range matched {
		if !seen[l.Before] {
			seen[l.Before] = true
			codes = append(codes, l.Before)
		}
	}
	names, err := s.accountNames(ctx, scope, codes)
	if err != nil {
		return AccountChange{}, err
	}
	for i := range matched {
		matched[i].BeforeName = names[matched[i].Before]
	}
	filter, err := json.Marshal(in.AccountChangeFilter)
	if err != nil {
		return AccountChange{}, err
	}
	body, err := json.Marshal(matched)
	if err != nil {
		return AccountChange{}, err
	}
	var request []byte
	if in.Request != nil {
		if request, err = json.Marshal(in.Request); err != nil {
			return AccountChange{}, err
		}
	}
	row, err := s.q.InsertJournalAccountChange(ctx, db.InsertJournalAccountChangeParams{
		OrganizationID: org, EngagementID: eng, Period: in.Period, Filter: filter, TargetAccount: in.TargetAccount,
		LineCount: int32(len(matched)), SkippedCount: int32(skipped), //nolint:gosec // bounded by MaxLineAccountChanges / previewMaxDrafts
		Lines: body, CreatedBy: actor(actorID), Request: request,
	})
	if err != nil {
		return AccountChange{}, err
	}
	v := accountChangeView(row, false)
	v.TargetName = names[in.TargetAccount]
	v.Warnings = warnings
	v.Lines = publicLines(matched)
	return v, nil
}

// publicLines hides the internal draft ids.
func publicLines(ls []AccountChangeLine) []AccountChangeLine {
	out := make([]AccountChangeLine, len(ls))
	for i, l := range ls {
		l.DraftID = 0
		out[i] = l
	}
	return out
}

func accountChangeView(r db.JournalAccountChange, latest bool) AccountChange {
	v := AccountChange{
		UUID: r.Uuid, Period: r.Period, TargetAccount: r.TargetAccount, Status: r.Status,
		LineCount: int(r.LineCount), SkippedCount: int(r.SkippedCount), AppliedCount: int(r.AppliedCount),
		UndoneCount: int(r.UndoneCount), Warnings: []string{}, CreatedAt: r.CreatedAt.Time,
		AppliedAt: tsPtr(r.AppliedAt), UndoneAt: tsPtr(r.UndoneAt), Undoable: latest && r.Status == AccountChangeApplied,
	}
	_ = json.Unmarshal(r.Filter, &v.Filter)
	if len(r.Request) > 0 {
		var req AccountChangeRequest
		if json.Unmarshal(r.Request, &req) == nil && req.Source != "" {
			v.Request = &req
		}
	}
	return v
}

// AccountChangeDetail is one proposal with its lines.
func (s *Service) AccountChangeDetail(ctx context.Context, scope engagementctx.Scope, id uuid.UUID) (AccountChange, error) {
	r, err := s.q.GetJournalAccountChange(ctx, db.GetJournalAccountChangeParams{
		OrganizationID: scope.OrganizationID, EngagementID: scope.ID, Uuid: id,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return AccountChange{}, ErrNotFound
	}
	if err != nil {
		return AccountChange{}, err
	}
	latest, err := s.latestApplied(ctx, s.q, scope)
	if err != nil {
		return AccountChange{}, err
	}
	v := accountChangeView(r, latest == r.Uuid)
	var ls []AccountChangeLine
	if err := json.Unmarshal(r.Lines, &ls); err != nil {
		return AccountChange{}, err
	}
	names, err := s.accountNames(ctx, scope, []string{r.TargetAccount})
	if err != nil {
		return AccountChange{}, err
	}
	v.TargetName = names[r.TargetAccount]
	v.Lines = publicLines(ls)
	return v, nil
}

// AccountChanges lists the taxpayer's latest proposals (without lines);
// period "" lists every period.
func (s *Service) AccountChanges(ctx context.Context, scope engagementctx.Scope, period string) ([]AccountChange, error) {
	rows, err := s.q.ListJournalAccountChanges(ctx, db.ListJournalAccountChangesParams{
		OrganizationID: scope.OrganizationID, EngagementID: scope.ID, Period: period, Lim: maxAccountChangeList,
	})
	if err != nil {
		return nil, err
	}
	latest, err := s.latestApplied(ctx, s.q, scope)
	if err != nil {
		return nil, err
	}
	out := make([]AccountChange, 0, len(rows))
	for _, r := range rows {
		out = append(out, accountChangeView(db.JournalAccountChange{
			Uuid: r.Uuid, Period: r.Period, Filter: r.Filter, TargetAccount: r.TargetAccount, Status: r.Status,
			LineCount: r.LineCount, SkippedCount: r.SkippedCount, CreatedAt: r.CreatedAt, AppliedAt: r.AppliedAt,
			AppliedCount: r.AppliedCount, UndoneAt: r.UndoneAt, UndoneCount: r.UndoneCount,
		}, latest == r.Uuid))
	}
	return out, nil
}

// latestApplied is the uuid of the taxpayer's latest applied change (zero
// when there is none).
func (s *Service) latestApplied(ctx context.Context, q *db.Queries, scope engagementctx.Scope) (uuid.UUID, error) {
	id, err := q.LatestAppliedJournalAccountChange(ctx, db.LatestAppliedJournalAccountChangeParams{
		OrganizationID: scope.OrganizationID, EngagementID: scope.ID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.UUID{}, nil
	}
	return id, err
}

// lockedPeriod reports whether the period is locked.
func lockedPeriod(ctx context.Context, q *db.Queries, scope engagementctx.Scope, period string) (bool, error) {
	_, err := q.GetPeriodLock(ctx, db.GetPeriodLockParams{OrganizationID: scope.OrganizationID, EngagementID: scope.ID, Period: period})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// ApplyAccountChange applies a proposal in one transaction. Each line
// changes only while its voucher is still a draft and the line still has
// the code it had in the proposal; the others are left and counted. The
// target code is checked again against the account plan.
func (s *Service) ApplyAccountChange(ctx context.Context, scope engagementctx.Scope, actorID int64, id uuid.UUID) (AccountChange, error) {
	tx, err := database.Begin(ctx, s.db)
	if err != nil {
		return AccountChange{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := db.New(tx)
	r, err := q.GetJournalAccountChangeForUpdate(ctx, db.GetJournalAccountChangeForUpdateParams{
		OrganizationID: scope.OrganizationID, EngagementID: scope.ID, Uuid: id,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return AccountChange{}, ErrNotFound
	}
	if err != nil {
		return AccountChange{}, err
	}
	if r.Status != AccountChangeProposed {
		return AccountChange{}, ErrChangeState
	}
	if locked, err := lockedPeriod(ctx, q, scope, r.Period); err != nil {
		return AccountChange{}, err
	} else if locked {
		return AccountChange{}, ErrPeriodLocked
	}
	warnings, err := s.checkTarget(ctx, q, scope, r.TargetAccount)
	if err != nil {
		return AccountChange{}, err
	}
	var ls []AccountChangeLine
	if err := json.Unmarshal(r.Lines, &ls); err != nil {
		return AccountChange{}, err
	}
	applied := 0
	for i := range ls {
		n, err := q.SwapJournalDraftLineAccount(ctx, db.SwapJournalDraftLineAccountParams{
			NewCode: r.TargetAccount, OrganizationID: scope.OrganizationID, EngagementID: scope.ID,
			DraftID: ls[i].DraftID, LineNo: ls[i].LineNo, OldCode: ls[i].Before,
		})
		if err != nil {
			return AccountChange{}, err
		}
		ls[i].Applied = n > 0
		if n > 0 {
			applied++
		}
	}
	body, err := json.Marshal(ls)
	if err != nil {
		return AccountChange{}, err
	}
	if err := q.MarkJournalAccountChangeApplied(ctx, db.MarkJournalAccountChangeAppliedParams{
		AppliedBy: actor(actorID), AppliedCount: int32(applied), Lines: body, //nolint:gosec // bounded by MaxLineAccountChanges
		OrganizationID: scope.OrganizationID, EngagementID: scope.ID, ID: r.ID,
	}); err != nil {
		return AccountChange{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return AccountChange{}, err
	}
	v, err := s.AccountChangeDetail(ctx, scope, id)
	if err != nil {
		return AccountChange{}, err
	}
	v.Warnings = warnings
	return v, nil
}

// UndoAccountChange puts the lines of the taxpayer's latest applied change
// back on their earlier codes, in one transaction. A line goes back only
// while its voucher is still a draft and it still has the change's code.
func (s *Service) UndoAccountChange(ctx context.Context, scope engagementctx.Scope, actorID int64, id uuid.UUID) (AccountChange, error) {
	tx, err := database.Begin(ctx, s.db)
	if err != nil {
		return AccountChange{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := db.New(tx)
	r, err := q.GetJournalAccountChangeForUpdate(ctx, db.GetJournalAccountChangeForUpdateParams{
		OrganizationID: scope.OrganizationID, EngagementID: scope.ID, Uuid: id,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return AccountChange{}, ErrNotFound
	}
	if err != nil {
		return AccountChange{}, err
	}
	if r.Status != AccountChangeApplied {
		return AccountChange{}, ErrChangeState
	}
	latest, err := s.latestApplied(ctx, q, scope)
	if err != nil {
		return AccountChange{}, err
	}
	if latest != r.Uuid {
		return AccountChange{}, ErrChangeNotLatest
	}
	if locked, err := lockedPeriod(ctx, q, scope, r.Period); err != nil {
		return AccountChange{}, err
	} else if locked {
		return AccountChange{}, ErrPeriodLocked
	}
	var ls []AccountChangeLine
	if err := json.Unmarshal(r.Lines, &ls); err != nil {
		return AccountChange{}, err
	}
	undone := 0
	for _, l := range ls {
		if !l.Applied {
			continue
		}
		n, err := q.SwapJournalDraftLineAccount(ctx, db.SwapJournalDraftLineAccountParams{
			NewCode: l.Before, OrganizationID: scope.OrganizationID, EngagementID: scope.ID,
			DraftID: l.DraftID, LineNo: l.LineNo, OldCode: r.TargetAccount,
		})
		if err != nil {
			return AccountChange{}, err
		}
		if n > 0 {
			undone++
		}
	}
	if err := q.MarkJournalAccountChangeUndone(ctx, db.MarkJournalAccountChangeUndoneParams{
		UndoneBy: actor(actorID), UndoneCount: int32(undone), //nolint:gosec // bounded by MaxLineAccountChanges
		OrganizationID: scope.OrganizationID, EngagementID: scope.ID, ID: r.ID,
	}); err != nil {
		return AccountChange{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return AccountChange{}, err
	}
	return s.AccountChangeDetail(ctx, scope, id)
}
