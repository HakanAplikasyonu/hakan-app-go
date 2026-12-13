package effort

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/middleware"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/authctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/module"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/orgctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rbac"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/pkg/response"
)

const maxBodyBytes = 8 << 10

// ManagerPermission marks owners and admins: they see everyone's time and
// the money, and set hourly costs and fees.
const ManagerPermission = rbac.PermTenantMembersWrite

// Handler serves the effort routes.
type Handler struct{ svc *Service }

// NewHandler builds the handler.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// Module mounts the routes.
type Module struct {
	H           *Handler
	Engagements engagementctx.Resolver
	Scope       func(http.Handler) http.Handler
}

// Name implements module.Module.
func (Module) Name() string { return "effort" }

// Routes implements module.Module.
func (m Module) Routes(r *module.Router) {
	h := m.H
	if h == nil {
		h = &Handler{}
	}
	r.Tenant("GET /v1/tenant/effort/report", rbac.PermTenantEngagementsRead, h.Report)
	r.Tenant("GET /v1/tenant/effort/report/export", rbac.PermTenantEngagementsRead, h.Export)
	r.Tenant("GET /v1/tenant/effort/timer", rbac.PermTenantEngagementsRead, h.Timer)
	r.Tenant("GET /v1/tenant/effort/rates", ManagerPermission, h.Rates)
	r.Tenant("PUT /v1/tenant/effort/rates/{userUuid}", ManagerPermission, h.PutRate)
	if m.Engagements == nil {
		return
	}
	eng := []func(http.Handler) http.Handler{
		middleware.RequireTenantPermission(rbac.PermTenantEngagementsRead),
		middleware.RequireEngagement(m.Engagements),
	}
	if m.Scope != nil {
		eng = append(eng, m.Scope)
	}
	base := "/v1/tenant/engagements/{" + engagementctx.PathParam + "}/effort"
	r.Tenant("GET "+base, rbac.PermTenantEngagementsRead, h.View, eng...)
	r.Tenant("POST "+base+"/heartbeat", rbac.PermTenantEngagementsRead, h.Heartbeat, eng...)
	r.Tenant("POST "+base+"/timer/start", rbac.PermTenantEngagementsRead, h.Start, eng...)
	r.Tenant("POST "+base+"/timer/stop", rbac.PermTenantEngagementsRead, h.Stop, eng...)
	r.Tenant("POST "+base+"/entries", rbac.PermTenantEngagementsRead, h.PostEntry, eng...)
	r.Tenant("PUT "+base+"/entries/{entryUuid}", rbac.PermTenantEngagementsRead, h.PutEntry, eng...)
	r.Tenant("DELETE "+base+"/entries/{entryUuid}", rbac.PermTenantEngagementsRead, h.DeleteEntry, eng...)
	r.Tenant("GET "+base+"/fee", ManagerPermission, h.GetFee, eng...)
	r.Tenant("PUT "+base+"/fee", ManagerPermission, h.PutFee, eng...)
}

func userID(r *http.Request) int64 {
	if p, ok := authctx.PrincipalFrom(r.Context()); ok {
		return p.UserInternal
	}
	return 0
}

func subject(r *http.Request) (Subject, uuid.UUID) {
	e := engagementctx.Must(r.Context())
	return Subject{OrganizationID: e.OrganizationID, EngagementID: e.ID, UserID: userID(r)}, e.UUID
}

func caller(r *http.Request) Caller {
	s := orgctx.Must(r.Context())
	return Caller{OrganizationID: s.ID, UserID: userID(r), Manager: s.Has(ManagerPermission)}
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		response.BadRequest(w, r, response.CodeValidationError, "Invalid request body")
		return false
	}
	return true
}

func pathUUID(w http.ResponseWriter, r *http.Request, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue(name))
	if err != nil {
		response.BadRequest(w, r, response.CodeValidationError, name+" is invalid")
		return uuid.Nil, false
	}
	return id, true
}

func monthParam(r *http.Request) string {
	if m := r.URL.Query().Get("month"); m != "" {
		return m
	}
	return time.Now().In(Istanbul).Format("2006-01")
}

// View: GET .../effort.
func (h *Handler) View(w http.ResponseWriter, r *http.Request) {
	sub, id := subject(r)
	out, err := h.svc.View(r.Context(), sub, id)
	if err != nil {
		writeError(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, out)
}

// HeartbeatInput is one heartbeat.
type HeartbeatInput struct {
	Actions int `json:"actions"`
}

// Heartbeat: POST .../effort/heartbeat.
func (h *Handler) Heartbeat(w http.ResponseWriter, r *http.Request) {
	var in HeartbeatInput
	if !decode(w, r, &in) {
		return
	}
	sub, _ := subject(r)
	out, err := h.svc.Heartbeat(r.Context(), sub, in.Actions)
	if err != nil {
		writeError(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, out)
}

// Start: POST .../effort/timer/start.
func (h *Handler) Start(w http.ResponseWriter, r *http.Request) {
	var in TimerInput
	if !decode(w, r, &in) {
		return
	}
	sub, id := subject(r)
	out, err := h.svc.Start(r.Context(), sub, id, in)
	if err != nil {
		writeError(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusCreated, out)
}

// Stop: POST .../effort/timer/stop.
func (h *Handler) Stop(w http.ResponseWriter, r *http.Request) {
	sub, _ := subject(r)
	out, err := h.svc.Stop(r.Context(), sub)
	if err != nil {
		writeError(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, out)
}

// PostEntry: POST .../effort/entries (work done outside HAKAN).
func (h *Handler) PostEntry(w http.ResponseWriter, r *http.Request) {
	var in EntryInput
	if !decode(w, r, &in) {
		return
	}
	sub, _ := subject(r)
	out, err := h.svc.AddEntry(r.Context(), sub, in)
	if err != nil {
		writeError(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusCreated, out)
}

// TimerView is the caller's running stopwatch, if any.
type TimerView struct {
	Timer *Timer `json:"timer"`
}

// Timer: GET /v1/tenant/effort/timer (the office header on every page).
func (h *Handler) Timer(w http.ResponseWriter, r *http.Request) {
	t, err := h.svc.CurrentTimer(r.Context(), caller(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, TimerView{Timer: t})
}

// PutEntry: PUT .../effort/entries/{entryUuid}.
func (h *Handler) PutEntry(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "entryUuid")
	if !ok {
		return
	}
	var in EntryInput
	if !decode(w, r, &in) {
		return
	}
	sub, _ := subject(r)
	out, err := h.svc.UpdateEntry(r.Context(), sub, id, in)
	if err != nil {
		writeError(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, out)
}

// DeleteEntry: DELETE .../effort/entries/{entryUuid}.
func (h *Handler) DeleteEntry(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "entryUuid")
	if !ok {
		return
	}
	sub, _ := subject(r)
	if err := h.svc.DeleteEntry(r.Context(), sub, id); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// AmountInput sets or clears an amount.
type AmountInput struct {
	Amount *string `json:"amount"`
}

// GetFee: GET .../effort/fee.
func (h *Handler) GetFee(w http.ResponseWriter, r *http.Request) {
	sub, _ := subject(r)
	out, err := h.svc.GetFee(r.Context(), caller(r), sub.EngagementID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, out)
}

// PutFee: PUT .../effort/fee.
func (h *Handler) PutFee(w http.ResponseWriter, r *http.Request) {
	var in AmountInput
	if !decode(w, r, &in) {
		return
	}
	sub, _ := subject(r)
	out, err := h.svc.SetFee(r.Context(), caller(r), sub.EngagementID, in.Amount)
	if err != nil {
		writeError(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, out)
}

// Report: GET /v1/tenant/effort/report?month=YYYY-MM.
func (h *Handler) Report(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Report(r.Context(), caller(r), monthParam(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, out)
}

// Export: GET /v1/tenant/effort/report/export?month=YYYY-MM (.xlsx).
func (h *Handler) Export(w http.ResponseWriter, r *http.Request) {
	month := monthParam(r)
	rep, err := h.svc.Report(r.Context(), caller(r), month)
	if err != nil {
		writeError(w, r, err)
		return
	}
	body, err := Excel(rep)
	if err != nil {
		writeError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="efor-%s.xlsx"`, month))
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

// Rates: GET /v1/tenant/effort/rates.
func (h *Handler) Rates(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Rates(r.Context(), caller(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, map[string]any{"items": out})
}

// PutRate: PUT /v1/tenant/effort/rates/{userUuid}.
func (h *Handler) PutRate(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "userUuid")
	if !ok {
		return
	}
	var in AmountInput
	if !decode(w, r, &in) {
		return
	}
	out, err := h.svc.SetRate(r.Context(), caller(r), id, in.Amount)
	if err != nil {
		writeError(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, out)
}

func writeError(w http.ResponseWriter, r *http.Request, err error) {
	response.RecordFailure(w, err)
	switch {
	case errors.Is(err, ErrNotFound):
		response.NotFound(w, r, "Effort entry not found")
	case errors.Is(err, ErrNoTimer):
		response.NotFound(w, r, "No running timer")
	case errors.Is(err, ErrForbidden):
		response.Forbidden(w, r, "Only owners and admins")
	case errors.Is(err, ErrInvalid):
		response.BadRequest(w, r, response.CodeValidationError, "Invalid effort input")
	default:
		response.InternalErr(w, r, err, "Unexpected server error")
	}
}
