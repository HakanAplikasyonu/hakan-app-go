package officesite

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/authctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/orgctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/ratelimit"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/storage"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/pkg/response"
)

// Files stores the site logo.
type Files interface {
	Upload(ctx context.Context, file storage.File, path string) error
	Download(ctx context.Context, path string) (io.ReadCloser, int64, error)
	Delete(ctx context.Context, path string) error
}

// Handler serves Ayarlar → Web sitesi and the public site.
type Handler struct {
	svc   *Service
	files Files
	// limiter caps the public application form; nil: no limit.
	limiter *ratelimit.Limiter
}

// NewHandler builds the handler; files may be nil (no logo upload).
func NewHandler(svc *Service, files Files) *Handler { return &Handler{svc: svc, files: files} }

var errNoService = errors.New("officesite: no database")

// CodeSubdomainTaken: another office uses the subdomain.
const CodeSubdomainTaken = "SUBDOMAIN_TAKEN"

func actor(r *http.Request) int64 {
	if p, ok := authctx.PrincipalFrom(r.Context()); ok {
		return p.UserInternal
	}
	return 0
}

// ready: the handler has its service (a server built without a database
// mounts the routes but cannot serve them).
func (h *Handler) ready(w http.ResponseWriter, r *http.Request) bool {
	if h.svc == nil {
		h.fail(w, r, errNoService)
		return false
	}
	return true
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, errNoService):
		response.InternalErr(w, r, err, "Web sitesi şu an kullanılamıyor.")
	case errors.Is(err, ErrNotFound):
		response.NotFound(w, r, "Site bulunamadı.")
	case errors.Is(err, ErrSubdomainTaken):
		response.Conflict(w, r, CodeSubdomainTaken, "Bu alt alan adını başka bir ofis kullanıyor.")
	case errors.Is(err, ErrNotSaved):
		response.Conflict(w, r, response.CodeConflict, "Önce taslağı kaydedin.")
	case errors.Is(err, ErrInvalid):
		msg := err.Error()
		if i := strings.Index(msg, ": "); i >= 0 {
			msg = msg[i+2:]
		}
		response.BadRequest(w, r, response.CodeValidationError, msg)
	default:
		response.InternalErr(w, r, err, "Web sitesi isteği işlenemedi.")
	}
}

// Get: GET /v1/tenant/site.
func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	v, err := h.svc.Get(r.Context(), orgctx.Must(r.Context()))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, v)
}

// Save: PUT /v1/tenant/site (the draft).
func (h *Handler) Save(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	var in SaveInput
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		response.BadRequest(w, r, response.CodeValidationError, "Invalid request body")
		return
	}
	v, err := h.svc.Save(r.Context(), orgctx.Must(r.Context()), actor(r), in)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, v)
}

// Publish: POST /v1/tenant/site/publish.
func (h *Handler) Publish(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	v, err := h.svc.Publish(r.Context(), orgctx.Must(r.Context()), actor(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, v)
}

// Unpublish: DELETE /v1/tenant/site/publish.
func (h *Handler) Unpublish(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	v, err := h.svc.Unpublish(r.Context(), orgctx.Must(r.Context()))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, v)
}

// UploadLogo: PUT /v1/tenant/site/logo (multipart, field "logo"; png, jpeg
// or webp up to 2 MiB, sniffed: no SVG or HTML).
func (h *Handler) UploadLogo(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	if h.files == nil {
		response.InternalErr(w, r, errors.New("officesite: no storage"), "Logo yüklenemedi.")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, (3<<20)+(1<<20))
	if err := r.ParseMultipartForm(3 << 20); err != nil {
		response.BadRequest(w, r, response.CodeValidationError, "Geçersiz dosya.")
		return
	}
	file, header, err := r.FormFile("logo")
	if err != nil {
		response.BadRequest(w, r, response.CodeValidationError, "Logo dosyası gerekli.")
		return
	}
	defer func() { _ = file.Close() }()
	head := make([]byte, 512)
	n, _ := io.ReadFull(file, head)
	mime, err := storage.DetectLogoMIME(header.Header.Get("Content-Type"), head[:n])
	if err != nil {
		response.BadRequest(w, r, response.CodeValidationError, "Logo PNG, JPEG ya da WEBP olmalı.")
		return
	}
	if err := storage.ValidateLogoSize(header.Size); err != nil {
		response.BadRequest(w, r, response.CodeValidationError, "Logo en fazla 2 MB olabilir.")
		return
	}
	ext, _ := storage.LogoExtForMIME(mime)
	org := orgctx.Must(r.Context())
	old, err := h.svc.LogoKey(r.Context(), org)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	key := storage.SiteLogoObjectKey(org.UUID, ext)
	body := io.MultiReader(strings.NewReader(string(head[:n])), file)
	if err := h.files.Upload(r.Context(), storage.File{Body: body, Size: header.Size, ContentType: mime, Filename: "site-logo." + ext}, key); err != nil {
		response.InternalErr(w, r, err, "Logo yüklenemedi.")
		return
	}
	v, err := h.svc.SetLogo(r.Context(), org, key)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if old != "" && old != key {
		_ = h.files.Delete(r.Context(), old)
	}
	response.JSON(w, r, http.StatusOK, v)
}

// DeleteLogo: DELETE /v1/tenant/site/logo.
func (h *Handler) DeleteLogo(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	org := orgctx.Must(r.Context())
	old, err := h.svc.LogoKey(r.Context(), org)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	v, err := h.svc.SetLogo(r.Context(), org, "")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if old != "" && h.files != nil {
		_ = h.files.Delete(r.Context(), old)
	}
	response.JSON(w, r, http.StatusOK, v)
}

// Public: GET /v1/public/sites/{subdomain} (the live site, anonymous).
func (h *Handler) Public(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	sub := strings.ToLower(r.PathValue("subdomain"))
	if CheckSubdomain(sub) != nil {
		response.NotFound(w, r, "Site bulunamadı.")
		return
	}
	v, err := h.svc.Published(r.Context(), sub)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=60")
	response.JSON(w, r, http.StatusOK, v)
}

// PublicLogo: GET /v1/public/sites/{subdomain}/logo.
func (h *Handler) PublicLogo(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	sub := strings.ToLower(r.PathValue("subdomain"))
	if CheckSubdomain(sub) != nil || h.files == nil {
		response.NotFound(w, r, "Logo bulunamadı.")
		return
	}
	key, err := h.svc.PublicLogo(r.Context(), sub)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	rc, _, err := h.files.Download(r.Context(), key)
	if err != nil {
		response.NotFound(w, r, "Logo bulunamadı.")
		return
	}
	defer func() { _ = rc.Close() }()
	w.Header().Set("Content-Type", storage.MIMEFromLogoKey(key))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = io.Copy(w, rc)
}
