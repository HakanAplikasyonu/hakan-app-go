package agenttasks

// Luca'dan kurulum (göç 000283). An office that starts with HAKAN and
// already keeps its taxpayers in Luca brings in what Luca knows:
//
//   - The helper's read of Luca's company list (lucacompanies.go) now also
//     carries the tax id an option showed next to the firm's name. The
//     panel lists Luca's firms that no taxpayer is linked to: one whose tax
//     id is an office taxpayer's is linked with one click; the others are
//     added through the existing add-mükellef request (consent, D1b) —
//     this file never opens a taxpayer or an engagement.
//   - "Hesap planlarını Luca'dan çek" queues one luca_chart_read task per
//     linked taxpayer, in one run so the helper takes them one at a time.
//     The helper selects the firm (header tax id checked), reads Luca's
//     "Hesap Planı Listesi" class by class (class filter and "Sonraki
//     Sayfa" only; nothing is written in Luca) and sends the list with the
//     result. The server keeps Luca's copy (luca_chart_accounts) and, when
//     the taxpayer has no account plan in HAKAN yet and every class was
//     read completely, writes it as the first plan. A loaded plan is never
//     replaced.
//
// The queue is resumable: tasks wait until the helper runs (they are not
// closed as "not taken"), and pressing the button again queues only the
// taxpayers without a complete reading.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
)

// KindChartRead reads a taxpayer's chart of accounts in Luca (read only).
const KindChartRead = "luca_chart_read"

// Firm statuses of the onboarding list (Luca firms no taxpayer is linked to).
const (
	// FirmLink: an office taxpayer has the firm's tax id; one click links.
	FirmLink = "link"
	// FirmAdd: a valid tax id no office taxpayer has; add it with an
	// add-mükellef request.
	FirmAdd = "add"
	// FirmManual: Luca's list showed no valid tax id; enter it by hand.
	FirmManual = "manual"
)

// Chart states of a linked taxpayer.
const (
	ChartNotRead    = "not_read"
	ChartQueued     = "queued"
	ChartRunning    = "running"
	ChartDone       = "done"
	ChartIncomplete = "incomplete"
	ChartFailed     = "failed"
)

// lucaScreenFormat is the account plan source of a plan written from
// Luca's screen.
const lucaScreenFormat = "luca_screen"

// maxChartReads bounds one press of the button.
const maxChartReads = 2000

// LucaOnboarding is the panel's "Luca'dan kurulum" card.
type LucaOnboarding struct {
	// CompaniesAt is when the helper last read Luca's company list.
	CompaniesAt *time.Time `json:"companies_at"`
	// CompanyCount is the number of firms in that list.
	CompanyCount int `json:"company_count"`
	// Firms are Luca's firms no taxpayer is linked to.
	Firms []LucaOnboardingFirm `json:"firms"`
	// UnlinkedTaxpayers is the number of active taxpayers without a Luca
	// firm (the matching screen links them).
	UnlinkedTaxpayers int `json:"unlinked_taxpayers"`
	// Taxpayers are the linked taxpayers with their chart state.
	Taxpayers []LucaOnboardingTaxpayer `json:"taxpayers"`
	Progress  LucaChartProgress        `json:"progress"`
}

// LucaOnboardingFirm is a Luca firm no taxpayer is linked to.
type LucaOnboardingFirm struct {
	Label  string  `json:"label"`
	TaxID  *string `json:"tax_id"`
	Status string  `json:"status"`
	// EngagementUUID / TaxpayerTitle: the office taxpayer with the same tax
	// id (status link).
	EngagementUUID *uuid.UUID `json:"engagement_uuid"`
	TaxpayerTitle  *string    `json:"taxpayer_title"`
}

// LucaOnboardingTaxpayer is a linked taxpayer and its chart reading.
type LucaOnboardingTaxpayer struct {
	EngagementUUID   uuid.UUID  `json:"engagement_uuid"`
	TaxpayerTitle    string     `json:"taxpayer_title"`
	TaxpayerTaxID    string     `json:"taxpayer_tax_id"`
	LucaCompanyLabel string     `json:"luca_company_label"`
	State            string     `json:"state"`
	ChartAccounts    int        `json:"chart_accounts"`
	ChartClasses     int        `json:"chart_classes"`
	IncompleteClass  int        `json:"incomplete_classes"`
	ChartReadAt      *time.Time `json:"chart_read_at"`
	// PlanAccounts is the size of the taxpayer's account plan in HAKAN
	// (Luca target); 0: none yet.
	PlanAccounts int        `json:"plan_accounts"`
	TaskUUID     *uuid.UUID `json:"task_uuid"`
	ErrorCode    string     `json:"error_code,omitempty"`
	Reason       string     `json:"reason,omitempty"`
}

// LucaChartProgress counts the linked taxpayers by chart state ("n/total").
type LucaChartProgress struct {
	Total      int `json:"total"`
	Done       int `json:"done"`
	Incomplete int `json:"incomplete"`
	Queued     int `json:"queued"`
	Running    int `json:"running"`
	Failed     int `json:"failed"`
	NotRead    int `json:"not_read"`
}

// ChartReadsInput is POST /v1/tenant/luca-onboarding/chart-reads.
type ChartReadsInput struct {
	// EngagementUUIDs limits the run to these linked taxpayers; empty: all.
	EngagementUUIDs []uuid.UUID `json:"engagement_uuids"`
	// Refresh reads again the taxpayers whose chart was read completely.
	Refresh bool `json:"refresh"`
}

// ChartReadsResult is the answer of the button.
type ChartReadsResult struct {
	Queued     int            `json:"queued"`
	Skipped    int            `json:"skipped"`
	RunUUID    *uuid.UUID     `json:"run_uuid"`
	Onboarding LucaOnboarding `json:"onboarding"`
}

// chartState derives a linked taxpayer's chart state: an open task first,
// then a failed last attempt, then the stored reading.
func chartState(r db.ListLucaOnboardingEngagementsRow) string {
	switch r.TaskStatus {
	case StatusQueued:
		return ChartQueued
	case StatusClaimed, StatusWaitingUser, StatusRunning:
		return ChartRunning
	case StatusFailed, StatusNeedsCheck, StatusPartial:
		return ChartFailed
	}
	switch {
	case r.ChartClasses > 0 && r.ChartIncomplete > 0:
		return ChartIncomplete
	case r.ChartClasses > 0:
		return ChartDone
	}
	return ChartNotRead
}

// onboardingFirms lists Luca's firms that no taxpayer is linked to. labels
// are the linked names; byTaxID the office's unlinked taxpayers by tax id.
func onboardingFirms(names []string, taxIDs map[string]string, linked map[string]bool,
	byTaxID map[string]db.ListLucaOnboardingEngagementsRow, linkedTaxIDs map[string]bool) []LucaOnboardingFirm {
	out := []LucaOnboardingFirm{}
	for _, n := range names {
		if linked[companyKey(n)] {
			continue
		}
		f := LucaOnboardingFirm{Label: n, Status: FirmManual}
		if id, ok := taxIDs[n]; ok && id != "" {
			id := id
			f.TaxID = &id
			switch e, own := byTaxID[id]; {
			case own:
				f.Status = FirmLink
				eng, title := e.EngagementUuid, e.TaxpayerTitle
				f.EngagementUUID, f.TaxpayerTitle = &eng, &title
			case linkedTaxIDs[id]:
				// The taxpayer is linked under another name of the list.
				continue
			default:
				f.Status = FirmAdd
			}
		}
		out = append(out, f)
	}
	order := map[string]int{FirmLink: 0, FirmAdd: 1, FirmManual: 2}
	sort.SliceStable(out, func(i, j int) bool { return order[out[i].Status] < order[out[j].Status] })
	return out
}

// companyKey is the normalised name used to compare Luca names.
func companyKey(name string) string { return strings.Join(nameTokens(name, false), " ") }

// LucaOnboarding builds the card: Luca's unlinked firms and the linked
// taxpayers' chart reading (those the user sees).
func (s *Service) LucaOnboarding(ctx context.Context, sc Scope) (LucaOnboarding, error) {
	list, err := s.lucaCompanyList(ctx, sc)
	if err != nil {
		return LucaOnboarding{}, err
	}
	taxIDs, err := s.lucaCompanyTaxIDs(ctx, sc)
	if err != nil {
		return LucaOnboarding{}, err
	}
	rows, err := s.onboardingRows(ctx, sc)
	if err != nil {
		return LucaOnboarding{}, err
	}
	out := LucaOnboarding{
		CompaniesAt: list.UpdatedAt, CompanyCount: len(list.Names),
		Taxpayers: []LucaOnboardingTaxpayer{},
	}
	linked := map[string]bool{}
	linkedTaxIDs := map[string]bool{}
	byTaxID := map[string]db.ListLucaOnboardingEngagementsRow{}
	for _, r := range rows {
		if r.LucaCompanyLabel == "" {
			out.UnlinkedTaxpayers++
			if r.TaxpayerTaxID != "" {
				byTaxID[r.TaxpayerTaxID] = r
			}
			continue
		}
		linked[companyKey(r.LucaCompanyLabel)] = true
		linkedTaxIDs[r.TaxpayerTaxID] = true
		out.Taxpayers = append(out.Taxpayers, onboardingTaxpayer(r))
	}
	out.Firms = onboardingFirms(list.Names, taxIDs, linked, byTaxID, linkedTaxIDs)
	out.Progress = chartProgress(out.Taxpayers)
	return out, nil
}

func onboardingTaxpayer(r db.ListLucaOnboardingEngagementsRow) LucaOnboardingTaxpayer {
	t := LucaOnboardingTaxpayer{
		EngagementUUID: r.EngagementUuid, TaxpayerTitle: r.TaxpayerTitle, TaxpayerTaxID: r.TaxpayerTaxID,
		LucaCompanyLabel: r.LucaCompanyLabel, State: chartState(r),
		ChartAccounts: int(r.ChartAccounts), ChartClasses: int(r.ChartClasses), IncompleteClass: int(r.ChartIncomplete),
		ChartReadAt: tsPtr(r.ChartReadAt), PlanAccounts: int(r.PlanAccounts),
	}
	if id, err := uuid.Parse(r.TaskUuid); err == nil {
		t.TaskUUID = &id
	}
	if t.State == ChartFailed {
		t.ErrorCode = r.TaskErrorCode
		t.Reason = clip(strings.TrimSpace(r.TaskErrorMessage), 300)
	}
	return t
}

func chartProgress(ts []LucaOnboardingTaxpayer) LucaChartProgress {
	p := LucaChartProgress{Total: len(ts)}
	for _, t := range ts {
		switch t.State {
		case ChartDone:
			p.Done++
		case ChartIncomplete:
			p.Incomplete++
		case ChartQueued:
			p.Queued++
		case ChartRunning:
			p.Running++
		case ChartFailed:
			p.Failed++
		default:
			p.NotRead++
		}
	}
	return p
}

func (s *Service) onboardingRows(ctx context.Context, sc Scope) ([]db.ListLucaOnboardingEngagementsRow, error) {
	return s.q.ListLucaOnboardingEngagements(ctx, db.ListLucaOnboardingEngagementsParams{
		OrganizationID: sc.OrganizationID, Target: lucaPlanTarget, AllEngagements: sc.ReadAll, UserID: sc.UserID,
	})
}

// lucaCompanyTaxIDs reads {name: tax id} of the last company list.
func (s *Service) lucaCompanyTaxIDs(ctx context.Context, sc Scope) (map[string]string, error) {
	out := map[string]string{}
	row, err := s.q.GetLucaCompanyList(ctx, sc.OrganizationID)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal(row.LucaCompanyTaxIds, &out)
	if out == nil {
		out = map[string]string{}
	}
	return out, nil
}

// chartReadTargets picks the linked taxpayers to read: without an open
// reading and, unless refresh, without a complete one. want limits the
// pick; a taxpayer of want that is not a linked one the user sees is
// ErrNotFound.
func chartReadTargets(rows []db.ListLucaOnboardingEngagementsRow, want []uuid.UUID, refresh bool) (pick []db.ListLucaOnboardingEngagementsRow, skipped int, err error) {
	wanted := map[uuid.UUID]bool{}
	for _, id := range want {
		wanted[id] = true
	}
	found := 0
	for _, r := range rows {
		if r.LucaCompanyLabel == "" {
			continue
		}
		if len(wanted) > 0 {
			if !wanted[r.EngagementUuid] {
				continue
			}
			found++
		}
		switch chartState(r) {
		case ChartQueued, ChartRunning:
			skipped++
			continue
		case ChartDone:
			if !refresh {
				skipped++
				continue
			}
		}
		pick = append(pick, r)
	}
	if len(wanted) > 0 && found != len(wanted) {
		return nil, 0, ErrNotFound
	}
	return pick, skipped, nil
}

// StartChartReads queues "hesap planını Luca'dan oku" for the linked
// taxpayers (one run, one at a time). The office must have the helper on,
// its Luca consent and a computer that runs the helper; the caller's press
// is the approval.
func (s *Service) StartChartReads(ctx context.Context, sc Scope, in ChartReadsInput) (ChartReadsResult, error) {
	if len(in.EngagementUUIDs) > maxChartReads {
		return ChartReadsResult{}, fmt.Errorf("%w: at most %d taxpayers", ErrInvalid, maxChartReads)
	}
	if err := s.lucaEnabled(ctx, sc); err != nil {
		return ChartReadsResult{}, err
	}
	if err := s.lucaConsented(ctx, sc); err != nil {
		return ChartReadsResult{}, err
	}
	runner, err := s.lucaRunner(ctx, sc)
	if err != nil {
		return ChartReadsResult{}, err
	}
	if runner == nil {
		return ChartReadsResult{}, ErrNoRunner
	}
	rows, err := s.onboardingRows(ctx, sc)
	if err != nil {
		return ChartReadsResult{}, err
	}
	pick, skipped, err := chartReadTargets(rows, in.EngagementUUIDs, in.Refresh)
	if err != nil {
		return ChartReadsResult{}, err
	}
	out := ChartReadsResult{Skipped: skipped}
	if len(pick) > 0 {
		run := uuid.New()
		for i, r := range pick {
			_, err := s.q.InsertChartReadAgentTask(ctx, db.InsertChartReadAgentTaskParams{
				OrganizationID: sc.OrganizationID, EngagementID: r.ID,
				RunUuid: pgtype.UUID{Bytes: run, Valid: true}, Sequence: int32(i + 1), //nolint:gosec // bounded by maxChartReads rows
				RequestedBy: optInt8(sc.UserID),
			})
			if errors.Is(err, pgx.ErrNoRows) {
				// Opened meanwhile (another press): it is already queued.
				out.Skipped++
				continue
			}
			if err != nil {
				return ChartReadsResult{}, err
			}
			out.Queued++
		}
		if out.Queued > 0 {
			out.RunUUID = &run
		}
	}
	view, err := s.LucaOnboarding(ctx, sc)
	if err != nil {
		return ChartReadsResult{}, err
	}
	out.Onboarding = view
	return out, nil
}

// CancelChartReads stops the queue: chart readings the helper has not taken
// are cancelled; the one it is reading ends by itself.
func (s *Service) CancelChartReads(ctx context.Context, sc Scope) (int64, error) {
	return s.q.CancelQueuedChartReads(ctx, db.CancelQueuedChartReadsParams{
		ResolvedBy: optInt8(sc.UserID), OrganizationID: sc.OrganizationID, AllEngagements: sc.ReadAll, UserID: sc.UserID,
	})
}

// storeChartRead keeps a finished chart reading: Luca's copy and, when the
// taxpayer has no account plan in HAKAN and every class was read
// completely, the plan itself (seedPlan).
func storeChartRead(ctx context.Context, q *db.Queries, r db.GetAgentTaskRow, p *PlanReport) error {
	if p == nil {
		return fmt.Errorf("%w: a chart reading ends done with its plan", ErrInvalid)
	}
	if err := checkPlan(p); err != nil {
		return err
	}
	if len(p.Accounts) == 0 {
		return fmt.Errorf("%w: the plan has no account", ErrInvalid)
	}
	if err := storeChart(ctx, q, r, *p); err != nil {
		return err
	}
	return seedPlan(ctx, q, r, *p)
}

// planRow is a row of account_plan_accounts as InsertAccountPlanAccounts
// takes it.
type planRow struct {
	Code     string `json:"code"`
	Name     string `json:"name"`
	MainCode string `json:"main_code"`
	Level    int    `json:"level"`
	IsLeaf   bool   `json:"is_leaf"`
}

// seedRows turns a complete reading into account plan rows; ok is false
// when a class is incomplete (a half list never becomes the plan).
func seedRows(p PlanReport) (rows []planRow, ok bool) {
	for _, c := range planClasses(p) {
		if !c.Complete {
			return nil, false
		}
	}
	rows = make([]planRow, 0, len(p.Accounts))
	for _, a := range p.Accounts {
		rows = append(rows, planRow{
			Code: a.Code, Name: a.Name, MainCode: a.Code[:3], Level: strings.Count(a.Code, ".") + 1, IsLeaf: a.Leaf,
		})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Code < rows[j].Code })
	return rows, len(rows) > 0
}

// seedPlan writes the reading as the taxpayer's first account plan (Luca
// target) when there is none; an existing plan is left as it is.
func seedPlan(ctx context.Context, q *db.Queries, r db.GetAgentTaskRow, p PlanReport) error {
	rows, ok := seedRows(p)
	if !ok {
		return nil
	}
	has, err := q.HasAccountPlanImport(ctx, db.HasAccountPlanImportParams{
		OrganizationID: r.OrganizationID, EngagementID: r.EngagementID, Target: lucaPlanTarget,
	})
	if err != nil || has {
		return err
	}
	raw, err := json.Marshal(rows)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(raw)
	imp, err := q.InsertAccountPlanImport(ctx, db.InsertAccountPlanImportParams{
		OrganizationID: r.OrganizationID, EngagementID: r.EngagementID, Target: lucaPlanTarget,
		SourceFormat: lucaScreenFormat, SourceKind: "account_plan", FileName: "Luca hesap planı listesi",
		Sha256: hex.EncodeToString(sum[:]), AccountCount: clamp32(len(rows)), ImportedBy: r.RequestedBy,
	})
	if err != nil {
		return err
	}
	_, err = q.InsertAccountPlanAccounts(ctx, db.InsertAccountPlanAccountsParams{
		OrganizationID: r.OrganizationID, EngagementID: r.EngagementID, ImportID: imp.ID, Target: lucaPlanTarget, Rows: raw,
	})
	return err
}
