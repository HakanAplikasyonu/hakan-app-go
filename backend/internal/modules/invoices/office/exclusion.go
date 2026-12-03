package office

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/repository"
	periodsrepo "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/periods/repository"
	periodsusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/periods/usecase"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/pkg/response"
)

// Exclusions leaves invoices out of the returns or takes them back (#546).
type Exclusions interface {
	SetInvoiceExclusion(ctx context.Context, s periodsusecase.Subject, inv db.Invoice, e periodsrepo.Exclusion, userID int64) (periodsrepo.ExclusionResult, error)
}

// WithExclusions turns the beyan dışı bırak routes on.
func (h *Handler) WithExclusions(x Exclusions) *Handler { h.exclusions = x; return h }

// ExclusionView is why, when and by whom an invoice was left out.
type ExclusionView struct {
	Reason    string    `json:"reason"`
	Note      *string   `json:"note"`
	SetByName string    `json:"set_by_name"`
	SetAt     time.Time `json:"set_at"`
	// DuplicateOf is the invoice that stays in the returns.
	DuplicateOf *ExclusionOriginal `json:"duplicate_of"`
}

// ExclusionOriginal points at the original of a duplicate.
type ExclusionOriginal struct {
	UUID          uuid.UUID `json:"uuid"`
	InvoiceNumber string    `json:"invoice_number"`
}

func (h *Handler) exclusionOf(ctx context.Context, inv db.Invoice) (*ExclusionView, int64, error) {
	matches, err := h.q.CountInvoiceBankMatches(ctx, db.CountInvoiceBankMatchesParams{TaxpayerID: inv.TaxpayerID, InvoiceID: inv.ID})
	if err != nil || !inv.ExcludedAt.Valid {
		return nil, matches, err
	}
	e, err := h.q.InvoiceExclusionEntry(ctx, db.InvoiceExclusionEntryParams{TaxpayerID: inv.TaxpayerID, ID: inv.ID})
	if err != nil {
		return nil, matches, err
	}
	v := &ExclusionView{
		Reason: inv.ExclusionReason.String, Note: textPtr(inv.ExclusionNote),
		SetByName: e.SetByName, SetAt: inv.ExcludedAt.Time,
	}
	if e.OriginalUuid.Valid {
		v.DuplicateOf = &ExclusionOriginal{UUID: e.OriginalUuid.Bytes, InvoiceNumber: e.OriginalNumber}
	}
	return v, matches, nil
}

// exclude leaves the invoice out of every return, voucher, reconciliation
// and report; the document stays. A locked month turns it into a change
// request (202).
func (h *Handler) exclude(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Reason      string     `json:"reason"`
		Note        string     `json:"note"`
		DuplicateOf *uuid.UUID `json:"duplicate_of"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&body); err != nil {
		response.Error(w, r, http.StatusBadRequest, "INVALID_BODY", "body must be {\"reason\": \"…\", \"note\": \"…\", \"duplicate_of\": \"…\"}")
		return
	}
	h.setExclusion(w, r, periodsrepo.Exclusion{
		Excluded: true, Reason: body.Reason, Note: strings.TrimSpace(body.Note), DuplicateOf: body.DuplicateOf,
	})
}

// include takes the invoice back into the returns and reopens the warnings
// the exclusion had closed.
func (h *Handler) include(w http.ResponseWriter, r *http.Request) {
	h.setExclusion(w, r, periodsrepo.Exclusion{})
}

func (h *Handler) setExclusion(w http.ResponseWriter, r *http.Request, e periodsrepo.Exclusion) {
	s := engagementctx.Must(r.Context())
	inv, ok := h.load(w, r)
	if !ok {
		return
	}
	actor := actorOf(r)
	res, err := h.exclusions.SetInvoiceExclusion(r.Context(), periodsusecase.Subject{
		OrganizationID: s.OrganizationID, EngagementID: s.ID, TaxpayerID: s.TaxpayerID,
	}, inv, e, actor.Int64)
	switch {
	case errors.Is(err, periodsrepo.ErrExclusionInvalid):
		response.Error(w, r, http.StatusBadRequest, "INVALID_EXCLUSION", "the reason is unknown, the note is missing or too long, or a duplicate has no original")
		return
	case errors.Is(err, periodsrepo.ErrExclusionOriginal):
		response.Error(w, r, http.StatusUnprocessableEntity, "INVALID_ORIGINAL", "the original must be another invoice of the same direction that is in the returns")
		return
	case errors.Is(err, periodsrepo.ErrInvoicePosted):
		response.Error(w, r, http.StatusConflict, "INVOICE_POSTED", "the invoice has a journal draft; delete the draft first")
		return
	case errors.Is(err, periodsrepo.ErrExclusionUnchanged):
		h.get(w, r) // the same request again
		return
	case err != nil:
		response.InternalErr(w, r, err, "could not change the exclusion")
		return
	}
	if actor.Valid {
		action := "invoice.exclusion.set"
		if !e.Excluded {
			action = "invoice.exclusion.clear"
		}
		payload := map[string]any{"engagement_uuid": s.UUID.String(), "period": inv.Period, "invoice_number": inv.InvoiceNumber}
		if e.Excluded {
			payload["reason"], payload["note"] = e.Reason, e.Note
		}
		if e.DuplicateOf != nil {
			payload["duplicate_of"] = e.DuplicateOf.String()
		}
		if res.HeldPeriod != "" {
			payload["change_request_uuid"] = res.ChangeRequestUUID.String()
		}
		invUUID := inv.Uuid
		h.activity.Record(r.Context(), &actor.Int64, action, "invoice", &invUUID, payload, r)
	}
	if res.HeldPeriod != "" {
		response.JSON(w, r, http.StatusAccepted, map[string]any{
			"change_request_uuid": res.ChangeRequestUUID, "period": res.HeldPeriod,
		})
		return
	}
	h.get(w, r)
}

// DuplicateCandidate is an invoice the given one may be a copy of.
type DuplicateCandidate struct {
	UUID          uuid.UUID `json:"uuid"`
	InvoiceNumber string    `json:"invoice_number"`
	IssueDate     string    `json:"issue_date"`
	CustomerName  string    `json:"customer_name"`
	PayableAmount string    `json:"payable_amount"`
	Currency      string    `json:"currency"`
	SourceSystem  string    `json:"source_system"`
}

func (h *Handler) duplicateCandidates(w http.ResponseWriter, r *http.Request) {
	s := engagementctx.Must(r.Context())
	inv, ok := h.load(w, r)
	if !ok {
		return
	}
	rows, err := h.q.ListDuplicateCandidates(r.Context(), db.ListDuplicateCandidatesParams{TaxpayerID: s.TaxpayerID, ID: inv.ID, EngagementID: s.ID})
	if err != nil {
		response.InternalErr(w, r, err, "could not list the candidates")
		return
	}
	items := make([]DuplicateCandidate, 0, len(rows))
	for _, c := range rows {
		items = append(items, DuplicateCandidate{
			UUID: c.Uuid, InvoiceNumber: c.InvoiceNumber, IssueDate: c.IssueDate.Time.Format("2006-01-02"),
			CustomerName: c.CustomerName, PayableAmount: repository.Dec(c.PayableAmount).StringFixed(2),
			Currency: c.Currency, SourceSystem: c.SourceSystem,
		})
	}
	response.JSON(w, r, http.StatusOK, map[string]any{"items": items})
}
