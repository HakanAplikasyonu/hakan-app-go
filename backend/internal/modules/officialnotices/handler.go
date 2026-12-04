package officialnotices

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/middleware"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/authctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/module"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/orgctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rbac"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/taxpayerctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/uploadbody"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/pkg/apiquery"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/pkg/response"
)

const maxBodyBytes = 16 << 10

// noticeParam is the path parameter of one notice.
const noticeParam = "officialNoticeUuid"

// Handler serves the routes.
type Handler struct{ svc *Service }

// NewHandler builds the handler.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// Module mounts the routes:
//   - office: /v1/tenant/official-notices (the list over all mükellefs) and
//     /v1/tenant/engagements/{engagementUuid}/official-notices/*, with the
//     document task permissions;
//   - mükellef (X-Taxpayer): /v1/taxpayer/official-notices/*, any member.
type Module struct {
	H           *Handler
	Engagements engagementctx.Resolver
	Taxpayers   taxpayerctx.Resolver
}

// Name implements module.Module.
func (Module) Name() string { return "officialnotices" }

// Routes implements module.Module.
func (m Module) Routes(r *module.Router) {
	h := m.H
	if h == nil {
		h = &Handler{}
	}
	tp := func(http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) { response.NotFound(w, req, "") })
	}
	if m.Taxpayers != nil {
		tp = middleware.RequireTaxpayer(m.Taxpayers)
	}
	one := "/{" + noticeParam + "}"
	mine := "/v1/taxpayer/official-notices"
	r.SignedIn("GET "+mine, h.listMine, tp)
	r.SignedIn("POST "+mine, h.create(taxpayerSide), tp)
	r.SignedIn("GET "+mine+one, h.get(taxpayerSide), tp)
	r.SignedIn("PATCH "+mine+one, h.update(taxpayerSide), tp)
	r.SignedIn("PUT "+mine+one+"/document", h.setDocument(taxpayerSide), tp)
	r.SignedIn("GET "+mine+one+"/document", h.document(taxpayerSide), tp)

	read, write := rbac.PermTenantDocTasksRead, rbac.PermTenantDocTasksWrite
	r.Tenant("GET /v1/tenant/official-notices", read, h.listOffice)
	if m.Engagements == nil {
		return
	}
	eng := []func(http.Handler) http.Handler{
		middleware.RequireTenantPermission(rbac.PermTenantEngagementsRead),
		middleware.RequireEngagement(m.Engagements),
	}
	base := "/v1/tenant/engagements/{" + engagementctx.PathParam + "}/official-notices"
	r.Tenant("POST "+base, write, h.create(officeSide), eng...)
	r.Tenant("GET "+base+one, read, h.get(officeSide), eng...)
	r.Tenant("PATCH "+base+one, write, h.update(officeSide), eng...)
	r.Tenant("PUT "+base+one+"/document", write, h.setDocument(officeSide), eng...)
	r.Tenant("GET "+base+one+"/document", read, h.document(officeSide), eng...)
}

// side tells whose request it is, which mükellef it is about and whether the
// office has the feature on.
type side func(h *Handler, ctx context.Context) (by string, taxpayerID int64, on bool, err error)

func officeSide(h *Handler, ctx context.Context) (string, int64, bool, error) {
	s := engagementctx.Must(ctx)
	on, err := h.svc.OfficeEnabled(ctx, s.OrganizationID)
	return ByOffice, s.TaxpayerID, on, err
}

func taxpayerSide(h *Handler, ctx context.Context) (string, int64, bool, error) {
	id := taxpayerctx.Must(ctx).ID
	on, err := h.svc.TaxpayerEnabled(ctx, id)
	return ByTaxpayer, id, on, err
}

// scope resolves the side; it has answered the request when ok is false.
func (h *Handler) scope(w http.ResponseWriter, r *http.Request, s side) (by string, taxpayerID int64, ok bool) {
	by, taxpayerID, on, err := s(h, r.Context())
	if err == nil && !on {
		err = ErrOff
	}
	if err != nil {
		writeError(w, r, err)
		return "", 0, false
	}
	return by, taxpayerID, true
}

// OfficePage is the office's list. Enabled is false when the office turned
// the feature off; the list is then empty.
type OfficePage struct {
	apiquery.Page[OfficeNotice]
	Enabled bool `json:"enabled"`
}

// TaxpayerPage is the mükellef's list.
type TaxpayerPage struct {
	apiquery.Page[Notice]
	Enabled bool `json:"enabled"`
}

func (h *Handler) listOffice(w http.ResponseWriter, r *http.Request) {
	f, ok := filter(w, r)
	if !ok {
		return
	}
	if v := r.URL.Query().Get("engagement"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			response.BadRequest(w, r, response.CodeValidationError, "engagement must be a uuid")
			return
		}
		f.Engagement = &id
	}
	org := orgctx.Must(r.Context()).ID
	on, err := h.svc.OfficeEnabled(r.Context(), org)
	items, total := []OfficeNotice{}, int64(0)
	if err == nil && on {
		items, total, err = h.svc.ListOffice(r.Context(), org, f)
	}
	if err != nil {
		writeError(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, OfficePage{Page: apiquery.NewPage(items, total, f.Limit, f.Offset), Enabled: on})
}

func (h *Handler) listMine(w http.ResponseWriter, r *http.Request) {
	f, ok := filter(w, r)
	if !ok {
		return
	}
	id := taxpayerctx.Must(r.Context()).ID
	on, err := h.svc.TaxpayerEnabled(r.Context(), id)
	items, total := []Notice{}, int64(0)
	if err == nil && on {
		items, total, err = h.svc.List(r.Context(), id, f)
	}
	if err != nil {
		writeError(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, TaxpayerPage{Page: apiquery.NewPage(items, total, f.Limit, f.Offset), Enabled: on})
}

func (h *Handler) create(s side) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		by, taxpayerID, ok := h.scope(w, r, s)
		if !ok {
			return
		}
		var in Input
		if !decode(w, r, &in) {
			return
		}
		var user int64
		if p, ok := authctx.PrincipalFrom(r.Context()); ok {
			user = p.UserInternal
		}
		n, err := h.svc.Create(r.Context(), taxpayerID, user, by, in)
		if err != nil {
			writeError(w, r, err)
			return
		}
		response.JSON(w, r, http.StatusCreated, n)
	}
}

// one resolves the side and the notice in the path.
func (h *Handler) one(w http.ResponseWriter, r *http.Request, s side) (taxpayerID int64, id uuid.UUID, ok bool) {
	id, err := uuid.Parse(r.PathValue(noticeParam))
	if err != nil {
		writeError(w, r, ErrNotFound)
		return 0, uuid.Nil, false
	}
	_, taxpayerID, ok = h.scope(w, r, s)
	return taxpayerID, id, ok
}

func (h *Handler) get(s side) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		taxpayerID, id, ok := h.one(w, r, s)
		if !ok {
			return
		}
		n, err := h.svc.Get(r.Context(), taxpayerID, id)
		if err != nil {
			writeError(w, r, err)
			return
		}
		response.JSON(w, r, http.StatusOK, n)
	}
}

func (h *Handler) update(s side) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		taxpayerID, id, ok := h.one(w, r, s)
		if !ok {
			return
		}
		var in Input
		if !decode(w, r, &in) {
			return
		}
		n, err := h.svc.Update(r.Context(), taxpayerID, id, in)
		if err != nil {
			writeError(w, r, err)
			return
		}
		response.JSON(w, r, http.StatusOK, n)
	}
}

// setDocument takes the multipart field "file".
func (h *Handler) setDocument(s side) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		taxpayerID, id, ok := h.one(w, r, s)
		if !ok {
			return
		}
		uploadbody.Extend(w)
		r.Body = http.MaxBytesReader(w, r.Body, MaxUploadBytes+(1<<20))
		if err := r.ParseMultipartForm(8 << 20); err != nil {
			if uploadbody.Status(err) == http.StatusRequestTimeout {
				response.Error(w, r, http.StatusRequestTimeout, uploadbody.TimeoutCode, uploadbody.TimeoutMessage)
				return
			}
			response.Error(w, r, http.StatusRequestEntityTooLarge, "UPLOAD_TOO_LARGE", "file is too large or the form is invalid")
			return
		}
		file, header, err := r.FormFile("file")
		if err != nil {
			response.Error(w, r, http.StatusBadRequest, "FILE_REQUIRED", "multipart field \"file\" is required")
			return
		}
		defer func() { _ = file.Close() }()
		data, err := io.ReadAll(io.LimitReader(file, MaxUploadBytes+1))
		if err != nil {
			response.Error(w, r, http.StatusBadRequest, "FILE_UNREADABLE", "could not read the file")
			return
		}
		n, err := h.svc.SetDocument(r.Context(), taxpayerID, id, header.Filename, data)
		if err != nil {
			writeError(w, r, err)
			return
		}
		response.JSON(w, r, http.StatusOK, n)
	}
}

func (h *Handler) document(s side) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		taxpayerID, id, ok := h.one(w, r, s)
		if !ok {
			return
		}
		f, err := h.svc.OpenDocument(r.Context(), taxpayerID, id)
		if err != nil {
			writeError(w, r, err)
			return
		}
		defer func() { _ = f.Body.Close() }()
		w.Header().Set("Content-Type", f.ContentType)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if f.Size > 0 {
			w.Header().Set("Content-Length", strconv.FormatInt(f.Size, 10))
		}
		safe := strings.Map(func(r rune) rune {
			if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '_' || r == '-' {
				return r
			}
			return '_'
		}, f.Name)
		// Always a download: uploaded content is never rendered inline.
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"; filename*=UTF-8''%s`, safe, url.PathEscape(f.Name)))
		_, _ = io.Copy(w, f.Body)
	}
}

// filter reads status (open by default, closed, all), limit and offset.
func filter(w http.ResponseWriter, r *http.Request) (Filter, bool) {
	q := r.URL.Query()
	f := Filter{Limit: apiquery.DefaultLimit}
	if v, err := strconv.Atoi(q.Get("limit")); err == nil && v > 0 && v <= int(apiquery.MaxLimit) {
		f.Limit = int32(v) //nolint:gosec // bounded above
	}
	if v, err := strconv.Atoi(q.Get("offset")); err == nil && v >= 0 && v <= 1_000_000 {
		f.Offset = int32(v) //nolint:gosec // bounded above
	}
	switch st := q.Get("status"); st {
	case "":
		f.Status = "open"
	case "open", "closed":
		f.Status = st
	case "all":
	default:
		response.BadRequest(w, r, response.CodeValidationError, "status must be open, closed or all")
		return f, false
	}
	return f, true
}

func decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		response.BadRequest(w, r, response.CodeValidationError, "Invalid request body")
		return false
	}
	return true
}

func writeError(w http.ResponseWriter, r *http.Request, err error) {
	response.RecordFailure(w, err)
	switch {
	case errors.Is(err, ErrNotFound):
		response.NotFound(w, r, "Official notice not found")
	case errors.Is(err, ErrOff):
		response.Conflict(w, r, "OFFICIAL_NOTICES_OFF", "The office turned official notice tracking off")
	case errors.Is(err, ErrInvalid):
		response.BadRequest(w, r, response.CodeValidationError, err.Error())
	case errors.Is(err, ErrEmpty):
		response.Error(w, r, http.StatusBadRequest, "FILE_EMPTY", "the file is empty")
	case errors.Is(err, ErrTooLarge):
		response.Error(w, r, http.StatusRequestEntityTooLarge, "UPLOAD_TOO_LARGE", "file is too large (max 20 MB)")
	case errors.Is(err, ErrUnsupported):
		response.Error(w, r, http.StatusUnsupportedMediaType, "UNSUPPORTED_FILE", "upload a photo (JPEG, PNG, WebP, HEIC) or a PDF")
	default:
		response.InternalErr(w, r, err, "Unexpected server error")
	}
}
