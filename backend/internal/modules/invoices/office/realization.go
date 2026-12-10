package office

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/model"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/authctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/pkg/response"
)

// maxRealizationShift bounds how far the realization date may be from the
// document date.
const maxRealizationShift = 366 * 24 * time.Hour

// RealizationAllowed says whether an invoice takes a gerçekleşme date
// (#1167): a foreign currency invoice, an export (IHRACAT profile) or an
// exempt / ihraç kayıtlı sale. It returns the error code, "" when allowed.
func RealizationAllowed(inv db.Invoice) string {
	if inv.Currency != "" && inv.Currency != "TRY" {
		return ""
	}
	if inv.Profile.String == model.ProfileIhracat {
		return ""
	}
	if inv.Direction == string(model.DirectionOutgoing) &&
		(inv.Type == model.TypeIstisna || inv.Type == model.TypeIhracKayitli || inv.GlobalTaxExemptionCode.String != "") {
		return ""
	}
	return "NOT_EXPORT_OR_FOREIGN"
}

// setRealization: PUT .../invoices/{uuid}/realization {"date": "YYYY-MM-DD",
// "rate": "35.1234"}; date null clears both. The invoice's fiş is then
// dated and converted with them and falls in the realization month. An
// invoice that already has a fiş and a locked month are refused.
func (h *Handler) setRealization(w http.ResponseWriter, r *http.Request) {
	s := engagementctx.Must(r.Context())
	var body struct {
		Date *string `json:"date"`
		Rate *string `json:"rate"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&body); err != nil {
		response.Error(w, r, http.StatusBadRequest, "INVALID_BODY", "body must be {\"date\": \"YYYY-MM-DD\" | null, \"rate\": \"…\" | null}")
		return
	}
	var date *time.Time
	if body.Date != nil && strings.TrimSpace(*body.Date) != "" {
		t, err := time.Parse("2006-01-02", strings.TrimSpace(*body.Date))
		if err != nil {
			response.Error(w, r, http.StatusBadRequest, "INVALID_DATE", "date must be YYYY-MM-DD")
			return
		}
		date = &t
	}
	var rate *decimal.Decimal
	if body.Rate != nil && strings.TrimSpace(*body.Rate) != "" {
		v, err := decimal.NewFromString(strings.ReplaceAll(strings.TrimSpace(*body.Rate), ",", "."))
		if err != nil || !v.IsPositive() || v.GreaterThan(maxExchangeRate) || v.Exponent() < -6 {
			response.Error(w, r, http.StatusBadRequest, "INVALID_RATE", "rate must be a positive number with at most 6 decimals")
			return
		}
		rate = &v
	}
	if date == nil && rate != nil {
		response.Error(w, r, http.StatusBadRequest, "INVALID_RATE", "a rate needs a date")
		return
	}
	inv, ok := h.load(w, r)
	if !ok {
		return
	}
	if code := RealizationAllowed(inv); code != "" {
		response.Error(w, r, http.StatusUnprocessableEntity, code, "only a foreign currency, export or exempt sales invoice has a realization date")
		return
	}
	if rate != nil && (inv.Currency == "" || inv.Currency == "TRY") {
		response.Error(w, r, http.StatusConflict, "NOT_FOREIGN_CURRENCY", "the invoice is in TL")
		return
	}
	if date != nil && inv.IssueDate.Valid {
		if d := date.Sub(inv.IssueDate.Time); d > maxRealizationShift || d < -maxRealizationShift {
			response.Error(w, r, http.StatusUnprocessableEntity, "REALIZATION_OUT_OF_WINDOW", "the realization date must be within a year of the invoice date")
			return
		}
	}
	// The fiş is already cut: it would stay on the old date and rate.
	if _, err := h.q.GetInvoiceJournalLink(r.Context(), db.GetInvoiceJournalLinkParams{
		OrganizationID: s.OrganizationID, EngagementID: s.ID, InvoiceID: inv.ID,
	}); err == nil {
		response.Error(w, r, http.StatusConflict, "INVOICE_POSTED", "the invoice already has a journal draft; delete it first")
		return
	} else if !errors.Is(err, pgx.ErrNoRows) {
		response.InternalErr(w, r, err, "could not check the invoice's journal draft")
		return
	}
	periods := []string{inv.Period}
	if inv.RealizationDate.Valid {
		periods = append(periods, inv.RealizationDate.Time.Format("2006-01"))
	}
	if date != nil {
		periods = append(periods, date.Format("2006-01"))
	}
	for _, p := range periods {
		if _, err := h.q.GetPeriodLock(r.Context(), db.GetPeriodLockParams{
			OrganizationID: s.OrganizationID, EngagementID: s.ID, Period: p,
		}); err == nil {
			response.Error(w, r, http.StatusConflict, "PERIOD_LOCKED", "the period "+p+" is locked")
			return
		} else if !errors.Is(err, pgx.ErrNoRows) {
			response.InternalErr(w, r, err, "could not check the period lock")
			return
		}
	}
	set := db.SetInvoiceRealizationParams{TaxpayerID: s.TaxpayerID, ID: inv.ID}
	if date != nil {
		set.RealizationDate = pgtype.Date{Time: *date, Valid: true}
		set.SetBy = actorOf(r)
		if rate != nil {
			if err := set.RealizationRate.Scan(rate.String()); err != nil {
				response.InternalErr(w, r, err, "could not set the realization rate")
				return
			}
		}
	}
	n, err := h.q.SetInvoiceRealization(r.Context(), set)
	if err != nil {
		response.InternalErr(w, r, err, "could not set the realization")
		return
	}
	if n == 0 {
		response.NotFound(w, r, "invoice not found")
		return
	}
	if p, ok := authctx.PrincipalFrom(r.Context()); ok && p.UserInternal > 0 && h.activity != nil {
		action, payload := "invoice.realization.clear", map[string]any{"engagement_uuid": s.UUID.String()}
		if date != nil {
			action, payload["date"] = "invoice.realization.set", date.Format("2006-01-02")
			if rate != nil {
				payload["rate"] = rate.String()
			}
		}
		uid, invUUID := p.UserInternal, inv.Uuid
		h.activity.Record(r.Context(), &uid, action, "invoice", &invUUID, payload, r)
	}
	h.get(w, r)
}
