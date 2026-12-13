package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/engine"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/usecase"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/pkg/response"
)

// Flagger raises and clears the office's review flag on a record (#1167).
type Flagger interface {
	Set(ctx context.Context, s engine.Subject, in usecase.FlagInput) (usecase.FlagResult, error)
}

// WithFlags attaches the review flags.
func (h *Handler) WithFlags(f Flagger) *Handler { h.flags = f; return h }

// FlagRecord: POST /v1/tenant/engagements/{engagementUuid}/warnings/review-flags
// {"entity_type","entity_uuid","period","flagged","note"}: the month
// screen's "İncelemeye işaretle" and its undo.
func (h *Handler) FlagRecord(w http.ResponseWriter, r *http.Request) {
	if h.flags == nil {
		response.InternalErr(w, r, errors.New("warnings: review flags are not configured"), "")
		return
	}
	var in usecase.FlagInput
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		response.BadRequest(w, r, response.CodeValidationError, "Invalid request body")
		return
	}
	e := engagementctx.Must(r.Context())
	res, err := h.flags.Set(r.Context(), engine.Subject{OrganizationID: e.OrganizationID, EngagementID: e.ID, TaxpayerID: e.TaxpayerID}, in)
	if errors.Is(err, usecase.ErrFlagRecord) {
		response.NotFound(w, r, "Record not found")
		return
	}
	if err != nil {
		writeError(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, res)
}
