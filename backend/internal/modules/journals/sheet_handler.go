package journals

import (
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/accountingexport/luca"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/periodq"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/pkg/response"
)

// sheetFilter reads period and kind of the Excel view routes; false after
// a 400.
func sheetFilter(w http.ResponseWriter, r *http.Request) (SheetFilter, bool) {
	q := r.URL.Query()
	f := SheetFilter{Period: strings.TrimSpace(q.Get("period")), Kind: strings.TrimSpace(q.Get("kind")), Limit: SheetMaxRows}
	if !periodq.Valid(f.Period) {
		response.Error(w, r, http.StatusBadRequest, periodq.CodeInvalid, "period (YYYY-MM) is required")
		return f, false
	}
	if f.Kind != "" && !slices.Contains(PreviewKinds, f.Kind) {
		response.BadRequest(w, r, "INVALID_KIND", "kind must be one of "+strings.Join(PreviewKinds, ", "))
		return f, false
	}
	return f, true
}

// sheet: GET .../journal-preview/sheet?period=YYYY-MM[&kind=…][&limit][&offset].
func (h *Handler) sheet(w http.ResponseWriter, r *http.Request) {
	f, ok := sheetFilter(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	if v, err := strconv.Atoi(q.Get("limit")); err == nil && v > 0 && v <= SheetMaxRows {
		f.Limit = int32(v) //nolint:gosec // bounded
	}
	if v, err := strconv.Atoi(q.Get("offset")); err == nil && v >= 0 && v <= 1_000_000 {
		f.Offset = int32(v) //nolint:gosec // bounded
	}
	out, err := h.svc.Sheet(r.Context(), engagementctx.Must(r.Context()), f)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, out)
}

// sheetFile: GET .../journal-preview/sheet/file?period=YYYY-MM[&kind=…][&name=…]:
// the Luca driver's xlsx of the Excel view (the file named, or the only
// one). Nothing is recorded and nothing goes to Luca.
func (h *Handler) sheetFile(w http.ResponseWriter, r *http.Request) {
	f, ok := sheetFilter(w, r)
	if !ok {
		return
	}
	name, data, err := h.svc.SheetFile(r.Context(), engagementctx.Must(r.Context()), f, strings.TrimSpace(r.URL.Query().Get("name")))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", luca.ContentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", name))
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.Header().Set("Cache-Control", "private, no-store")
	_, _ = w.Write(data)
}
