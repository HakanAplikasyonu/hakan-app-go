package agenttasks

// Luca'dan mizan ve bordro çekme (luca-ajan-sozlesme.md 1.6). The office
// (usually from the accountant's mobile app) asks for a taxpayer's trial
// balance or payroll report; the task goes to the office's desktop helper.
// The helper selects the firm, opens the report screen, sets the period,
// presses "Listele" and "Excel'e aktar" — it never changes a record in
// Luca — and uploads the file here. The server reads it with the existing
// agent document import (agents/documents → account plan / payroll) and
// tells the person who asked.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/agents/documents"
	notifmodel "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/notifications/model"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/dbtx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/periodq"
)

// Notification kinds of a report task (payload "kind"; lock-screen texts in
// notifications/pushtext).
const (
	NoticeReportReady  = "luca_report_ready"
	NoticeReportFailed = "luca_report_failed"
)

// Error codes the server sets on a report task.
const (
	CodeImportFailed   = "IMPORT_FAILED"
	CodeReportConflict = "REPORT_CONFLICT"
)

var (
	// ErrNoRunner: no computer in the office has polled for helper tasks.
	ErrNoRunner = errors.New("agenttasks: no computer in the office runs the Luca helper")
	// ErrReportOpen: the taxpayer already has an open task of the kind for
	// the period.
	ErrReportOpen = errors.New("agenttasks: an open report task exists for the taxpayer and period")
	// ErrReportsUnavailable: the import is not wired (no storage).
	ErrReportsUnavailable = errors.New("agenttasks: report import is not available")
)

// ReportImporter is the agent document import (agents/documents.Service).
type ReportImporter interface {
	ImportForTask(ctx context.Context, in documents.TaskImport) (documents.Document, error)
}

// Notifier enqueues an in-app notification (mirrored to mobile push).
type Notifier interface {
	Enqueue(ctx context.Context, in notifmodel.EnqueueInput) ([]notifmodel.Notification, error)
}

// WithReports turns on the report pulls: imp reads the uploaded file, n
// tells the person who asked (nil: no notification). frontendURL makes the
// notification's link.
func (s *Service) WithReports(imp ReportImporter, n Notifier, frontendURL string, log *slog.Logger) *Service {
	if log == nil {
		log = slog.Default()
	}
	s.reports, s.notifier, s.frontendURL, s.log = imp, n, strings.TrimRight(frontendURL, "/"), log
	return s
}

// IsReport reports whether kind pulls a report from Luca.
func IsReport(kind string) bool {
	return kind == KindTrialBalanceExport || kind == KindPayrollExport
}

// docKind is the agent document kind a report task imports as.
func docKind(kind string) string {
	if kind == KindPayrollExport {
		return documents.KindPayroll
	}
	return documents.KindTrialBalance
}

// ReportInput is POST /v1/tenant/agent-tasks/luca-trial-balance and
// …/luca-payroll.
type ReportInput struct {
	EngagementUUID uuid.UUID `json:"engagement_uuid"`
	// Period "YYYY-MM": the payroll month, or the trial balance's last month.
	Period string `json:"period"`
	// PeriodStart "YYYY-MM": the trial balance's first month (same year, not
	// after period); empty means January. Ignored for payroll.
	PeriodStart string `json:"period_start"`
}

// ReportPeriods checks and completes a report's period: payroll is one
// month; a trial balance runs from period_start (January when empty) to
// period within one year. A month after the current one is refused.
func ReportPeriods(kind string, in ReportInput, now time.Time) (start, end string, err error) {
	end = strings.TrimSpace(in.Period)
	if !periodq.Valid(end) {
		return "", "", fmt.Errorf("%w: period must be YYYY-MM", ErrInvalid)
	}
	if end > now.Format("2006-01") {
		return "", "", fmt.Errorf("%w: period cannot be in the future", ErrInvalid)
	}
	if kind != KindTrialBalanceExport {
		return "", end, nil
	}
	start = strings.TrimSpace(in.PeriodStart)
	if start == "" {
		start = end[:4] + "-01"
	}
	if !periodq.Valid(start) || start[:4] != end[:4] || start > end {
		return "", "", fmt.Errorf("%w: period_start must be a month of the same year, not after period", ErrInvalid)
	}
	return start, end, nil
}

// StartReport opens a report pull for one taxpayer. The office must have the
// helper turned on, its Luca consent and a computer that runs the helper.
// The caller's request is the approval. An open task of the same kind for
// the taxpayer and period answers ErrReportOpen.
func (s *Service) StartReport(ctx context.Context, sc Scope, kind string, in ReportInput) (Task, error) {
	if !IsReport(kind) {
		return Task{}, fmt.Errorf("%w: unknown report kind", ErrInvalid)
	}
	start, end, err := ReportPeriods(kind, in, time.Now())
	if err != nil {
		return Task{}, err
	}
	if in.EngagementUUID == uuid.Nil {
		return Task{}, fmt.Errorf("%w: engagement_uuid is required", ErrInvalid)
	}
	if err := s.lucaEnabled(ctx, sc); err != nil {
		return Task{}, err
	}
	if err := s.lucaConsented(ctx, sc); err != nil {
		return Task{}, err
	}
	runner, err := s.lucaRunner(ctx, sc)
	if err != nil {
		return Task{}, err
	}
	if runner == nil {
		return Task{}, ErrNoRunner
	}
	engs, err := s.q.ListHelperEngagements(ctx, db.ListHelperEngagementsParams{
		OrganizationID: sc.OrganizationID, Uuids: []uuid.UUID{in.EngagementUUID}, AllEngagements: sc.ReadAll, UserID: sc.UserID,
	})
	if err != nil {
		return Task{}, err
	}
	if len(engs) == 0 {
		return Task{}, ErrNotFound
	}
	t, err := s.q.InsertReportAgentTask(ctx, db.InsertReportAgentTaskParams{
		OrganizationID: sc.OrganizationID, EngagementID: engs[0].ID, Kind: kind,
		Period: pgtype.Text{String: end, Valid: true}, PeriodStart: start, RequestedBy: optInt8(sc.UserID),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Task{}, ErrReportOpen
	}
	if err != nil {
		return Task{}, err
	}
	return s.Get(ctx, sc, t.Uuid)
}

// ReportUpload is the file the helper exported from Luca.
type ReportUpload struct {
	AgentUUID uuid.UUID
	FileName  string
	Data      []byte
}

// UploadReport takes the helper's Excel for a report task it holds, imports
// it with the existing import and ends the task: imported → done, refused →
// failed with the import's reason. The person who asked is told.
func (s *Service) UploadReport(ctx context.Context, sc Scope, id uuid.UUID, in ReportUpload) (Task, error) {
	if s.reports == nil {
		return Task{}, ErrReportsUnavailable
	}
	if len(in.Data) == 0 || len(in.Data) > documents.MaxFileBytes {
		return Task{}, fmt.Errorf("%w: the file is empty or larger than 20 MB", ErrInvalid)
	}
	agentID, err := s.agentID(ctx, sc, in.AgentUUID)
	if err != nil {
		return Task{}, err
	}
	r, err := s.row(ctx, sc, id)
	if err != nil {
		return Task{}, err
	}
	if !IsReport(r.Kind) || !r.AgentID.Valid || r.AgentID.Int64 != agentID || Terminal(r.Status) || r.Status == StatusQueued {
		return Task{}, ErrState
	}
	scope := engagementctx.Scope{
		ID: r.EngagementID, UUID: r.EngagementUuid, OrganizationID: r.OrganizationID, TaxpayerID: r.TaxpayerID,
		TaxpayerUUID: r.TaxpayerUuid, Status: r.EngagementStatus, StartedAt: r.EngagementStartedAt.Time,
		ViaReadAll: sc.ReadAll,
	}
	// The import is the asker's (checked for the import permission when the
	// task was opened); the approver, then the uploader, when they are gone.
	user := r.RequestedBy.Int64
	if !r.RequestedBy.Valid {
		user = r.ApprovedBy.Int64
	}
	if user == 0 {
		user = sc.UserID
	}
	doc, err := s.reports.ImportForTask(ctx, documents.TaskImport{
		AgentID: agentID, UserID: user, Scope: scope, Kind: docKind(r.Kind), Period: r.Period.String,
		FileName: in.FileName, Data: in.Data,
	})
	p := db.FinishReportAgentTaskParams{
		OrganizationID: sc.OrganizationID, EngagementID: r.EngagementID, ID: r.ID, AgentID: optInt8(agentID),
	}
	switch {
	case errors.Is(err, documents.ErrInvalid):
		return Task{}, fmt.Errorf("%w: %v", ErrInvalid, err)
	case errors.Is(err, documents.ErrStorageMissing):
		return Task{}, ErrReportsUnavailable
	case errors.Is(err, documents.ErrConflict):
		p.Status, p.ErrorCode = StatusFailed, optCode(CodeReportConflict)
		p.ErrorMessage = optText("Luca'dan gelen dosya daha önce başka bir mükellefe ya da türe içe aktarılmış.", 2000)
	case err != nil:
		return Task{}, err
	case doc.Status == documents.StatusImported:
		p.Status = StatusDone
		p.AgentDocumentID = optInt8(doc.ID)
		if doc.ResultUUID != nil {
			p.ResultUuid = pgtype.UUID{Bytes: *doc.ResultUUID, Valid: true}
		}
	default:
		p.Status, p.ErrorCode = StatusFailed, optCode(CodeImportFailed)
		p.ErrorMessage = optText(nonEmpty(doc.Reason, "Luca'dan gelen dosya içe aktarılamadı."), 2000)
		p.AgentDocumentID = optInt8(doc.ID)
	}
	if _, err := s.q.FinishReportAgentTask(ctx, p); errors.Is(err, pgx.ErrNoRows) {
		return Task{}, ErrState
	} else if err != nil {
		return Task{}, err
	}
	s.notifyReport(ctx, r, p.Status == StatusDone, p.ErrorMessage.String)
	return s.Get(ctx, sc, id)
}

// ReportLabel is the report and its period in a sentence: "Ocak–Ekim 2026
// mizanı", "Ekim 2026 bordrosu".
func ReportLabel(kind, start, end string) string {
	if kind == KindPayrollExport {
		return monthYear(end) + " bordrosu"
	}
	if start == "" || start == end {
		return monthYear(end) + " mizanı"
	}
	return monthName(start) + "–" + monthYear(end) + " mizanı"
}

var monthNames = [...]string{"Ocak", "Şubat", "Mart", "Nisan", "Mayıs", "Haziran", "Temmuz", "Ağustos", "Eylül", "Ekim", "Kasım", "Aralık"}

func monthName(p string) string {
	if !periodq.Valid(p) {
		return p
	}
	m := atoi(p[5:])
	if m < 1 || m > 12 {
		return p
	}
	return monthNames[m-1]
}

func monthYear(p string) string {
	if !periodq.Valid(p) {
		return p
	}
	return monthName(p) + " " + p[:4]
}

// ReportNotice is the in-app text for the asker. Pure: tested without a
// database. reason is the import's (Turkish) refusal.
func ReportNotice(kind, taxpayer, start, end string, ok bool, reason string) (title, body string) {
	what := "mizan"
	if kind == KindPayrollExport {
		what = "bordro"
	}
	label := ReportLabel(kind, start, end)
	if ok {
		return "Luca'dan " + what + " geldi", taxpayer + " için " + label + " Luca'dan alındı ve HAKAN'a aktarıldı."
	}
	body = taxpayer + " için " + label + " Luca'dan alınamadı."
	if reason = strings.TrimSpace(reason); reason != "" {
		body += " " + reason
	}
	return "Luca'dan " + what + " alınamadı", body
}

// notifyReport tells the person who asked how the pull ended. Best effort,
// in a savepoint: a failed notification never fails the task.
func (s *Service) notifyReport(ctx context.Context, r db.GetAgentTaskRow, ok bool, reason string) {
	if s.notifier == nil || !r.RequestedBy.Valid {
		return
	}
	log := s.log
	if log == nil {
		log = slog.Default()
	}
	tx, err := database.Begin(ctx, s.pool)
	if err != nil {
		log.Warn("luca_report_notify_failed", "error", err, "task_id", r.ID)
		return
	}
	sctx := dbtx.WithTx(ctx, tx)
	names, err := s.q.GetEngagementAlertNames(sctx, db.GetEngagementAlertNamesParams{OrganizationID: r.OrganizationID, EngagementID: r.EngagementID})
	if err != nil {
		_ = tx.Rollback(ctx)
		log.Warn("luca_report_notify_failed", "error", err, "task_id", r.ID)
		return
	}
	title, body := ReportNotice(r.Kind, names.TaxpayerTitle, r.PeriodStart, r.Period.String, ok, reason)
	base := s.frontendURL + "/t/" + names.OrganizationSlug + "/engagements/" + names.EngagementUuid.String()
	link, kind := base, NoticeReportFailed
	if ok {
		kind = NoticeReportReady
		link += "/trial-balance"
		if r.Kind == KindPayrollExport {
			link = base + "/payroll"
		}
	}
	org, user := r.OrganizationID, r.RequestedBy.Int64
	if _, err := s.notifier.Enqueue(sctx, notifmodel.EnqueueInput{
		OrganizationID: &org, UserID: &user,
		Channels: []string{notifmodel.ChannelInapp}, Priority: notifmodel.PriorityNormal,
		Title: title, Body: body, ActionURL: &link,
		Payload: map[string]any{
			"kind": kind, "task_uuid": r.Uuid.String(), "task_kind": r.Kind, "period": r.Period.String,
			"engagement_uuid": names.EngagementUuid.String(), "organization_slug": names.OrganizationSlug,
		},
	}); err != nil {
		_ = tx.Rollback(ctx)
		log.Warn("luca_report_notify_failed", "error", err, "task_id", r.ID)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		log.Warn("luca_report_notify_failed", "error", err, "task_id", r.ID)
	}
}
