// Package handler serves the receipt capture and vehicle list routes.
package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"

	ae "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/accountingexport"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/extract"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/sheet"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/usecase"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/authctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/orgctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/periodq"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/uploadbody"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/pkg/apiquery"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/pkg/intconv"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/pkg/response"
)

// Handler serves the routes.
type Handler struct {
	svc   *usecase.Service
	audit Auditor
}

// New builds the handler.
func New(svc *usecase.Service) *Handler { return &Handler{svc: svc} }

// Auditor records an audit event (activity.Recorder).
type Auditor interface {
	Record(ctx context.Context, actorID *int64, action, resource string, resourceUUID *uuid.UUID, payload map[string]any, r *http.Request)
}

// WithAudit turns on the audit record of rejections and their reasons (#780).
func (h *Handler) WithAudit(a Auditor) *Handler {
	h.audit = a
	return h
}

// ActionRejected is the audit action of a rejected receipt, expense or Z
// report; the payload carries the reason (#780).
const ActionRejected = "receipt.rejected"

// readRejection reads the optional reason of a reject endpoint
// ({"reason_code","reason_text"}); an empty body is no reason.
func readRejection(w http.ResponseWriter, r *http.Request) (usecase.Rejection, bool) {
	var in usecase.Rejection
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil && !errors.Is(err, io.EOF) {
		response.BadRequest(w, r, response.CodeValidationError, "Invalid request body")
		return usecase.Rejection{}, false
	}
	return in, true
}

// auditRejection writes the rejection and its reason to the audit log.
func (h *Handler) auditRejection(r *http.Request, resource string, id uuid.UUID, rej usecase.Rejection) {
	if h.audit == nil {
		return
	}
	rej, _ = rej.Normalize()
	payload := rej.AuditPayload()
	sc := engagementctx.Must(r.Context())
	payload["engagement_uuid"] = sc.UUID.String()
	actor := userID(r)
	h.audit.Record(r.Context(), &actor, ActionRejected, resource, &id, payload, r)
}

// Capture: POST .../receipts (multipart: image, kind).
func (h *Handler) Capture(w http.ResponseWriter, r *http.Request) {
	parts, ok := ReadImages(w, r)
	if !ok {
		return
	}
	v, err := h.svc.CaptureParts(r.Context(), engagementctx.Must(r.Context()), userID(r), parts, r.FormValue("kind"), r.Header.Get("Idempotency-Key"))
	WriteCapture(w, r, v, err)
}

// partFields are the multipart fields of a document photographed in parts,
// in order: every "image" file, then image_2 … image_5 (Oğuz'un demo geri
// bildirimi: a long Z report as parça 1/2/3).
var partFields = []string{"image", "image_2", "image_3", "image_4", "image_5"}

// writeFormError answers a multipart body that could not be read. A body
// that stopped arriving (timeout, dropped connection) is 408 UPLOAD_TIMEOUT
// and a body over the size limit is 413 UPLOAD_TOO_LARGE, so the mobile
// queue can tell a retryable transfer problem from a malformed request
// (400) (#780).
func writeFormError(w http.ResponseWriter, r *http.Request, err error, msg string) {
	switch uploadbody.Status(err) {
	case http.StatusRequestTimeout:
		response.Error(w, r, http.StatusRequestTimeout, uploadbody.TimeoutCode, uploadbody.TimeoutMessage)
	case http.StatusRequestEntityTooLarge:
		response.Error(w, r, http.StatusRequestEntityTooLarge, "UPLOAD_TOO_LARGE", msg)
	default:
		response.BadRequest(w, r, response.CodeValidationError, msg)
	}
}

// ReadImages reads the photos of one document (1 to usecase.MaxParts, 10 MB
// each) in order. On failure it has written the 4xx and returns ok=false.
// Shared with the taxpayer panel.
func ReadImages(w http.ResponseWriter, r *http.Request) ([]usecase.Part, bool) {
	uploadbody.Extend(w)
	r.Body = http.MaxBytesReader(w, r.Body, usecase.MaxParts*(usecase.MaxImageBytes+1<<20))
	if err := r.ParseMultipartForm(4 << 20); err != nil {
		writeFormError(w, r, err, "multipart form with an image is required (max 10 MB per photo)")
		return nil, false
	}
	var parts []usecase.Part
	for _, field := range partFields {
		for _, hdr := range r.MultipartForm.File[field] {
			if len(parts) == usecase.MaxParts {
				response.BadRequest(w, r, response.CodeValidationError, fmt.Sprintf("at most %d photos per document", usecase.MaxParts))
				return nil, false
			}
			f, err := hdr.Open()
			if err != nil {
				response.BadRequest(w, r, response.CodeValidationError, "image could not be read")
				return nil, false
			}
			data, err := io.ReadAll(io.LimitReader(f, usecase.MaxImageBytes+1))
			_ = f.Close()
			if err != nil {
				response.BadRequest(w, r, response.CodeValidationError, "image could not be read")
				return nil, false
			}
			parts = append(parts, usecase.Part{FileName: hdr.Filename, Data: data})
		}
	}
	if len(parts) == 0 {
		response.BadRequest(w, r, response.CodeValidationError, "image is required")
		return nil, false
	}
	return parts, true
}

// ReadImage reads the multipart "image" field (max 10 MB). On failure it has
// written the 400 and returns ok=false. Shared with the taxpayer panel (#199).
func ReadImage(w http.ResponseWriter, r *http.Request) (string, []byte, bool) {
	uploadbody.Extend(w)
	r.Body = http.MaxBytesReader(w, r.Body, usecase.MaxImageBytes+1<<20)
	if err := r.ParseMultipartForm(4 << 20); err != nil {
		writeFormError(w, r, err, "multipart form with an image is required (max 10 MB)")
		return "", nil, false
	}
	f, hdr, err := r.FormFile("image")
	if err != nil {
		response.BadRequest(w, r, response.CodeValidationError, "image is required")
		return "", nil, false
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, usecase.MaxImageBytes+1))
	if err != nil {
		response.BadRequest(w, r, response.CodeValidationError, "image could not be read")
		return "", nil, false
	}
	return hdr.Filename, data, true
}

// WriteCapture answers a capture: 201, or 200 when it was replayed from an
// earlier upload with the same Idempotency-Key.
func WriteCapture(w http.ResponseWriter, r *http.Request, v usecase.View, err error) {
	if err != nil {
		WriteError(w, r, err)
		return
	}
	status := http.StatusCreated
	if v.Replayed {
		status = http.StatusOK
	}
	response.JSON(w, r, status, v)
}

// List: GET .../receipts.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	limit, offset := apiquery.DefaultLimit, int32(0)
	limit = intconv.ParseInt32(r.URL.Query().Get("limit"), limit, 1, apiquery.MaxLimit)
	offset = intconv.ParseInt32(r.URL.Query().Get("offset"), offset, 0, 1_000_000)
	period, ok := periodq.Parse(w, r)
	if !ok {
		return
	}
	items, total, err := h.svc.List(r.Context(), engagementctx.Must(r.Context()), r.URL.Query().Get("status"), period, limit, offset)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, apiquery.NewPage(items, total, limit, offset))
}

// Get: GET .../receipts/{receiptUuid}.
func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "receiptUuid")
	if !ok {
		return
	}
	v, err := h.svc.Get(r.Context(), engagementctx.Must(r.Context()), id)
	reply(w, r, v, err)
}

// Approve / Reject: POST .../receipts/{receiptUuid}/approve|reject.
func (h *Handler) Approve(w http.ResponseWriter, r *http.Request) { h.decide(w, r, true) }
func (h *Handler) Reject(w http.ResponseWriter, r *http.Request)  { h.decide(w, r, false) }

func (h *Handler) decide(w http.ResponseWriter, r *http.Request, approve bool) {
	id, ok := pathID(w, r, "receiptUuid")
	if !ok {
		return
	}
	var rej usecase.Rejection
	if !approve {
		if rej, ok = readRejection(w, r); !ok {
			return
		}
	}
	v, err := h.svc.DecideWithReason(r.Context(), engagementctx.Must(r.Context()), id, userID(r), approve, rej)
	if err == nil && !approve {
		h.auditRejection(r, "receipt", id, rej)
	}
	reply(w, r, v, err)
}

// Vehicles: GET .../vehicles.
func (h *Handler) Vehicles(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.Vehicles(r.Context(), engagementctx.Must(r.Context()))
	if err != nil {
		WriteError(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, map[string]any{"items": items})
}

// AddVehicle: POST .../vehicles.
func (h *Handler) AddVehicle(w http.ResponseWriter, r *http.Request) {
	var in usecase.VehicleInput
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		response.BadRequest(w, r, response.CodeValidationError, "Invalid request body")
		return
	}
	v, err := h.svc.AddVehicle(r.Context(), engagementctx.Must(r.Context()), userID(r), in)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusCreated, v)
}

// SetVehicle: PATCH .../vehicles/{vehicleUuid} {"passenger_car": bool}
// (#780 binek otomobil, KKEG %30).
func (h *Handler) SetVehicle(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "vehicleUuid")
	if !ok {
		return
	}
	var in struct {
		PassengerCar *bool `json:"passenger_car"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil || in.PassengerCar == nil {
		response.BadRequest(w, r, response.CodeValidationError, "passenger_car is required")
		return
	}
	v, err := h.svc.SetVehiclePassengerCar(r.Context(), engagementctx.Must(r.Context()), id, *in.PassengerCar)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, v)
}

// DeleteVehicle: DELETE .../vehicles/{vehicleUuid}.
func (h *Handler) DeleteVehicle(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "vehicleUuid")
	if !ok {
		return
	}
	if err := h.svc.DeleteVehicle(r.Context(), engagementctx.Must(r.Context()), id); err != nil {
		WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func reply(w http.ResponseWriter, r *http.Request, v usecase.View, err error) {
	if err != nil {
		WriteError(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, v)
}

// SheetHeaderNotFound: an expense / Z report sheet whose header row could not
// be found by name (Tarih and Toplam); the columns need a mapping.
const SheetHeaderNotFound = "SHEET_HEADER_NOT_FOUND"

// WriteError maps service errors to responses.
func WriteError(w http.ResponseWriter, r *http.Request, err error) {
	response.RecordFailure(w, err)
	var missing *ae.DocTypeMissingError
	switch {
	case errors.As(err, &missing):
		details := make([]response.Detail, 0, len(missing.Kinds))
		for _, k := range missing.Kinds {
			details = append(details, response.Detail{Field: "kind", Code: k, Message: "no Luca belge türü code"})
		}
		response.ErrorWithDetails(w, r, http.StatusConflict, "LUCA_DOC_TYPE_MISSING",
			"some documents have no Luca belge türü code; set it in the office settings or send allow_missing_doc_type", details)
	case errors.Is(err, usecase.ErrNotFound):
		response.NotFound(w, r, "Receipt or vehicle not found")
	case errors.Is(err, usecase.ErrPeriodLocked):
		// #1130: as the invoice manual paths (409 PERIOD_LOCKED); the detail
		// names the period for the screen's message.
		var locked *usecase.PeriodLockedError
		var details []response.Detail
		msg := "the period is locked"
		if errors.As(err, &locked) {
			details = []response.Detail{{Field: "period", Message: locked.Period, Code: "PERIOD_LOCKED"}}
			msg = "the period " + locked.Period + " is locked"
		}
		response.ErrorWithDetails(w, r, http.StatusConflict, "PERIOD_LOCKED", msg, details)
	case errors.Is(err, usecase.ErrPartsOff):
		response.Error(w, r, http.StatusConflict, "Z_REPORT_PARTS_OFF", "capturing a document in parts is turned off for this office")
	case incomplete(err):
		response.Error(w, r, http.StatusUnprocessableEntity, "RECORD_INCOMPLETE", err.Error())
	case errors.Is(err, usecase.ErrNothingToExport):
		var done *ae.AlreadyExportedError
		if errors.As(err, &done) {
			// Second download of the period (#780): when and how many.
			response.ErrorWithDetails(w, r, http.StatusUnprocessableEntity, "NOTHING_TO_EXPORT", err.Error(), []response.Detail{
				{Field: "exported_at", Code: ae.IssueDocumentAlreadyExported, Message: done.At.UTC().Format(time.RFC3339)},
				{Field: "count", Code: ae.IssueDocumentAlreadyExported, Message: strconv.Itoa(done.Count)},
			})
			return
		}
		response.Error(w, r, http.StatusUnprocessableEntity, "NOTHING_TO_EXPORT", err.Error())
	case errors.Is(err, sheet.ErrNoHeader):
		// Expense / Z report sheet without the Tarih and Toplam headers: the
		// office's drop zone then tries the common Excel import (column
		// mapping) instead of showing a plain validation error.
		response.BadRequest(w, r, SheetHeaderNotFound, err.Error())
	case errors.Is(err, usecase.ErrInvalid):
		response.BadRequest(w, r, response.CodeValidationError, err.Error())
	case errors.Is(err, usecase.ErrState), errors.Is(err, usecase.ErrConflict):
		response.Conflict(w, r, response.CodeConflict, err.Error())
	case errors.Is(err, usecase.ErrNoWarnings):
		response.Error(w, r, http.StatusServiceUnavailable, "WARNINGS_UNAVAILABLE", "the warning engine is not available")
	case errors.Is(err, usecase.ErrNoReviewQueue):
		response.Error(w, r, http.StatusServiceUnavailable, "REVIEW_UNAVAILABLE", "the review queue is not available")
	case errors.Is(err, extract.ErrAIUnavailable):
		response.Error(w, r, http.StatusServiceUnavailable, "AI_UNAVAILABLE", "AI is not configured")
	default:
		response.InternalErr(w, r, err, "Unexpected server error")
	}
}

func pathID(w http.ResponseWriter, r *http.Request, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue(name))
	if err != nil {
		response.BadRequest(w, r, response.CodeValidationError, name+" is invalid")
		return uuid.Nil, false
	}
	return id, true
}

func userID(r *http.Request) int64 {
	if p, ok := authctx.PrincipalFrom(r.Context()); ok {
		return p.UserInternal
	}
	return 0
}

// PartsSettings: GET /v1/tenant/z-report-parts-settings (parçalı Z raporu).
func (h *Handler) PartsSettings(w http.ResponseWriter, r *http.Request) {
	st, err := h.svc.PartsSettings(r.Context(), orgctx.Must(r.Context()).ID)
	if err != nil {
		response.InternalErr(w, r, err, "could not load z report parts settings")
		return
	}
	response.JSON(w, r, http.StatusOK, st)
}

// SavePartsSettings: PUT /v1/tenant/z-report-parts-settings {"enabled": bool}.
func (h *Handler) SavePartsSettings(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Enabled *bool `json:"enabled"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Enabled == nil {
		response.BadRequest(w, r, "INVALID_BODY", "enabled is required")
		return
	}
	st, err := h.svc.SavePartsSettings(r.Context(), orgctx.Must(r.Context()).ID, userID(r), *in.Enabled)
	if err != nil {
		response.InternalErr(w, r, err, "could not save z report parts settings")
		return
	}
	response.JSON(w, r, http.StatusOK, st)
}
