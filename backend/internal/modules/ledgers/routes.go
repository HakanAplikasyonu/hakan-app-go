package ledgers

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/middleware"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/ledgers/parse"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/authctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/module"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/orgctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rbac"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/pkg/response"
)

// PathParam is the file path parameter.
const PathParam = "ledgerUuid"

// Handler serves the Defterler routes.
type Handler struct{ svc *Service }

// NewHandler builds the handler.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// Module mounts the routes. Scope runs requests in one row level security
// transaction (rls.Middleware).
type Module struct {
	H           *Handler
	Engagements engagementctx.Resolver
	Scope       func(http.Handler) http.Handler
}

// Name implements module.Module.
func (Module) Name() string { return "ledgers" }

// Routes implements module.Module. The books are taxpayer documents:
// reading needs tenant.documents.read, uploading, deleting and the Defter
// dönemi setting tenant.documents.write.
func (m Module) Routes(r *module.Router) {
	h := m.H
	if h == nil {
		h = &Handler{}
	}
	// Ofis geneli e-Defter sayfası (#1167): okuma belge okuma izniyle
	// (read_all yoksa atanan mükellefler); süre uzatması ofis ayarı.
	r.Tenant("GET /v1/tenant/e-defter", rbac.PermTenantDocumentsRead, h.Office)
	r.Tenant("PUT /v1/tenant/e-defter/deadlines/{period}", rbac.PermTenantSettingsWrite, h.PutDeadline)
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
	read, write := rbac.PermTenantDocumentsRead, rbac.PermTenantDocumentsWrite
	base := "/v1/tenant/engagements/{" + engagementctx.PathParam + "}/ledgers"
	one := base + "/{" + PathParam + "}"
	r.Tenant("GET "+base, read, h.List, eng...)
	r.Tenant("POST "+base, write, h.Upload, eng...)
	r.Tenant("PUT "+base+"/settings", write, h.PutSettings, eng...)
	r.Tenant("GET "+base+"/e-defter", read, h.EDefter, eng...)
	r.Tenant("POST "+base+"/e-defter/import", write, h.Import, eng...)
	r.Tenant("GET "+base+"/e-defter/archive", read, h.Archive, eng...)
	r.Tenant("GET "+one, read, h.Get, eng...)
	r.Tenant("GET "+one+"/file", read, h.File, eng...)
	r.Tenant("DELETE "+one, write, h.Delete, eng...)
}

func subject(r *http.Request) Subject {
	e := engagementctx.Must(r.Context())
	return Subject{OrganizationID: e.OrganizationID, EngagementID: e.ID, TaxpayerID: e.TaxpayerID, StartedAt: e.StartedAt}
}

func userID(r *http.Request) int64 {
	if p, ok := authctx.PrincipalFrom(r.Context()); ok {
		return p.UserInternal
	}
	return 0
}

func fileID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue(PathParam))
	if err != nil {
		response.BadRequest(w, r, response.CodeValidationError, "ledgerUuid is invalid")
		return uuid.Nil, false
	}
	return id, true
}

// List: GET .../ledgers.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.List(r.Context(), subject(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, out)
}

// Upload: POST .../ledgers (multipart: file, period, kind).
func (h *Handler) Upload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, parse.MaxBytes+(1<<20))
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		response.BadRequest(w, r, response.CodeValidationError, "file must be an Excel, CSV, XML or ZIP file up to 20 MB")
		return
	}
	file, hdr, err := r.FormFile("file")
	if err != nil {
		response.BadRequest(w, r, response.CodeValidationError, "file is required")
		return
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(io.LimitReader(file, parse.MaxBytes+1))
	if err != nil {
		response.BadRequest(w, r, response.CodeValidationError, "file could not be read")
		return
	}
	out, err := h.svc.Upload(r.Context(), subject(r), UploadInput{
		FileName: hdr.Filename, Data: data, Period: strings.TrimSpace(r.FormValue("period")),
		Kind: strings.TrimSpace(r.FormValue("kind")), UserID: userID(r),
	})
	if err != nil {
		writeError(w, r, err)
		return
	}
	status := http.StatusCreated
	if out.Replayed {
		status = http.StatusOK
	}
	response.JSON(w, r, status, out)
}

// PutSettings: PUT .../ledgers/settings.
func (h *Handler) PutSettings(w http.ResponseWriter, r *http.Request) {
	var in Settings
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		response.BadRequest(w, r, response.CodeValidationError, "Invalid request body")
		return
	}
	out, err := h.svc.SaveSettings(r.Context(), subject(r), in, userID(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, out)
}

// Get: GET .../ledgers/{ledgerUuid}.
func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	id, ok := fileID(w, r)
	if !ok {
		return
	}
	out, err := h.svc.Get(r.Context(), subject(r), id)
	if err != nil {
		writeError(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, out)
}

// File: GET .../ledgers/{ledgerUuid}/file (download).
func (h *Handler) File(w http.ResponseWriter, r *http.Request) {
	id, ok := fileID(w, r)
	if !ok {
		return
	}
	rc, it, err := h.svc.File(r.Context(), subject(r), id)
	if err != nil {
		writeError(w, r, err)
		return
	}
	defer func() { _ = rc.Close() }()
	safe := strings.Map(func(c rune) rune {
		if c < 0x20 || c == 0x7f || c == '"' || c == '\\' || c > 0x7e {
			return '_'
		}
		return c
	}, it.FileName)
	w.Header().Set("Content-Type", it.ContentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, safe))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, rc)
}

// Delete: DELETE .../ledgers/{ledgerUuid}.
func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	id, ok := fileID(w, r)
	if !ok {
		return
	}
	if err := h.svc.Delete(r.Context(), subject(r), id); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// yearParam reads ?year= (empty: 0, the service picks the last completed
// month's year).
func yearParam(w http.ResponseWriter, r *http.Request) (int, bool) {
	v := strings.TrimSpace(r.URL.Query().Get("year"))
	if v == "" {
		return 0, true
	}
	y, err := strconv.Atoi(v)
	if err != nil || !ValidYear(y) {
		response.BadRequest(w, r, response.CodeValidationError, "year is invalid")
		return 0, false
	}
	return y, true
}

// EDefter: GET .../ledgers/e-defter?year= (the taxpayer's e-defter grid).
func (h *Handler) EDefter(w http.ResponseWriter, r *http.Request) {
	y, ok := yearParam(w, r)
	if !ok {
		return
	}
	out, err := h.svc.EDefter(r.Context(), subject(r), y)
	if err != nil {
		writeError(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, out)
}

// Import: POST .../ledgers/e-defter/import (multipart: files, period).
func (h *Handler) Import(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, MaxImportBytes+(1<<20))
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		response.BadRequest(w, r, response.CodeValidationError, "files must be ZIP, XML or PDF files up to 100 MB in all")
		return
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }()
	var files []NamedFile
	for _, fh := range r.MultipartForm.File["files"] {
		f, err := fh.Open()
		if err != nil {
			response.BadRequest(w, r, response.CodeValidationError, "file could not be read")
			return
		}
		data, err := io.ReadAll(io.LimitReader(f, MaxImportBytes+1))
		_ = f.Close()
		if err != nil || len(data) > MaxImportBytes {
			response.BadRequest(w, r, response.CodeValidationError, "file could not be read")
			return
		}
		if len(data) > 0 {
			files = append(files, NamedFile{Name: fh.Filename, Data: data})
		}
	}
	out, err := h.svc.Import(r.Context(), subject(r), ImportInput{
		Files: files, Period: strings.TrimSpace(r.FormValue("period")), UserID: userID(r),
	})
	if err != nil {
		writeError(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, out)
}

// Archive: GET .../ledgers/e-defter/archive?year= (the year's e-defter
// files as one ZIP).
func (h *Handler) Archive(w http.ResponseWriter, r *http.Request) {
	y, ok := yearParam(w, r)
	if !ok {
		return
	}
	if y == 0 {
		response.BadRequest(w, r, response.CodeValidationError, "year is required")
		return
	}
	files, err := h.svc.Archive(r.Context(), subject(r), y)
	if err != nil {
		writeError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="e-defter-%d.zip"`, y))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	if err := h.svc.WriteArchive(r.Context(), w, files); err != nil {
		h.svc.log.WarnContext(r.Context(), "ledgers: archive", "error", err)
	}
}

// Office: GET /v1/tenant/e-defter?year=&only_incomplete=. Without
// tenant.engagements.read_all only assigned engagements are listed.
func (h *Handler) Office(w http.ResponseWriter, r *http.Request) {
	y, ok := yearParam(w, r)
	if !ok {
		return
	}
	s := orgctx.Must(r.Context())
	only := r.URL.Query().Get("only_incomplete")
	out, err := h.svc.OfficeEDefter(r.Context(), OfficeFilter{
		OrganizationID: s.ID, AllEngagements: s.Has(rbac.PermTenantEngagementsReadAll), UserID: userID(r),
		Year: y, OnlyIncomplete: only == "true" || only == "1",
	})
	if err != nil {
		writeError(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, out)
}

// DeadlineInput is the body of PUT /v1/tenant/e-defter/deadlines/{period}:
// due_date null (or empty) clears the office's day.
type DeadlineInput struct {
	DueDate *string `json:"due_date"`
	Note    string  `json:"note"`
}

// PutDeadline: PUT /v1/tenant/e-defter/deadlines/{period}.
func (h *Handler) PutDeadline(w http.ResponseWriter, r *http.Request) {
	var in DeadlineInput
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		response.BadRequest(w, r, response.CodeValidationError, "Invalid request body")
		return
	}
	due := ""
	if in.DueDate != nil {
		due = strings.TrimSpace(*in.DueDate)
	}
	s := orgctx.Must(r.Context())
	out, err := h.svc.SetDeadline(r.Context(), s.ID, r.PathValue("period"), due, in.Note, userID(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	if out == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	response.JSON(w, r, http.StatusOK, out)
}

func writeError(w http.ResponseWriter, r *http.Request, err error) {
	response.RecordFailure(w, err)
	switch {
	case errors.Is(err, ErrNotFound):
		response.NotFound(w, r, "Ledger file not found")
	case errors.Is(err, ErrInvalid):
		response.BadRequest(w, r, response.CodeValidationError, err.Error())
	case errors.Is(err, ErrUnsupported):
		response.BadRequest(w, r, response.CodeValidationError, "file must be an Excel (xlsx, xls), CSV, XML, PDF or ZIP file")
	case errors.Is(err, ErrStorageMissing):
		response.Error(w, r, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "file storage is not configured")
	default:
		response.InternalErr(w, r, err, "Unexpected server error")
	}
}
