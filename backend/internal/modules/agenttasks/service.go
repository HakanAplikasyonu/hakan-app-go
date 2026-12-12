// Package agenttasks is the task queue of the desktop helper (docs/tasarim/
// masaustu-luca-sgk.md §2): the office's desktop app works in the user's own
// Luca session — the user signs in and types the verification code; no Luca
// password, cookie or page content reaches the server. The server keeps the
// tasks, builds the files (Luca limits, double export guard) and records the
// outcome per file and per row.
//
// Two kinds:
//   - luca_cari_sync: look the taxpayer's new counterparties up in Luca, open
//     the missing ones, write the codes back to the counterparty memory.
//   - luca_bulk_export: "Luca'ya aktar" for one taxpayer and period: bank,
//     Z reports, invoices, expenses and journal exports, built when the agent
//     claims the task (after the taxpayer's cari task of the same run).
//   - luca_trial_balance_export / luca_payroll_export: pull the taxpayer's
//     trial balance (mizan) or payroll (bordro) report from Luca as Excel;
//     the helper only lists and exports the report, uploads the file, and
//     the server reads it with the existing import (reports.go).
package agenttasks

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	ae "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/accountingexport"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/periodq"
)

// Task kinds.
const (
	KindCariSync   = "luca_cari_sync"
	KindBulkExport = "luca_bulk_export"
	// Report pulls (sözleşme 1.6).
	KindTrialBalanceExport = "luca_trial_balance_export"
	KindPayrollExport      = "luca_payroll_export"
)

// Task statuses.
const (
	StatusQueued      = "queued"
	StatusClaimed     = "claimed"
	StatusWaitingUser = "waiting_user"
	StatusRunning     = "running"
	StatusDone        = "done"
	StatusPartial     = "partial"
	StatusFailed      = "failed"
	StatusNeedsCheck  = "needs_check"
	StatusCancelled   = "cancelled"
)

// File kinds of a bulk export, in upload order.
const (
	FileBank     = "bank"
	FileZ        = "z"
	FileIncoming = "incoming_invoices"
	FileOutgoing = "outgoing_invoices"
	FileExpenses = "expenses"
	FileJournals = "journals"
)

// FileKinds is the upload order of a bulk export (cari first, as its own
// task; then bank, Z, invoices, expenses, journal exports).
var FileKinds = []string{FileBank, FileZ, FileIncoming, FileOutgoing, FileExpenses, FileJournals}

// File and row statuses reported by the agent.
const (
	FilePending = "pending"
	FileOK      = "ok"
	FileFailed  = "failed"
	FileUnknown = "unknown"
	// FileManual: the office uploaded the file to Luca by hand ("Elle
	// yap", retry.go); it is never sent again.
	FileManual = "manual"
)

// Counterparty row statuses.
const (
	CariPending  = "pending"
	CariFound    = "found"
	CariCreated  = "created"
	CariFailed   = "failed"
	CariConflict = "conflict"
)

var (
	ErrNotFound = errors.New("agenttasks: not found")
	ErrDisabled = errors.New("agenttasks: the desktop helper is turned off for this office")
	ErrInvalid  = errors.New("agenttasks: invalid request")
	ErrState    = errors.New("agenttasks: the task is not in a state that allows this")
	// ErrTaskRunning: the desktop helper holds the task (claimed, waiting
	// for the user or running); the office cannot close it by hand.
	ErrTaskRunning = errors.New("agenttasks: the desktop helper is working on the task")
	// ErrAutoExportLocked: the Luca map does not know the Fiş Kes step.
	ErrAutoExportLocked = errors.New("agenttasks: Luca auto export is locked")
	ErrNotApproved      = errors.New("agenttasks: the task is not approved")
	ErrNotReady         = errors.New("agenttasks: an earlier task of the run is not finished")
	ErrAgentBusy        = errors.New("agenttasks: the agent already works on another task")
	ErrAgentUnknown     = errors.New("agenttasks: desktop agent not found or revoked")
	ErrNothingToSend    = errors.New("agenttasks: nothing to export")
	// ErrNothingBefore: "Luca'ya aktar" found no document of the chosen
	// kinds in the period for any chosen taxpayer; no task is opened.
	ErrNothingBefore = errors.New("agenttasks: the period has no document to transfer")
	// ErrConsentRequired: the office has not given its explicit consent for
	// the helper to sign in to Luca and transfer on its behalf.
	ErrConsentRequired = errors.New("agenttasks: the office has not consented to the Luca helper")
)

var (
	errorCodeRe = regexp.MustCompile(`^[A-Z][A-Z0-9_]{1,63}$`)
	taxIDRe     = regexp.MustCompile(`^[0-9]{10,11}$`)
	mainCodeRe  = regexp.MustCompile(`^[0-9]{3}$`)
	accountRe   = regexp.MustCompile(`^[0-9]{3}(\.[0-9A-Za-zÇĞİÖŞÜçğıöşü]+)*$`)
)

// Terminal reports whether status ends a task.
func Terminal(status string) bool {
	switch status {
	case StatusDone, StatusPartial, StatusFailed, StatusNeedsCheck, StatusCancelled:
		return true
	}
	return false
}

// Scope is the office and the caller.
type Scope struct {
	OrganizationID int64
	UserID         int64
	// ReadAll: the caller sees every engagement of the office.
	ReadAll bool
}

// Settings is the office's helper switch (default off), the office's Luca
// consent and the computer that runs the tasks.
type Settings struct {
	LucaEnabled bool       `json:"luca_enabled"`
	SGKEnabled  bool       `json:"sgk_enabled"`
	UpdatedAt   *time.Time `json:"updated_at"`
	// LucaConsent is nil until someone in the office approves the consent
	// screen on a desktop (consent.go).
	LucaConsent *Consent `json:"luca_consent"`
	// LucaRunner is the agent that polled for helper tasks last.
	LucaRunner *Runner `json:"luca_runner"`
	// SGKMap is the runner's SGK screen map (null: unknown, e.g. an older
	// desktop or no runner).
	SGKMap *SGKMap `json:"sgk_map"`
	// LucaMap is the runner's Luca screen map; without a report (an older
	// desktop or no runner) the server's own Luca map. Placeholder: the
	// helper takes no Luca task yet; the panel offers the file to upload
	// by hand (null: unknown).
	LucaMap *SGKMap `json:"luca_map"`
}

// TaskTaxpayer names the taxpayer for the Luca firm check. LucaLabel is the
// firm's name in Luca's company list as the office confirmed it (göç
// 000265): the helper picks that entry and still checks the tax id in
// Luca's page header every time. Empty: not matched yet.
type TaskTaxpayer struct {
	Title     string `json:"title"`
	TaxID     string `json:"tax_id"`
	LucaLabel string `json:"luca_label,omitempty"`
}

// TaskAgent names the desktop agent of a task.
type TaskAgent struct {
	UUID uuid.UUID `json:"uuid"`
	Name string    `json:"name"`
}

// Progress is the agent's counter ("Dosya 2/4").
type Progress struct {
	Step    int    `json:"step"`
	Steps   int    `json:"steps"`
	Message string `json:"message,omitempty"`
}

// ReportRow is a document the file builder left out or wrote with a
// fallback account.
type ReportRow struct {
	Kind       string `json:"kind"`
	DocumentNo string `json:"document_no"`
	Date       string `json:"date,omitempty"`
	Reason     string `json:"reason"`
	Account    string `json:"account,omitempty"`
	// ExportedAt (RFC 3339): when an already exported document last went.
	ExportedAt string `json:"exported_at,omitempty"`
	// Hint says the reason in plain words and what to do (reasons.go);
	// filled when the task is read, not stored.
	Hint *LocalText `json:"hint,omitempty"`
}

// KindCount is a file kind's documents of the period: Total were found,
// Going went (or, in the pre-check, would go) into a file. The rest are
// the kind's Skipped and AlreadyExported rows.
type KindCount struct {
	Kind  string `json:"kind"`
	Total int    `json:"total"`
	Going int    `json:"going"`
	// Why (pre-check only, never stored): why the kind's other documents
	// do not go, so the window shows each kind on its own row.
	Why *LocalText `json:"why,omitempty"`
}

// ServerReport is what the file builder left out.
type ServerReport struct {
	Check           []ReportRow `json:"check"`
	Skipped         []ReportRow `json:"skipped"`
	AlreadyExported []ReportRow `json:"already_exported"`
	// Counts: per chosen kind with documents, how many there were and how
	// many went into a file (tasks built before this field have none).
	Counts []KindCount `json:"counts"`
}

// FileDocument is a document in a file.
type FileDocument struct {
	DocumentKey  string `json:"document_key"`
	DocumentNo   string `json:"document_no,omitempty"`
	DocumentDate string `json:"document_date,omitempty"`
}

// EntryResult is one row of the error report.
type EntryResult struct {
	EntryNo     string `json:"entry_no,omitempty"`
	DocumentNo  string `json:"document_no,omitempty"`
	DocumentKey string `json:"document_key,omitempty"`
	Row         int    `json:"row,omitempty"`
	Status      string `json:"status"`
	LucaEntryNo string `json:"luca_entry_no,omitempty"`
	Reason      string `json:"reason,omitempty"`
}

// FileView is one file of a bulk export.
type FileView struct {
	UUID         uuid.UUID      `json:"uuid"`
	Sequence     int32          `json:"sequence"`
	Kind         string         `json:"kind"`
	Name         string         `json:"name"`
	ContentType  string         `json:"content_type"`
	Size         int64          `json:"size"`
	SHA256       string         `json:"sha256"`
	Entries      int32          `json:"entries"`
	Documents    []FileDocument `json:"documents"`
	Status       string         `json:"status"`
	LucaMessage  string         `json:"luca_message,omitempty"`
	EntryResults []EntryResult  `json:"entry_results"`
	ReportedAt   *time.Time     `json:"reported_at,omitempty"`
	// ImportedCount is how many rows Luca took from a file it partly
	// rejected; such a file is not sent again by "Tekrar dene".
	ImportedCount *int32 `json:"imported_count,omitempty"`
}

// CounterpartyView is one counterparty of a cari task.
type CounterpartyView struct {
	TaxID            string `json:"tax_id"`
	Title            string `json:"title"`
	MainCode         string `json:"main_code"`
	Status           string `json:"status"`
	AccountCode      string `json:"account_code,omitempty"`
	HakanAccountCode string `json:"hakan_account_code,omitempty"`
	Message          string `json:"message,omitempty"`
}

// Task is the API view of a task.
type Task struct {
	UUID           uuid.UUID    `json:"uuid"`
	RunUUID        *uuid.UUID   `json:"run_uuid"`
	Sequence       int32        `json:"sequence"`
	Kind           string       `json:"kind"`
	EngagementUUID uuid.UUID    `json:"engagement_uuid"`
	Taxpayer       TaskTaxpayer `json:"taxpayer"`
	Period         *string      `json:"period"`
	// PeriodStart is the first month of a trial balance pulled from Luca
	// (period is the last); null for the other kinds.
	PeriodStart *string  `json:"period_start"`
	Kinds       []string `json:"kinds"`
	// Auto: opened by the background auto export ("Otomatik").
	Auto            bool               `json:"auto"`
	Status          string             `json:"status"`
	Approved        bool               `json:"approved"`
	ApprovedByName  string             `json:"approved_by_name,omitempty"`
	ApprovedAt      *time.Time         `json:"approved_at,omitempty"`
	RequestedByName string             `json:"requested_by_name,omitempty"`
	Agent           *TaskAgent         `json:"agent"`
	Progress        *Progress          `json:"progress"`
	Files           []FileView         `json:"files"`
	Counterparties  []CounterpartyView `json:"counterparties"`
	ServerReport    *ServerReport      `json:"server_report"`
	ErrorCode       string             `json:"error_code,omitempty"`
	ErrorMessage    string             `json:"error_message,omitempty"`
	Resolution      *string            `json:"resolution"`
	// ResultUUID is what a report task imported: the trial balance import
	// (account plan import uuid) or the payroll run.
	ResultUUID *uuid.UUID `json:"result_uuid"`
	ClaimedAt  *time.Time `json:"claimed_at,omitempty"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
	// SGK is the workplace, code and document of an SGK task (sgk.go).
	SGK *SGKTaskInfo `json:"sgk,omitempty"`
	// Edefter is what an e-Defter check read in Luca (edefter.go); null
	// until the check is done.
	Edefter *EdefterResult `json:"edefter,omitempty"`
	// ManualCompletedAt / ManualCompletedByName: the office marked the
	// export "elle tamamlandı" (retry.go).
	ManualCompletedAt     *time.Time `json:"manual_completed_at,omitempty"`
	ManualCompletedByName string     `json:"manual_completed_by_name,omitempty"`
	// DisplayStatus / DisplayReason: the plain status of the row (display.go)
	// and its short reason.
	DisplayStatus string `json:"display_status"`
	DisplayReason string `json:"display_reason"`
	// DisplayReasonEN: the reason in English, where the server writes one
	// (a transfer that ended without a file).
	DisplayReasonEN string `json:"display_reason_en,omitempty"`
	// Summary: per document kind, what was found, sent, cut and refused
	// (summary.go); empty for tasks without files or counts.
	Summary []KindSummary `json:"summary"`
	// Accounts: the accounts this export asked the helper to open in Luca
	// because the documents post on them and Luca's chart lacked them
	// (lucaplan.go), with what became of each.
	Accounts []AccountView `json:"accounts"`
	// AccountStepPending: files wait until the helper has sent Luca's chart
	// of accounts and reported the cari step.
	AccountStepPending bool `json:"account_step_pending"`
}

// TaskPage is a page of tasks.
type TaskPage struct {
	Items  []Task `json:"items"`
	Total  int64  `json:"total"`
	Limit  int32  `json:"limit"`
	Offset int32  `json:"offset"`
}

// Run is the answer to "Luca'ya aktar".
type Run struct {
	RunUUID uuid.UUID `json:"run_uuid"`
	Items   []Task    `json:"items"`
	// CariNotice is set when the Luca map cannot read the account plan
	// rows: the run opens no cari task and the office sees which invoices
	// need a new counterparty account (nil otherwise).
	CariNotice *CariNotice `json:"cari_notice"`
}

// CariNotice: invoiced transfer needs the account plan introduced; the
// listed invoices' counterparties are not in the counterparty memory.
type CariNotice struct {
	Message   string         `json:"message"`
	Documents []CariDocument `json:"documents"`
	// More: the list was cut at maxCariDocuments.
	More bool `json:"more"`
}

// CariDocument is one invoice whose counterparty needs a new cari account.
type CariDocument struct {
	TaxpayerTitle string `json:"taxpayer_title"`
	DocumentNo    string `json:"document_no"`
	// Date is YYYY-MM-DD, "" when unknown.
	Date         string `json:"date"`
	Counterparty string `json:"counterparty"`
}

// msgCariNotice is the transfer screen's note while the account plan rows
// cannot be read.
const msgCariNotice = "Faturalı aktarım için hesap planı tanıtılmalı; masraf ve Z aktarılabilir."

// maxCariDocuments caps the notice list of a run.
const maxCariDocuments = 50

// Filter narrows List.
type Filter struct {
	Status         string
	Kind           string
	OpenOnly       bool
	RunUUID        *uuid.UUID
	EngagementUUID *uuid.UUID
	// Period (YYYY-MM): only the tasks of the month (a page's "Luca'ya
	// aktar" button reads its taxpayer's transfers of the month).
	Period string
	Limit  int32
	Offset int32
}

// Service runs the task queue.
type Service struct {
	pool    database.Pool
	q       *db.Queries
	builder *Builder
	// sgk: notifications and archive of the SGK task (sgk.go).
	sgk sgkDeps
	// Report pulls (reports.go): the import, the asker's notification.
	reports     ReportImporter
	notifier    Notifier
	frontendURL string
	log         *slog.Logger
	// now is the clock (tests); nil is time.Now.
	now func() time.Time
	// candidates counts a taxpayer's documents to transfer before a run
	// opens its task (tests); nil runs CountLucaExportCandidates.
	candidates func(ctx context.Context, q *db.Queries, p db.CountLucaExportCandidatesParams) (int64, error)
	// accountsKnown reports whether the served Luca map can read the
	// account plan list (tests); nil reads helpermaps/luca.json.
	accountsKnown func() bool
	// fisKesReady reports whether the served Luca map knows the whole Fiş
	// Kes step (tests); nil reads helpermaps/luca.json.
	fisKesReady func() bool
}

// msgCariNoAccounts: a cari task ends without touching Luca while the map
// cannot read the account plan rows.
const msgCariNoAccounts = "Luca hesap planı listesi henüz tanıtılmadı; yardımcı carileri okuyamaz. Yeni cariler çift açılmasın diye bu görev Luca'ya dokunmadan kapatıldı; carileri Luca'da elle açın."

// lucaAccountsKnown: a live Luca map whose accounts row / code selectors are
// still placeholders would read an empty account plan, and the helper
// would open every counterparty again (duplicate cari accounts in Luca).
// A placeholder map is not judged here (the helper keeps its own map).
func (s *Service) lucaAccountsKnown() bool {
	if s.accountsKnown != nil {
		return s.accountsKnown()
	}
	m, err := LoadHelperMap(ScreenSiteLuca)
	if err != nil {
		return false
	}
	if m.Placeholder {
		return true
	}
	return LucaAccountsReadable([]byte(m.Content))
}

// lucaFisKesReady: the served Luca map can make the vouchers by itself.
func (s *Service) lucaFisKesReady() bool {
	if s.fisKesReady != nil {
		return s.fisKesReady()
	}
	m, err := LoadHelperMap(ScreenSiteLuca)
	return err == nil && LucaFisKesReady([]byte(m.Content))
}

func (s *Service) countCandidates(ctx context.Context, q *db.Queries, p db.CountLucaExportCandidatesParams) (int64, error) {
	if s.candidates != nil {
		return s.candidates(ctx, q, p)
	}
	return q.CountLucaExportCandidates(ctx, p)
}

func (s *Service) clock() time.Time {
	if s.now != nil {
		return s.now()
	}
	return time.Now()
}

// SilentAgentAfter: a running task whose agent has not reported for this
// long can be cancelled from the panel (desktop audit K5; the helper
// reports every 20 s).
const SilentAgentAfter = 5 * time.Minute

// New builds the service. builder makes the files of a bulk export; nil
// means bulk exports cannot be claimed (no storage).
func New(pool database.Pool, builder *Builder) *Service {
	return &Service{pool: pool, q: database.QueriesFor(pool), builder: builder}
}

// GetSettings returns the office's helper switch (off when never set).
func (s *Service) GetSettings(ctx context.Context, sc Scope) (Settings, error) {
	var st Settings
	r, err := s.q.GetDesktopHelperSettings(ctx, sc.OrganizationID)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return Settings{}, err
	default:
		st = Settings{LucaEnabled: r.LucaEnabled, SGKEnabled: r.SgkEnabled, UpdatedAt: tsPtr(r.UpdatedAt)}
		if st.LucaConsent, err = s.consentOf(ctx, sc, r); err != nil {
			return Settings{}, err
		}
	}
	if st.LucaRunner, err = s.lucaRunner(ctx, sc); err != nil {
		return Settings{}, err
	}
	if st.LucaRunner != nil {
		st.SGKMap = st.LucaRunner.sgkMap
		st.LucaMap = st.LucaRunner.lucaMap
	}
	if st.LucaMap == nil {
		st.LucaMap = serverLucaMap()
	}
	return st, nil
}

// PutSettings stores the office's helper switch.
func (s *Service) PutSettings(ctx context.Context, sc Scope, in Settings) (Settings, error) {
	if _, err := s.q.UpsertDesktopHelperSettings(ctx, db.UpsertDesktopHelperSettingsParams{
		OrganizationID: sc.OrganizationID, LucaEnabled: in.LucaEnabled, SgkEnabled: in.SGKEnabled,
		UpdatedBy: optInt8(sc.UserID),
	}); err != nil {
		return Settings{}, err
	}
	return s.GetSettings(ctx, sc)
}

func (s *Service) lucaEnabled(ctx context.Context, sc Scope) error {
	st, err := s.GetSettings(ctx, sc)
	if err != nil {
		return err
	}
	if !st.LucaEnabled {
		return ErrDisabled
	}
	return nil
}

// ExportInput is one "Luca'ya aktar" click.
type ExportInput struct {
	EngagementUUIDs []uuid.UUID `json:"engagement_uuids"`
	Period          string      `json:"period"`
	Kinds           []string    `json:"kinds"`
	// SkipInvoices leaves the invoice files out (the pre-check's account
	// plan row is a warning: the plan cannot be read).
	SkipInvoices bool `json:"skip_invoices"`
	// IncludeExported sends the documents that already went to Luca again
	// (the pre-check's "yine de aktar"); never set by the auto export.
	IncludeExported bool `json:"include_exported"`
	// auto: opened by the background auto export (auto.go), not a click.
	auto bool
}

// maxRunEngagements bounds one click.
const maxRunEngagements = 200

// DefaultKinds are the kinds of a transfer that names none: every kind but
// the approved entries (journals). Those are the office's own journal
// exports; they go only when chosen, so a "Luca'ya aktar" click does not
// send them along unasked.
var DefaultKinds = []string{FileBank, FileZ, FileIncoming, FileOutgoing, FileExpenses}

// NormalizeKinds keeps the known kinds in upload order; empty means
// DefaultKinds.
func NormalizeKinds(in []string) ([]string, error) {
	if len(in) == 0 {
		return append([]string(nil), DefaultKinds...), nil
	}
	want := map[string]bool{}
	for _, k := range in {
		k = strings.TrimSpace(k)
		if !validFileKind(k) {
			return nil, fmt.Errorf("%w: unknown kind %q", ErrInvalid, k)
		}
		want[k] = true
	}
	out := make([]string, 0, len(want))
	for _, k := range FileKinds {
		if want[k] {
			out = append(out, k)
		}
	}
	return out, nil
}

func validFileKind(k string) bool {
	for _, f := range FileKinds {
		if f == k {
			return true
		}
	}
	return false
}

// startExport opens a run: one bulk export per taxpayer (in title order) —
// one row per transfer. Its first step is the cari step: with invoices
// and a readable account plan, the period's invoice counterparties missing
// from the counterparty memory are the export's counterparties; no
// separate luca_cari_sync task is opened (older helpers get the export
// only). The request is the approval (one confirmation for the whole list,
// recorded with who and when). A taxpayer whose period already has an
// open export with one of the chosen kinds, or no document of the chosen
// kinds, is skipped; other kinds of the same month go in parallel.
func (s *Service) startExport(ctx context.Context, sc Scope, in ExportInput) (Run, error) {
	if err := s.lucaEnabled(ctx, sc); err != nil {
		return Run{}, err
	}
	period := strings.TrimSpace(in.Period)
	if !periodq.Valid(period) {
		return Run{}, fmt.Errorf("%w: period must be YYYY-MM", ErrInvalid)
	}
	if len(in.EngagementUUIDs) == 0 || len(in.EngagementUUIDs) > maxRunEngagements {
		return Run{}, fmt.Errorf("%w: choose 1–%d taxpayers", ErrInvalid, maxRunEngagements)
	}
	kinds, err := NormalizeKinds(in.Kinds)
	if err != nil {
		return Run{}, err
	}
	if in.SkipInvoices {
		if kinds = withoutInvoices(kinds); len(kinds) == 0 {
			return Run{RunUUID: uuid.Nil, Items: []Task{}}, ErrNothingBefore
		}
	}
	engs, err := s.q.ListHelperEngagements(ctx, db.ListHelperEngagementsParams{
		OrganizationID: sc.OrganizationID, Uuids: in.EngagementUUIDs, AllEngagements: sc.ReadAll, UserID: sc.UserID,
	})
	if err != nil {
		return Run{}, err
	}
	if len(engs) == 0 {
		return Run{}, ErrNotFound
	}
	run := uuid.New()
	runID := pgtype.UUID{Bytes: run, Valid: true}
	// Without readable account plan rows the helper would open every
	// counterparty again: the run gets no cari task, only a notice.
	accounts := s.lucaAccountsKnown()
	var notice *CariNotice
	if !accounts {
		notice = &CariNotice{Message: msgCariNotice, Documents: []CariDocument{}}
	}
	var ids []uuid.UUID
	empty := 0
	// The cari step (open the new counterparties in Luca) is the first step
	// of the export, never a task of its own; it goes only with invoices and
	// a readable account plan.
	cariStep := accounts && (hasKind(kinds, FileIncoming) || hasKind(kinds, FileOutgoing))
	err = database.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		seq := int32(0)
		for _, e := range engs {
			// No document of the chosen kinds: no task ("0 dosya" never
			// shows as done).
			n, err := s.countCandidates(ctx, q, db.CountLucaExportCandidatesParams{
				Kinds: kinds, TaxpayerID: e.TaxpayerID, Period: period, OrganizationID: sc.OrganizationID, EngagementID: e.ID,
			})
			if err != nil {
				return err
			}
			if n == 0 {
				empty++
				continue
			}
			var docs []db.ListInvoicesNeedingCariRow
			if !accounts {
				docs, err = q.ListInvoicesNeedingCari(ctx, db.ListInvoicesNeedingCariParams{
					TaxpayerID: e.TaxpayerID, Period: period, OrganizationID: sc.OrganizationID, EngagementID: e.ID,
					Lim: maxCariDocuments + 1,
				})
				if err != nil {
					return err
				}
			}
			// One open export per taxpayer + period + kind (migration
			// 000302): the bank of the month may go while its invoices are
			// still open; a chosen kind already in an open export skips the
			// taxpayer. The lock serialises the check with the insert.
			if err := q.LockLucaExportPeriod(ctx, db.LockLucaExportPeriodParams{EngagementID: e.ID, Period: period}); err != nil {
				return err
			}
			open, err := q.HasOpenLucaExport(ctx, db.HasOpenLucaExportParams{
				OrganizationID: sc.OrganizationID, EngagementID: e.ID, Period: period, Kinds: kinds,
			})
			if err != nil {
				return err
			}
			if open {
				continue
			}
			seq++
			bulk, err := q.InsertBulkAgentTask(ctx, db.InsertBulkAgentTaskParams{
				OrganizationID: sc.OrganizationID, EngagementID: e.ID, RunUuid: runID, Sequence: seq,
				Period: pgtype.Text{String: period, Valid: true}, Kinds: kinds, RequestedBy: optInt8(sc.UserID),
				Auto: in.auto, IncludeExported: in.IncludeExported && !in.auto,
			})
			if err != nil {
				return err
			}
			if notice != nil {
				notice.add(e.TaxpayerTitle, docs)
			}
			if cariStep {
				// The export's cari step: the period's invoice
				// counterparties missing from the counterparty memory.
				missing, err := q.ListMissingCounterparties(ctx, db.ListMissingCounterpartiesParams{
					TaxpayerID: e.TaxpayerID, Period: period, OrganizationID: sc.OrganizationID, EngagementID: e.ID,
				})
				if err != nil {
					return err
				}
				for _, m := range missing {
					if _, err := q.AddAgentTaskCounterparty(ctx, db.AddAgentTaskCounterpartyParams{
						OrganizationID: sc.OrganizationID, EngagementID: e.ID, TaskID: bulk.ID,
						TaxID: m.TaxID, MainCode: m.MainCode, Title: clip(m.Title, 300),
					}); err != nil {
						return err
					}
				}
			}
			ids = append(ids, bulk.Uuid)
		}
		return nil
	})
	if err != nil {
		return Run{}, err
	}
	out := Run{RunUUID: run, Items: []Task{}}
	if len(ids) == 0 && empty == len(engs) {
		return out, ErrNothingBefore
	}
	if len(ids) == 0 {
		return out, ErrState
	}
	page, err := s.List(ctx, sc, Filter{RunUUID: &run, Limit: 500})
	if err != nil {
		return Run{}, err
	}
	out.Items = page.Items
	out.CariNotice = notice
	return out, nil
}

// add appends a taxpayer's invoices that need a new cari, up to
// maxCariDocuments in all.
func (n *CariNotice) add(taxpayer string, rows []db.ListInvoicesNeedingCariRow) {
	for _, r := range rows {
		if len(n.Documents) >= maxCariDocuments {
			n.More = true
			return
		}
		d := CariDocument{TaxpayerTitle: taxpayer, DocumentNo: r.InvoiceNumber, Counterparty: r.Counterparty}
		if r.IssueDate.Valid {
			d.Date = r.IssueDate.Time.Format("2006-01-02")
		}
		n.Documents = append(n.Documents, d)
	}
}

// List lists the office's tasks the caller can see, newest first; a run's
// tasks in their order.
func (s *Service) List(ctx context.Context, sc Scope, f Filter) (TaskPage, error) {
	p := db.ListAgentTasksParams{
		OrganizationID: sc.OrganizationID, AllEngagements: sc.ReadAll, UserID: sc.UserID,
		Status: pgtype.Text{String: f.Status, Valid: f.Status != ""}, OpenOnly: f.OpenOnly,
		Kind: pgtype.Text{String: f.Kind, Valid: f.Kind != ""}, Lim: f.Limit, Off: f.Offset,
		Period: pgtype.Text{String: f.Period, Valid: f.Period != ""},
	}
	if f.RunUUID != nil {
		p.RunUuid = pgtype.UUID{Bytes: *f.RunUUID, Valid: true}
	}
	if f.EngagementUUID != nil {
		p.EngagementUuid = pgtype.UUID{Bytes: *f.EngagementUUID, Valid: true}
	}
	rows, err := s.q.ListAgentTasks(ctx, p)
	if err != nil {
		return TaskPage{}, err
	}
	out := TaskPage{Items: make([]Task, 0, len(rows)), Limit: f.Limit, Offset: f.Offset}
	ids := make([]int64, 0, len(rows))
	for _, r := range rows {
		out.Total = r.Total
		ids = append(ids, r.ID)
	}
	files, cps, err := s.children(ctx, sc, ids)
	if err != nil {
		return TaskPage{}, err
	}
	for _, r := range rows {
		out.Items = append(out.Items, taskView(db.GetAgentTaskRow{
			ID: r.ID, Uuid: r.Uuid, OrganizationID: r.OrganizationID, EngagementID: r.EngagementID, Kind: r.Kind,
			RunUuid: r.RunUuid, Sequence: r.Sequence, Period: r.Period, Kinds: r.Kinds, Status: r.Status,
			Progress: r.Progress, ServerReport: r.ServerReport, ErrorCode: r.ErrorCode, ErrorMessage: r.ErrorMessage,
			Resolution: r.Resolution, RequestedBy: r.RequestedBy, ApprovedBy: r.ApprovedBy, ApprovedAt: r.ApprovedAt,
			ResolvedBy: r.ResolvedBy, AgentID: r.AgentID, ClaimedAt: r.ClaimedAt, FinishedAt: r.FinishedAt,
			CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, EngagementUuid: r.EngagementUuid, TaxpayerID: r.TaxpayerID,
			EngagementStatus: r.EngagementStatus, EngagementStartedAt: r.EngagementStartedAt, TaxpayerUuid: r.TaxpayerUuid,
			TaxpayerTitle: r.TaxpayerTitle, TaxpayerTaxID: r.TaxpayerTaxID, AgentUuid: r.AgentUuid, AgentName: r.AgentName,
			RequestedByName: r.RequestedByName, ApprovedByName: r.ApprovedByName,
			PeriodStart: r.PeriodStart, AgentDocumentID: r.AgentDocumentID, ResultUuid: r.ResultUuid, EdefterResult: r.EdefterResult,
			ManualCompletedBy: r.ManualCompletedBy, ManualCompletedAt: r.ManualCompletedAt,
			LucaCompanyLabel: r.LucaCompanyLabel, ManualCompletedByName: r.ManualCompletedByName,
			Auto: r.Auto,
		}, files[r.ID], cps[r.ID]))
	}
	byUUID := make(map[uuid.UUID]int64, len(rows))
	for _, r := range rows {
		byUUID[r.Uuid] = r.ID
	}
	if err := s.decorateSGK(ctx, sc, out.Items, byUUID); err != nil {
		return TaskPage{}, err
	}
	if f.RunUUID != nil {
		// Bir çalıştırmanın görevleri iş sırasıyla (cari görevi tetikle daha
		// önce açılmış olabilir; oluşturma zamanı sırayı vermez).
		sort.SliceStable(out.Items, func(i, j int) bool { return out.Items[i].Sequence < out.Items[j].Sequence })
	}
	return out, nil
}

func (s *Service) children(ctx context.Context, sc Scope, ids []int64) (map[int64][]db.AgentTaskFile, map[int64][]db.AgentTaskCounterparty, error) {
	files := map[int64][]db.AgentTaskFile{}
	cps := map[int64][]db.AgentTaskCounterparty{}
	if len(ids) == 0 {
		return files, cps, nil
	}
	fr, err := s.q.ListAgentTaskFiles(ctx, db.ListAgentTaskFilesParams{OrganizationID: sc.OrganizationID, TaskIds: ids})
	if err != nil {
		return nil, nil, err
	}
	for _, f := range fr {
		files[f.TaskID] = append(files[f.TaskID], f)
	}
	cr, err := s.q.ListAgentTaskCounterparties(ctx, db.ListAgentTaskCounterpartiesParams{OrganizationID: sc.OrganizationID, TaskIds: ids})
	if err != nil {
		return nil, nil, err
	}
	for _, c := range cr {
		cps[c.TaskID] = append(cps[c.TaskID], c)
	}
	return files, cps, nil
}

// row loads a task the caller can see.
func (s *Service) row(ctx context.Context, sc Scope, id uuid.UUID) (db.GetAgentTaskRow, error) {
	r, err := s.q.GetAgentTask(ctx, db.GetAgentTaskParams{
		OrganizationID: sc.OrganizationID, Uuid: id, AllEngagements: sc.ReadAll, UserID: sc.UserID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return db.GetAgentTaskRow{}, ErrNotFound
	}
	return r, err
}

// Get returns one task with its files and counterparties.
func (s *Service) Get(ctx context.Context, sc Scope, id uuid.UUID) (Task, error) {
	r, err := s.row(ctx, sc, id)
	if err != nil {
		return Task{}, err
	}
	files, cps, err := s.children(ctx, sc, []int64{r.ID})
	if err != nil {
		return Task{}, err
	}
	t := []Task{taskView(r, files[r.ID], cps[r.ID])}
	if err := s.decorateSGK(ctx, sc, t, map[uuid.UUID]int64{r.Uuid: r.ID}); err != nil {
		return Task{}, err
	}
	return t[0], nil
}

// Approve is the single confirmation of a cari task opened by the new
// counterparty trigger: the agent may run it from now on.
func (s *Service) Approve(ctx context.Context, sc Scope, id uuid.UUID) (Task, error) {
	if err := s.lucaEnabled(ctx, sc); err != nil {
		return Task{}, err
	}
	r, err := s.row(ctx, sc, id)
	if err != nil {
		return Task{}, err
	}
	if _, err := s.q.ApproveAgentTask(ctx, db.ApproveAgentTaskParams{
		ApprovedBy: optInt8(sc.UserID), OrganizationID: sc.OrganizationID, EngagementID: r.EngagementID, ID: r.ID,
	}); errors.Is(err, pgx.ErrNoRows) {
		return Task{}, ErrState
	} else if err != nil {
		return Task{}, err
	}
	return s.Get(ctx, sc, id)
}

// Cancel stops a task that has not started uploading. A running task (the
// user may be pressing "Yükle" in Luca) cannot be cancelled from the panel
// while its agent reports; once the agent is silent for 5 minutes it can
// (desktop audit K5).
func (s *Service) Cancel(ctx context.Context, sc Scope, id uuid.UUID) (Task, error) {
	r, err := s.row(ctx, sc, id)
	if err != nil {
		return Task{}, err
	}
	err = database.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if _, err := q.CancelAgentTask(ctx, db.CancelAgentTaskParams{
			ResolvedBy: optInt8(sc.UserID), OrganizationID: sc.OrganizationID, EngagementID: r.EngagementID, ID: r.ID,
			SilentBefore: pgtype.Timestamptz{Time: s.clock().Add(-SilentAgentAfter), Valid: true},
		}); errors.Is(err, pgx.ErrNoRows) {
			return ErrState
		} else if err != nil {
			return err
		}
		if err := cancelSGK(ctx, q, r); err != nil {
			return err
		}
		return s.closeTransfers(ctx, q, sc.OrganizationID, r.EngagementID, r.ID, sc.UserID, "TASK_CANCELLED")
	})
	if err != nil {
		return Task{}, err
	}
	return s.Get(ctx, sc, id)
}

// ResolveInput closes a needs_check task.
type ResolveInput struct {
	Imported *bool `json:"imported"`
}

// Resolve: the user looked in Luca and closes a needs_check task as
// imported or not. It is never retried by itself.
func (s *Service) Resolve(ctx context.Context, sc Scope, id uuid.UUID, in ResolveInput) (Task, error) {
	if in.Imported == nil {
		return Task{}, fmt.Errorf("%w: imported is required", ErrInvalid)
	}
	r, err := s.row(ctx, sc, id)
	if err != nil {
		return Task{}, err
	}
	res := "not_imported"
	if *in.Imported {
		res = "imported"
	}
	err = database.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if _, err := q.ResolveAgentTask(ctx, db.ResolveAgentTaskParams{
			Resolution: pgtype.Text{String: res, Valid: true}, ResolvedBy: optInt8(sc.UserID),
			OrganizationID: sc.OrganizationID, EngagementID: r.EngagementID, ID: r.ID,
		}); errors.Is(err, pgx.ErrNoRows) {
			return ErrState
		} else if err != nil {
			return err
		}
		files, err := q.ListTaskFilesOfTask(ctx, db.ListTaskFilesOfTaskParams{OrganizationID: sc.OrganizationID, EngagementID: r.EngagementID, TaskID: r.ID})
		if err != nil {
			return err
		}
		status, code := "failed", "NOT_IMPORTED"
		if *in.Imported {
			status, code = "imported", ""
		}
		for _, f := range files {
			if !f.TransferID.Valid || f.Status == FileOK || f.Status == FileFailed {
				continue
			}
			if _, err := q.FinishLucaWebTransfer(ctx, db.FinishLucaWebTransferParams{
				Status: status, CompletedBy: optInt8(sc.UserID), ErrorCode: optCode(code),
				OrganizationID: sc.OrganizationID, EngagementID: r.EngagementID, ID: f.TransferID.Int64,
			}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return Task{}, err
	}
	return s.Get(ctx, sc, id)
}

// agentID resolves the office's active desktop agent.
func (s *Service) agentID(ctx context.Context, sc Scope, agent uuid.UUID) (int64, error) {
	if agent == uuid.Nil {
		return 0, ErrAgentUnknown
	}
	a, err := s.q.GetActiveDesktopAgent(ctx, db.GetActiveDesktopAgentParams{OrganizationID: sc.OrganizationID, Uuid: agent})
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrAgentUnknown
	}
	if err != nil {
		return 0, err
	}
	return a.ID, nil
}

// Claim lets an office agent take an approved queued task. The agent works
// on one task at a time and a run in order. A bulk export's files are built
// now — after the taxpayer's cari task wrote the Luca codes — inside the
// double export guard; when nothing can go, the task ends as done with
// NOTHING_TO_EXPORT. The same agent claiming again gets the same task.
func (s *Service) Claim(ctx context.Context, sc Scope, id, agent uuid.UUID) (Task, error) {
	return s.ClaimWith(ctx, sc, id, agent, ClaimOptions{})
}

// ClaimOptions is what the claiming helper can do.
type ClaimOptions struct {
	// CariStep: the helper runs a bulk export's cari step itself (opens the
	// new counterparties in Luca, then reports them with CariStep). The
	// invoices wait for that report; a task with nothing else to send stays
	// open for it instead of ending as NOTHING_TO_EXPORT.
	CariStep bool
	// PlanStep: the helper reads Luca's chart of accounts and opens the
	// accounts the documents need (lucaplan.go). Every file waits for the
	// cari step's report, so the accounts exist before a file is built.
	// Only a helper that also runs the cari step can say so.
	PlanStep bool
}

// ClaimWith is Claim for a helper that names what it can do.
func (s *Service) ClaimWith(ctx context.Context, sc Scope, id, agent uuid.UUID, opts ClaimOptions) (Task, error) {
	if r, err := s.row(ctx, sc, id); err == nil && r.Kind == KindSGKDebt {
		return s.claimSGK(ctx, sc, r, agent)
	}
	if err := s.lucaEnabled(ctx, sc); err != nil {
		return Task{}, err
	}
	if err := s.lucaConsented(ctx, sc); err != nil {
		return Task{}, err
	}
	agentID, err := s.agentID(ctx, sc, agent)
	if err != nil {
		return Task{}, err
	}
	r, err := s.row(ctx, sc, id)
	if err != nil {
		return Task{}, err
	}
	if !r.ApprovedAt.Valid {
		return Task{}, ErrNotApproved
	}
	// Aynı ajanın bitmemiş görevi yeniden alınabilir (idempotent claim).
	ownOpen := r.AgentID.Valid && r.AgentID.Int64 == agentID && !Terminal(r.Status)
	if r.Status != StatusQueued && !ownOpen {
		return Task{}, ErrState
	}
	busy, err := s.q.CountAgentBusyTasks(ctx, db.CountAgentBusyTasksParams{OrganizationID: sc.OrganizationID, AgentID: optInt8(agentID), ID: r.ID})
	if err != nil {
		return Task{}, err
	}
	if busy > 0 {
		return Task{}, ErrAgentBusy
	}
	if r.RunUuid.Valid {
		n, err := s.q.CountRunBlockers(ctx, db.CountRunBlockersParams{OrganizationID: sc.OrganizationID, RunUuid: r.RunUuid, Sequence: r.Sequence})
		if err != nil {
			return Task{}, err
		}
		if n > 0 {
			return Task{}, ErrNotReady
		}
	}
	// Files are built on the first claim only; a retried task ("Tekrar
	// dene", retry.go) keeps claimed_at and its files.
	first := r.Status == StatusQueued && !r.ClaimedAt.Valid && r.Kind == KindBulkExport
	err = database.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if first {
			// Ofis dosyaları "Dosyayı hazırla" ile önce kurduysa (elle yol)
			// yeniden kurulmaz; satır kilidi yarışı tek kazanana bırakır.
			if built, err := s.markFilesBuilt(ctx, q, sc, r); err != nil {
				return err
			} else if !built {
				first = false
			}
		}
		if _, err := q.ClaimAgentTask(ctx, db.ClaimAgentTaskParams{
			AgentID: optInt8(agentID), OrganizationID: sc.OrganizationID, EngagementID: r.EngagementID, ID: r.ID,
		}); errors.Is(err, pgx.ErrNoRows) {
			return ErrState
		} else if err != nil {
			return err
		}
		if r.Kind == KindCariSync && !s.lucaAccountsKnown() {
			_, err := q.FinishAgentTaskBySystem(ctx, db.FinishAgentTaskBySystemParams{
				Status: StatusFailed, ErrorCode: optCode("MAP_UNSUPPORTED"), ErrorMessage: optText(msgCariNoAccounts, 2000),
				OrganizationID: sc.OrganizationID, EngagementID: r.EngagementID, ID: r.ID,
			})
			return err
		}
		if !first {
			return nil
		}
		return s.buildFiles(ctx, q, sc, r, agentID, opts.CariStep, opts.CariStep && opts.PlanStep)
	})
	if err != nil {
		return Task{}, err
	}
	return s.Get(ctx, sc, id)
}

// markFilesBuilt locks a queued bulk export whose files were never built
// and marks them built (claimed_at). False: someone else built them first
// or the task no longer waits.
func (s *Service) markFilesBuilt(ctx context.Context, q *db.Queries, sc Scope, r db.GetAgentTaskRow) (bool, error) {
	_, err := q.MarkAgentTaskFilesBuilt(ctx, db.MarkAgentTaskFilesBuiltParams{
		OrganizationID: sc.OrganizationID, EngagementID: r.EngagementID, ID: r.ID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// buildFiles builds a bulk export's files inside the double export guard;
// when nothing can go, the task ends as done with NOTHING_TO_EXPORT.
func (s *Service) buildFiles(ctx context.Context, q *db.Queries, sc Scope, r db.GetAgentTaskRow, agentID int64, cariStep, planStep bool) error {
	if s.builder == nil {
		return fmt.Errorf("agenttasks: no file builder")
	}
	// Cari step not done (no helper runs it inside the export yet): the
	// invoices wait, their new counterparties are not in Luca. With the
	// account step every kind waits for the helper's reading of Luca's chart.
	pending, err := q.CountPendingAgentTaskCounterparties(ctx, db.CountPendingAgentTaskCounterpartiesParams{
		OrganizationID: sc.OrganizationID, EngagementID: r.EngagementID, TaskID: r.ID,
	})
	if err != nil {
		return err
	}
	kinds, held := holdForSteps(r.Kinds, pending > 0, planStep)
	built, err := s.builder.Build(ctx, q, BuildInput{
		OrganizationID: sc.OrganizationID, EngagementID: r.EngagementID, EngagementUUID: r.EngagementUuid,
		TaxpayerID: r.TaxpayerID, TaxpayerUUID: r.TaxpayerUuid, EngagementStatus: r.EngagementStatus,
		EngagementStartedAt: r.EngagementStartedAt.Time,
		TaskID:              r.ID, TaskUUID: r.Uuid, Period: r.Period.String, Kinds: kinds,
		UserID: sc.UserID, AgentID: agentID, IncludeExported: r.IncludeExported,
	})
	if err != nil {
		return err
	}
	built.Report.Skipped = append(built.Report.Skipped, held...)
	rep, _ := json.Marshal(built.Report)
	if err := q.SetAgentTaskServerReport(ctx, db.SetAgentTaskServerReportParams{
		ServerReport: rep, OrganizationID: sc.OrganizationID, EngagementID: r.EngagementID, ID: r.ID,
	}); err != nil {
		return err
	}
	if built.Files == 0 && (!cariStep || len(held) == 0) && !planStep {
		_, err := q.FinishAgentTaskBySystem(ctx, db.FinishAgentTaskBySystemParams{
			Status: StatusDone, ErrorCode: optCode("NOTHING_TO_EXPORT"),
			OrganizationID: sc.OrganizationID, EngagementID: r.EngagementID, ID: r.ID,
		})
		return err
	}
	return nil
}

// CariStepInput is the helper's report of a bulk export's cari step: what
// became of the counterparties the task asked for.
type CariStepInput struct {
	AgentUUID      uuid.UUID            `json:"agent_uuid"`
	Counterparties []CounterpartyResult `json:"counterparties"`
	// Plan is Luca's chart of accounts as the helper read it (lucaplan.go):
	// before the step with PlanOnly, after the upload to prove what opened.
	Plan *PlanReport `json:"plan"`
	// PlanOnly: the helper only sends the chart and asks which accounts to
	// open; nothing is built and the task's Accounts answer.
	PlanOnly bool `json:"plan_only"`
	// Accounts: what became of the accounts the task asked to open.
	Accounts []AccountResult `json:"accounts"`
}

// CariStep ends a bulk export's cari step. The helper looked the task's
// new counterparties up in Luca's account plan and opened the missing
// ones; their codes go to the counterparty memory (only the ones the task
// asked for, as in Finish) and the invoice files held at claim
// (CARI_STEP_PENDING) are built now, after the files the task already has.
// When no counterparty was resolved the invoices keep waiting. A task that
// then has no file at all ends as done with NOTHING_TO_EXPORT. Calling it
// again is harmless: the invoices are built once.
//
// The account step (lucaplan.go) runs through the same call. With PlanOnly
// the helper sends Luca's chart of accounts: it is stored, the documents
// are counted against it and the accounts to open come back in the task
// (nothing is built). The closing call names what was opened and, when the
// helper read the chart again, carries that reading; the waiting files are
// built on the accounts Luca has, and a document whose account could not be
// opened is left out (ACCOUNT_NOT_OPEN_IN_LUCA).
func (s *Service) CariStep(ctx context.Context, sc Scope, id uuid.UUID, in CariStepInput) (Task, error) {
	if len(in.Counterparties) > 1000 {
		return Task{}, fmt.Errorf("%w: at most 1000 counterparties", ErrInvalid)
	}
	if len(in.Accounts) > maxOpenAccounts {
		return Task{}, fmt.Errorf("%w: at most %d accounts", ErrInvalid, maxOpenAccounts)
	}
	if in.PlanOnly && in.Plan == nil {
		return Task{}, fmt.Errorf("%w: plan_only needs a plan", ErrInvalid)
	}
	if err := checkPlan(in.Plan); err != nil {
		return Task{}, err
	}
	for _, c := range in.Counterparties {
		if err := checkCounterparty(c); err != nil {
			return Task{}, err
		}
	}
	agentID, err := s.agentID(ctx, sc, in.AgentUUID)
	if err != nil {
		return Task{}, err
	}
	r, err := s.row(ctx, sc, id)
	if err != nil {
		return Task{}, err
	}
	if r.Kind != KindBulkExport {
		return Task{}, fmt.Errorf("%w: the cari step belongs to a bulk export", ErrInvalid)
	}
	if !r.AgentID.Valid || r.AgentID.Int64 != agentID || Terminal(r.Status) {
		return Task{}, ErrState
	}
	if s.builder == nil {
		return Task{}, fmt.Errorf("agenttasks: no file builder")
	}
	build := func(q *db.Queries, kinds []string, last int32, chart *ae.Chart, dry bool) (Built, error) {
		return s.builder.Build(ctx, q, BuildInput{
			OrganizationID: sc.OrganizationID, EngagementID: r.EngagementID, EngagementUUID: r.EngagementUuid,
			TaxpayerID: r.TaxpayerID, TaxpayerUUID: r.TaxpayerUuid, EngagementStatus: r.EngagementStatus,
			EngagementStartedAt: r.EngagementStartedAt.Time,
			TaskID:              r.ID, TaskUUID: r.Uuid, Period: r.Period.String, Kinds: kinds,
			UserID: sc.UserID, AgentID: agentID, IncludeExported: r.IncludeExported, SequenceFrom: last,
			Chart: chart, DryRun: dry,
		})
	}
	setAccounts := func(q *db.Queries, list []AccountView) error {
		raw, _ := json.Marshal(list)
		return q.SetAgentTaskLucaAccounts(ctx, db.SetAgentTaskLucaAccountsParams{
			LucaAccounts: raw, OrganizationID: sc.OrganizationID, EngagementID: r.EngagementID, ID: r.ID,
		})
	}
	before, stepRan := accountsOf(r.LucaAccounts)
	if in.PlanOnly {
		err = database.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
			q := s.q.WithTx(tx)
			if err := storeChart(ctx, q, r, *in.Plan); err != nil {
				return err
			}
			chart, err := loadChart(ctx, q, r)
			if err != nil {
				return err
			}
			var kinds []string
			for _, k := range r.Kinds {
				if chartKinds[k] {
					kinds = append(kinds, k)
				}
			}
			built, err := build(q, kinds, 0, chart, true)
			if err != nil {
				return err
			}
			return setAccounts(q, accountsToOpen(built.Needs, before))
		})
		if err != nil {
			return Task{}, err
		}
		return s.Get(ctx, sc, id)
	}
	err = database.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		// The account step ran in this task: the files follow Luca's chart
		// (read again after the upload when the helper sent it).
		var chart *ae.Chart
		if in.Plan != nil {
			if err := storeChart(ctx, q, r, *in.Plan); err != nil {
				return err
			}
		}
		if stepRan || in.Plan != nil {
			var err error
			if chart, err = loadChart(ctx, q, r); err != nil {
				return err
			}
			if err := setAccounts(q, settleAccounts(before, in.Accounts, chart, in.Plan != nil)); err != nil {
				return err
			}
		}
		asked, err := q.ListTaskCounterpartiesOfTask(ctx, db.ListTaskCounterpartiesOfTaskParams{OrganizationID: sc.OrganizationID, EngagementID: r.EngagementID, TaskID: r.ID})
		if err != nil {
			return err
		}
		want := make(map[string]bool, len(asked))
		for _, a := range asked {
			want[a.TaxID+"/"+a.MainCode] = true
		}
		for _, c := range in.Counterparties {
			if !want[c.TaxID+"/"+c.MainCode] {
				continue
			}
			if err := s.writeCounterparty(ctx, q, r, c); err != nil {
				return err
			}
		}
		pending, err := q.CountPendingAgentTaskCounterparties(ctx, db.CountPendingAgentTaskCounterpartiesParams{
			OrganizationID: sc.OrganizationID, EngagementID: r.EngagementID, TaskID: r.ID,
		})
		if err != nil {
			return err
		}
		var rep ServerReport
		if len(r.ServerReport) > 0 {
			if err := json.Unmarshal(r.ServerReport, &rep); err != nil {
				return err
			}
		}
		// Nothing held (built before), or no counterparty resolved (the
		// invoices keep waiting; the kinds held for the account step go).
		kinds, rest := heldKinds(rep.Skipped, len(asked) > 0 && int(pending) >= len(asked))
		if len(kinds) == 0 {
			return nil
		}
		files, err := q.ListTaskFilesOfTask(ctx, db.ListTaskFilesOfTaskParams{OrganizationID: sc.OrganizationID, EngagementID: r.EngagementID, TaskID: r.ID})
		if err != nil {
			return err
		}
		last := int32(0)
		for _, f := range files {
			last = max(last, f.Sequence)
		}
		built, err := build(q, kinds, last, chart, false)
		if err != nil {
			return err
		}
		rep.Skipped = append(rest, built.Report.Skipped...)
		rep.Check = append(rep.Check, built.Report.Check...)
		rep.AlreadyExported = append(rep.AlreadyExported, built.Report.AlreadyExported...)
		rep.Counts = append(rep.Counts, built.Report.Counts...)
		raw, _ := json.Marshal(rep)
		if err := q.SetAgentTaskServerReport(ctx, db.SetAgentTaskServerReportParams{
			ServerReport: raw, OrganizationID: sc.OrganizationID, EngagementID: r.EngagementID, ID: r.ID,
		}); err != nil {
			return err
		}
		if len(files)+built.Files == 0 && !accountStepPending(&rep) {
			_, err := q.FinishAgentTaskBySystem(ctx, db.FinishAgentTaskBySystemParams{
				Status: StatusDone, ErrorCode: optCode("NOTHING_TO_EXPORT"),
				OrganizationID: sc.OrganizationID, EngagementID: r.EngagementID, ID: r.ID,
			})
			return err
		}
		return nil
	})
	if err != nil {
		return Task{}, err
	}
	return s.Get(ctx, sc, id)
}

// ReasonCariStepPending: the invoices of an export wait for its cari step
// (new counterparties not opened in Luca yet); they are not in the files.
const ReasonCariStepPending = "CARI_STEP_PENDING"

// ProgressInput is the agent's counter.
type ProgressInput struct {
	AgentUUID uuid.UUID `json:"agent_uuid"`
	Status    string    `json:"status"`
	Step      int       `json:"step"`
	Steps     int       `json:"steps"`
	Message   string    `json:"message"`
}

// Progress records waiting_user / running and "Dosya 2/4".
func (s *Service) Progress(ctx context.Context, sc Scope, id uuid.UUID, in ProgressInput) (Task, error) {
	if in.Status != StatusWaitingUser && in.Status != StatusRunning {
		return Task{}, fmt.Errorf("%w: status must be waiting_user or running", ErrInvalid)
	}
	if in.Step < 0 || in.Steps < 0 || in.Step > 10000 || in.Steps > 10000 {
		return Task{}, fmt.Errorf("%w: step out of range", ErrInvalid)
	}
	agentID, err := s.agentID(ctx, sc, in.AgentUUID)
	if err != nil {
		return Task{}, err
	}
	r, err := s.row(ctx, sc, id)
	if err != nil {
		return Task{}, err
	}
	raw, _ := json.Marshal(Progress{Step: in.Step, Steps: in.Steps, Message: clip(in.Message, 200)})
	if _, err := s.q.SetAgentTaskProgress(ctx, db.SetAgentTaskProgressParams{
		Status: in.Status, Progress: raw, OrganizationID: sc.OrganizationID, EngagementID: r.EngagementID, ID: r.ID, AgentID: optInt8(agentID),
	}); errors.Is(err, pgx.ErrNoRows) {
		return Task{}, ErrState
	} else if err != nil {
		return Task{}, err
	}
	return s.Get(ctx, sc, id)
}

// FileRef is a stored task file for download.
type FileRef struct {
	Name        string
	ContentType string
	SHA256      string
	StorageKey  string
	Size        int64
}

// File returns a file of a task the caller can see (agent download).
func (s *Service) File(ctx context.Context, sc Scope, id, file uuid.UUID) (FileRef, error) {
	r, err := s.row(ctx, sc, id)
	if err != nil {
		return FileRef{}, err
	}
	if Terminal(r.Status) {
		// An ended task is not run again (desktop audit K5): a helper that
		// retries an old task gets 409 TASK_STATE and drops it.
		return FileRef{}, ErrState
	}
	f, err := s.q.GetAgentTaskFile(ctx, db.GetAgentTaskFileParams{OrganizationID: sc.OrganizationID, EngagementID: r.EngagementID, TaskID: r.ID, Uuid: file})
	if errors.Is(err, pgx.ErrNoRows) {
		return FileRef{}, ErrNotFound
	}
	if err != nil {
		return FileRef{}, err
	}
	return FileRef{Name: f.Name, ContentType: f.ContentType, SHA256: f.Sha256, StorageKey: f.StorageKey, Size: f.Size}, nil
}

// FileResultInput is the agent's outcome of one uploaded file.
type FileResultInput struct {
	AgentUUID   uuid.UUID     `json:"agent_uuid"`
	Status      string        `json:"status"`
	LucaMessage string        `json:"luca_message"`
	Entries     []EntryResult `json:"entries"`
	// ImportedCount: rows Luca took from a file it partly rejected
	// (status failed); missing when Luca took none or did not say.
	ImportedCount *int32 `json:"imported_count"`
}

// maxEntryResults bounds the error report of one file.
const maxEntryResults = 2000

// ReportFile records the outcome of one file right after its upload, so a
// crash later loses nothing. Error rows are matched to the file's
// documents (entry number or document number → document key). A journal
// export's transfer becomes imported / failed with its file.
func (s *Service) ReportFile(ctx context.Context, sc Scope, id, file uuid.UUID, in FileResultInput) (Task, error) {
	switch in.Status {
	case FileOK, FileFailed, FileUnknown:
	default:
		return Task{}, fmt.Errorf("%w: status must be ok, failed or unknown", ErrInvalid)
	}
	if len(in.Entries) > maxEntryResults {
		return Task{}, fmt.Errorf("%w: at most %d entry results", ErrInvalid, maxEntryResults)
	}
	imported := pgtype.Int4{}
	if in.ImportedCount != nil {
		if *in.ImportedCount < 0 || in.Status != FileFailed {
			return Task{}, fmt.Errorf("%w: imported_count is only for a failed file and not negative", ErrInvalid)
		}
		imported = pgtype.Int4{Int32: *in.ImportedCount, Valid: *in.ImportedCount > 0}
	}
	agentID, err := s.agentID(ctx, sc, in.AgentUUID)
	if err != nil {
		return Task{}, err
	}
	r, err := s.row(ctx, sc, id)
	if err != nil {
		return Task{}, err
	}
	if !r.AgentID.Valid || r.AgentID.Int64 != agentID || Terminal(r.Status) || r.Status == StatusQueued {
		return Task{}, ErrState
	}
	f, err := s.q.GetAgentTaskFile(ctx, db.GetAgentTaskFileParams{OrganizationID: sc.OrganizationID, EngagementID: r.EngagementID, TaskID: r.ID, Uuid: file})
	if errors.Is(err, pgx.ErrNoRows) {
		return Task{}, ErrNotFound
	}
	if err != nil {
		return Task{}, err
	}
	if r.Kind == KindBulkExport && in.Status != FileUnknown {
		before, err := s.q.HasLucaImportBefore(ctx, db.HasLucaImportBeforeParams{
			OrganizationID: sc.OrganizationID, EngagementID: r.EngagementID, TaskID: r.ID,
		})
		if err != nil {
			return Task{}, err
		}
		in.Status, in.LucaMessage = ReviewLucaFileResult(in.Status, in.LucaMessage, len(in.Entries), in.ImportedCount != nil, before)
		if in.Status != FileFailed {
			imported = pgtype.Int4{}
		}
	}
	var docs []FileDocument
	_ = json.Unmarshal(f.Documents, &docs)
	entries, err := MatchEntries(in.Entries, docs)
	if err != nil {
		return Task{}, err
	}
	raw, _ := json.Marshal(entries)
	err = database.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if _, err := q.ReportAgentTaskFile(ctx, db.ReportAgentTaskFileParams{
			Status: in.Status, LucaMessage: optText(in.LucaMessage, 500), EntryResults: raw, ImportedCount: imported,
			OrganizationID: sc.OrganizationID, EngagementID: r.EngagementID, TaskID: r.ID, Uuid: file,
		}); errors.Is(err, pgx.ErrNoRows) {
			return ErrState
		} else if err != nil {
			return err
		}
		// Luca's "<kod> alt hesap değildir" is not learned from: it only
		// says the code is not an existing sub account (missing, or a main
		// account), not that it has sub accounts. What Luca has is read
		// from its chart of accounts (lucaplan.go).
		if !f.TransferID.Valid {
			return nil
		}
		return settleTransfer(ctx, q, r, f.TransferID.Int64, in.LucaMessage)
	})
	if err != nil {
		return Task{}, err
	}
	return s.Get(ctx, sc, id)
}

// lucaPlanTarget is the account plan target of the Luca exports.
const lucaPlanTarget = "luca"

// Review messages of a Luca upload the server does not take as settled.
const (
	msgLucaResultUnclear = "Luca'nın sonucu anlaşılamadı; sonucu Luca'da kontrol edip panelden onaylayın. Belgeler aktarıldı sayılmadı."
	msgLucaFirstImport   = "Bu firmaya yardımcıyla ilk Luca aktarımı: sonucu Luca'da kontrol edip panelden onaylayın. Belgeler aktarıldı sayılmadı."
)

// ReviewLucaFileResult is the server's guard over a bulk export file's
// outcome (desktop beta.12 sends the status and the result text it read):
//   - "ok" without any result text, and "failed" without a matched error
//     row or an imported count (only a failure word in the page text), are
//     not understood: the file becomes unknown, the task needs_check, its
//     documents are not marked transferred and "Tekrar dene" never sends it
//     again (a failed file would be re-uploaded: a duplicate in Luca);
//   - the first Luca upload of a firm (importedBefore false) always waits
//     for the accountant's own check, whatever the helper read.
//
// The helper's text is kept after the reason.
func ReviewLucaFileResult(status, message string, entries int, importedCount, importedBefore bool) (string, string) {
	note := ""
	switch {
	case status == FileOK && strings.TrimSpace(message) == "",
		status == FileFailed && entries == 0 && !importedCount:
		note = msgLucaResultUnclear
	case !importedBefore && (status == FileOK || status == FileFailed):
		note = msgLucaFirstImport
	}
	if note == "" {
		return status, message
	}
	if m := strings.TrimSpace(message); m != "" {
		note += " Luca: " + m
	}
	return FileUnknown, note
}

// TransferOutcome is a journal export's transfer status once each of its
// files has an outcome: all ok → imported, one failed → failed; a file
// without an outcome (or unknown) leaves it open ("" ).
func TransferOutcome(files []string) string {
	failed := false
	for _, st := range files {
		switch st {
		case FilePending, FileUnknown:
			return ""
		case FileFailed:
			failed = true
		}
	}
	if failed {
		return "failed"
	}
	return "imported"
}

// settleTransfer closes a luca_web transfer when every file of its export
// in the task has an outcome.
func settleTransfer(ctx context.Context, q *db.Queries, r db.GetAgentTaskRow, transferID int64, message string) error {
	files, err := q.ListTaskFilesOfTask(ctx, db.ListTaskFilesOfTaskParams{OrganizationID: r.OrganizationID, EngagementID: r.EngagementID, TaskID: r.ID})
	if err != nil {
		return err
	}
	var sts []string
	for _, f := range files {
		if f.TransferID.Valid && f.TransferID.Int64 == transferID {
			sts = append(sts, f.Status)
		}
	}
	st := TransferOutcome(sts)
	if st == "" {
		return nil
	}
	code := ""
	if st == "failed" {
		code = "LUCA_REJECTED"
	}
	_, err = q.FinishLucaWebTransfer(ctx, db.FinishLucaWebTransferParams{
		Status: st, CompletedBy: r.ApprovedBy, ErrorCode: optCode(code), ErrorMessage: optText(message, 2000),
		OrganizationID: r.OrganizationID, EngagementID: r.EngagementID, ID: transferID,
	})
	return err
}

// MatchEntries checks the agent's error rows and fills document_key from
// the file's documents: by document number, else by entry number (the
// 1-based position of the document in the file: Fiş No runs 1…n).
func MatchEntries(in []EntryResult, docs []FileDocument) ([]EntryResult, error) {
	byNo := map[string]string{}
	for _, d := range docs {
		if d.DocumentNo != "" {
			byNo[strings.TrimSpace(d.DocumentNo)] = d.DocumentKey
		}
	}
	out := make([]EntryResult, 0, len(in))
	for _, e := range in {
		if e.Status != FileOK && e.Status != FileFailed {
			return nil, fmt.Errorf("%w: entry status must be ok or failed", ErrInvalid)
		}
		if e.Row < 0 {
			return nil, fmt.Errorf("%w: row out of range", ErrInvalid)
		}
		e.EntryNo = clip(strings.TrimSpace(e.EntryNo), 40)
		e.DocumentNo = clip(strings.TrimSpace(e.DocumentNo), 100)
		e.LucaEntryNo = clip(strings.TrimSpace(e.LucaEntryNo), 40)
		e.Reason = clip(strings.TrimSpace(e.Reason), 300)
		e.DocumentKey = ""
		if k, ok := byNo[e.DocumentNo]; ok && e.DocumentNo != "" {
			e.DocumentKey = k
		} else if n := atoi(e.EntryNo); n >= 1 && n <= len(docs) {
			e.DocumentKey = docs[n-1].DocumentKey
			if e.DocumentNo == "" {
				e.DocumentNo = docs[n-1].DocumentNo
			}
		}
		out = append(out, e)
	}
	return out, nil
}

// CounterpartyResult is the agent's outcome for one counterparty.
type CounterpartyResult struct {
	TaxID       string `json:"tax_id"`
	MainCode    string `json:"main_code"`
	Status      string `json:"status"`
	AccountCode string `json:"account_code"`
	Title       string `json:"title"`
	Message     string `json:"message"`
}

// ResultInput is the agent's final report.
type ResultInput struct {
	AgentUUID      uuid.UUID            `json:"agent_uuid"`
	Outcome        string               `json:"outcome"`
	ErrorCode      string               `json:"error_code"`
	ErrorMessage   string               `json:"error_message"`
	Counterparties []CounterpartyResult `json:"counterparties"`
	// Edefter is an e-Defter check's reading (required when it ends done).
	Edefter *EdefterResult `json:"edefter"`
	// LucaLabel is the Luca name of the taxpayer's firm when the helper
	// picked it as the only candidate by the taxpayer's title and Luca's
	// page header showed the taxpayer's tax id. Stored as the engagement's
	// luca_label unless the office already chose one.
	LucaLabel string `json:"luca_label"`
	// Plan is a chart reading's result (luca_chart_read, required when it
	// ends done): Luca's chart of accounts as the helper read it.
	Plan *PlanReport `json:"plan"`
}

// FinalStatus derives a task's end from the agent's outcome and its files:
// failed / needs_check as reported; otherwise every file ok → done, a
// failed file → partial, a file without an outcome → needs_check (the
// upload may have happened: never retried by itself).
func FinalStatus(outcome string, files []string) string {
	if outcome == StatusFailed || outcome == StatusNeedsCheck {
		return outcome
	}
	failed := false
	for _, st := range files {
		switch st {
		case FilePending, FileUnknown:
			return StatusNeedsCheck
		case FileFailed:
			failed = true
		}
	}
	if failed {
		return StatusPartial
	}
	return StatusDone
}

// Finish records the agent's final report. Cari results are written to the
// counterparty memory (source Luca, the task's approver as decider); a
// memory entry with another code is kept and the row becomes conflict for
// the office to check.
func (s *Service) Finish(ctx context.Context, sc Scope, id uuid.UUID, in ResultInput) (Task, error) {
	if r, err := s.row(ctx, sc, id); err == nil && r.Kind == KindSGKDebt {
		return s.finishSGK(ctx, sc, r, in)
	}
	switch in.Outcome {
	case StatusDone, StatusFailed, StatusNeedsCheck:
	default:
		return Task{}, fmt.Errorf("%w: outcome must be done, failed or needs_check", ErrInvalid)
	}
	code := strings.TrimSpace(in.ErrorCode)
	if code != "" && !errorCodeRe.MatchString(code) {
		return Task{}, fmt.Errorf("%w: error_code", ErrInvalid)
	}
	if len(in.Counterparties) > 1000 {
		return Task{}, fmt.Errorf("%w: at most 1000 counterparties", ErrInvalid)
	}
	for _, c := range in.Counterparties {
		if err := checkCounterparty(c); err != nil {
			return Task{}, err
		}
	}
	agentID, err := s.agentID(ctx, sc, in.AgentUUID)
	if err != nil {
		return Task{}, err
	}
	r, err := s.row(ctx, sc, id)
	if err != nil {
		return Task{}, err
	}
	if !r.AgentID.Valid || r.AgentID.Int64 != agentID || Terminal(r.Status) {
		return Task{}, ErrState
	}
	if r.Kind == KindEdefterCheck && in.Outcome == StatusDone {
		// A read-only check: no files, no counterparties; its reading ends it.
		return s.finishEdefter(ctx, sc, r, agentID, in.Edefter)
	}
	if in.Edefter != nil && r.Kind != KindEdefterCheck {
		return Task{}, fmt.Errorf("%w: edefter is only for an e-Defter check", ErrInvalid)
	}
	if in.Plan != nil && r.Kind != KindChartRead {
		return Task{}, fmt.Errorf("%w: plan is only for a chart reading", ErrInvalid)
	}
	if r.Kind == KindChartRead && in.Outcome == StatusDone && in.Plan == nil {
		return Task{}, fmt.Errorf("%w: a chart reading ends done with its plan", ErrInvalid)
	}
	if IsReport(r.Kind) && in.Outcome == StatusDone {
		// A report task is done only by its file (POST …/report-file).
		return Task{}, fmt.Errorf("%w: a report task ends with its file; send outcome failed or needs_check otherwise", ErrInvalid)
	}
	err = database.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		// Only the counterparties the task asked for are written; any other
		// tax id is ignored the same way whether or not it is on the
		// platform (D1b), and never reaches the counterparty memory.
		asked, err := q.ListTaskCounterpartiesOfTask(ctx, db.ListTaskCounterpartiesOfTaskParams{OrganizationID: sc.OrganizationID, EngagementID: r.EngagementID, TaskID: r.ID})
		if err != nil {
			return err
		}
		want := make(map[string]bool, len(asked))
		for _, a := range asked {
			want[a.TaxID+"/"+a.MainCode] = true
		}
		for _, c := range in.Counterparties {
			if !want[c.TaxID+"/"+c.MainCode] {
				continue
			}
			if err := s.writeCounterparty(ctx, q, r, c); err != nil {
				return err
			}
		}
		files, err := q.ListTaskFilesOfTask(ctx, db.ListTaskFilesOfTaskParams{OrganizationID: sc.OrganizationID, EngagementID: r.EngagementID, TaskID: r.ID})
		if err != nil {
			return err
		}
		sts := make([]string, 0, len(files))
		for _, f := range files {
			sts = append(sts, f.Status)
		}
		status := FinalStatus(in.Outcome, sts)
		if r.Kind == KindCariSync && in.Outcome == StatusDone {
			status = cariStatus(in.Counterparties)
		}
		if (r.Kind == KindEdefterCheck || r.Kind == KindChartRead) && status == StatusNeedsCheck {
			// Nothing was written in Luca: there is nothing to check by hand.
			status = StatusFailed
		}
		if r.Kind == KindChartRead && status == StatusDone {
			// Luca's copy of the chart and, if HAKAN has none, the plan.
			if err := storeChartRead(ctx, q, r, in.Plan); err != nil {
				return err
			}
		}
		if _, err := q.FinishAgentTask(ctx, db.FinishAgentTaskParams{
			Status: status, ErrorCode: optCode(code), ErrorMessage: optText(in.ErrorMessage, 2000),
			OrganizationID: sc.OrganizationID, EngagementID: r.EngagementID, ID: r.ID, AgentID: optInt8(agentID),
		}); errors.Is(err, pgx.ErrNoRows) {
			return ErrState
		} else if err != nil {
			return err
		}
		if label := CleanLucaCompanyName(in.LucaLabel); label != "" {
			if err := q.LearnLucaCompanyMatch(ctx, db.LearnLucaCompanyMatchParams{
				OrganizationID: sc.OrganizationID, EngagementID: r.EngagementID, LucaCompanyLabel: label,
			}); err != nil {
				return err
			}
		}
		if status == StatusFailed {
			// Nothing was uploaded for the files without an outcome.
			return s.closeTransfers(ctx, q, sc.OrganizationID, r.EngagementID, r.ID, 0, nonEmpty(code, "TASK_FAILED"))
		}
		return nil
	})
	if err != nil {
		return Task{}, err
	}
	if IsReport(r.Kind) {
		s.notifyReport(ctx, r, false, reportFailText(code, in.ErrorMessage))
	}
	return s.Get(ctx, sc, id)
}

// reportFailText is the asker's reason for a report the helper could not
// bring: the helper's message, else a sentence for its error code.
func reportFailText(code, message string) string {
	if m := strings.TrimSpace(message); m != "" {
		return clip(m, 300)
	}
	switch code {
	case "FIRM_NOT_FOUND", "FIRM_MISMATCH":
		return "Mükellefin firması Luca'da bulunamadı."
	case "FIRM_NOT_IN_LUCA":
		return "Bu mükellef Luca kayıtlarında görünmüyor."
	case "LOGIN_TIMEOUT":
		return "Ofis bilgisayarında Luca'ya giriş yapılmadı."
	case "SCREEN_CHANGED":
		return "Luca'nın rapor ekranı tanınmadı; \"Luca ekranlarını tanıt\" ile ekranları yeniden tanıtın."
	case "DOWNLOAD_TIMEOUT":
		return "Luca'dan Excel dosyası inmedi."
	case "USER_CANCELLED":
		return "Ofis bilgisayarında işlem durduruldu."
	}
	return "Ofis bilgisayarındaki Luca yardımcısı raporu getiremedi."
}

// cariStatus: every counterparty found or created → done; some failed →
// partial.
func cariStatus(rs []CounterpartyResult) string {
	for _, c := range rs {
		if c.Status == CariFailed {
			return StatusPartial
		}
	}
	return StatusDone
}

func checkCounterparty(c CounterpartyResult) error {
	if !taxIDRe.MatchString(c.TaxID) || !mainCodeRe.MatchString(c.MainCode) {
		return fmt.Errorf("%w: counterparty tax_id / main_code", ErrInvalid)
	}
	switch c.Status {
	case CariFound, CariCreated:
		if !accountRe.MatchString(c.AccountCode) || !strings.HasPrefix(c.AccountCode, c.MainCode) {
			return fmt.Errorf("%w: counterparty account_code %q", ErrInvalid, c.AccountCode)
		}
	case CariFailed:
	default:
		return fmt.Errorf("%w: counterparty status must be found, created or failed", ErrInvalid)
	}
	return nil
}

// writeCounterparty stores one cari result and, when found / created,
// writes the code to the counterparty memory without overwriting another
// decision.
func (s *Service) writeCounterparty(ctx context.Context, q *db.Queries, r db.GetAgentTaskRow, c CounterpartyResult) error {
	p := db.SetAgentTaskCounterpartyResultParams{
		Status: c.Status, Message: optText(c.Message, 500), Title: clip(c.Title, 300),
		OrganizationID: r.OrganizationID, EngagementID: r.EngagementID, TaskID: r.ID, TaxID: c.TaxID, MainCode: c.MainCode,
	}
	if c.Status == CariFound || c.Status == CariCreated {
		p.AccountCode = pgtype.Text{String: c.AccountCode, Valid: true}
		existing, err := q.GetCounterpartyAccountCode(ctx, db.GetCounterpartyAccountCodeParams{
			OrganizationID: r.OrganizationID, EngagementID: r.EngagementID, TaxID: c.TaxID, MainCode: c.MainCode,
		})
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			if _, err := q.InsertCounterpartyAccountFromLuca(ctx, db.InsertCounterpartyAccountFromLucaParams{
				OrganizationID: r.OrganizationID, EngagementID: r.EngagementID, TaxpayerID: r.TaxpayerID,
				TaxID: c.TaxID, MainCode: c.MainCode, AccountCode: c.AccountCode, AccountName: clip(c.Title, 300),
				DecidedBy: r.ApprovedBy,
			}); err != nil {
				return err
			}
		case err != nil:
			return err
		case existing != c.AccountCode:
			p.Status = CariConflict
			p.HakanAccountCode = pgtype.Text{String: existing, Valid: true}
		}
	}
	_, err := q.SetAgentTaskCounterpartyResult(ctx, p)
	return err
}

// StaleTaskAfter is how long a claimed or running task may go without
// progress from its agent (the helper reports every 20 s) before the sweep
// ends it (desktop audit K5); it then no longer blocks the computer's
// queue (AGENT_BUSY).
const StaleTaskAfter = 15 * time.Minute

// msgAgentTimeout is the user's reason of a task its agent left.
const msgAgentTimeout = "Masaüstü uygulaması 15 dakikadır bu görevde ilerlemedi; görev kapatıldı. Luca'ya yüklenmiş olabilecek aktarımı Luca'da kontrol edin; bilgisayarın açık ve uygulamanın çalışır olduğunu denetleyip gerekirse görevi yeniden başlatın."

// SweepStaleTasks is the scheduled sweep across offices (rls.System): a
// task whose agent stopped reporting ends (desktop audit K5). Luca export
// and counterparty tasks that may have uploaded become needs_check, the
// others failed; failed tasks release their journal transfers. It returns
// how many tasks ended.
func (s *Service) SweepStaleTasks(ctx context.Context, now time.Time) (int, error) {
	rows, err := s.q.ExpireStaleAgentTasks(ctx, db.ExpireStaleAgentTasksParams{
		ErrorMessage: optText(msgAgentTimeout, 2000),
		StaleBefore:  pgtype.Timestamptz{Time: now.Add(-StaleTaskAfter), Valid: true},
	})
	if err != nil {
		return 0, err
	}
	for _, r := range rows {
		if r.Kind == KindSGKDebt {
			if err := s.q.DeleteSGKCaptchasOfTask(ctx, db.DeleteSGKCaptchasOfTaskParams{OrganizationID: r.OrganizationID, EngagementID: r.EngagementID, TaskID: r.ID}); err != nil {
				return 0, err
			}
		}
		if r.Status != StatusFailed {
			continue
		}
		if err := s.closeTransfers(ctx, s.q, r.OrganizationID, r.EngagementID, r.ID, 0, "AGENT_TIMEOUT"); err != nil {
			return 0, err
		}
	}
	return len(rows), nil
}

// closeTransfers fails the luca_web transfers of a task's files without an
// outcome, so the journal export can be sent again.
func (s *Service) closeTransfers(ctx context.Context, q *db.Queries, orgID, engID, taskID, userID int64, code string) error {
	files, err := q.ListTaskFilesOfTask(ctx, db.ListTaskFilesOfTaskParams{OrganizationID: orgID, EngagementID: engID, TaskID: taskID})
	if err != nil {
		return err
	}
	for _, f := range files {
		if !f.TransferID.Valid || f.Status != FilePending {
			continue
		}
		if _, err := q.FinishLucaWebTransfer(ctx, db.FinishLucaWebTransferParams{
			Status: "failed", CompletedBy: optInt8(userID), ErrorCode: optCode(code),
			OrganizationID: orgID, EngagementID: engID, ID: f.TransferID.Int64,
		}); err != nil {
			return err
		}
	}
	return nil
}

func taskView(r db.GetAgentTaskRow, files []db.AgentTaskFile, cps []db.AgentTaskCounterparty) Task {
	t := Task{
		UUID: r.Uuid, Sequence: r.Sequence, Kind: r.Kind, EngagementUUID: r.EngagementUuid,
		Taxpayer: TaskTaxpayer{Title: r.TaxpayerTitle, TaxID: r.TaxpayerTaxID, LucaLabel: r.LucaCompanyLabel},
		Kinds:    nonNilStrings(r.Kinds), Auto: r.Auto, Status: r.Status, Approved: r.ApprovedAt.Valid,
		ApprovedByName: r.ApprovedByName, ApprovedAt: tsPtr(r.ApprovedAt), RequestedByName: r.RequestedByName,
		ErrorCode: r.ErrorCode.String, ErrorMessage: r.ErrorMessage.String,
		ClaimedAt: tsPtr(r.ClaimedAt), FinishedAt: tsPtr(r.FinishedAt),
		CreatedAt: r.CreatedAt.Time, UpdatedAt: r.UpdatedAt.Time,
		Files: make([]FileView, 0, len(files)), Counterparties: make([]CounterpartyView, 0, len(cps)),
	}
	if !r.ApprovedAt.Valid {
		t.ApprovedByName = ""
	}
	if r.RunUuid.Valid {
		u := uuid.UUID(r.RunUuid.Bytes)
		t.RunUUID = &u
	}
	if r.Period.Valid {
		p := r.Period.String
		t.Period = &p
	}
	if r.Resolution.Valid {
		res := r.Resolution.String
		t.Resolution = &res
	}
	if r.PeriodStart != "" {
		ps := r.PeriodStart
		t.PeriodStart = &ps
	}
	if r.ResultUuid.Valid {
		u := uuid.UUID(r.ResultUuid.Bytes)
		t.ResultUUID = &u
	}
	t.Edefter = edefterView(r.EdefterResult)
	if r.ManualCompletedAt.Valid {
		t.ManualCompletedAt = tsPtr(r.ManualCompletedAt)
		t.ManualCompletedByName = r.ManualCompletedByName
	}
	if r.AgentUuid.Valid {
		t.Agent = &TaskAgent{UUID: uuid.UUID(r.AgentUuid.Bytes), Name: r.AgentName.String}
	}
	if len(r.Progress) > 0 {
		var p Progress
		if json.Unmarshal(r.Progress, &p) == nil {
			t.Progress = &p
		}
	}
	if len(r.ServerReport) > 0 {
		var rep ServerReport
		if json.Unmarshal(r.ServerReport, &rep) == nil {
			rep.Check, rep.Skipped, rep.AlreadyExported = withHints(nonNilRows(rep.Check)), withHints(nonNilRows(rep.Skipped)), withHints(nonNilRows(rep.AlreadyExported))
			if rep.Counts == nil {
				rep.Counts = []KindCount{}
			}
			t.ServerReport = &rep
		}
	}
	for _, f := range files {
		v := FileView{
			UUID: f.Uuid, Sequence: f.Sequence, Kind: f.Kind, Name: f.Name, ContentType: f.ContentType,
			Size: f.Size, SHA256: f.Sha256, Entries: f.Entries, Status: f.Status, LucaMessage: f.LucaMessage.String,
			Documents: []FileDocument{}, EntryResults: []EntryResult{}, ReportedAt: tsPtr(f.ReportedAt),
		}
		_ = json.Unmarshal(f.Documents, &v.Documents)
		_ = json.Unmarshal(f.EntryResults, &v.EntryResults)
		if v.Documents == nil {
			v.Documents = []FileDocument{}
		}
		if v.EntryResults == nil {
			v.EntryResults = []EntryResult{}
		}
		if f.ImportedCount.Valid {
			n := f.ImportedCount.Int32
			v.ImportedCount = &n
		}
		t.Files = append(t.Files, v)
	}
	for _, c := range cps {
		t.Counterparties = append(t.Counterparties, CounterpartyView{
			TaxID: c.TaxID, Title: c.Title, MainCode: c.MainCode, Status: c.Status,
			AccountCode: c.AccountCode.String, HakanAccountCode: c.HakanAccountCode.String, Message: c.Message.String,
		})
	}
	t.Accounts, _ = accountsOf(r.LucaAccounts)
	t.AccountStepPending = accountStepPending(t.ServerReport) && !Terminal(t.Status)
	t.Summary = SummarizeKinds(t.Files, t.ServerReport)
	t.DisplayStatus, t.DisplayReason = displayOf(t)
	if t.Status == StatusDone && t.ErrorCode == "NOTHING_TO_EXPORT" && t.Resolution == nil {
		_, why := emptyReason(t.ServerReport)
		t.DisplayReasonEN = why.EN
	}
	return t
}

func tsPtr(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	v := t.Time
	return &v
}

func optInt8(v int64) pgtype.Int8 { return pgtype.Int8{Int64: v, Valid: v > 0} }

func optText(s string, max int) pgtype.Text {
	s = strings.TrimSpace(s)
	if s == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: clip(s, max), Valid: true}
}

func optCode(code string) pgtype.Text { return pgtype.Text{String: code, Valid: code != ""} }

func nonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// clip cuts s to max runes.
func clip(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	r := []rune(s)
	return string(r[:max])
}

func atoi(s string) int {
	n := 0
	if s == "" || len(s) > 6 {
		return 0
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0
		}
		n = n*10 + int(c-'0')
	}
	return n
}

func nonNilStrings(v []string) []string {
	if v == nil {
		return []string{}
	}
	return v
}

func nonNilRows(v []ReportRow) []ReportRow {
	if v == nil {
		return []ReportRow{}
	}
	return v
}

// clamp32 bounds a count to the int32 column range.
func clamp32(n int) int32 {
	switch {
	case n < 0:
		return 0
	case n > math.MaxInt32:
		return math.MaxInt32
	}
	return int32(n) //nolint:gosec // bounded above
}
