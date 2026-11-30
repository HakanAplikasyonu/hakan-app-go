package handler

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/usecase"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/orgctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/pkg/response"
)

// Audit actions of the bulk approval (#780): who, how many documents, the
// threshold; and who took it back and why.
const (
	ActionBulkApproved = "receipt.bulk_approved"
	ActionBulkUndone   = "receipt.bulk_approval_undone"
)

// PreviewExpenseBulk / PreviewRetailBulk: GET .../expenses|retail-sales/bulk-approve?period=.
func (h *Handler) PreviewExpenseBulk(w http.ResponseWriter, r *http.Request) {
	h.previewBulk(w, r, usecase.TargetExpense)
}
func (h *Handler) PreviewRetailBulk(w http.ResponseWriter, r *http.Request) {
	h.previewBulk(w, r, usecase.TargetRetailSale)
}

func (h *Handler) previewBulk(w http.ResponseWriter, r *http.Request, kind string) {
	v, err := h.svc.PreviewBulkApprove(r.Context(), engagementctx.Must(r.Context()), kind, r.URL.Query().Get("period"))
	writeBulk(w, r, http.StatusOK, v, err)
}

// BulkApproveExpenses / BulkApproveRetail: POST .../expenses|retail-sales/bulk-approve.
func (h *Handler) BulkApproveExpenses(w http.ResponseWriter, r *http.Request) {
	h.bulkApprove(w, r, usecase.TargetExpense)
}
func (h *Handler) BulkApproveRetail(w http.ResponseWriter, r *http.Request) {
	h.bulkApprove(w, r, usecase.TargetRetailSale)
}

func (h *Handler) bulkApprove(w http.ResponseWriter, r *http.Request, kind string) {
	var in usecase.BulkApproveInput
	if !decode(w, r, &in) {
		return
	}
	sc := engagementctx.Must(r.Context())
	v, err := h.svc.BulkApprove(r.Context(), sc, kind, userID(r), in)
	if err == nil && h.audit != nil {
		actor := userID(r)
		id := v.UUID
		h.audit.Record(r.Context(), &actor, ActionBulkApproved, "receipt_bulk_approval", &id, map[string]any{
			"engagement_uuid": sc.UUID.String(), "kind": kind, "period": v.Period, "count": v.Count,
			"total_amount": v.Total.StringFixed(2), "confidence_threshold": v.Threshold.StringFixed(2),
		}, r)
	}
	writeBulk(w, r, http.StatusCreated, v, err)
}

// BulkApprovals: GET .../receipt-bulk-approvals?kind=&period= (latest five).
func (h *Handler) BulkApprovals(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	items, err := h.svc.BulkApprovals(r.Context(), engagementctx.Must(r.Context()), q.Get("kind"), q.Get("period"))
	if err != nil {
		writeBulkError(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, map[string]any{"items": items})
}

// UndoBulkApproval: POST .../receipt-bulk-approvals/{bulkApprovalUuid}/undo {"reason"}.
func (h *Handler) UndoBulkApproval(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "bulkApprovalUuid")
	if !ok {
		return
	}
	var in struct {
		Reason string `json:"reason"`
	}
	if !decode(w, r, &in) {
		return
	}
	sc := engagementctx.Must(r.Context())
	v, err := h.svc.UndoBulkApproval(r.Context(), sc, id, userID(r), in.Reason)
	if err == nil && h.audit != nil {
		actor := userID(r)
		h.audit.Record(r.Context(), &actor, ActionBulkUndone, "receipt_bulk_approval", &id, map[string]any{
			"engagement_uuid": sc.UUID.String(), "kind": v.Kind, "period": v.Period, "count": v.Count, "reason": in.Reason,
		}, r)
	}
	writeBulk(w, r, http.StatusOK, v, err)
}

// BulkSettings: GET /v1/tenant/receipt-bulk-approve-settings.
func (h *Handler) BulkSettings(w http.ResponseWriter, r *http.Request) {
	st, err := h.svc.BulkSettings(r.Context(), orgctx.Must(r.Context()).ID)
	writeBulk(w, r, http.StatusOK, st, err)
}

// SaveBulkSettings: PUT /v1/tenant/receipt-bulk-approve-settings {"enabled", "confidence_threshold"}.
func (h *Handler) SaveBulkSettings(w http.ResponseWriter, r *http.Request) {
	var in usecase.BulkSettingsInput
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil || (in.Enabled == nil && in.Threshold == nil) {
		response.BadRequest(w, r, response.CodeValidationError, "enabled or confidence_threshold is required")
		return
	}
	st, err := h.svc.SaveBulkSettings(r.Context(), orgctx.Must(r.Context()).ID, userID(r), in)
	writeBulk(w, r, http.StatusOK, st, err)
}

func writeBulk(w http.ResponseWriter, r *http.Request, status int, v any, err error) {
	if err != nil {
		writeBulkError(w, r, err)
		return
	}
	response.JSON(w, r, status, v)
}

// writeBulkError answers the bulk approval errors with their own codes (the
// screen shows a Turkish text for each); the rest as WriteError.
func writeBulkError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, usecase.ErrBulkOff):
		response.RecordFailure(w, err)
		response.Error(w, r, http.StatusConflict, "BULK_APPROVE_OFF", err.Error())
	case errors.Is(err, usecase.ErrBulkStale):
		response.RecordFailure(w, err)
		response.Error(w, r, http.StatusConflict, "BULK_APPROVE_STALE", err.Error())
	case errors.Is(err, usecase.ErrBulkFailed):
		response.RecordFailure(w, err)
		response.Error(w, r, http.StatusConflict, "BULK_APPROVE_FAILED", err.Error())
	case errors.Is(err, usecase.ErrUndoBlocked):
		response.RecordFailure(w, err)
		response.Error(w, r, http.StatusConflict, "BULK_UNDO_BLOCKED", err.Error())
	case errors.Is(err, usecase.ErrUndoReason):
		response.RecordFailure(w, err)
		response.BadRequest(w, r, "REASON_REQUIRED", err.Error())
	default:
		WriteError(w, r, err)
	}
}
