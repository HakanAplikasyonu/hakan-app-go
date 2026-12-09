package whatsapp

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
	"time"

	"github.com/google/uuid"

	authusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/auth/usecase"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking/statement"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/doctasks"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/foreigninvoices"
	receiptshandler "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/handler"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/authctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/clientip"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/orgctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/ratelimit"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rbac"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/pkg/apiquery"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/pkg/intconv"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/pkg/response"
)

const (
	rateWindow      = 15 * time.Minute
	pairIPLimit     = 20
	createUserLimit = 20
)

// Handler serves the extension routes.
type Handler struct {
	svc         *Service
	pairings    *Pairings
	limiter     *ratelimit.Limiter
	engagements engagementctx.Resolver
	audit       Auditor
}

// NewHandler builds the handler. limiter may be nil.
func NewHandler(svc *Service, pairings *Pairings, limiter *ratelimit.Limiter) *Handler {
	return &Handler{svc: svc, pairings: pairings, limiter: limiter}
}

// Auditor records an audit event (activity.Recorder).
type Auditor interface {
	Record(ctx context.Context, actorID *int64, action, resource string, resourceUUID *uuid.UUID, payload map[string]any, r *http.Request)
}

// WithEngagements enables moving a capture to another taxpayer: both
// engagements are resolved and checked like RequireEngagement does.
func (h *Handler) WithEngagements(r engagementctx.Resolver) *Handler {
	h.engagements = r
	return h
}

// WithAudit records retries, moves and "handled" marks (#780).
func (h *Handler) WithAudit(a Auditor) *Handler {
	h.audit = a
	return h
}

// Audit actions of the office's capture decisions.
const (
	ActionCaptureRetried = "whatsapp.capture_retried"
	ActionCaptureMoved   = "whatsapp.capture_moved"
	ActionCaptureHandled = "whatsapp.capture_handled"
)

func (h *Handler) record(r *http.Request, action string, id uuid.UUID, payload map[string]any) {
	if h.audit == nil {
		return
	}
	p, ok := authctx.PrincipalFrom(r.Context())
	if !ok {
		return
	}
	actor := p.UserInternal
	h.audit.Record(r.Context(), &actor, action, "whatsapp_capture", &id, payload, r)
}

// CreatePairing: POST /v1/tenant/whatsapp/pairings.
func (h *Handler) CreatePairing(w http.ResponseWriter, r *http.Request) {
	p := authctx.MustPrincipal(r.Context())
	if !h.allow(w, r, "whatsapp_pair_create", p.UserID.String(), createUserLimit) {
		return
	}
	org := orgctx.Must(r.Context())
	out, err := h.pairings.Create(r.Context(), p.UserID, p.ImpersonatorUserID != nil,
		Office{UUID: org.UUID.String(), Slug: org.Slug, Name: org.Name})
	if err != nil {
		writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	response.JSON(w, r, http.StatusCreated, out)
}

// Pair: POST /v1/auth/whatsapp/pair (public; the code is the credential).
func (h *Handler) Pair(w http.ResponseWriter, r *http.Request) {
	ip := clientip.From(r)
	if !h.allow(w, r, "whatsapp_pair_ip", ip, pairIPLimit) {
		return
	}
	var in struct {
		Code       string `json:"code"`
		DeviceName string `json:"device_name"`
	}
	if !decode(w, r, &in) {
		return
	}
	out, err := h.pairings.Redeem(r.Context(), in.Code, in.DeviceName, ip)
	if err != nil {
		writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	response.JSON(w, r, http.StatusOK, out)
}

// LookupChat: GET /v1/tenant/whatsapp/chat-lookup?chat_key=.
func (h *Handler) LookupChat(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.LookupChat(r.Context(), orgctx.Must(r.Context()).ID, r.URL.Query().Get("chat_key"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, out)
}

// ListLinks: GET /v1/tenant/whatsapp/chat-links.
func (h *Handler) ListLinks(w http.ResponseWriter, r *http.Request) {
	limit, offset := page(r)
	items, total, err := h.svc.ListLinks(r.Context(), orgctx.Must(r.Context()).ID, limit, offset)
	if err != nil {
		writeError(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, apiquery.NewPage(items, total, limit, offset))
}

// DeleteLink: DELETE /v1/tenant/whatsapp/chat-links/{linkUuid}.
func (h *Handler) DeleteLink(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "linkUuid")
	if !ok {
		return
	}
	if err := h.svc.DeleteLink(r.Context(), orgctx.Must(r.Context()).ID, id); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// SetLink: PUT /v1/tenant/engagements/{engagementUuid}/whatsapp/chat-link.
func (h *Handler) SetLink(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ChatKey string `json:"chat_key"`
		Label   string `json:"label"`
	}
	if !decode(w, r, &in) {
		return
	}
	sc := engagementctx.Must(r.Context())
	out, err := h.svc.SetLink(r.Context(), sc, userID(r), LinkInput{ChatKey: in.ChatKey, EngagementUUID: sc.UUID, Label: in.Label})
	if err != nil {
		writeError(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, out)
}

// Capture: POST /v1/tenant/engagements/{engagementUuid}/whatsapp/captures
// (multipart: file, target, chat_key, task_uuid, cash_box_uuid).
func (h *Handler) Capture(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, MaxFileBytes+1<<20)
	if err := r.ParseMultipartForm(4 << 20); err != nil {
		response.Error(w, r, http.StatusRequestEntityTooLarge, "UPLOAD_TOO_LARGE", fmt.Sprintf("multipart form with a file is required (max %d MB)", MaxFileBytes>>20))
		return
	}
	f, hdr, err := r.FormFile("file")
	if err != nil {
		response.BadRequest(w, r, response.CodeValidationError, "file is required")
		return
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, MaxFileBytes+1))
	if err != nil {
		response.BadRequest(w, r, response.CodeValidationError, "file could not be read")
		return
	}
	in := CaptureInput{Target: r.FormValue("target"), ChatKey: r.FormValue("chat_key"), FileName: hdr.Filename, Data: data}
	if raw := strings.TrimSpace(r.FormValue("task_uuid")); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			response.BadRequest(w, r, response.CodeValidationError, "task_uuid is invalid")
			return
		}
		// Answering a document request is a document task write.
		if !orgctx.Must(r.Context()).Has(rbac.PermTenantDocTasksWrite) {
			response.Forbidden(w, r, "tenant.doc_tasks.write is required to answer a document task")
			return
		}
		in.TaskUUID = &id
	}
	if in.Target == TargetBankStatement {
		// Importing a statement is a bank write (the panel's upload needs it too).
		if !orgctx.Must(r.Context()).Has(rbac.PermTenantBankWrite) {
			response.Forbidden(w, r, "tenant.bank.write is required to import a bank statement")
			return
		}
		if raw := strings.TrimSpace(r.FormValue("cash_box_uuid")); raw != "" {
			id, err := uuid.Parse(raw)
			if err != nil {
				response.BadRequest(w, r, response.CodeValidationError, "cash_box_uuid is invalid")
				return
			}
			in.CashBoxUUID = &id
		}
	}
	// A document saved without a task may answer the engagement's only
	// open request (#571); only for a user who may answer document tasks.
	in.AutoLink = orgctx.Must(r.Context()).Has(rbac.PermTenantDocTasksWrite)
	v, err := h.svc.Capture(r.Context(), engagementctx.Must(r.Context()), userID(r), in)
	if err != nil {
		writeError(w, r, err)
		return
	}
	status := http.StatusCreated
	if v.Replayed {
		status = http.StatusOK
	}
	response.JSON(w, r, status, v)
}

// LinkTask: PUT /v1/tenant/engagements/{engagementUuid}/whatsapp/captures/{captureUuid}/task
// {"task_uuid": "..."} (#571). Needs tenant.doc_tasks.write as well.
func (h *Handler) LinkTask(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "captureUuid")
	if !ok {
		return
	}
	if !orgctx.Must(r.Context()).Has(rbac.PermTenantDocTasksWrite) {
		response.Forbidden(w, r, "tenant.doc_tasks.write is required to answer a document task")
		return
	}
	var in struct {
		TaskUUID uuid.UUID `json:"task_uuid"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&in); err != nil || in.TaskUUID == uuid.Nil {
		response.BadRequest(w, r, response.CodeValidationError, "task_uuid is required")
		return
	}
	v, err := h.svc.LinkTask(r.Context(), engagementctx.Must(r.Context()), userID(r), id, in.TaskUUID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, v)
}

// ListCaptures: GET /v1/tenant/whatsapp/captures?target=&status=&engagement=&from=&to=.
func (h *Handler) ListCaptures(w http.ResponseWriter, r *http.Request) {
	limit, offset := page(r)
	q := r.URL.Query()
	f := Filter{Target: strings.TrimSpace(q.Get("target")), Status: strings.TrimSpace(q.Get("status")), Limit: limit, Offset: offset}
	if v := strings.TrimSpace(q.Get("engagement")); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			response.BadRequest(w, r, response.CodeValidationError, "engagement is invalid")
			return
		}
		f.Engagement = &id
	}
	for _, d := range []struct {
		name string
		dst  **time.Time
	}{{"from", &f.From}, {"to", &f.To}} {
		if v := strings.TrimSpace(q.Get(d.name)); v != "" {
			t, err := time.Parse(time.DateOnly, v)
			if err != nil {
				response.BadRequest(w, r, response.CodeValidationError, d.name+" must be YYYY-MM-DD")
				return
			}
			*d.dst = &t
		}
	}
	items, total, err := h.svc.ListCaptures(r.Context(), orgctx.Must(r.Context()).ID, f)
	if err != nil {
		writeError(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, apiquery.NewPage(items, total, limit, offset))
}

// CaptureStatuses: GET /v1/tenant/whatsapp/captures/status?sha256=a,b (#780):
// the extension's badges on saved media.
func (h *Handler) CaptureStatuses(w http.ResponseWriter, r *http.Request) {
	shas, err := ParseShaList(r.URL.Query().Get("sha256"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	items, err := h.svc.CaptureStatuses(r.Context(), orgctx.Must(r.Context()).ID, shas)
	if err != nil {
		writeError(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, map[string]any{"items": items})
}

// CaptureFile: GET /v1/tenant/engagements/{engagementUuid}/whatsapp/captures/{captureUuid}/file.
func (h *Handler) CaptureFile(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "captureUuid")
	if !ok {
		return
	}
	f, err := h.svc.CaptureFile(r.Context(), engagementctx.Must(r.Context()), id)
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

func writeError(w http.ResponseWriter, r *http.Request, err error) {
	response.RecordFailure(w, err)
	var se *StatementError
	if errors.As(err, &se) {
		// Same codes as the panel's statement upload (STATEMENT_LAYOUT_UNKNOWN, …).
		statement.WriteImportError(w, r, se.Err)
		return
	}
	switch {
	case errors.Is(err, ErrPairingNotFound):
		response.Error(w, r, http.StatusNotFound, "PAIRING_CODE_INVALID", "This pairing code has expired or was already used")
	case errors.Is(err, ErrPairingDisabled):
		response.ServiceUnavailable(w, r, "PAIRING_UNAVAILABLE", "Pairing is not available")
	case errors.Is(err, ErrImpersonating):
		response.Forbidden(w, r, "Stop impersonating before pairing a device")
	case errors.Is(err, authusecase.ErrAccountDeactivated):
		response.Error(w, r, http.StatusForbidden, response.CodeAccountDeactivated, "This account has been deleted")
	case errors.Is(err, authusecase.ErrUserDisabled):
		response.Forbidden(w, r, "User is disabled")
	case errors.Is(err, authusecase.ErrInvalidCredentials):
		response.Unauthorized(w, r, "Account is no longer available")
	case errors.Is(err, ErrNotFound):
		response.NotFound(w, r, "Not found")
	case errors.Is(err, ErrInvalid):
		response.BadRequest(w, r, response.CodeValidationError, err.Error())
	case errors.Is(err, ErrNotRetryable):
		response.Conflict(w, r, "CAPTURE_NOT_RETRYABLE", "Only a failed capture with its kept file is tried again")
	case errors.Is(err, ErrNotMovable):
		response.Conflict(w, r, "CAPTURE_NOT_MOVABLE", "The capture already made a record for its taxpayer (reject the receipt draft first)")
	case errors.Is(err, ErrExistsThere):
		response.Conflict(w, r, "CAPTURE_EXISTS_THERE", "The same file is already saved for that taxpayer")
	case errors.Is(err, ErrNotPending):
		response.Conflict(w, r, "CAPTURE_NOT_PENDING", "The capture does not wait in the inbox")
	case errors.Is(err, ErrLinkedElsewhere):
		response.Conflict(w, r, "CHAT_LINKED_ELSEWHERE", "This chat is linked to a taxpayer you cannot see")
	case errors.Is(err, ErrAlreadyLinked):
		response.Conflict(w, r, "CAPTURE_NOT_LINKABLE", "The document already answers a task or is not kept here")
	case errors.Is(err, doctasks.ErrNotFound):
		response.NotFound(w, r, "Document task not found")
	case errors.Is(err, doctasks.ErrClosed):
		response.Conflict(w, r, "TASK_CLOSED", "The task is no longer open")
	case errors.Is(err, doctasks.ErrEmpty), errors.Is(err, doctasks.ErrTooLarge), errors.Is(err, doctasks.ErrUnsupported):
		response.BadRequest(w, r, response.CodeValidationError, err.Error())
	case errors.Is(err, foreigninvoices.ErrDisabled):
		response.Conflict(w, r, "FOREIGN_INVOICES_OFF", "The office turned foreign invoices off (Ayarlar → Yabancı hizmet faturaları)")
	case errors.Is(err, foreigninvoices.ErrInvalid), errors.Is(err, foreigninvoices.ErrUnsupported):
		response.BadRequest(w, r, response.CodeValidationError, err.Error())
	default:
		// Receipt capture errors (validation, AI unavailable, …).
		receiptshandler.WriteError(w, r, err)
	}
}

func (h *Handler) allow(w http.ResponseWriter, r *http.Request, action, subject string, limit int) bool {
	if h.limiter == nil || strings.TrimSpace(subject) == "" {
		return true
	}
	ok, retry := h.limiter.Allow(r.Context(), action, subject, limit, rateWindow)
	if ok {
		return true
	}
	if retry > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(int(retry.Seconds())+1))
	}
	response.TooManyRequests(w, r, "")
	return false
}

func page(r *http.Request) (int32, int32) {
	limit := intconv.ParseInt32(r.URL.Query().Get("limit"), apiquery.DefaultLimit, 1, apiquery.MaxLimit)
	offset := intconv.ParseInt32(r.URL.Query().Get("offset"), 0, 0, 1_000_000)
	return limit, offset
}

func pathID(w http.ResponseWriter, r *http.Request, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue(name))
	if err != nil {
		response.BadRequest(w, r, response.CodeValidationError, name+" is invalid")
		return uuid.Nil, false
	}
	return id, true
}

func decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		response.BadRequest(w, r, response.CodeValidationError, "Invalid JSON body")
		return false
	}
	return true
}

func userID(r *http.Request) int64 {
	if p, ok := authctx.PrincipalFrom(r.Context()); ok {
		return p.UserInternal
	}
	return 0
}
