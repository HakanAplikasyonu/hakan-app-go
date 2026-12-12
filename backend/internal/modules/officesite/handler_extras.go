package officesite

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/clientip"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/orgctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/ratelimit"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/storage"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/pkg/apiquery"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/pkg/response"
)

// MaxImageBytes caps a site image (banner photos are larger than logos).
const MaxImageBytes = 5 << 20

// Application form limits: per visitor address and per site.
const (
	applyPerIP   = 5
	applyPerSite = 60
	applyWindow  = time.Hour
)

// WithLimiter sets the limiter for the public application form.
func (h *Handler) WithLimiter(l *ratelimit.Limiter) *Handler {
	h.limiter = l
	return h
}

// UploadImage: POST /v1/tenant/site/images (multipart field image: PNG,
// JPEG or WEBP up to 5 MiB, sniffed).
func (h *Handler) UploadImage(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	if h.files == nil {
		response.InternalErr(w, r, errors.New("officesite: no storage"), "Görsel yüklenemedi.")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, MaxImageBytes+(1<<20))
	if err := r.ParseMultipartForm(MaxImageBytes); err != nil {
		response.BadRequest(w, r, response.CodeValidationError, "Görsel en fazla 5 MB olabilir.")
		return
	}
	file, header, err := r.FormFile("image")
	if err != nil {
		response.BadRequest(w, r, response.CodeValidationError, "Görsel dosyası gerekli.")
		return
	}
	defer func() { _ = file.Close() }()
	head := make([]byte, 512)
	n, _ := io.ReadFull(file, head)
	mime, err := storage.DetectLogoMIME(header.Header.Get("Content-Type"), head[:n])
	if err != nil {
		response.BadRequest(w, r, response.CodeValidationError, "Görsel PNG, JPEG ya da WEBP olmalı.")
		return
	}
	if header.Size <= 0 || header.Size > MaxImageBytes {
		response.BadRequest(w, r, response.CodeValidationError, "Görsel en fazla 5 MB olabilir.")
		return
	}
	ext, _ := storage.LogoExtForMIME(mime)
	org := orgctx.Must(r.Context())
	key := ImageObjectKey(org.UUID, uuid.New(), ext)
	body := io.MultiReader(strings.NewReader(string(head[:n])), file)
	if err := h.files.Upload(r.Context(), storage.File{Body: body, Size: header.Size, ContentType: mime,
		Filename: "site-image." + ext}, key); err != nil {
		response.InternalErr(w, r, err, "Görsel yüklenemedi.")
		return
	}
	img, err := h.svc.AddImage(r.Context(), org, actor(r), key, mime, header.Size)
	if err != nil {
		_ = h.files.Delete(r.Context(), key)
		h.fail(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusCreated, img)
}

func (h *Handler) serveImage(w http.ResponseWriter, r *http.Request, key, mime, cache string) {
	rc, _, err := h.files.Download(r.Context(), key)
	if err != nil {
		response.NotFound(w, r, "Görsel bulunamadı.")
		return
	}
	defer func() { _ = rc.Close() }()
	w.Header().Set("Content-Type", mime)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", cache)
	_, _ = io.Copy(w, rc)
}

// TenantImage: GET /v1/tenant/site/images/{imageUuid} (the panel preview).
func (h *Handler) TenantImage(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	id, err := uuid.Parse(r.PathValue("imageUuid"))
	if err != nil || h.files == nil {
		response.NotFound(w, r, "Görsel bulunamadı.")
		return
	}
	key, mime, err := h.svc.TenantImage(r.Context(), orgctx.Must(r.Context()), id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.serveImage(w, r, key, mime, "private, max-age=3600")
}

// PublicImage: GET /v1/public/sites/{subdomain}/images/{imageUuid}.
func (h *Handler) PublicImage(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	sub := strings.ToLower(r.PathValue("subdomain"))
	id, err := uuid.Parse(r.PathValue("imageUuid"))
	if err != nil || CheckSubdomain(sub) != nil || h.files == nil {
		response.NotFound(w, r, "Görsel bulunamadı.")
		return
	}
	key, mime, err := h.svc.PublicImage(r.Context(), sub, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.serveImage(w, r, key, mime, "public, max-age=86400, immutable")
}

func (h *Handler) allow(w http.ResponseWriter, r *http.Request, action, subject string, limit int) bool {
	if h.limiter == nil || subject == "" {
		return true
	}
	ok, retry := h.limiter.Allow(r.Context(), action, subject, limit, applyWindow)
	if ok {
		return true
	}
	if retry > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(int(retry.Seconds())+1))
	}
	response.TooManyRequests(w, r, "Çok fazla başvuru gönderildi. Lütfen biraz sonra yeniden deneyin.")
	return false
}

// Apply: POST /v1/public/sites/{subdomain}/applications ("Mükellefimiz
// olun"). Limited per visitor address and per site; a filled honeypot is
// answered as accepted and dropped.
func (h *Handler) Apply(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	sub := strings.ToLower(r.PathValue("subdomain"))
	if CheckSubdomain(sub) != nil {
		response.NotFound(w, r, "Site bulunamadı.")
		return
	}
	if !h.allow(w, r, "site_apply_ip", clientip.From(r), applyPerIP) ||
		!h.allow(w, r, "site_apply_site", sub, applyPerSite) {
		return
	}
	var in ApplyInput
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		response.BadRequest(w, r, response.CodeValidationError, "Invalid request body")
		return
	}
	err := h.svc.Apply(r.Context(), sub, in)
	if errors.Is(err, ErrSpam) {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

// Applications: GET /v1/tenant/site/applications (Başvurular).
func (h *Handler) Applications(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	limit, offset := apiquery.DefaultLimit, int32(0)
	q := r.URL.Query()
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			response.BadRequest(w, r, response.CodeValidationError, "limit must be a positive number")
			return
		}
		limit = int32(min(n, int(apiquery.MaxLimit))) //nolint:gosec // bounded above
	}
	if v := q.Get("offset"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 || n > 1_000_000 {
			response.BadRequest(w, r, response.CodeValidationError, "offset must be between 0 and 1000000")
			return
		}
		offset = int32(n) //nolint:gosec // bounded above
	}
	page, err := h.svc.Applications(r.Context(), orgctx.Must(r.Context()), limit, offset)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, page)
}

// ApplicationStatus: PATCH /v1/tenant/site/applications/{applicationUuid}.
func (h *Handler) ApplicationStatus(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	id, err := uuid.Parse(r.PathValue("applicationUuid"))
	if err != nil {
		response.NotFound(w, r, "Başvuru bulunamadı.")
		return
	}
	var in struct {
		Status string `json:"status"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		response.BadRequest(w, r, response.CodeValidationError, "Invalid request body")
		return
	}
	a, err := h.svc.SetApplicationStatus(r.Context(), orgctx.Must(r.Context()), actor(r), id, in.Status)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, a)
}
