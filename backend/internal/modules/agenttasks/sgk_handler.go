package agenttasks

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/module"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rbac"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/pkg/response"
)

// SGK audit actions. The security code and its image are never recorded.
const (
	ActionSGKRequested        = "agent_task.sgk_requested"
	ActionSGKWorkplaceSaved   = "agent_task.sgk_workplace_saved"
	ActionSGKWorkplaceRevoked = "agent_task.sgk_workplace_revoked"
	sgkWorkplaceResource      = "sgk_workplace"
)

// sgkRoutes mounts the SGK e-Borcu Yoktur routes (sgk.go). Office (mobile,
// web): workplaces, the request, the code image and the typed code. Agent
// (tenant.agents.write): the code image upload, the code poll, the PDF.
func sgkRoutes(r *module.Router, h *Handler, mw ...func(http.Handler) http.Handler) {
	read, export, agent := rbac.PermTenantJournalsRead, rbac.PermTenantJournalsExport, rbac.PermTenantAgentsWrite
	r.Tenant("GET /v1/tenant/sgk-workplaces", read, h.listSGKWorkplaces, mw...)
	r.Tenant("POST /v1/tenant/sgk-workplaces", export, h.saveSGKWorkplace, mw...)
	r.Tenant("DELETE /v1/tenant/sgk-workplaces/{sgkWorkplaceUuid}", export, h.revokeSGKWorkplace, mw...)
	base := "/v1/tenant/agent-tasks"
	r.Tenant("POST "+base+"/sgk-debt-clearance", export, h.requestSGK, mw...)
	task := base + "/{agentTaskUuid}"
	r.Tenant("GET "+task+"/captcha", export, h.getCaptcha, mw...)
	r.Tenant("POST "+task+"/captcha/{sgkCaptchaUuid}/answer", export, h.answerCaptcha, mw...)
	r.Tenant("POST "+task+"/captcha", agent, h.submitCaptcha, mw...)
	r.Tenant("POST "+task+"/captcha/{sgkCaptchaUuid}/take", agent, h.takeCaptcha, mw...)
	r.Tenant("POST "+task+"/sgk-document", agent, h.sgkDocument, mw...)
}

func (h *Handler) sgkFail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrSGKTaskOpen):
		response.Conflict(w, r, "SGK_TASK_OPEN", "the chosen workplaces already have an open SGK task")
	case errors.Is(err, ErrSGKNoWorkplace):
		response.Conflict(w, r, "SGK_NO_WORKPLACE", "no SGK login is registered for the chosen taxpayers")
	case errors.Is(err, ErrCaptchaExpired):
		response.Conflict(w, r, "CAPTCHA_EXPIRED", "the security code expired; the task ended")
	case errors.Is(err, ErrCaptchaAnswered):
		response.Conflict(w, r, "CAPTCHA_ANSWERED", "the security code was already typed")
	default:
		h.fail(w, r, err)
	}
}

// listSGKWorkplaces: GET /v1/tenant/sgk-workplaces[?engagement_uuid=].
func (h *Handler) listSGKWorkplaces(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	var eng *uuid.UUID
	if v := strings.TrimSpace(r.URL.Query().Get("engagement_uuid")); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			response.BadRequest(w, r, response.CodeValidationError, "engagement_uuid must be a UUID")
			return
		}
		eng = &id
	}
	items, err := h.svc.ListSGKWorkplaces(r.Context(), scopeOf(r), eng)
	if err != nil {
		h.sgkFail(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, map[string]any{"items": items})
}

// saveSGKWorkplace: POST /v1/tenant/sgk-workplaces. The body never carries
// a password: the e-Bildirge login stays in the computer's credential store.
func (h *Handler) saveSGKWorkplace(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	var in SGKWorkplaceInput
	if !decode(w, r, &in) {
		return
	}
	sc := scopeOf(r)
	wp, err := h.svc.SaveSGKWorkplace(r.Context(), sc, in)
	if err != nil {
		h.sgkFail(w, r, err)
		return
	}
	if h.audit != nil {
		actor, id := sc.UserID, wp.UUID
		h.audit.Record(r.Context(), &actor, ActionSGKWorkplaceSaved, sgkWorkplaceResource, &id, map[string]any{
			"engagement_uuid": wp.EngagementUUID.String(), "sicil_suffix": wp.SicilSuffix, "text_version": wp.TextVersion,
			"agent_uuid": in.AgentUUID.String(),
		}, r)
	}
	response.JSON(w, r, http.StatusOK, wp)
}

// revokeSGKWorkplace: DELETE /v1/tenant/sgk-workplaces/{sgkWorkplaceUuid}.
func (h *Handler) revokeSGKWorkplace(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	id, ok := pathUUID(w, r, "sgkWorkplaceUuid")
	if !ok {
		return
	}
	sc := scopeOf(r)
	if err := h.svc.RevokeSGKWorkplace(r.Context(), sc, id); err != nil {
		h.sgkFail(w, r, err)
		return
	}
	if h.audit != nil {
		actor := sc.UserID
		h.audit.Record(r.Context(), &actor, ActionSGKWorkplaceRevoked, sgkWorkplaceResource, &id, nil, r)
	}
	response.JSON(w, r, http.StatusOK, map[string]any{"revoked": true})
}

// requestSGK: POST /v1/tenant/agent-tasks/sgk-debt-clearance.
func (h *Handler) requestSGK(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	var in SGKRequestInput
	if !decode(w, r, &in) {
		return
	}
	run, err := h.svc.RequestSGK(r.Context(), scopeOf(r), in)
	if err != nil {
		h.sgkFail(w, r, err)
		return
	}
	for _, t := range run.Items {
		h.record(r, ActionSGKRequested, t, map[string]any{"runner_online": run.RunnerOnline})
	}
	response.JSON(w, r, http.StatusCreated, run)
}

// getCaptcha: GET …/{agentTaskUuid}/captcha — the waiting code image for
// the phone.
func (h *Handler) getCaptcha(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	id, ok := pathUUID(w, r, "agentTaskUuid")
	if !ok {
		return
	}
	img, err := h.svc.Captcha(r.Context(), scopeOf(r), id)
	if err != nil {
		h.sgkFail(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	response.JSON(w, r, http.StatusOK, img)
}

// answerCaptcha: POST …/captcha/{sgkCaptchaUuid}/answer — the code the user
// typed. It is neither logged nor audited.
func (h *Handler) answerCaptcha(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	id, ok := pathUUID(w, r, "agentTaskUuid")
	if !ok {
		return
	}
	cid, ok := pathUUID(w, r, "sgkCaptchaUuid")
	if !ok {
		return
	}
	var in struct {
		Code string `json:"code"`
	}
	if !decode(w, r, &in) {
		return
	}
	if err := h.svc.AnswerCaptcha(r.Context(), scopeOf(r), id, cid, in.Code); err != nil {
		h.sgkFail(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, map[string]any{"status": CaptchaAnswered})
}

// submitCaptcha: POST …/{agentTaskUuid}/captcha — the helper uploads the
// code image (no OCR, no solver: the user types the code).
func (h *Handler) submitCaptcha(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	id, ok := pathUUID(w, r, "agentTaskUuid")
	if !ok {
		return
	}
	var in CaptchaInput
	if !decode(w, r, &in) {
		return
	}
	info, err := h.svc.SubmitCaptcha(r.Context(), scopeOf(r), id, in)
	if err != nil {
		h.sgkFail(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, info)
}

// takeCaptcha: POST …/captcha/{sgkCaptchaUuid}/take — the helper's poll;
// the code is given once and deleted with its image.
func (h *Handler) takeCaptcha(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	id, ok := pathUUID(w, r, "agentTaskUuid")
	if !ok {
		return
	}
	cid, ok := pathUUID(w, r, "sgkCaptchaUuid")
	if !ok {
		return
	}
	var in struct {
		AgentUUID uuid.UUID `json:"agent_uuid"`
	}
	if !decode(w, r, &in) {
		return
	}
	out, err := h.svc.TakeCaptcha(r.Context(), scopeOf(r), id, cid, in.AgentUUID)
	if err != nil {
		h.sgkFail(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	response.JSON(w, r, http.StatusOK, out)
}

// sgkDocument: POST …/{agentTaskUuid}/sgk-document — the e-Borcu Yoktur PDF
// (base64, ≤ 5 MB) goes to the taxpayer archive and the task ends as done.
func (h *Handler) sgkDocument(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	id, ok := pathUUID(w, r, "agentTaskUuid")
	if !ok {
		return
	}
	var in SGKDocumentInput
	if err := json.NewDecoder(io.LimitReader(r.Body, MaxSGKDocumentBytes*4/3+64<<10)).Decode(&in); err != nil {
		response.BadRequest(w, r, "INVALID_BODY", "request body is not valid JSON")
		return
	}
	t, err := h.svc.SaveSGKDocument(r.Context(), scopeOf(r), id, in)
	if err != nil {
		h.sgkFail(w, r, err)
		return
	}
	h.record(r, ActionFinished, t, map[string]any{"document": t.SGK != nil && t.SGK.Document != nil})
	response.JSON(w, r, http.StatusOK, t)
}
