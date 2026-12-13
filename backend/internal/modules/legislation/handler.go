package legislation

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/brandkit"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/authctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/module"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/orgctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rbac"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/pkg/apiquery"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/pkg/response"
)

// CodeAlreadyApproved: the office already approved the item.
const CodeAlreadyApproved = "ALREADY_APPROVED"

// Handler serves the office's Mevzuat page and the public post page.
type Handler struct {
	svc    *Service
	brands *brandkit.Service
	files  brandkit.Files
	// frontend is the app URL (the public post page lives under it).
	frontend string
}

// NewHandler builds the handler; svc may be nil (no database), files nil
// (outputs without the logo).
func NewHandler(svc *Service, brands *brandkit.Service, files brandkit.Files, frontend string) *Handler {
	return &Handler{svc: svc, brands: brands, files: files, frontend: strings.TrimRight(frontend, "/")}
}

// Module mounts the routes: every member with settings read sees the
// feed; asking for an AI note and approving is the settings writer's.
type Module struct{ H *Handler }

// Name implements module.Module.
func (Module) Name() string { return "legislation" }

// Routes implements module.Module.
func (m Module) Routes(r *module.Router) {
	h := m.H
	if h == nil {
		h = &Handler{}
	}
	r.Tenant("GET /v1/tenant/legislation", rbac.PermTenantSettingsRead, h.List)
	r.Tenant("POST /v1/tenant/legislation/seen", rbac.PermTenantSettingsRead, h.Seen)
	r.Tenant("POST /v1/tenant/legislation/items/{itemUuid}/summary", rbac.PermTenantSettingsWrite, h.Summary)
	r.Tenant("POST /v1/tenant/legislation/items/{itemUuid}/approve", rbac.PermTenantSettingsWrite, h.Approve)
	r.Tenant("GET /v1/tenant/legislation/posts", rbac.PermTenantSettingsRead, h.ListPosts)
	r.Tenant("GET /v1/tenant/legislation/posts/{postUuid}", rbac.PermTenantSettingsRead, h.GetPost)
	r.Tenant("PATCH /v1/tenant/legislation/posts/{postUuid}", rbac.PermTenantSettingsWrite, h.UpdatePost)
	r.Tenant("GET /v1/tenant/legislation/posts/{postUuid}/pdf", rbac.PermTenantSettingsRead, h.PostPDF)
	r.Tenant("POST /v1/tenant/legislation/shares", rbac.PermTenantSettingsRead, h.Share)
	r.Public("GET /v1/public/legislation/{slug}", h.PublicList)
	r.Public("GET /v1/public/legislation/{slug}/{postUuid}", h.PublicPost)
}

var errNoService = errors.New("legislation: no database")

func actor(r *http.Request) int64 {
	if p, ok := authctx.PrincipalFrom(r.Context()); ok {
		return p.UserInternal
	}
	return 0
}

func (h *Handler) ready(w http.ResponseWriter, r *http.Request) bool {
	if h.svc == nil {
		h.fail(w, r, errNoService)
		return false
	}
	return true
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrNotFound), errors.Is(err, brandkit.ErrNotFound):
		response.NotFound(w, r, "Mevzuat kaydı bulunamadı.")
	case errors.Is(err, errNoService):
		response.InternalErr(w, r, err, "Mevzuat şu an kullanılamıyor.")
	case errors.Is(err, ErrAlreadyApproved):
		response.Conflict(w, r, CodeAlreadyApproved, "Bu düzenleme zaten onaylandı.")
	case errors.Is(err, ErrInvalid):
		msg := err.Error()
		if i := strings.Index(msg, ": "); i >= 0 {
			msg = msg[i+2:]
		}
		// Hata metinleri noktasız (Go kuralı); kullanıcıya cümle olarak.
		response.BadRequest(w, r, response.CodeValidationError, msg+".")
	default:
		response.InternalErr(w, r, err, "Mevzuat isteği işlenemedi.")
	}
}

func itemID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue("itemUuid"))
	if err != nil {
		response.NotFound(w, r, "Mevzuat kaydı bulunamadı.")
		return uuid.Nil, false
	}
	return id, true
}

// pageArgs reads ?limit (default apiquery.DefaultLimit, capped) and
// ?offset; a bad value answers 400.
func pageArgs(w http.ResponseWriter, r *http.Request) (limit, offset int32, ok bool) {
	q := r.URL.Query()
	limit = apiquery.DefaultLimit
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			response.BadRequest(w, r, response.CodeValidationError, "limit must be a positive number")
			return 0, 0, false
		}
		limit = int32(min(n, int(apiquery.MaxLimit))) //nolint:gosec // bounded above
	}
	if v := q.Get("offset"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 || n > 1_000_000 {
			response.BadRequest(w, r, response.CodeValidationError, "offset must be between 0 and 1000000")
			return 0, 0, false
		}
		offset = int32(n) //nolint:gosec // bounded above
	}
	return limit, offset, true
}

// maxSearch caps the search text (runes).
const maxSearch = 100

// filterFromQuery reads the feed's filter (without limit and offset); msg
// is the validation error.
func filterFromQuery(q url.Values) (f ListFilter, msg string) {
	f.Limit = apiquery.DefaultLimit
	switch q.Get("filter") {
	case "", "relevant":
		f.RelevantOnly = true
	case "all":
	default:
		return f, "filter must be relevant or all"
	}
	f.Search = clip(strings.TrimSpace(q.Get("q")), maxSearch)
	if c := q.Get("category"); c != "" {
		if _, ok := Categories[c]; !ok {
			return f, "unknown category"
		}
		f.Category = c
	}
	f.Status = q.Get("status")
	if !Statuses[f.Status] {
		return f, "status must be new, pending, approved or published"
	}
	for _, d := range []struct {
		key string
		to  *time.Time
	}{{"from", &f.From}, {"to", &f.To}} {
		if v := q.Get(d.key); v != "" {
			t, err := time.Parse("2006-01-02", v)
			if err != nil {
				return f, d.key + " must be YYYY-MM-DD"
			}
			*d.to = t
		}
	}
	if !f.From.IsZero() && !f.To.IsZero() && f.To.Before(f.From) {
		return f, "to must not be before from"
	}
	return f, ""
}

// List: GET /v1/tenant/legislation?filter=relevant|all&q&category&status&from&to&limit&offset.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	f, msg := filterFromQuery(r.URL.Query())
	if msg != "" {
		response.BadRequest(w, r, response.CodeValidationError, msg)
		return
	}
	var ok bool
	if f.Limit, f.Offset, ok = pageArgs(w, r); !ok {
		return
	}
	page, err := h.svc.List(r.Context(), orgctx.Must(r.Context()), actor(r), f)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, page)
}

// Seen: POST /v1/tenant/legislation/seen (the user opened the page).
func (h *Handler) Seen(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	if err := h.svc.MarkSeen(r.Context(), orgctx.Must(r.Context()), actor(r)); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Summary: POST /v1/tenant/legislation/items/{itemUuid}/summary.
func (h *Handler) Summary(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	id, ok := itemID(w, r)
	if !ok {
		return
	}
	res, err := h.svc.Summary(r.Context(), orgctx.Must(r.Context()), actor(r), id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, res)
}

// Approve: POST /v1/tenant/legislation/items/{itemUuid}/approve.
func (h *Handler) Approve(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	id, ok := itemID(w, r)
	if !ok {
		return
	}
	var in PostInput
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		response.BadRequest(w, r, response.CodeValidationError, "Invalid request body")
		return
	}
	post, err := h.svc.Approve(r.Context(), orgctx.Must(r.Context()), actor(r), id, in)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusCreated, post)
}
