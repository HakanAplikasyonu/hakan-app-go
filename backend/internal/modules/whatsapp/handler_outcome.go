package whatsapp

import (
	"errors"
	"net/http"

	"github.com/google/uuid"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/authctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/orgctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rbac"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/pkg/response"
)

// Retry: POST /v1/tenant/engagements/{engagementUuid}/whatsapp/captures/{captureUuid}/retry
// ("Yeniden dene"): a failed capture is processed again from its kept file.
// The answer may be failed again (200 either way).
func (h *Handler) Retry(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "captureUuid")
	if !ok {
		return
	}
	v, err := h.svc.Retry(r.Context(), engagementctx.Must(r.Context()), userID(r), id,
		orgctx.Must(r.Context()).Has(rbac.PermTenantDocTasksWrite))
	if err != nil {
		writeError(w, r, err)
		return
	}
	h.record(r, ActionCaptureRetried, id, map[string]any{
		"target": v.Target, "status": v.Status, "error_code": v.ErrorCode, "attempts": v.Attempts,
	})
	response.JSON(w, r, http.StatusOK, v)
}

// MarkHandled: POST /v1/tenant/engagements/{engagementUuid}/whatsapp/captures/{captureUuid}/handled
// ("İşlendi"): the capture leaves the inbox.
func (h *Handler) MarkHandled(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "captureUuid")
	if !ok {
		return
	}
	v, err := h.svc.MarkHandled(r.Context(), engagementctx.Must(r.Context()), userID(r), id)
	if err != nil {
		writeError(w, r, err)
		return
	}
	h.record(r, ActionCaptureHandled, id, map[string]any{
		"target": v.Target, "status": v.Status, "engagement_uuid": v.Taxpayer.EngagementUUID,
	})
	response.JSON(w, r, http.StatusOK, v)
}

// Move: POST /v1/tenant/whatsapp/captures/{captureUuid}/move {"engagement_uuid"}
// ("Başka mükellefe taşı"). The caller must reach both engagements
// (assigned or tenant.engagements.read_all); the target must be active.
func (h *Handler) Move(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "captureUuid")
	if !ok {
		return
	}
	var in struct {
		EngagementUUID uuid.UUID `json:"engagement_uuid"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.EngagementUUID == uuid.Nil {
		response.BadRequest(w, r, response.CodeValidationError, "engagement_uuid is required")
		return
	}
	if h.engagements == nil {
		response.ServiceUnavailable(w, r, "SERVICE_UNAVAILABLE", "Moving captures is not available")
		return
	}
	org := orgctx.Must(r.Context())
	src, err := h.svc.CaptureEngagement(r.Context(), org.ID, id)
	if err != nil {
		writeError(w, r, err)
		return
	}
	from, ok := h.engagementScope(w, r, src)
	if !ok {
		return
	}
	to, ok := h.engagementScope(w, r, in.EngagementUUID)
	if !ok {
		return
	}
	v, err := h.svc.Move(r.Context(), from, to, userID(r), id, org.Has(rbac.PermTenantDocTasksWrite))
	if err != nil {
		writeError(w, r, err)
		return
	}
	h.record(r, ActionCaptureMoved, id, map[string]any{
		"target": v.Target, "from_engagement_uuid": from.UUID, "to_engagement_uuid": to.UUID,
		"status": v.Status, "error_code": v.ErrorCode,
	})
	response.JSON(w, r, http.StatusOK, v)
}

// engagementScope resolves an engagement as RequireEngagement does: the
// caller must be assigned (or read every engagement) and it must be active.
func (h *Handler) engagementScope(w http.ResponseWriter, r *http.Request, id uuid.UUID) (engagementctx.Scope, bool) {
	org := orgctx.Must(r.Context())
	p := authctx.MustPrincipal(r.Context())
	acc, err := h.engagements.ResolveEngagement(r.Context(), org.ID, id, p.UserInternal)
	if err != nil && !errors.Is(err, engagementctx.ErrNotFound) {
		response.InternalErr(w, r, err, "")
		return engagementctx.Scope{}, false
	}
	if err != nil || acc.OrganizationID != org.ID || (!acc.Assigned && !org.Has(rbac.PermTenantEngagementsReadAll)) {
		response.RecordFailure(w, errors.New("whatsapp: no access to engagement"))
		response.Error(w, r, http.StatusForbidden, response.CodeNoEngagementAccess, "You do not have access to this engagement")
		return engagementctx.Scope{}, false
	}
	if acc.Status != engagementctx.StatusActive {
		response.RecordFailure(w, engagementctx.ErrEnded)
		response.Error(w, r, http.StatusForbidden, response.CodeEngagementEnded, "Engagement has ended")
		return engagementctx.Scope{}, false
	}
	return engagementctx.Scope{
		ID: acc.ID, UUID: acc.UUID, OrganizationID: acc.OrganizationID, TaxpayerID: acc.TaxpayerID,
		TaxpayerUUID: acc.TaxpayerUUID, Status: acc.Status, StartedAt: acc.StartedAt, ArchiveUntil: acc.ArchiveUntil,
		ViaReadAll: !acc.Assigned,
	}, true
}
