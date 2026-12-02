package payroll

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/pkg/response"
)

// SGK hizmet listesi uçları:
//
//	GET   .../payroll/sgk-service/{period}                           liste (maskeli TCKN), tenant.payroll.read
//	PATCH .../payroll/sgk-service/{period}/employees/{employeeUuid}  bildirge alanları, tenant.payroll.write
//	GET   .../payroll/sgk-service/{period}/export?format=xlsx|csv    dosya (tam TCKN), tenant.payroll.sgk_export

func periodParam(w http.ResponseWriter, r *http.Request) (string, bool) {
	p := r.PathValue("period")
	if !periodRe.MatchString(p) {
		response.BadRequest(w, r, response.CodeValidationError, "period must be YYYY-MM")
		return "", false
	}
	return p, true
}

func (h *Handler) serviceList(w http.ResponseWriter, r *http.Request) {
	period, ok := periodParam(w, r)
	if !ok {
		return
	}
	l, err := h.svc.ServiceList(r.Context(), engagementctx.Must(r.Context()).TaxpayerID, period)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, l)
}

func (h *Handler) updateServiceEntry(w http.ResponseWriter, r *http.Request) {
	period, ok := periodParam(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "employeeUuid")
	if !ok {
		return
	}
	var in ServiceEntryInput
	if !decode(w, r, &in) {
		return
	}
	l, err := h.svc.UpdateServiceEntry(r.Context(), engagementctx.Must(r.Context()).TaxpayerID, userID(r), period, id, in)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, l)
}

// exportServiceList writes the file. Blocking findings answer 422 with one
// detail per row and code; the national id is never in the answer.
func (h *Handler) exportServiceList(w http.ResponseWriter, r *http.Request) {
	period, ok := periodParam(w, r)
	if !ok {
		return
	}
	format := r.URL.Query().Get("format")
	f, err := h.svc.ExportServiceList(r.Context(), engagementctx.Must(r.Context()).TaxpayerID, period, format)
	var incomplete *ServiceIncompleteError
	if errors.As(err, &incomplete) {
		details := make([]response.Detail, 0, len(incomplete.Findings))
		for _, fd := range incomplete.Findings {
			details = append(details, response.Detail{Field: "row:" + strconv.Itoa(fd.Row), Code: fd.Code, Message: "blocking finding"})
		}
		response.ErrorWithDetails(w, r, http.StatusUnprocessableEntity, "SGK_SERVICE_INCOMPLETE",
			"the SGK service list has blocking findings; fix them before downloading the file", details)
		return
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", f.ContentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, f.Name))
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Length", strconv.Itoa(len(f.Data)))
	_, _ = w.Write(f.Data)
}
