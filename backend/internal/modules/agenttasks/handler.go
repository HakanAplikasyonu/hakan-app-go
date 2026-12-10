package agenttasks

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/agents/documents"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/authctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/module"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/orgctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/periodq"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rbac"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/pkg/response"
)

// Downloader reads a stored file back.
type Downloader interface {
	Download(ctx context.Context, path string) (io.ReadCloser, int64, error)
}

// Auditor records an audit event (activity.Recorder).
type Auditor interface {
	Record(ctx context.Context, actorID *int64, action, resource string, resourceUUID *uuid.UUID, payload map[string]any, r *http.Request)
}

// Audit actions.
const (
	ActionExportStarted = "agent_task.luca_export_started"
	ActionApproved      = "agent_task.approved"
	ActionCancelled     = "agent_task.cancelled"
	ActionResolved      = "agent_task.resolved"
	// "Tekrar dene" / "Elle yap" (retry.go).
	ActionRetried         = "agent_task.retried"
	ActionManualCompleted = "agent_task.manual_completed"
	ActionFinished        = "agent_task.finished"
	// The helper ended a bulk export's cari step (CariStep).
	ActionCariStep = "agent_task.cari_step"
	// Luca'dan mizan / bordro çekme (reports.go).
	ActionReportStarted  = "agent_task.luca_report_started"
	ActionReportReceived = "agent_task.luca_report_received"
	// Luca'da e-Defter uyumu kontrolü (edefter.go).
	ActionEdefterCheckStarted = "agent_task.luca_edefter_check_started"
	// "Hesap planlarını Luca'dan çek" and its stop (lucaonboarding.go).
	ActionChartReadsStarted   = "agent_task.luca_chart_reads_started"
	ActionChartReadsCancelled = "agent_task.luca_chart_reads_cancelled"
	// The office's Luca consent (consent.go).
	ActionConsentGiven     = "agent_task.luca_consent_given"
	ActionConsentWithdrawn = "agent_task.luca_consent_withdrawn"
	// The office confirmed taxpayers' Luca firm names (lucacompanies.go).
	ActionLucaCompanyMatched = "agent_task.luca_company_matched"
	// A Luca screen report (screens.go) was sent.
	ActionScreenReport = "agent_task.luca_screen_report_sent"
	// ActionAutoExportChanged: the office administrator turned a
	// taxpayer's background auto export on or off (auto.go).
	ActionAutoExportChanged = "agent_task.luca_auto_export_changed"
	screenReportResource    = "luca_screen_report"
	auditResource           = "agent_task"
	settingsResource        = "desktop_helper_settings"
)

// ScreenReportPermission guards the Luca screen reports: the office
// administrator (owner and admin roles) only.
const ScreenReportPermission = rbac.PermTenantSettingsWrite

// Handler serves the routes.
type Handler struct {
	svc   *Service
	files Downloader
	audit Auditor
}

// NewHandler builds the handler.
func NewHandler(svc *Service, files Downloader) *Handler { return &Handler{svc: svc, files: files} }

// WithAudit turns on the audit record (who opened, approved, finished).
func (h *Handler) WithAudit(a Auditor) *Handler {
	h.audit = a
	return h
}

// WithSGK wires the SGK task's notifications and archive (sgk.go).
func (h *Handler) WithSGK(n Notifier, a Archiver, frontendURL string, log *slog.Logger) *Handler {
	if h.svc != nil {
		h.svc.WithSGK(n, a, frontendURL, log)
	}
	return h
}

// Module mounts the routes. Scope runs requests in one row level security
// transaction (rls.Middleware): the file builders read enforced tables.
type Module struct {
	H     *Handler
	Scope func(http.Handler) http.Handler
}

// Name implements module.Module.
func (Module) Name() string { return "agenttasks" }

// Routes implements module.Module. Office routes: the panel reads tasks,
// opens a "Luca'ya aktar" run, approves a cari task, cancels, closes a
// needs_check task. Agent routes (tenant.agents.write) take a task, report
// progress, download its files and send the results.
func (m Module) Routes(r *module.Router) {
	h := m.H
	if h == nil {
		h = &Handler{}
	}
	var mw []func(http.Handler) http.Handler
	if m.Scope != nil {
		mw = append(mw, m.Scope)
	}
	read, export, agent := rbac.PermTenantJournalsRead, rbac.PermTenantJournalsExport, rbac.PermTenantAgentsWrite
	r.Tenant("GET /v1/tenant/desktop-helper-settings", read, h.getSettings, mw...)
	r.Tenant("PUT /v1/tenant/desktop-helper-settings", export, h.putSettings, mw...)
	r.Tenant("POST /v1/tenant/desktop-helper-settings/luca-consent", export, h.giveConsent, mw...)
	r.Tenant("DELETE /v1/tenant/desktop-helper-settings/luca-consent", export, h.withdrawConsent, mw...)
	base := "/v1/tenant/agent-tasks"
	r.Tenant("GET "+base, read, h.list, mw...)
	r.Tenant("POST "+base+"/luca-export", export, h.startExport, mw...)
	// Ön kontrol: yardımcı, ekran tanıtma, firma, belge türü, hesap planı,
	// belge sayısı (tasarım: Luca'ya aktar ön kontrol penceresi).
	r.Tenant("GET "+base+"/luca-export/preflight", export, h.preflight, mw...)
	// "Eskileri temizle": başarısız, iptal ve belgesiz eski satırlar gizlenir.
	r.Tenant("POST "+base+"/hide-old", export, h.hideOld, mw...)
	task := base + "/{agentTaskUuid}"
	r.Tenant("GET "+task, read, h.get, mw...)
	r.Tenant("POST "+task+"/approve", export, h.approve, mw...)
	r.Tenant("POST "+task+"/cancel", export, h.cancel, mw...)
	r.Tenant("POST "+task+"/resolve", export, h.resolve, mw...)
	// Hata yönetimi (retry.go): yeniden dene, elle tamamla, dosyayı indir.
	r.Tenant("POST "+task+"/retry", export, h.retry, mw...)
	r.Tenant("POST "+task+"/manual-complete", export, h.manualComplete, mw...)
	r.Tenant("POST "+task+"/manual-files", export, h.prepareManual, mw...)
	r.Tenant("GET "+task+"/files/{agentFileUuid}/download", export, h.officeFile, mw...)
	r.Tenant("POST "+task+"/claim", agent, h.claim, mw...)
	r.Tenant("POST "+task+"/cari-step", agent, h.cariStep, mw...)
	r.Tenant("POST "+task+"/progress", agent, h.progress, mw...)
	r.Tenant("POST "+task+"/result", agent, h.result, mw...)
	r.Tenant("GET "+task+"/files/{agentFileUuid}/content", agent, h.fileContent, mw...)
	// Luca screen reports (screens.go): the office administrator only.
	admin := ScreenReportPermission
	r.Tenant("POST /v1/tenant/luca-screen-reports", admin, h.saveScreenReport, mw...)
	r.Tenant("GET /v1/tenant/luca-screen-reports", admin, h.listScreenReports, mw...)
	r.Tenant("GET /v1/tenant/luca-screen-reports/{lucaScreenReportUuid}", admin, h.getScreenReport, mw...)
	// Arka planda otomatik aktarım (auto.go): herkes görür, yalnız ofis
	// yöneticisi açar / kapatır; değişiklik audit'e düşer.
	r.Tenant("GET /v1/tenant/luca-auto-exports", read, h.listAutoExports, mw...)
	r.Tenant("PUT /v1/tenant/luca-auto-exports/{engagementUuid}", admin, h.setAutoExport, mw...)
	r.Tenant("POST "+task+"/files/{agentFileUuid}/result", agent, h.fileResult, mw...)
	// Luca'dan mizan / bordro çekme (sözleşme 1.6): opening needs the
	// import permission of the report; the helper uploads the Excel.
	r.Tenant("POST "+base+"/luca-trial-balance", rbac.PermTenantAccountPlanWrite, h.startTrialBalance, mw...)
	r.Tenant("POST "+base+"/luca-payroll", rbac.PermTenantPayrollWrite, h.startPayroll, mw...)
	r.Tenant("POST "+task+"/report-file", agent, h.reportFile, mw...)
	// Luca'da e-Defter uyumu kontrolü (salt okuma): the helper only reads
	// Luca's listing; opening it is a journal export action of the office.
	r.Tenant("POST "+base+"/luca-edefter-check", export, h.startEdefterCheck, mw...)
	// Versioned screen maps of the desktop helper (helpermaps.go).
	r.Tenant("GET /v1/tenant/desktop-helper-maps/{site}", agent, h.getHelperMap, mw...)
	// Luca mükellef eşleştirme (lucacompanies.go): the helper sends the
	// names of Luca's company list; the office confirms each taxpayer's.
	r.Tenant("POST /v1/tenant/luca-companies", agent, h.saveLucaCompanies, mw...)
	r.Tenant("GET /v1/tenant/luca-companies/matches", read, h.lucaCompanyMatches, mw...)
	r.Tenant("PUT /v1/tenant/luca-companies/matches", export, h.saveLucaCompanyMatches, mw...)
	// Luca'dan kurulum (lucaonboarding.go): Luca firmaları ve mükellef
	// başına hesap planı okuma sırası (salt okuma).
	r.Tenant("GET /v1/tenant/luca-onboarding", read, h.lucaOnboarding, mw...)
	r.Tenant("POST /v1/tenant/luca-onboarding/chart-reads", export, h.startChartReads, mw...)
	r.Tenant("POST /v1/tenant/luca-onboarding/chart-reads/cancel", export, h.cancelChartReads, mw...)
	// SGK e-Borcu Yoktur (sgk_handler.go).
	sgkRoutes(r, h, mw...)
}

func scopeOf(r *http.Request) Scope {
	org := orgctx.Must(r.Context())
	p, _ := authctx.PrincipalFrom(r.Context())
	return Scope{OrganizationID: org.ID, UserID: p.UserInternal, ReadAll: org.Has(rbac.PermTenantEngagementsReadAll)}
}

func (h *Handler) ready(w http.ResponseWriter, r *http.Request) bool {
	if h.svc == nil {
		response.Error(w, r, http.StatusServiceUnavailable, "AGENT_TASKS_UNAVAILABLE", "the desktop helper is not available")
		return false
	}
	return true
}

// decode reads a small JSON body; an empty body leaves dst as is.
func decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(dst)
	if err != nil && err != io.EOF {
		response.BadRequest(w, r, "INVALID_BODY", "request body is not valid JSON")
		return false
	}
	return true
}

func pathUUID(w http.ResponseWriter, r *http.Request, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue(name))
	if err != nil {
		response.NotFound(w, r, "not found")
		return uuid.Nil, false
	}
	return id, true
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		response.NotFound(w, r, "task not found")
	case errors.Is(err, ErrAgentUnknown):
		response.Error(w, r, http.StatusNotFound, "AGENT_UNKNOWN", "desktop agent not found or revoked")
	case errors.Is(err, ErrInvalid):
		response.BadRequest(w, r, response.CodeValidationError, err.Error())
	case errors.Is(err, ErrDisabled):
		response.Conflict(w, r, "HELPER_DISABLED", "the desktop helper is turned off for this office")
	case errors.Is(err, ErrConsentRequired):
		response.Conflict(w, r, "CONSENT_REQUIRED", "the office has not consented to the Luca helper")
	case errors.Is(err, ErrAgentBusy):
		response.Conflict(w, r, "AGENT_BUSY", "the agent already works on another task")
	case errors.Is(err, ErrNotReady):
		response.Conflict(w, r, "TASK_NOT_READY", "an earlier task of the run is not finished")
	case errors.Is(err, ErrNotApproved):
		response.Conflict(w, r, "TASK_NOT_APPROVED", "the task is not approved")
	case errors.Is(err, ErrTaskRunning):
		response.Conflict(w, r, "TASK_RUNNING", "the desktop helper is working on the task")
	case errors.Is(err, ErrState):
		response.Conflict(w, r, "TASK_STATE", "the task is not in a state that allows this")
	case errors.Is(err, ErrAutoExportLocked):
		response.Conflict(w, r, "LUCA_AUTO_EXPORT_LOCKED", msgAutoLocked)
	case errors.Is(err, ErrNothingBefore):
		response.Error(w, r, http.StatusUnprocessableEntity, "NOTHING_TO_EXPORT_BEFORE", "the period has no approved document to transfer; no task was opened")
	default:
		response.InternalErr(w, r, err, "could not process the task")
	}
}

func (h *Handler) record(r *http.Request, action string, t Task, payload map[string]any) {
	if h.audit == nil {
		return
	}
	sc := scopeOf(r)
	if payload == nil {
		payload = map[string]any{}
	}
	payload["kind"] = t.Kind
	payload["engagement_uuid"] = t.EngagementUUID.String()
	payload["status"] = t.Status
	if t.Period != nil {
		payload["period"] = *t.Period
	}
	if t.RunUUID != nil {
		payload["run_uuid"] = t.RunUUID.String()
	}
	if t.Agent != nil {
		payload["agent_uuid"] = t.Agent.UUID.String()
	}
	actor := sc.UserID
	id := t.UUID
	h.audit.Record(r.Context(), &actor, action, auditResource, &id, payload, r)
}

// getSettings: GET /v1/tenant/desktop-helper-settings.
func (h *Handler) getSettings(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	st, err := h.svc.GetSettings(r.Context(), scopeOf(r))
	if err != nil {
		response.InternalErr(w, r, err, "could not read the helper settings")
		return
	}
	response.JSON(w, r, http.StatusOK, st)
}

// putSettings: PUT /v1/tenant/desktop-helper-settings.
func (h *Handler) putSettings(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	var in Settings
	if !decode(w, r, &in) {
		return
	}
	st, err := h.svc.PutSettings(r.Context(), scopeOf(r), in)
	if err != nil {
		response.InternalErr(w, r, err, "could not save the helper settings")
		return
	}
	response.JSON(w, r, http.StatusOK, st)
}

// AutoExports is the office's auto export settings.
type AutoExports struct {
	Items []AutoExport `json:"items"`
	// LockedReason: why nobody can turn auto export on now; empty when open.
	LockedReason string `json:"locked_reason"`
}

// listAutoExports: GET /v1/tenant/luca-auto-exports.
func (h *Handler) listAutoExports(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	items, err := h.svc.ListAutoExports(r.Context(), scopeOf(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, AutoExports{Items: items, LockedReason: h.svc.AutoExportLock()})
}

// setAutoExport: PUT /v1/tenant/luca-auto-exports/{engagementUuid}
// ("Onaylanan belgeleri Luca'ya kendiliğinden aktar").
func (h *Handler) setAutoExport(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	id, ok := pathUUID(w, r, "engagementUuid")
	if !ok {
		return
	}
	var in AutoExportInput
	if !decode(w, r, &in) {
		return
	}
	sc := scopeOf(r)
	a, err := h.svc.SetAutoExport(r.Context(), sc, id, in)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.recordSettings(r, sc, ActionAutoExportChanged, map[string]any{"engagement_uuid": id.String(), "enabled": in.Enabled})
	response.JSON(w, r, http.StatusOK, a)
}

// giveConsent: POST /v1/tenant/desktop-helper-settings/luca-consent.
func (h *Handler) giveConsent(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	var in ConsentInput
	if !decode(w, r, &in) {
		return
	}
	sc := scopeOf(r)
	st, err := h.svc.GiveConsent(r.Context(), sc, in)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.recordSettings(r, sc, ActionConsentGiven, map[string]any{"text_version": in.TextVersion, "agent_uuid": in.AgentUUID})
	response.JSON(w, r, http.StatusOK, st)
}

// withdrawConsent: DELETE /v1/tenant/desktop-helper-settings/luca-consent.
func (h *Handler) withdrawConsent(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	sc := scopeOf(r)
	st, err := h.svc.WithdrawConsent(r.Context(), sc)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.recordSettings(r, sc, ActionConsentWithdrawn, nil)
	response.JSON(w, r, http.StatusOK, st)
}

// recordSettings audits an office-level helper change (no task resource).
func (h *Handler) recordSettings(r *http.Request, sc Scope, action string, payload map[string]any) {
	if h.audit == nil {
		return
	}
	actor := sc.UserID
	h.audit.Record(r.Context(), &actor, action, settingsResource, nil, payload, r)
}

var listStatuses = map[string]bool{
	StatusQueued: true, StatusClaimed: true, StatusWaitingUser: true, StatusRunning: true, StatusDone: true,
	StatusPartial: true, StatusFailed: true, StatusNeedsCheck: true, StatusCancelled: true,
}

func paging(limit, offset string) (int32, int32) {
	l, err := strconv.ParseInt(limit, 10, 32)
	if err != nil || l <= 0 {
		l = 50
	}
	if l > 200 {
		l = 200
	}
	o, err := strconv.ParseInt(offset, 10, 32)
	if err != nil || o < 0 {
		o = 0
	}
	if o > 1_000_000 {
		o = 1_000_000
	}
	return int32(l), int32(o) //nolint:gosec // both parsed with bitSize 32 and clamped above
}

// list: GET /v1/tenant/agent-tasks.
func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	q := r.URL.Query()
	f := Filter{Status: strings.TrimSpace(q.Get("status")), Kind: strings.TrimSpace(q.Get("kind"))}
	if f.Status != "" && !listStatuses[f.Status] {
		response.BadRequest(w, r, "INVALID_STATUS", "unknown task status")
		return
	}
	if f.Kind != "" && f.Kind != KindCariSync && f.Kind != KindBulkExport && !IsReport(f.Kind) && f.Kind != KindSGKDebt && f.Kind != KindEdefterCheck && f.Kind != KindChartRead {
		response.BadRequest(w, r, "INVALID_KIND", "unknown task kind")
		return
	}
	f.OpenOnly = q.Get("open") == "true" || q.Get("open") == "1"
	for name, dst := range map[string]**uuid.UUID{"run_uuid": &f.RunUUID, "engagement_uuid": &f.EngagementUUID} {
		if v := strings.TrimSpace(q.Get(name)); v != "" {
			id, err := uuid.Parse(v)
			if err != nil {
				response.BadRequest(w, r, response.CodeValidationError, fmt.Sprintf("%s must be a UUID", name))
				return
			}
			*dst = &id
		}
	}
	period, ok := periodq.Parse(w, r)
	if !ok {
		return
	}
	f.Period = period
	f.Limit, f.Offset = paging(q.Get("limit"), q.Get("offset"))
	// The helper polls with its agent_uuid: the "runner computer" indicator
	// reads the last poll (sözleşme 1.3). A failed write does not fail the poll.
	if v := strings.TrimSpace(q.Get("agent_uuid")); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			response.BadRequest(w, r, response.CodeValidationError, "agent_uuid must be a UUID")
			return
		}
		if f.OpenOnly {
			_ = h.svc.TouchHelper(r.Context(), scopeOf(r), id)
		}
	}
	page, err := h.svc.List(r.Context(), scopeOf(r), f)
	if err != nil {
		response.InternalErr(w, r, err, "could not list tasks")
		return
	}
	response.JSON(w, r, http.StatusOK, page)
}

// startExport: POST /v1/tenant/agent-tasks/luca-export.
func (h *Handler) startExport(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	var in ExportInput
	if !decode(w, r, &in) {
		return
	}
	run, err := h.svc.StartCheckedExport(r.Context(), scopeOf(r), in)
	var pre *PrecheckError
	if errors.As(err, &pre) {
		details := make([]response.Detail, 0, len(pre.Checks))
		for _, c := range pre.Checks {
			details = append(details, response.Detail{Field: c.Key, Code: c.Action, Message: c.Message.TR})
		}
		response.ErrorWithDetails(w, r, http.StatusConflict, "PRECHECK_FAILED",
			"the pre-check has failing rows; see details or GET luca-export/preflight", details)
		return
	}
	if errors.Is(err, ErrState) {
		response.Conflict(w, r, "EXPORT_OPEN", "the chosen taxpayers already have an open export for this period")
		return
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	for _, t := range run.Items {
		var payload map[string]any
		if in.IncludeExported {
			payload = map[string]any{"include_exported": true}
		}
		h.record(r, ActionExportStarted, t, payload)
	}
	response.JSON(w, r, http.StatusCreated, run)
}

// preflight: GET /v1/tenant/agent-tasks/luca-export/preflight?period=YYYY-MM
// [&engagement_uuid=…]…[&kinds=bank,z][&include_exported=true]. Without a taxpayer only the
// office rows (helper, discovery, accounts) come back.
func (h *Handler) preflight(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	q := r.URL.Query()
	in := PreflightInput{Period: q.Get("period")}
	for _, v := range q["engagement_uuid"] {
		for _, part := range strings.Split(v, ",") {
			if part = strings.TrimSpace(part); part == "" {
				continue
			}
			id, err := uuid.Parse(part)
			if err != nil {
				response.BadRequest(w, r, response.CodeValidationError, "engagement_uuid must be a uuid")
				return
			}
			in.EngagementUUIDs = append(in.EngagementUUIDs, id)
		}
	}
	if k := strings.TrimSpace(q.Get("kinds")); k != "" {
		in.Kinds = strings.Split(k, ",")
	}
	in.IncludeExported = q.Get("include_exported") == "true"
	pf, err := h.svc.Preflight(r.Context(), scopeOf(r), in)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, pf)
}

// HiddenTasks is the answer of "Eskileri temizle".
type HiddenTasks struct {
	Hidden int64 `json:"hidden"`
}

// hideOld: POST /v1/tenant/agent-tasks/hide-old. Failed, cancelled and
// document-less finished tasks leave the list; no row is deleted.
func (h *Handler) hideOld(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	n, err := h.svc.HideOld(r.Context(), scopeOf(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, HiddenTasks{Hidden: n})
}

// get: GET /v1/tenant/agent-tasks/{agentTaskUuid}.
func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	id, ok := pathUUID(w, r, "agentTaskUuid")
	if !ok {
		return
	}
	t, err := h.svc.Get(r.Context(), scopeOf(r), id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, t)
}

func (h *Handler) approve(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	id, ok := pathUUID(w, r, "agentTaskUuid")
	if !ok {
		return
	}
	t, err := h.svc.Approve(r.Context(), scopeOf(r), id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.record(r, ActionApproved, t, map[string]any{"counterparties": len(t.Counterparties)})
	response.JSON(w, r, http.StatusOK, t)
}

func (h *Handler) cancel(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	id, ok := pathUUID(w, r, "agentTaskUuid")
	if !ok {
		return
	}
	t, err := h.svc.Cancel(r.Context(), scopeOf(r), id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.record(r, ActionCancelled, t, nil)
	response.JSON(w, r, http.StatusOK, t)
}

func (h *Handler) resolve(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	id, ok := pathUUID(w, r, "agentTaskUuid")
	if !ok {
		return
	}
	var in ResolveInput
	if !decode(w, r, &in) {
		return
	}
	t, err := h.svc.Resolve(r.Context(), scopeOf(r), id, in)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.record(r, ActionResolved, t, map[string]any{"resolution": derefString(t.Resolution)})
	response.JSON(w, r, http.StatusOK, t)
}

// retry: POST /v1/tenant/agent-tasks/{uuid}/retry ("Tekrar dene").
func (h *Handler) retry(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	id, ok := pathUUID(w, r, "agentTaskUuid")
	if !ok {
		return
	}
	t, err := h.svc.Retry(r.Context(), scopeOf(r), id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.record(r, ActionRetried, t, nil)
	response.JSON(w, r, http.StatusOK, t)
}

// manualComplete: POST /v1/tenant/agent-tasks/{uuid}/manual-complete
// ("Elle tamamlandı").
func (h *Handler) manualComplete(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	id, ok := pathUUID(w, r, "agentTaskUuid")
	if !ok {
		return
	}
	t, err := h.svc.ManualComplete(r.Context(), scopeOf(r), id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.record(r, ActionManualCompleted, t, nil)
	response.JSON(w, r, http.StatusOK, t)
}

// prepareManual: POST /v1/tenant/agent-tasks/{uuid}/manual-files — builds
// a queued Luca export's files for the office to upload by hand.
func (h *Handler) prepareManual(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	id, ok := pathUUID(w, r, "agentTaskUuid")
	if !ok {
		return
	}
	t, err := h.svc.PrepareManual(r.Context(), scopeOf(r), id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, t)
}

func (h *Handler) claim(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	id, ok := pathUUID(w, r, "agentTaskUuid")
	if !ok {
		return
	}
	var in struct {
		AgentUUID string `json:"agent_uuid"`
		CariStep  bool   `json:"cari_step"`
		PlanStep  bool   `json:"plan_step"`
	}
	if !decode(w, r, &in) {
		return
	}
	agent, err := uuid.Parse(in.AgentUUID)
	if err != nil {
		response.BadRequest(w, r, "AGENT_REQUIRED", "agent_uuid is required")
		return
	}
	t, err := h.svc.ClaimWith(r.Context(), scopeOf(r), id, agent, ClaimOptions{CariStep: in.CariStep, PlanStep: in.PlanStep})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, t)
}

// cariStep: POST /v1/tenant/agent-tasks/{agentTaskUuid}/cari-step. The
// helper reports the counterparties it found or opened in Luca; the held
// invoice files are built and come back in the task. With plan_only it
// sends Luca's chart of accounts first and reads the accounts to open from
// the task (lucaplan.go).
func (h *Handler) cariStep(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	id, ok := pathUUID(w, r, "agentTaskUuid")
	if !ok {
		return
	}
	var in CariStepInput
	if !decode(w, r, &in) {
		return
	}
	if in.AgentUUID == uuid.Nil {
		response.BadRequest(w, r, "AGENT_REQUIRED", "agent_uuid is required")
		return
	}
	t, err := h.svc.CariStep(r.Context(), scopeOf(r), id, in)
	if errors.Is(err, ErrState) {
		// 422, not 409: the body carries tax ids (D1b), as in result.
		response.Error(w, r, http.StatusUnprocessableEntity, "TASK_STATE", "the task is not in a state that takes a cari step")
		return
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.record(r, ActionCariStep, t, map[string]any{"counterparties": len(t.Counterparties), "files": len(t.Files),
		"plan_only": in.PlanOnly, "accounts": len(t.Accounts)})
	response.JSON(w, r, http.StatusOK, t)
}

func (h *Handler) progress(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	id, ok := pathUUID(w, r, "agentTaskUuid")
	if !ok {
		return
	}
	var in ProgressInput
	if !decode(w, r, &in) {
		return
	}
	t, err := h.svc.Progress(r.Context(), scopeOf(r), id, in)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, t)
}

func (h *Handler) result(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	id, ok := pathUUID(w, r, "agentTaskUuid")
	if !ok {
		return
	}
	var in ResultInput
	if !decode(w, r, &in) {
		return
	}
	t, err := h.svc.Finish(r.Context(), scopeOf(r), id, in)
	if errors.Is(err, ErrState) {
		// The body carries tax ids: no 409 here (D1b); the code still says
		// the task is not in a state that takes a result.
		response.Error(w, r, http.StatusUnprocessableEntity, "TASK_STATE", "the task is not in a state that takes a result")
		return
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	ok2, failed := 0, 0
	for _, f := range t.Files {
		switch f.Status {
		case FileOK:
			ok2++
		case FileFailed:
			failed++
		}
	}
	h.record(r, ActionFinished, t, map[string]any{
		"files": len(t.Files), "files_ok": ok2, "files_failed": failed,
		"counterparties": len(t.Counterparties), "error_code": t.ErrorCode,
	})
	response.JSON(w, r, http.StatusOK, t)
}

// fileContent: GET .../files/{agentFileUuid}/content — the file's bytes with
// X-Content-SHA256 (the agent checks it against files[].sha256).
func (h *Handler) fileContent(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	id, ok := pathUUID(w, r, "agentTaskUuid")
	if !ok {
		return
	}
	fid, ok := pathUUID(w, r, "agentFileUuid")
	if !ok {
		return
	}
	f, err := h.svc.File(r.Context(), scopeOf(r), id, fid)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.sendFile(w, r, f)
}

// officeFile: GET …/files/{uuid}/download — the same file for the office to
// upload to Luca by hand ("Elle yap").
func (h *Handler) officeFile(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	id, ok := pathUUID(w, r, "agentTaskUuid")
	if !ok {
		return
	}
	fid, ok := pathUUID(w, r, "agentFileUuid")
	if !ok {
		return
	}
	f, err := h.svc.OfficeFile(r.Context(), scopeOf(r), id, fid)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.sendFile(w, r, f)
}

func (h *Handler) sendFile(w http.ResponseWriter, r *http.Request, f FileRef) {
	if h.files == nil {
		response.Error(w, r, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "file storage is not available")
		return
	}
	body, _, err := h.files.Download(r.Context(), f.StorageKey)
	if err != nil {
		response.InternalErr(w, r, err, "could not read the file")
		return
	}
	defer func() { _ = body.Close() }()
	w.Header().Set("Content-Type", f.ContentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, strings.ReplaceAll(f.Name, `"`, "")))
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-SHA256", f.SHA256)
	if f.Size > 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(f.Size, 10))
	}
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, body)
}

func (h *Handler) fileResult(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	id, ok := pathUUID(w, r, "agentTaskUuid")
	if !ok {
		return
	}
	fid, ok := pathUUID(w, r, "agentFileUuid")
	if !ok {
		return
	}
	var in FileResultInput
	if !decode(w, r, &in) {
		return
	}
	t, err := h.svc.ReportFile(r.Context(), scopeOf(r), id, fid, in)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, t)
}

func derefString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// screenReportBodyMax bounds the raw report: the helper sends it before
// cleaning (long selectors, labels), which may be several times the stored
// ScreenReportMaxBytes; the cleaned report is checked against that.
const screenReportBodyMax = 16 << 20

// saveScreenReport: POST /v1/tenant/luca-screen-reports. A body over
// screenReportBodyMax is 413 REPORT_TOO_LARGE (it used to be cut and read
// as invalid JSON).
func (h *Handler) saveScreenReport(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	var in ScreenReportInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, screenReportBodyMax)).Decode(&in); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			response.Error(w, r, http.StatusRequestEntityTooLarge, "REPORT_TOO_LARGE", "the screen report is larger than 16 MB")
			return
		}
		response.BadRequest(w, r, "INVALID_BODY", "request body is not valid JSON")
		return
	}
	sc := scopeOf(r)
	info, err := h.svc.SaveScreenReport(r.Context(), sc, in)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if h.audit != nil {
		actor, id := sc.UserID, info.UUID
		h.audit.Record(r.Context(), &actor, ActionScreenReport, screenReportResource, &id, map[string]any{
			"site": info.Site, "screen_count": info.ScreenCount, "size_bytes": info.SizeBytes, "map_version": info.MapVersion,
		}, r)
	}
	response.JSON(w, r, http.StatusCreated, info)
}

// listScreenReports: GET /v1/tenant/luca-screen-reports.
func (h *Handler) listScreenReports(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	items, err := h.svc.ListScreenReports(r.Context(), scopeOf(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, map[string]any{"items": items})
}

// getScreenReport: GET /v1/tenant/luca-screen-reports/{lucaScreenReportUuid}.
func (h *Handler) getScreenReport(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	id, ok := pathUUID(w, r, "lucaScreenReportUuid")
	if !ok {
		return
	}
	info, err := h.svc.GetScreenReport(r.Context(), scopeOf(r), id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, info)
}

// failReport answers a report pull's refusals in Turkish: the accountant
// reads them on the phone.
func (h *Handler) failReport(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrDisabled):
		response.Conflict(w, r, "HELPER_DISABLED", "Ofiste Luca yardımcısı kapalı; ofis panelinde Luca yardımcısını açın.")
	case errors.Is(err, ErrConsentRequired):
		response.Conflict(w, r, "CONSENT_REQUIRED", "Ofis Luca yardımcısına izin vermedi; izni ofis bilgisayarındaki yardımcıdan verin.")
	case errors.Is(err, ErrNoRunner):
		response.Conflict(w, r, "NO_HELPER_COMPUTER", "Ofiste Luca yardımcısı çalışan bilgisayar yok.")
	case errors.Is(err, ErrReportOpen):
		response.Conflict(w, r, "REPORT_OPEN", "Bu mükellef ve dönem için açık bir Luca görevi var; bitmesini bekleyin.")
	case errors.Is(err, ErrEdefterOpen):
		response.Conflict(w, r, "EDEFTER_CHECK_OPEN", "Bu mükellef ve ay için e-Defter uyumu kontrolü zaten sürüyor; bitmesini bekleyin.")
	case errors.Is(err, ErrNotFound):
		response.NotFound(w, r, "Mükellef bulunamadı ya da erişiminiz yok.")
	case errors.Is(err, ErrReportsUnavailable):
		response.Error(w, r, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "Dosya deposu yapılandırılmamış.")
	default:
		h.fail(w, r, err)
	}
}

func (h *Handler) startReport(w http.ResponseWriter, r *http.Request, kind string) {
	if !h.ready(w, r) {
		return
	}
	var in ReportInput
	if !decode(w, r, &in) {
		return
	}
	t, err := h.svc.StartReport(r.Context(), scopeOf(r), kind, in)
	if err != nil {
		h.failReport(w, r, err)
		return
	}
	h.record(r, ActionReportStarted, t, map[string]any{"period_start": derefString(t.PeriodStart)})
	response.JSON(w, r, http.StatusCreated, t)
}

// startTrialBalance: POST /v1/tenant/agent-tasks/luca-trial-balance.
func (h *Handler) startTrialBalance(w http.ResponseWriter, r *http.Request) {
	h.startReport(w, r, KindTrialBalanceExport)
}

// startPayroll: POST /v1/tenant/agent-tasks/luca-payroll.
func (h *Handler) startPayroll(w http.ResponseWriter, r *http.Request) {
	h.startReport(w, r, KindPayrollExport)
}

// reportFile: POST /v1/tenant/agent-tasks/{agentTaskUuid}/report-file
// (multipart "agent_uuid", "file"): the Excel the helper exported from Luca.
func (h *Handler) reportFile(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	id, ok := pathUUID(w, r, "agentTaskUuid")
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, documents.MaxFileBytes+(1<<20))
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		response.Error(w, r, http.StatusRequestEntityTooLarge, "UPLOAD_TOO_LARGE", "file is too large or the form is invalid")
		return
	}
	agent, err := uuid.Parse(strings.TrimSpace(r.FormValue("agent_uuid")))
	if err != nil {
		response.BadRequest(w, r, "AGENT_REQUIRED", "agent_uuid is required")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		response.Error(w, r, http.StatusBadRequest, "FILE_REQUIRED", "multipart field \"file\" is required")
		return
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(io.LimitReader(file, documents.MaxFileBytes+1))
	if err != nil {
		response.Error(w, r, http.StatusBadRequest, "FILE_UNREADABLE", "could not read the file")
		return
	}
	t, err := h.svc.UploadReport(r.Context(), scopeOf(r), id, ReportUpload{AgentUUID: agent, FileName: header.Filename, Data: data})
	if err != nil {
		h.failReport(w, r, err)
		return
	}
	h.record(r, ActionReportReceived, t, map[string]any{"error_code": t.ErrorCode, "size_bytes": len(data)})
	response.JSON(w, r, http.StatusOK, t)
}

// startEdefterCheck: POST /v1/tenant/agent-tasks/luca-edefter-check.
func (h *Handler) startEdefterCheck(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	var in EdefterCheckInput
	if !decode(w, r, &in) {
		return
	}
	t, err := h.svc.StartEdefterCheck(r.Context(), scopeOf(r), in)
	if err != nil {
		h.failReport(w, r, err)
		return
	}
	h.record(r, ActionEdefterCheckStarted, t, nil)
	response.JSON(w, r, http.StatusCreated, t)
}

// saveLucaCompanies: POST /v1/tenant/luca-companies (helper).
func (h *Handler) saveLucaCompanies(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	var in LucaCompaniesInput
	if !decode(w, r, &in) {
		return
	}
	out, err := h.svc.SaveLucaCompanies(r.Context(), scopeOf(r), in)
	if errors.Is(err, ErrDisabled) {
		// 422, not 409: the body may carry tax ids (D1b), as in result.
		response.Error(w, r, http.StatusUnprocessableEntity, "HELPER_DISABLED", "the desktop helper is turned off for this office")
		return
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, out)
}

// lucaCompanyMatches: GET /v1/tenant/luca-companies/matches.
func (h *Handler) lucaCompanyMatches(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	out, err := h.svc.LucaCompanyMatches(r.Context(), scopeOf(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, out)
}

// saveLucaCompanyMatches: PUT /v1/tenant/luca-companies/matches.
func (h *Handler) saveLucaCompanyMatches(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	var in LucaCompanyMatchInput
	if !decode(w, r, &in) {
		return
	}
	sc := scopeOf(r)
	out, err := h.svc.SaveLucaCompanyMatches(r.Context(), sc, in)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	engs := make([]string, 0, len(in.Items))
	for _, it := range in.Items {
		engs = append(engs, it.EngagementUUID.String())
	}
	h.recordSettings(r, sc, ActionLucaCompanyMatched, map[string]any{"engagement_uuids": engs})
	response.JSON(w, r, http.StatusOK, out)
}
