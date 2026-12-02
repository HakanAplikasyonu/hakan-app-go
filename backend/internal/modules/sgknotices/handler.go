package sgknotices

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/google/uuid"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/middleware"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/authctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/jwt"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/orgctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rbac"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/pkg/response"
)

// Handler serves the notice routes.
type Handler struct{ svc *Service }

// NewHandler builds the handler.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// RegisterRoutes mounts the office routes behind the active-engagement chain
// (/v1/tenant/engagements/{engagementUuid}/payroll/sgk-notices...), with the
// payroll permissions (personnel data). The GET routes are also what the
// office mobile app reads. A nil resolver registers nothing.
func RegisterRoutes(mux *http.ServeMux, tokens *jwt.Manager, loader middleware.IdentityLoader,
	orgResolver orgctx.Resolver, engResolver engagementctx.Resolver, h *Handler,
) {
	if orgResolver == nil || engResolver == nil || h == nil {
		return
	}
	authn := middleware.Authenticate(tokens, loader)
	org := middleware.RequireOrganization(orgResolver)
	eng := middleware.RequireEngagement(engResolver)
	route := func(method, path, perm string, fn http.HandlerFunc) {
		mux.Handle(method+" /v1/tenant/engagements/{"+engagementctx.PathParam+"}/payroll/sgk-notices"+path,
			middleware.Chain(fn, authn, org, middleware.RequireTenantPermission(perm), eng))
	}
	read, write := rbac.PermTenantPayrollRead, rbac.PermTenantPayrollWrite
	route("GET", "", read, h.list)
	route("POST", "", write, h.create)
	route("GET", "/exit-codes", read, h.exitCodes)
	route("PATCH", "/{noticeUuid}", write, h.update)
}

func userID(r *http.Request) int64 {
	if p, ok := authctx.PrincipalFrom(r.Context()); ok {
		return p.UserInternal
	}
	return 0
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		response.NotFound(w, r, "not found")
	case errors.Is(err, ErrEmployeeNotFound):
		response.NotFound(w, r, "employee not found")
	case errors.Is(err, ErrInvalid):
		response.BadRequest(w, r, response.CodeValidationError, err.Error())
	case errors.Is(err, ErrDuplicate):
		response.Conflict(w, r, "SGK_NOTICE_EXISTS", "the employee already has this notice for that date")
	default:
		response.InternalErr(w, r, err, "sgk notice request failed")
	}
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<16))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		response.BadRequest(w, r, "INVALID_BODY", "request body is not valid JSON for this endpoint")
		return false
	}
	return true
}

// filter reads kind (hire, exit), status (open, filed), limit (1..200,
// default 50) and offset.
func filter(w http.ResponseWriter, r *http.Request) (Filter, bool) {
	q := r.URL.Query()
	f := Filter{Kind: q.Get("kind"), Status: q.Get("status"), Limit: 50}
	switch f.Kind {
	case "", KindHire, KindExit:
	default:
		response.BadRequest(w, r, response.CodeValidationError, "kind must be hire or exit")
		return f, false
	}
	switch f.Status {
	case "", "all":
		f.Status = ""
	case "open", "filed":
	default:
		response.BadRequest(w, r, response.CodeValidationError, "status must be open, filed or all")
		return f, false
	}
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 200 {
			response.BadRequest(w, r, response.CodeValidationError, "limit must be 1..200")
			return f, false
		}
		f.Limit = int32(n) //nolint:gosec // bounded
	}
	if v := q.Get("offset"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 || n > 1_000_000 {
			response.BadRequest(w, r, response.CodeValidationError, "offset must be 0..1000000")
			return f, false
		}
		f.Offset = int32(n) //nolint:gosec // bounded
	}
	return f, true
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	s := engagementctx.Must(r.Context())
	f, ok := filter(w, r)
	if !ok {
		return
	}
	p, err := h.svc.List(r.Context(), s.TaxpayerID, f)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, p)
}

// ExitCodeList is the exit reason catalog answer.
type ExitCodeList struct {
	Items []ExitCode `json:"items"`
}

func (h *Handler) exitCodes(w http.ResponseWriter, r *http.Request) {
	response.JSON(w, r, http.StatusOK, ExitCodeList{Items: ExitCodes})
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	s := engagementctx.Must(r.Context())
	var in Input
	if !decode(w, r, &in) {
		return
	}
	n, err := h.svc.Create(r.Context(), s, userID(r), in)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusCreated, n)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("noticeUuid"))
	if err != nil {
		response.NotFound(w, r, "not found")
		return
	}
	s := engagementctx.Must(r.Context())
	var in Input
	if !decode(w, r, &in) {
		return
	}
	n, err := h.svc.Update(r.Context(), s, id, in)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, n)
}
