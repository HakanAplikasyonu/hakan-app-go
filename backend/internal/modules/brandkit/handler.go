package brandkit

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/authctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/ioengine"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/module"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/orgctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rbac"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/storage"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/pkg/response"
)

// Files stores the logos.
type Files interface {
	Upload(ctx context.Context, file storage.File, path string) error
	Download(ctx context.Context, path string) (io.ReadCloser, int64, error)
	Delete(ctx context.Context, path string) error
}

// maxLogoRead caps a logo read for drawing (uploads are at most 2 MiB).
const maxLogoRead = 3 << 20

// LogoBytes reads a stored logo ("" or a failure: nil, the outputs draw
// the initials instead).
func LogoBytes(ctx context.Context, files Files, key string) []byte {
	if files == nil || key == "" {
		return nil
	}
	rc, _, err := files.Download(ctx, key)
	if err != nil {
		return nil
	}
	defer func() { _ = rc.Close() }()
	b, err := io.ReadAll(io.LimitReader(rc, maxLogoRead))
	if err != nil {
		return nil
	}
	return b
}

// Handler serves Kurumsal kimlik and the public brand.
type Handler struct {
	svc   *Service
	files Files
}

// NewHandler builds the handler; files may be nil (no logo upload).
func NewHandler(svc *Service, files Files) *Handler { return &Handler{svc: svc, files: files} }

// Module mounts the routes: every member with settings read sees the kit
// and downloads the letterhead; changing it is the settings writer's. The
// brand and the logos are public (the office's public pages use them).
type Module struct{ H *Handler }

// Name implements module.Module.
func (Module) Name() string { return "brandkit" }

// Routes implements module.Module.
func (m Module) Routes(r *module.Router) {
	h := m.H
	if h == nil {
		h = &Handler{}
	}
	r.Tenant("GET /v1/tenant/brand-kit", rbac.PermTenantSettingsRead, h.Get)
	r.Tenant("PUT /v1/tenant/brand-kit", rbac.PermTenantSettingsWrite, h.Save)
	r.Tenant("PUT /v1/tenant/brand-kit/logo", rbac.PermTenantSettingsWrite, h.UploadLogo)
	r.Tenant("DELETE /v1/tenant/brand-kit/logo", rbac.PermTenantSettingsWrite, h.DeleteLogo)
	r.Tenant("GET /v1/tenant/brand-kit/letterhead", rbac.PermTenantSettingsRead, h.Letterhead)
	r.Public("GET /v1/public/brand/{slug}", h.Public)
	r.Public("GET /v1/public/brand/{slug}/logo", h.PublicLogo)
}

var errNoService = errors.New("brandkit: no database")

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
	case errors.Is(err, ErrNotFound):
		response.NotFound(w, r, "Bulunamadı.")
	case errors.Is(err, ErrInvalid):
		msg := err.Error()
		if i := strings.Index(msg, ": "); i >= 0 {
			msg = msg[i+2:]
		}
		response.BadRequest(w, r, response.CodeValidationError, msg)
	default:
		response.InternalErr(w, r, err, "Kurumsal kimlik isteği işlenemedi.")
	}
}

// Get: GET /v1/tenant/brand-kit.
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

// Save: PUT /v1/tenant/brand-kit.
func (h *Handler) Save(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	var in Kit
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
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

func variantOf(r *http.Request) (string, bool) {
	v := r.URL.Query().Get("variant")
	if v == "" {
		v = r.FormValue("variant")
	}
	if v == "" {
		v = VariantLight
	}
	return v, ValidVariant(v)
}

// UploadLogo: PUT /v1/tenant/brand-kit/logo (multipart: logo, variant
// light|dark; png, jpeg or webp up to 2 MiB, sniffed: no SVG or HTML).
func (h *Handler) UploadLogo(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	if h.files == nil {
		response.InternalErr(w, r, errors.New("brandkit: no storage"), "Logo yüklenemedi.")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, (3<<20)+(1<<20))
	if err := r.ParseMultipartForm(3 << 20); err != nil {
		response.BadRequest(w, r, response.CodeValidationError, "Geçersiz dosya.")
		return
	}
	variant, ok := variantOf(r)
	if !ok {
		response.BadRequest(w, r, response.CodeValidationError, "Logo türü light ya da dark olmalı.")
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
	// Read it whole (at most 2 MiB) and check the canvas: a small file can
	// declare a huge one, and every PDF and image draws the logo.
	data, err := io.ReadAll(io.LimitReader(io.MultiReader(bytes.NewReader(head[:n]), file), storage.MaxLogoBytes+1))
	if err != nil || len(data) > storage.MaxLogoBytes {
		response.BadRequest(w, r, response.CodeValidationError, "Logo en fazla 2 MB olabilir.")
		return
	}
	if cfg, _, err := image.DecodeConfig(bytes.NewReader(data)); err != nil ||
		cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > ioengine.LogoMaxSide || cfg.Height > ioengine.LogoMaxSide {
		response.BadRequest(w, r, response.CodeValidationError, "Logo okunamadı ya da çok büyük (en çok 4096 × 4096 piksel).")
		return
	}
	ext, _ := storage.LogoExtForMIME(mime)
	org := orgctx.Must(r.Context())
	cur, err := h.svc.Get(r.Context(), org)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	old := cur.LogoKey(variant)
	key := LogoObjectKey(org.UUID, variant, ext)
	if err := h.files.Upload(r.Context(), storage.File{Body: bytes.NewReader(data), Size: int64(len(data)), ContentType: mime,
		Filename: "brand-logo-" + variant + "." + ext}, key); err != nil {
		response.InternalErr(w, r, err, "Logo yüklenemedi.")
		return
	}
	v, err := h.svc.SetLogo(r.Context(), org, variant, key)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if old != "" && old != key {
		_ = h.files.Delete(r.Context(), old)
	}
	response.JSON(w, r, http.StatusOK, v)
}

// DeleteLogo: DELETE /v1/tenant/brand-kit/logo?variant=light|dark.
func (h *Handler) DeleteLogo(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	variant, ok := variantOf(r)
	if !ok {
		response.BadRequest(w, r, response.CodeValidationError, "Logo türü light ya da dark olmalı.")
		return
	}
	org := orgctx.Must(r.Context())
	cur, err := h.svc.Get(r.Context(), org)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	old := cur.LogoKey(variant)
	v, err := h.svc.SetLogo(r.Context(), org, variant, "")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if old != "" && h.files != nil {
		_ = h.files.Delete(r.Context(), old)
	}
	response.JSON(w, r, http.StatusOK, v)
}

// Letterhead: GET /v1/tenant/brand-kit/letterhead (the empty A4
// letterhead, PDF).
func (h *Handler) Letterhead(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	v, err := h.svc.Get(r.Context(), orgctx.Must(r.Context()))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	pdf, err := BlankLetterhead(v.Brand, LogoBytes(r.Context(), h.files, v.AnyLogoKey()))
	if err != nil {
		response.InternalErr(w, r, err, "Antetli kağıt hazırlanamadı.")
		return
	}
	WritePDF(w, "antetli-kagit.pdf", pdf)
}

// WritePDF sends a PDF download.
func WritePDF(w http.ResponseWriter, name string, pdf []byte) {
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"; filename*=UTF-8''%s`, name, url.PathEscape(name)))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(pdf)
}

// Public: GET /v1/public/brand/{slug} (an active office's brand).
func (h *Handler) Public(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	slug := strings.ToLower(r.PathValue("slug"))
	if !SlugOK(slug) {
		response.NotFound(w, r, "Bulunamadı.")
		return
	}
	b, err := h.svc.Public(r.Context(), slug)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=60")
	response.JSON(w, r, http.StatusOK, b)
}

// PublicLogo: GET /v1/public/brand/{slug}/logo?variant=light|dark.
func (h *Handler) PublicLogo(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	slug := strings.ToLower(r.PathValue("slug"))
	variant, ok := variantOf(r)
	if !SlugOK(slug) || !ok || h.files == nil {
		response.NotFound(w, r, "Logo bulunamadı.")
		return
	}
	b, err := h.svc.Public(r.Context(), slug)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	key := b.LogoKey(variant)
	if key == "" {
		response.NotFound(w, r, "Logo bulunamadı.")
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

// SlugOK: an office slug shape (lowercase letters, digits, hyphens).
func SlugOK(s string) bool {
	if s == "" || len(s) > 100 {
		return false
	}
	for _, c := range s {
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' {
			return false
		}
	}
	return true
}
