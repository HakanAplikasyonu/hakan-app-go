package asistan

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/agents/documents"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/authctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/module"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/orgctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rbac"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/pkg/response"
)

// Handler serves /v1/tenant/asistan.
type Handler struct{ svc *Service }

// NewHandler builds the handler.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// Module mounts the routes. Every route needs engagement read; each file
// kind and each confirmed action checks its own permission (the same as the
// screen the office would use by hand).
type Module struct{ H *Handler }

// Name implements module.Module.
func (Module) Name() string { return "asistan" }

// Routes implements module.Module.
func (m Module) Routes(r *module.Router) {
	h := m.H
	if h == nil {
		h = &Handler{}
	}
	read := rbac.PermTenantEngagementsRead
	base := "/v1/tenant/asistan"
	r.Tenant("GET "+base+"/messages", read, h.Messages)
	r.Tenant("POST "+base+"/messages", read, h.Ask)
	r.Tenant("POST "+base+"/conversation/archive", read, h.Archive)
	r.Tenant("POST "+base+"/files", read, h.Upload)
	r.Tenant("POST "+base+"/files/{messageUuid}/resolve", read, h.Resolve)
	r.Tenant("POST "+base+"/batches/{batch}/close", read, h.CloseBatch)
	r.Tenant("POST "+base+"/actions/{actionUuid}/confirm", read, h.Confirm)
	r.Tenant("POST "+base+"/actions/{actionUuid}/cancel", read, h.Cancel)
	r.Tenant("GET "+base+"/taxpayers", read, h.Taxpayers)
}

func viewer(r *http.Request) Viewer {
	org, _ := orgctx.From(r.Context())
	v := Viewer{Scope: org}
	if p, ok := authctx.PrincipalFrom(r.Context()); ok {
		v.UserID = p.UserInternal
	}
	return v
}

func (h *Handler) ready(w http.ResponseWriter, r *http.Request) bool {
	if h.svc == nil {
		response.ServiceUnavailable(w, r, "ASISTAN_UNAVAILABLE", "the assistant is not configured")
		return false
	}
	return true
}

// Messages: GET /v1/tenant/asistan/messages?after={messageUuid} — the chat
// (polling: only the messages after the given one).
func (h *Handler) Messages(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	var after *uuid.UUID
	if v := strings.TrimSpace(r.URL.Query().Get("after")); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			response.BadRequest(w, r, response.CodeValidationError, "after must be a uuid")
			return
		}
		after = &id
	}
	limit, ok := limitParam(w, r)
	if !ok {
		return
	}
	out, err := h.svc.Conversation(r.Context(), viewer(r), after, limit)
	if err != nil {
		writeError(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, out)
}

// Ask: POST /v1/tenant/asistan/messages {text, engagement_uuid, period}.
// With "Accept: text/event-stream" the answer streams as SSE events: user
// (the stored question), status (what is being read), delta (answer text),
// message (the stored answer), done; an error event carries {code,
// message}. Without it the answer comes as JSON {user, reply}.
func (h *Handler) Ask(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	var in AskInput
	if !decode(w, r, &in) {
		return
	}
	if !strings.Contains(r.Header.Get("Accept"), "text/event-stream") {
		out, err := h.svc.Ask(r.Context(), viewer(r), in, nil)
		if err != nil {
			writeError(w, r, err)
			return
		}
		response.JSON(w, r, http.StatusCreated, out)
		return
	}
	rc := http.NewResponseController(w)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	emit := func(event string, data any) {
		raw, err := json.Marshal(data)
		if err != nil {
			return
		}
		_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, raw)
		_ = rc.Flush()
	}
	out, err := h.svc.Ask(r.Context(), viewer(r), in, emit)
	if err != nil {
		response.RecordFailure(w, err)
		code, msg := errorCode(err)
		emit("error", map[string]string{"code": code, "message": msg})
		return
	}
	emit("message", out.Reply)
	emit("done", map[string]bool{"ok": true})
}

// Archive: POST /v1/tenant/asistan/conversation/archive — "Yeni sohbet".
func (h *Handler) Archive(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	if err := h.svc.Archive(r.Context(), viewer(r)); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Upload: POST /v1/tenant/asistan/files (multipart: file; optional batch,
// engagement_uuid, period, kind, receipt_kind). One file per request: the
// client sends a drop's files side by side.
func (h *Handler) Upload(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, documents.MaxFileBytes+(1<<20))
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		response.Error(w, r, http.StatusRequestEntityTooLarge, "UPLOAD_TOO_LARGE", "file is too large or the form is invalid")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		response.Error(w, r, http.StatusBadRequest, "FILE_REQUIRED", "multipart field \"file\" is required")
		return
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(io.LimitReader(file, documents.MaxFileBytes+1))
	if err != nil {
		response.Error(w, r, http.StatusBadRequest, "FILE_UNREADABLE", "could not read the file")
		return
	}
	in := UploadInput{FileName: header.Filename, Data: data, Batch: strings.TrimSpace(r.FormValue("batch")),
		Period: r.FormValue("period"), Kind: strings.TrimSpace(r.FormValue("kind")), ReceiptKind: strings.TrimSpace(r.FormValue("receipt_kind"))}
	if in.Kind != "" {
		k, rk, ok := splitKind(in.Kind)
		if !ok {
			response.BadRequest(w, r, response.CodeValidationError, "kind is invalid")
			return
		}
		in.Kind = k
		if in.ReceiptKind == "" {
			in.ReceiptKind = rk
		}
	}
	if v := strings.TrimSpace(r.FormValue("engagement_uuid")); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			response.BadRequest(w, r, response.CodeValidationError, "engagement_uuid must be a uuid")
			return
		}
		in.EngagementUUID = &id
	}
	out, err := h.svc.Upload(r.Context(), viewer(r), in)
	if err != nil {
		writeError(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusCreated, out)
}

// Resolve: POST /v1/tenant/asistan/files/{messageUuid}/resolve — the answer
// to a file card's question.
func (h *Handler) Resolve(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	id, err := uuid.Parse(r.PathValue("messageUuid"))
	if err != nil {
		response.NotFound(w, r, "File not found")
		return
	}
	var in ResolveInput
	if !decode(w, r, &in) {
		return
	}
	out, err := h.svc.Resolve(r.Context(), viewer(r), id, in)
	if err != nil {
		writeError(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, out)
}

// CloseBatch: POST /v1/tenant/asistan/batches/{batch}/close — the drop's
// summary message once its files are routed.
func (h *Handler) CloseBatch(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	out, err := h.svc.CloseBatch(r.Context(), viewer(r), r.PathValue("batch"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusCreated, out)
}

func (h *Handler) decide(w http.ResponseWriter, r *http.Request, confirm bool) {
	if !h.ready(w, r) {
		return
	}
	id, err := uuid.Parse(r.PathValue("actionUuid"))
	if err != nil {
		response.NotFound(w, r, "Action not found")
		return
	}
	out, err := h.svc.Decide(r.Context(), viewer(r), id, confirm)
	if err != nil {
		writeError(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, out)
}

// Confirm: POST /v1/tenant/asistan/actions/{actionUuid}/confirm.
func (h *Handler) Confirm(w http.ResponseWriter, r *http.Request) { h.decide(w, r, true) }

// Cancel: POST /v1/tenant/asistan/actions/{actionUuid}/cancel.
func (h *Handler) Cancel(w http.ResponseWriter, r *http.Request) { h.decide(w, r, false) }

// Taxpayers: GET /v1/tenant/asistan/taxpayers?q= — the question's picker.
func (h *Handler) Taxpayers(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	limit, ok := limitParam(w, r)
	if !ok {
		return
	}
	out, err := h.svc.taxpayers(r.Context(), viewer(r), r.URL.Query().Get("q"), limit)
	if err != nil {
		writeError(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, map[string]any{"items": out})
}

// limitParam reads ?limit (1..200; empty: the default).
func limitParam(w http.ResponseWriter, r *http.Request) (int, bool) {
	v := strings.TrimSpace(r.URL.Query().Get("limit"))
	if v == "" {
		return 0, true
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 {
		response.BadRequest(w, r, response.CodeValidationError, "limit must be a positive number")
		return 0, false
	}
	return min(n, historyLimit), true
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		response.BadRequest(w, r, response.CodeValidationError, "Invalid request body")
		return false
	}
	return true
}

func errorCode(err error) (string, string) {
	switch {
	case errors.Is(err, ErrInvalid), errors.Is(err, documents.ErrInvalid):
		return response.CodeValidationError, err.Error()
	case errors.Is(err, ErrForbidden):
		return "FORBIDDEN", "You may not do this"
	case errors.Is(err, ErrNotFound), errors.Is(err, documents.ErrNotFound):
		return "NOT_FOUND", "Not found"
	case errors.Is(err, ErrState), errors.Is(err, documents.ErrConflict):
		return "STATE", "Already decided"
	}
	return "INTERNAL", "The assistant could not answer"
}

func writeError(w http.ResponseWriter, r *http.Request, err error) {
	response.RecordFailure(w, err)
	switch {
	case errors.Is(err, ErrInvalid), errors.Is(err, documents.ErrInvalid):
		msg := err.Error()
		msg = strings.TrimPrefix(msg, "asistan: invalid input: ")
		msg = strings.TrimPrefix(msg, "agentdocs: invalid input: ")
		response.BadRequest(w, r, response.CodeValidationError, msg)
	case errors.Is(err, ErrForbidden):
		response.Forbidden(w, r, "You may not do this")
	case errors.Is(err, ErrNotFound), errors.Is(err, documents.ErrNotFound):
		response.NotFound(w, r, "Not found")
	case errors.Is(err, ErrState):
		response.Conflict(w, r, response.CodeConflict, "The action is already decided")
	case errors.Is(err, documents.ErrConflict):
		response.Conflict(w, r, response.CodeConflict, "The file is already imported")
	case errors.Is(err, documents.ErrStorageMissing):
		response.ServiceUnavailable(w, r, "STORAGE_UNAVAILABLE", "file storage is not configured")
	case errors.Is(err, documents.ErrFileMissing):
		response.Conflict(w, r, response.CodeConflict, "The stored file is missing; drop it again")
	default:
		response.InternalErr(w, r, err, "Assistant request failed")
	}
}
