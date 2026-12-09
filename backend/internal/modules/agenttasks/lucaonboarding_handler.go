package agenttasks

import (
	"net/http"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/pkg/response"
)

// lucaOnboarding: GET /v1/tenant/luca-onboarding.
func (h *Handler) lucaOnboarding(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	out, err := h.svc.LucaOnboarding(r.Context(), scopeOf(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, out)
}

// startChartReads: POST /v1/tenant/luca-onboarding/chart-reads.
func (h *Handler) startChartReads(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	var in ChartReadsInput
	if !decode(w, r, &in) {
		return
	}
	sc := scopeOf(r)
	out, err := h.svc.StartChartReads(r.Context(), sc, in)
	if err != nil {
		h.failReport(w, r, err)
		return
	}
	payload := map[string]any{"queued": out.Queued, "skipped": out.Skipped, "refresh": in.Refresh}
	if out.RunUUID != nil {
		payload["run_uuid"] = out.RunUUID.String()
	}
	h.recordSettings(r, sc, ActionChartReadsStarted, payload)
	response.JSON(w, r, http.StatusOK, out)
}

// cancelChartReads: POST /v1/tenant/luca-onboarding/chart-reads/cancel.
func (h *Handler) cancelChartReads(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	sc := scopeOf(r)
	n, err := h.svc.CancelChartReads(r.Context(), sc)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.recordSettings(r, sc, ActionChartReadsCancelled, map[string]any{"cancelled": n})
	out, err := h.svc.LucaOnboarding(r.Context(), sc)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, map[string]any{"cancelled": n, "onboarding": out})
}
