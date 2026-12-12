package legislation

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/brandkit"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/orgctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/pkg/response"
)

func postID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue("postUuid"))
	if err != nil {
		response.NotFound(w, r, "Paylaşım bulunamadı.")
		return uuid.Nil, false
	}
	return id, true
}

// ListPosts: GET /v1/tenant/legislation/posts (Yayınlananlar).
func (h *Handler) ListPosts(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	limit, offset, ok := pageArgs(w, r)
	if !ok {
		return
	}
	page, err := h.svc.Posts(r.Context(), orgctx.Must(r.Context()), limit, offset)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, page)
}

// UpdatePost: PATCH /v1/tenant/legislation/posts/{postUuid}.
func (h *Handler) UpdatePost(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	id, ok := postID(w, r)
	if !ok {
		return
	}
	var in PostUpdate
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		response.BadRequest(w, r, response.CodeValidationError, "Invalid request body")
		return
	}
	p, err := h.svc.UpdatePost(r.Context(), orgctx.Must(r.Context()), actor(r), id, in)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, p)
}

// GetPost: GET /v1/tenant/legislation/posts/{postUuid}.
func (h *Handler) GetPost(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	id, ok := postID(w, r)
	if !ok {
		return
	}
	p, err := h.svc.Post(r.Context(), orgctx.Must(r.Context()), id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, p)
}

// PostPDF: GET /v1/tenant/legislation/posts/{postUuid}/pdf (the post on
// the office's letterhead).
func (h *Handler) PostPDF(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	if h.brands == nil {
		h.fail(w, r, errNoService)
		return
	}
	id, ok := postID(w, r)
	if !ok {
		return
	}
	org := orgctx.Must(r.Context())
	p, err := h.svc.Post(r.Context(), org, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	v, err := h.brands.Get(r.Context(), org)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	public := ""
	if p.Status == "published" && h.frontend != "" {
		public = h.frontend + PublicPath(org.Slug, p.UUID)
	}
	pdf, err := PostPDF(v.Brand, brandkit.LogoBytes(r.Context(), h.files, v.AnyLogoKey()), p, public)
	if err != nil {
		response.InternalErr(w, r, err, "PDF hazırlanamadı.")
		return
	}
	brandkit.WritePDF(w, "mevzuat-"+p.Item.IssueDate+".pdf", pdf)
}

// PublicPath is the post's public page under the app.
func PublicPath(slug string, id uuid.UUID) string {
	return "/mevzuat/" + slug + "/" + id.String()
}

// ShareInput counts a share.
type ShareInput struct {
	Posts   []uuid.UUID `json:"posts"`
	Channel string      `json:"channel"`
}

// Share: POST /v1/tenant/legislation/shares.
func (h *Handler) Share(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	var in ShareInput
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		response.BadRequest(w, r, response.CodeValidationError, "Invalid request body")
		return
	}
	n, err := h.svc.CountShare(r.Context(), orgctx.Must(r.Context()), in.Posts, in.Channel)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, map[string]int{"counted": n})
}

// PublicPostView is the public page's data: the post and the office's
// brand.
type PublicPostView struct {
	Post  PublicPost     `json:"post"`
	Brand brandkit.Brand `json:"brand"`
}

// PublicPost: GET /v1/public/legislation/{slug}/{postUuid}.
func (h *Handler) PublicPost(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	if h.brands == nil {
		h.fail(w, r, errNoService)
		return
	}
	slug := strings.ToLower(r.PathValue("slug"))
	id, err := uuid.Parse(r.PathValue("postUuid"))
	if err != nil || !brandkit.SlugOK(slug) {
		response.NotFound(w, r, "Paylaşım bulunamadı.")
		return
	}
	p, err := h.svc.Public(r.Context(), slug, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	b, err := h.brands.Public(r.Context(), slug)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	response.JSON(w, r, http.StatusOK, PublicPostView{Post: p, Brand: b})
}
