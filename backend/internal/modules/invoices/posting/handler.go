package posting

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/middleware"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/journals"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/authctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/jwt"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/orgctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rbac"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/pkg/response"
)

// Handler serves the invoice → journal draft routes.
type Handler struct {
	svc   *Service
	audit Auditor
}

// NewHandler builds the handler.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// ActionInvoiceEntriesRebuilt is the audit action of a rebuild (#1160).
const ActionInvoiceEntriesRebuilt = "journal_invoice_entries.rebuilt"

// Auditor records an audit event (activity.Recorder).
type Auditor interface {
	Record(ctx context.Context, actorID *int64, action, resource string, resourceUUID *uuid.UUID, payload map[string]any, r *http.Request)
}

// WithAudit turns on the audit record of invoice fiş rebuilds (#1160).
func (h *Handler) WithAudit(a Auditor) *Handler {
	h.audit = a
	return h
}

// RegisterRoutes mounts the routes. Reading the link needs invoice read;
// booking writes a journal draft, so it needs journal write.
func RegisterRoutes(mux *http.ServeMux, tokens *jwt.Manager, loader middleware.IdentityLoader,
	orgResolver orgctx.Resolver, engResolver engagementctx.Resolver, h *Handler,
) {
	if orgResolver == nil || engResolver == nil || h == nil {
		return
	}
	chain := func(perm string, fn http.HandlerFunc) http.Handler {
		return middleware.Chain(fn,
			middleware.Authenticate(tokens, loader),
			middleware.RequireOrganization(orgResolver),
			middleware.RequireTenantPermission(perm),
			middleware.RequireEngagement(engResolver),
		)
	}
	base := "/v1/tenant/engagements/{" + engagementctx.PathParam + "}"
	mux.Handle("GET "+base+"/invoices/{invoiceUuid}/journal-draft", chain(rbac.PermTenantInvoicesRead, h.get))
	mux.Handle("POST "+base+"/invoices/{invoiceUuid}/journal-draft", chain(rbac.PermTenantJournalsWrite, h.post))
	mux.Handle("POST "+base+"/invoice-postings", chain(rbac.PermTenantJournalsWrite, h.postPeriod))
	// Dönemin fatura fişlerini yeni düzene göre yeniden kur (#1160).
	mux.Handle("POST "+base+"/invoice-postings/rebuild", chain(rbac.PermTenantJournalsWrite, h.rebuild))
	// Mükellefin fatura vergi hesapları (#1167): ÖTV / ÖİV hesabı ilk
	// seferde sorulur, sonra hatırlanır; tevkifat, 601, 610.
	// Binek otomobil KKEG (#1167): faturanın plaka kararı; müşavir plakayı
	// seçer ya da "binek değil" der.
	mux.Handle("GET "+base+"/invoices/{invoiceUuid}/passenger-car", chain(rbac.PermTenantInvoicesRead, h.getCar))
	mux.Handle("PUT "+base+"/invoices/{invoiceUuid}/passenger-car", chain(rbac.PermTenantJournalsWrite, h.putCar))
	mux.Handle("GET "+base+"/invoice-tax-accounts", chain(rbac.PermTenantInvoicesRead, h.taxAccounts))
	mux.Handle("PUT "+base+"/invoice-tax-accounts", chain(rbac.PermTenantJournalsWrite, h.saveTaxAccounts))
}

// taxAccounts: GET .../invoice-tax-accounts.
func (h *Handler) taxAccounts(w http.ResponseWriter, r *http.Request) {
	s := engagementctx.Must(r.Context())
	t, err := h.svc.TaxAccounts(r.Context(), s)
	if err != nil {
		response.InternalErr(w, r, err, "could not load the invoice tax accounts")
		return
	}
	response.JSON(w, r, http.StatusOK, t)
}

// saveTaxAccounts: PUT .../invoice-tax-accounts with the whole settings
// object; a special tax key with an empty account is cleared.
func (h *Handler) saveTaxAccounts(w http.ResponseWriter, r *http.Request) {
	s := engagementctx.Must(r.Context())
	p, _ := authctx.PrincipalFrom(r.Context())
	var body TaxAccounts
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<14))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&body); err != nil {
		response.Error(w, r, http.StatusBadRequest, "INVALID_BODY", "body must be the invoice tax accounts object")
		return
	}
	t, err := h.svc.SaveTaxAccounts(r.Context(), s, p.UserInternal, body)
	if errors.Is(err, ErrTaxAccounts) {
		response.Error(w, r, http.StatusUnprocessableEntity, "INVALID_TAX_ACCOUNTS", err.Error())
		return
	}
	if err != nil {
		response.InternalErr(w, r, err, "could not save the invoice tax accounts")
		return
	}
	response.JSON(w, r, http.StatusOK, t)
}

// rebuild: POST .../invoice-postings/rebuild {"period": "YYYY-MM",
// "dry_run": true}. The dry run is the confirmation's counts.
func (h *Handler) rebuild(w http.ResponseWriter, r *http.Request) {
	s := engagementctx.Must(r.Context())
	p, _ := authctx.PrincipalFrom(r.Context())
	var body struct {
		Period string `json:"period"`
		DryRun bool   `json:"dry_run"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&body); err != nil {
		response.Error(w, r, http.StatusBadRequest, "INVALID_BODY", "body must be {\"period\": \"YYYY-MM\", \"dry_run\": false}")
		return
	}
	period := strings.TrimSpace(body.Period)
	if _, err := time.Parse("2006-01", period); err != nil {
		response.Error(w, r, http.StatusBadRequest, "INVALID_PERIOD", "period must be YYYY-MM")
		return
	}
	res, err := h.svc.RebuildPeriod(r.Context(), s, period, body.DryRun)
	if errors.Is(err, journals.ErrPeriodLocked) {
		response.Conflict(w, r, "PERIOD_LOCKED", "the period is locked")
		return
	}
	if err != nil {
		response.InternalErr(w, r, err, "could not rebuild the invoice entries")
		return
	}
	if !res.DryRun && h.audit != nil {
		actorID := p.UserInternal
		id := s.UUID
		h.audit.Record(r.Context(), &actorID, ActionInvoiceEntriesRebuilt, "engagement", &id, map[string]any{
			"engagement_uuid": s.UUID.String(), "period": res.Period, "mode": res.Mode,
			"rebuilt": res.Rebuilt, "unchanged": res.Unchanged, "skipped": res.Skipped, "truncated": res.Truncated,
		}, r)
	}
	response.JSON(w, r, http.StatusOK, res)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	s := engagementctx.Must(r.Context())
	inv, ok := h.invoice(w, r)
	if !ok {
		return
	}
	ref, err := h.svc.Link(r.Context(), s, inv)
	if err != nil {
		response.InternalErr(w, r, err, "could not load the invoice's journal draft")
		return
	}
	response.JSON(w, r, http.StatusOK, map[string]any{"draft": ref})
}

func (h *Handler) post(w http.ResponseWriter, r *http.Request) {
	s := engagementctx.Must(r.Context())
	p, _ := authctx.PrincipalFrom(r.Context())
	id, err := uuid.Parse(r.PathValue("invoiceUuid"))
	if err != nil {
		response.NotFound(w, r, "invoice not found")
		return
	}
	inv, err := h.svc.Invoice(r.Context(), s, id)
	if errors.Is(err, ErrNotFound) {
		response.NotFound(w, r, "invoice not found")
		return
	}
	if err != nil {
		response.InternalErr(w, r, err, "could not load invoice")
		return
	}
	// Optional body {"rebuild": true} (#1167): an existing draft is rebuilt
	// with the invoice's current accounts when it is still untouched.
	var body struct {
		Rebuild bool `json:"rebuild"`
	}
	if r.ContentLength != 0 {
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&body); err != nil && !errors.Is(err, io.EOF) {
			response.Error(w, r, http.StatusBadRequest, "INVALID_BODY", "body must be empty or {\"rebuild\": true}")
			return
		}
	}
	res, err := h.svc.Post(r.Context(), s, p.UserInternal, inv)
	if err != nil {
		response.InternalErr(w, r, err, "could not book the invoice")
		return
	}
	if body.Rebuild && res.Outcome == OutcomeExisting && res.Draft != nil {
		item, found, err := h.svc.RebuildInvoice(r.Context(), s, inv, *res.Draft)
		switch {
		case errors.Is(err, journals.ErrPeriodLocked):
			res.Rebuild = &RebuildItem{
				DraftUUID: res.Draft.UUID.String(), EntryNo: res.Draft.EntryNo,
				InvoiceUUID: inv.Uuid.String(), InvoiceNumber: inv.InvoiceNumber,
				Outcome: RebuildSkipped, Reason: SkipPeriodLocked,
			}
		case err != nil:
			response.InternalErr(w, r, err, "could not rebuild the invoice entry")
			return
		case found:
			res.Rebuild = &item
			if item.Outcome == RebuildRebuilt && h.audit != nil {
				actorID := p.UserInternal
				id := s.UUID
				h.audit.Record(r.Context(), &actorID, ActionInvoiceEntriesRebuilt, "engagement", &id, map[string]any{
					"engagement_uuid": s.UUID.String(), "period": res.Draft.Period, "invoice_uuid": inv.Uuid.String(),
					"draft_uuid": item.DraftUUID, "rebuilt": 1,
				}, r)
			}
		}
	}
	status := http.StatusOK
	if res.Outcome == OutcomeCreated {
		status = http.StatusCreated
	}
	response.JSON(w, r, status, res)
}

// postPeriod books every unbooked invoice of the entry period.
func (h *Handler) postPeriod(w http.ResponseWriter, r *http.Request) {
	s := engagementctx.Must(r.Context())
	p, _ := authctx.PrincipalFrom(r.Context())
	var body struct {
		Period string `json:"period"`
		// DocumentClass books only that class (e-Müstahsil page: mustahsil).
		DocumentClass string `json:"document_class"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&body); err != nil {
		response.Error(w, r, http.StatusBadRequest, "INVALID_BODY", "body must be {\"period\": \"YYYY-MM\"}")
		return
	}
	period := strings.TrimSpace(body.Period)
	if _, err := time.Parse("2006-01", period); err != nil {
		response.Error(w, r, http.StatusBadRequest, "INVALID_PERIOD", "period must be YYYY-MM")
		return
	}
	class := strings.TrimSpace(body.DocumentClass)
	if !validDocumentClass(class) {
		response.Error(w, r, http.StatusBadRequest, "INVALID_DOCUMENT_CLASS", "document_class must be invoice, smm, mustahsil or price_difference")
		return
	}
	items, err := h.svc.PostPeriod(r.Context(), s, p.UserInternal, period, class)
	if err != nil {
		response.InternalErr(w, r, err, "could not book the invoices")
		return
	}
	var created, refused int
	for _, it := range items {
		switch it.Outcome {
		case OutcomeCreated:
			created++
		case OutcomeRefused:
			refused++
		}
	}
	response.JSON(w, r, http.StatusOK, map[string]any{
		"period": period, "created": created, "refused": refused, "items": items, "groups": Groups(items),
	})
}

// validDocumentClass: empty (every class) or one of invoices.document_class.
func validDocumentClass(c string) bool {
	switch c {
	case "", "invoice", "smm", DocumentClassMustahsil, "price_difference":
		return true
	}
	return false
}

// invoice resolves the path invoice to its internal id.
func (h *Handler) invoice(w http.ResponseWriter, r *http.Request) (int64, bool) {
	inv, ok := h.loadInvoice(w, r)
	return inv.ID, ok
}

// loadInvoice loads the path invoice; false when it answered already.
func (h *Handler) loadInvoice(w http.ResponseWriter, r *http.Request) (db.Invoice, bool) {
	id, err := uuid.Parse(r.PathValue("invoiceUuid"))
	if err != nil {
		response.NotFound(w, r, "invoice not found")
		return db.Invoice{}, false
	}
	inv, err := h.svc.Invoice(r.Context(), engagementctx.Must(r.Context()), id)
	if errors.Is(err, ErrNotFound) {
		response.NotFound(w, r, "invoice not found")
		return db.Invoice{}, false
	}
	if err != nil {
		response.InternalErr(w, r, err, "could not load invoice")
		return db.Invoice{}, false
	}
	return inv, true
}
