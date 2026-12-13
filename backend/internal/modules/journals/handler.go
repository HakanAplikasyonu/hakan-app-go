package journals

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/accountingexport"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/middleware"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/authctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/jwt"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/ledger"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/orgctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/periodq"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rbac"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/pkg/response"
)

// Handler serves the journal draft and export routes (issue #143).
type Handler struct {
	svc   *Service
	files FileStore
	audit Auditor
}

// NewHandler builds the handler. files reads stored export files back.
func NewHandler(svc *Service, files FileStore) *Handler { return &Handler{svc: svc, files: files} }

// Auditor records an audit event (activity.Recorder).
type Auditor interface {
	Record(ctx context.Context, actorID *int64, action, resource string, resourceUUID *uuid.UUID, payload map[string]any, r *http.Request)
}

// WithAudit turns on the audit record of applied and undone account
// changes (#1154).
func (h *Handler) WithAudit(a Auditor) *Handler {
	h.audit = a
	return h
}

// RegisterRoutes mounts the routes. Engagement routes go through the
// active-engagement chain. A nil resolver (tenancy off) or handler registers
// nothing.
func RegisterRoutes(mux *http.ServeMux, tokens *jwt.Manager, loader middleware.IdentityLoader,
	orgResolver orgctx.Resolver, engResolver engagementctx.Resolver, h *Handler,
	scope func(http.Handler) http.Handler,
) {
	if orgResolver == nil || engResolver == nil || h == nil {
		return
	}
	authn := middleware.Authenticate(tokens, loader)
	org := middleware.RequireOrganization(orgResolver)
	eng := middleware.RequireEngagement(engResolver)
	tenant := func(perm string, fn http.HandlerFunc) http.Handler {
		return middleware.Chain(fn, authn, org, middleware.RequireTenantPermission(perm))
	}
	engaged := func(perm string, fn http.HandlerFunc) http.Handler {
		return middleware.Chain(fn, authn, org, middleware.RequireTenantPermission(perm), eng)
	}
	// Routes reading export_settings (enforced, issue #166) run in one row
	// level security transaction.
	scoped := func(perm string, fn http.HandlerFunc) http.Handler {
		if scope == nil {
			return engaged(perm, fn)
		}
		return middleware.Chain(fn, authn, org, middleware.RequireTenantPermission(perm), eng, scope)
	}
	read, write, export := rbac.PermTenantJournalsRead, rbac.PermTenantJournalsWrite, rbac.PermTenantJournalsExport
	approve := rbac.PermTenantJournalsApprove
	mux.Handle("GET /v1/tenant/export-drivers", tenant(read, h.drivers))
	// Office-wide export settings (#466): integrators Luca fetches itself.
	mux.Handle("GET /v1/tenant/journal-export-settings", tenant(read, h.getOfficeSettings))
	mux.Handle("PUT /v1/tenant/journal-export-settings", tenant(export, h.putOfficeSettings))
	// Office-wide transfer overview (#574): pending entries per taxpayer
	// period and the latest transfers with their trial balance check.
	mux.Handle("GET /v1/tenant/journal-transfers", tenant(read, h.listOfficeTransfers))
	mux.Handle("GET /v1/tenant/journal-transfers/pending", tenant(read, h.listOfficePending))
	// Aktarımlar özeti (#1167): the month's vouchers per taxpayer and kind.
	mux.Handle("GET /v1/tenant/journal-transfers/kinds", tenant(read, h.officeMonthKinds))
	base := "/v1/tenant/engagements/{" + engagementctx.PathParam + "}"
	mux.Handle("GET "+base+"/journal-drafts", engaged(read, h.listDrafts))
	mux.Handle("POST "+base+"/journal-drafts", engaged(write, h.createDraft))
	mux.Handle("GET "+base+"/journal-drafts/{draftUuid}", engaged(read, h.getDraft))
	// Onay sorumlu müşavirde (#566): hazırlayan stajyer onaylayamaz.
	mux.Handle("POST "+base+"/journal-drafts/{draftUuid}/approve", engaged(approve, h.approve))
	// Onayı gerekçeyle geri al (#566): onaylayan yetki geri de alır.
	mux.Handle("POST "+base+"/journal-drafts/{draftUuid}/unapprove", engaged(approve, h.unapprove))
	mux.Handle("PATCH "+base+"/journal-drafts/{draftUuid}/lines/{lineNo}", engaged(write, h.setLineAccount))
	// Luca önizleme: the period's vouchers in Luca's columns, their issues
	// and the cari list; the bulk account fix of "same kind" lines.
	mux.Handle("GET "+base+"/journal-preview", engaged(read, h.preview))
	mux.Handle("POST "+base+"/journal-drafts/line-accounts", engaged(write, h.setLineAccounts))
	// Hesap kodu değişiklik önerisi (#1154): öner (önce / sonra), onayla
	// uygula, en son uygulananı geri al. Yalnız taslak satırlar değişir.
	changes := base + "/journal-account-changes"
	mux.Handle("GET "+changes, engaged(read, h.listAccountChanges))
	mux.Handle("POST "+changes, engaged(write, h.proposeAccountChange))
	mux.Handle("GET "+changes+"/{changeUuid}", engaged(read, h.getAccountChange))
	mux.Handle("POST "+changes+"/{changeUuid}/apply", engaged(write, h.applyAccountChange))
	mux.Handle("POST "+changes+"/{changeUuid}/undo", engaged(write, h.undoAccountChange))
	// Excel görünümü: the sheet the Luca driver writes for the period's
	// open vouchers, and that file itself (nothing is recorded or sent).
	mux.Handle("GET "+base+"/journal-preview/sheet", scoped(read, h.sheet))
	mux.Handle("GET "+base+"/journal-preview/sheet/file", scoped(read, h.sheetFile))
	mux.Handle("POST "+base+"/journal-drafts/{draftUuid}/reverse", engaged(export, h.reverse))
	// Aktarılmış fişin tamamen iptali (#710): aktarımdan çıkar, taslağa döner.
	mux.Handle("POST "+base+"/journal-drafts/{draftUuid}/cancel-export", engaged(export, h.cancelExport))

	// Fişe elle bağlanan kayıt (#710): fatura ya da banka hareketi.
	links := base + "/journal-drafts/{draftUuid}/links"
	mux.Handle("PUT "+links+"/invoices/{invoiceUuid}", engaged(write, h.manualLink(LinkInvoice, "invoiceUuid", true)))
	mux.Handle("DELETE "+links+"/invoices/{invoiceUuid}", engaged(write, h.manualLink(LinkInvoice, "invoiceUuid", false)))
	mux.Handle("PUT "+links+"/bank-transactions/{transactionUuid}", engaged(write, h.manualLink(LinkBankTransaction, "transactionUuid", true)))
	mux.Handle("DELETE "+links+"/bank-transactions/{transactionUuid}", engaged(write, h.manualLink(LinkBankTransaction, "transactionUuid", false)))
	mux.Handle("PUT "+links+"/customers/{customerUuid}", engaged(write, h.manualLink(LinkCustomer, "customerUuid", true)))
	mux.Handle("DELETE "+links+"/customers/{customerUuid}", engaged(write, h.manualLink(LinkCustomer, "customerUuid", false)))
	// Fişe bağlanabilecek cari kartları (#710).
	mux.Handle("GET "+base+"/link-candidates/customers", engaged(read, h.customerCandidates))
	mux.Handle("GET "+base+"/journal-exports", engaged(read, h.listBatches))
	mux.Handle("POST "+base+"/journal-exports", scoped(export, h.export))
	// Pre-export check and the document → file trail (#466).
	mux.Handle("POST "+base+"/journal-exports/check", scoped(export, h.check))
	mux.Handle("GET "+base+"/journal-export-documents", engaged(read, h.listDocuments))
	mux.Handle("GET "+base+"/journal-exports/{batchUuid}", engaged(read, h.getBatch))
	mux.Handle("GET "+base+"/journal-exports/{batchUuid}/files/{fileName}", engaged(read, h.download))
	mux.Handle("GET "+base+"/journal-export-settings", scoped(read, h.getSettings))
	mux.Handle("PUT "+base+"/journal-export-settings", scoped(export, h.putSettings))

	// Transfers to the accounting program (#391). The office asks, closes,
	// cancels and retries (export); the desktop agent of the office claims
	// and reports delivery with its own agent permission.
	agent := rbac.PermTenantAgentsWrite
	mux.Handle("POST "+base+"/journal-exports/{batchUuid}/transfers", engaged(export, h.requestTransfer))
	mux.Handle("GET "+base+"/journal-transfers", engaged(read, h.listTransfers))
	mux.Handle("GET "+base+"/journal-transfers/{transferUuid}", engaged(read, h.getTransfer))
	mux.Handle("POST "+base+"/journal-transfers/{transferUuid}/claim", engaged(agent, h.claimTransfer))
	mux.Handle("POST "+base+"/journal-transfers/{transferUuid}/delivery", engaged(agent, h.deliverTransfer))
	mux.Handle("POST "+base+"/journal-transfers/{transferUuid}/complete", engaged(export, h.completeTransfer))
	mux.Handle("POST "+base+"/journal-transfers/{transferUuid}/cancel", engaged(export, h.cancelTransfer))
	mux.Handle("POST "+base+"/journal-transfers/{transferUuid}/retry", engaged(export, h.retryTransfer))
}

func (h *Handler) drivers(w http.ResponseWriter, r *http.Request) {
	ds := Drivers()
	sort.Slice(ds, func(i, j int) bool { return ds[i].Name < ds[j].Name })
	response.JSON(w, r, http.StatusOK, map[string]any{"items": ds})
}

func (h *Handler) listDrafts(w http.ResponseWriter, r *http.Request) {
	s := engagementctx.Must(r.Context())
	q := r.URL.Query()
	limit, offset := paging(q.Get("limit"), q.Get("offset"))
	status := strings.TrimSpace(q.Get("status"))
	switch status {
	case "", "draft", "approved", "exported":
	default:
		response.BadRequest(w, r, "INVALID_STATUS", "status must be draft, approved or exported")
		return
	}
	page, err := h.svc.ListDrafts(r.Context(), s, DraftFilter{Period: strings.TrimSpace(q.Get("period")), Status: status, Limit: limit, Offset: offset})
	if err != nil {
		response.InternalErr(w, r, err, "could not list journal drafts")
		return
	}
	response.JSON(w, r, http.StatusOK, page)
}

func (h *Handler) createDraft(w http.ResponseWriter, r *http.Request) {
	s := engagementctx.Must(r.Context())
	p, _ := authctx.PrincipalFrom(r.Context())
	var in DraftInput
	if err := json.NewDecoder(io.LimitReader(r.Body, 4<<20)).Decode(&in); err != nil {
		response.BadRequest(w, r, "INVALID_BODY", "request body is not a valid journal draft")
		return
	}
	d, err := h.svc.CreateDraft(r.Context(), s, p.UserInternal, in)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusCreated, d)
}

func (h *Handler) getDraft(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "draftUuid")
	if !ok {
		return
	}
	d, err := h.svc.GetDraft(r.Context(), engagementctx.Must(r.Context()), id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, d)
}

func (h *Handler) approve(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "draftUuid")
	if !ok {
		return
	}
	// Gövde isteğe bağlı: {"confirm_warnings": true, "note": "..."} (#669);
	// mükerrer fiş için {"send_duplicate": true, "reason": "..."} (#710).
	var in struct {
		ConfirmWarnings bool   `json:"confirm_warnings"`
		Note            string `json:"note"`
		SendDuplicate   bool   `json:"send_duplicate"`
		Reason          string `json:"reason"`
	}
	if r.ContentLength != 0 {
		if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&in); err != nil && !errors.Is(err, io.EOF) {
			response.BadRequest(w, r, "INVALID_BODY", "body must be {\"confirm_warnings\": true, \"note\": \"...\"}")
			return
		}
	}
	if len(in.Note) > 1000 || len(in.Reason) > 1000 {
		response.BadRequest(w, r, "INVALID_BODY", "note and reason must be at most 1000 characters")
		return
	}
	s := engagementctx.Must(r.Context())
	p, _ := authctx.PrincipalFrom(r.Context())
	if err := h.svc.ApproveWith(r.Context(), s, p.UserInternal, id, Confirmation{
		Confirmed: in.ConfirmWarnings, Note: in.Note, SendDuplicate: in.SendDuplicate, Reason: in.Reason,
	}); err != nil {
		h.fail(w, r, err)
		return
	}
	d, err := h.svc.GetDraft(r.Context(), s, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, d)
}

// unapprove: POST .../journal-drafts/{draftUuid}/unapprove {"reason": "..."}.
func (h *Handler) unapprove(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "draftUuid")
	if !ok {
		return
	}
	var in struct {
		Reason string `json:"reason"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&in); err != nil {
		response.BadRequest(w, r, "INVALID_BODY", "body must be {\"reason\": \"...\"}")
		return
	}
	s := engagementctx.Must(r.Context())
	p, _ := authctx.PrincipalFrom(r.Context())
	if err := h.svc.Unapprove(r.Context(), s, p.UserInternal, id, in.Reason); err != nil {
		h.fail(w, r, err)
		return
	}
	d, err := h.svc.GetDraft(r.Context(), s, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, d)
}

// setLineAccount: kontrol ekranında satırın hesap kodu ve / veya tutarı
// düzeltilir (#566). Gövde: {"account"?, "debit"?, "credit"?}; en az biri.
// manualLink links or unlinks the path record to the draft by hand (#710).
func (h *Handler) manualLink(kind, param string, on bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathUUID(w, r, "draftUuid")
		if !ok {
			return
		}
		target, ok := pathUUID(w, r, param)
		if !ok {
			return
		}
		linked, err := h.svc.SetManualLink(r.Context(), engagementctx.Must(r.Context()), id, kind, target, on)
		if err != nil {
			h.fail(w, r, err)
			return
		}
		response.JSON(w, r, http.StatusOK, map[string]any{"kind": kind, "uuid": target, "linked": linked})
	}
}

func (h *Handler) customerCandidates(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if len([]rune(q)) > 100 {
		response.BadRequest(w, r, response.CodeValidationError, "q is at most 100 characters")
		return
	}
	limit := int32(200)
	if l := r.URL.Query().Get("limit"); l != "" {
		limit, _ = paging(l, "")
	}
	items, err := h.svc.CustomerCandidates(r.Context(), engagementctx.Must(r.Context()), q, limit)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) setLineAccount(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "draftUuid")
	if !ok {
		return
	}
	line, err := strconv.ParseInt(r.PathValue("lineNo"), 10, 32)
	if err != nil || line < 1 {
		response.BadRequest(w, r, "INVALID_LINE", "lineNo must be a positive integer")
		return
	}
	var in struct {
		Account     string           `json:"account"`
		Debit       *decimal.Decimal `json:"debit"`
		Credit      *decimal.Decimal `json:"credit"`
		Description *string          `json:"description"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&in); err != nil {
		response.BadRequest(w, r, "INVALID_BODY", "body must be {\"account\": \"770.01\"}, {\"debit\": \"100.00\", \"credit\": \"0\"} and / or {\"description\": \"…\"}")
		return
	}
	amounts := in.Debit != nil || in.Credit != nil
	if strings.TrimSpace(in.Account) == "" && !amounts && in.Description == nil {
		response.BadRequest(w, r, "INVALID_BODY", "account, debit / credit or description is required")
		return
	}
	s := engagementctx.Must(r.Context())
	if in.Description != nil {
		if err := h.svc.SetLineDescription(r.Context(), s, id, int32(line), *in.Description); err != nil {
			h.fail(w, r, err)
			return
		}
	}
	if amounts {
		var debit, credit decimal.Decimal
		if in.Debit != nil {
			debit = *in.Debit
		}
		if in.Credit != nil {
			credit = *in.Credit
		}
		if err := h.svc.SetLineAmounts(r.Context(), s, id, int32(line), debit, credit); err != nil {
			h.fail(w, r, err)
			return
		}
	}
	if strings.TrimSpace(in.Account) != "" {
		if err := h.svc.SetLineAccount(r.Context(), s, id, int32(line), in.Account); err != nil {
			h.fail(w, r, err)
			return
		}
	}
	d, err := h.svc.GetDraft(r.Context(), s, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, d)
}

func (h *Handler) reverse(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "draftUuid")
	if !ok {
		return
	}
	var in struct {
		Reason string `json:"reason"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&in); err != nil {
		response.BadRequest(w, r, "INVALID_BODY", "body must be {\"reason\": \"...\"}")
		return
	}
	s := engagementctx.Must(r.Context())
	p, _ := authctx.PrincipalFrom(r.Context())
	if err := h.svc.Reverse(r.Context(), s, p.UserInternal, id, in.Reason); err != nil {
		h.fail(w, r, err)
		return
	}
	d, err := h.svc.GetDraft(r.Context(), s, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, d)
}

// cancelExport cancels an exported entry completely (#710). It takes the
// entry out of its export (export permission, the route) and back to draft
// (approve permission, checked here).
func (h *Handler) cancelExport(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "draftUuid")
	if !ok {
		return
	}
	if org, ok := orgctx.From(r.Context()); !ok || !org.Has(rbac.PermTenantJournalsApprove) {
		response.Forbidden(w, r, "Missing permission: "+rbac.PermTenantJournalsApprove)
		return
	}
	var in struct {
		Reason string `json:"reason"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&in); err != nil {
		response.BadRequest(w, r, "INVALID_BODY", "body must be {\"reason\": \"...\"}")
		return
	}
	s := engagementctx.Must(r.Context())
	p, _ := authctx.PrincipalFrom(r.Context())
	if err := h.svc.CancelExport(r.Context(), s, p.UserInternal, id, in.Reason); err != nil {
		h.fail(w, r, err)
		return
	}
	d, err := h.svc.GetDraft(r.Context(), s, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, d)
}

func (h *Handler) listBatches(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, offset := paging(q.Get("limit"), q.Get("offset"))
	items, err := h.svc.ListBatches(r.Context(), engagementctx.Must(r.Context()), limit, offset)
	if err != nil {
		response.InternalErr(w, r, err, "could not list exports")
		return
	}
	response.JSON(w, r, http.StatusOK, map[string]any{"items": items, "limit": limit, "offset": offset})
}

func (h *Handler) export(w http.ResponseWriter, r *http.Request) {
	s := engagementctx.Must(r.Context())
	p, _ := authctx.PrincipalFrom(r.Context())
	var in ExportInput
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&in); err != nil {
		response.BadRequest(w, r, "INVALID_BODY", "request body is not a valid export request")
		return
	}
	if strings.TrimSpace(in.Driver) == "" {
		response.BadRequest(w, r, "DRIVER_REQUIRED", "driver is required (see GET /v1/tenant/export-drivers)")
		return
	}
	if in.Period == "" && len(in.Drafts) == 0 {
		response.BadRequest(w, r, "SELECTION_REQUIRED", "give a period or the drafts to export")
		return
	}
	b, err := h.svc.Export(r.Context(), s, p.UserInternal, in)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusCreated, b)
}

// check is the pre-export check: same body as export, nothing is written.
func (h *Handler) check(w http.ResponseWriter, r *http.Request) {
	var in ExportInput
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&in); err != nil {
		response.BadRequest(w, r, "INVALID_BODY", "request body is not a valid export request")
		return
	}
	if strings.TrimSpace(in.Driver) == "" {
		response.BadRequest(w, r, "DRIVER_REQUIRED", "driver is required (see GET /v1/tenant/export-drivers)")
		return
	}
	if in.Period == "" && len(in.Drafts) == 0 {
		response.BadRequest(w, r, "SELECTION_REQUIRED", "give a period or the drafts to export")
		return
	}
	v, err := h.svc.Check(r.Context(), engagementctx.Must(r.Context()), in)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, v)
}

// listDocuments is the document → file trail of the export history.
func (h *Handler) listDocuments(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, offset := paging(q.Get("limit"), q.Get("offset"))
	f := DocumentFilter{Q: q.Get("q"), Limit: limit, Offset: offset}
	if b := strings.TrimSpace(q.Get("batch")); b != "" {
		id, err := uuid.Parse(b)
		if err != nil {
			response.BadRequest(w, r, "INVALID_BATCH", "batch must be an export uuid")
			return
		}
		f.Batch = &id
	}
	items, err := h.svc.ListDocuments(r.Context(), engagementctx.Must(r.Context()), f)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, map[string]any{"items": items, "limit": limit, "offset": offset})
}

func (h *Handler) getOfficeSettings(w http.ResponseWriter, r *http.Request) {
	org := orgctx.Must(r.Context())
	st, err := h.svc.GetOfficeSettings(r.Context(), org.ID)
	if err != nil {
		response.InternalErr(w, r, err, "could not load office export settings")
		return
	}
	response.JSON(w, r, http.StatusOK, st)
}

func (h *Handler) putOfficeSettings(w http.ResponseWriter, r *http.Request) {
	org := orgctx.Must(r.Context())
	var in OfficeSettings
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&in); err != nil {
		response.BadRequest(w, r, "INVALID_BODY", "request body is not valid office export settings")
		return
	}
	p, _ := authctx.PrincipalFrom(r.Context())
	st, err := h.svc.SaveOfficeSettings(r.Context(), org.ID, p.UserInternal, in)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, st)
}

func (h *Handler) getBatch(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "batchUuid")
	if !ok {
		return
	}
	b, err := h.svc.GetBatch(r.Context(), engagementctx.Must(r.Context()), id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, b)
}

func (h *Handler) download(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "batchUuid")
	if !ok {
		return
	}
	if h.files == nil {
		response.NotFound(w, r, "file storage is not configured")
		return
	}
	f, rc, err := h.svc.OpenFile(r.Context(), engagementctx.Must(r.Context()), id, r.PathValue("fileName"), h.files)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	defer func() { _ = rc.Close() }()
	ct := f.ContentType
	if ct == "" {
		ct = "application/octet-stream"
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", f.Name))
	if f.Size > 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(f.Size, 10))
	}
	w.Header().Set("Cache-Control", "private, no-store")
	_, _ = io.Copy(w, rc)
}

func (h *Handler) getSettings(w http.ResponseWriter, r *http.Request) {
	st, err := h.svc.GetSettings(r.Context(), engagementctx.Must(r.Context()))
	if err != nil {
		response.InternalErr(w, r, err, "could not load export settings")
		return
	}
	response.JSON(w, r, http.StatusOK, st)
}

func (h *Handler) putSettings(w http.ResponseWriter, r *http.Request) {
	var in SettingsInput
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&in); err != nil {
		response.BadRequest(w, r, "INVALID_BODY", "request body is not valid export settings")
		return
	}
	p, _ := authctx.PrincipalFrom(r.Context())
	st, err := h.svc.SaveSettings(r.Context(), engagementctx.Must(r.Context()), p.UserInternal, in)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, st)
}

// fail maps service errors to HTTP. A blocked export lists its issues as
// error details (code = issue code, field = entry/line).
func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	var blocked *BlockedError
	var draftBlocked *DraftBlockedError
	var needsConfirm *DraftNeedsConfirmationError
	var duplicate *DraftDuplicateError
	switch {
	case errors.As(err, &duplicate):
		details := make([]response.Detail, 0, len(duplicate.Issues))
		for _, is := range duplicate.Issues {
			details = append(details, response.Detail{Code: is.Code})
		}
		response.ErrorWithDetails(w, r, http.StatusConflict, "JOURNAL_DUPLICATE",
			"the draft's source document is in another entry; send it anyway with send_duplicate and a reason", details)
	case errors.As(err, &needsConfirm):
		details := make([]response.Detail, 0, len(needsConfirm.Issues))
		for _, is := range needsConfirm.Issues {
			details = append(details, response.Detail{Code: is.Code})
		}
		response.ErrorWithDetails(w, r, http.StatusConflict, "JOURNAL_NEEDS_CONFIRMATION",
			"the draft has warnings (missing document / possible duplicate); approve with confirm_warnings", details)
	case errors.As(err, &draftBlocked):
		details := make([]response.Detail, 0, len(draftBlocked.Issues))
		for _, is := range draftBlocked.Issues {
			field := ""
			if is.LineNo > 0 {
				field = fmt.Sprintf("line %d", is.LineNo)
			}
			details = append(details, response.Detail{Field: field, Code: is.Code, Message: is.Account})
		}
		response.ErrorWithDetails(w, r, http.StatusUnprocessableEntity, "JOURNAL_BLOCKED", "the draft has blocking issues", details)
	case errors.As(err, &blocked):
		details := make([]response.Detail, 0, len(blocked.Issues))
		for _, is := range blocked.Issues {
			details = append(details, response.Detail{Field: issueField(is), Code: is.Code, Message: issueMessage(is)})
		}
		response.ErrorWithDetails(w, r, http.StatusUnprocessableEntity, "EXPORT_BLOCKED", "export blocked by validation issues", details)
	case errors.Is(err, ErrNotFound):
		response.NotFound(w, r, "not found")
	case errors.Is(err, ErrPrefixRequired):
		response.BadRequest(w, r, "ACCOUNT_PREFIX_REQUIRED",
			"account_prefix is required: the start of the current account code keeps cash, bank and VAT lines from changing by mistake")
	case errors.Is(err, ErrNoMatchingLines):
		response.Error(w, r, http.StatusUnprocessableEntity, "NO_MATCHING_LINES", "no draft line matches the filter")
	case errors.Is(err, ErrTooManyLines):
		response.Error(w, r, http.StatusUnprocessableEntity, "TOO_MANY_LINES", err.Error())
	case errors.Is(err, ErrAccountNotInPlan):
		response.Error(w, r, http.StatusUnprocessableEntity, "ACCOUNT_NOT_IN_PLAN", "the target account is not in the account plan")
	case errors.Is(err, ErrAccountIsParent):
		response.Error(w, r, http.StatusUnprocessableEntity, "ACCOUNT_IS_PARENT", "the target account has sub accounts")
	case errors.Is(err, ErrChangeState):
		response.Conflict(w, r, "CHANGE_STATE", "the change was already applied or undone")
	case errors.Is(err, ErrChangeNotLatest):
		response.Conflict(w, r, "CHANGE_NOT_LATEST", "only the latest applied change can be undone")
	case errors.Is(err, ErrPeriodLocked):
		response.Conflict(w, r, "PERIOD_LOCKED", "the period is locked")
	case errors.Is(err, ledger.ErrNotBalanceSheet):
		response.Conflict(w, r, "LEDGER_NOT_BALANCE_SHEET", "the taxpayer keeps an income/expense book; journal entries are not created")
	case errors.Is(err, ErrInvalidIntegrator):
		response.BadRequest(w, r, "INVALID_INTEGRATOR", err.Error())
	case errors.Is(err, ErrInvalidLineMode):
		response.BadRequest(w, r, "INVALID_LINE_MODE", err.Error())
	case errors.Is(err, ErrUnbalanced):
		response.Error(w, r, http.StatusUnprocessableEntity, "JOURNAL_UNBALANCED", err.Error())
	case errors.Is(err, ErrReasonRequired):
		response.BadRequest(w, r, "REASON_REQUIRED", "a reason is required")
	case errors.Is(err, ErrLineFromSource):
		response.Conflict(w, r, "LINE_FROM_SOURCE", err.Error())
	case errors.Is(err, ErrInvalid):
		response.BadRequest(w, r, "INVALID_DRAFT", err.Error())
	case errors.Is(err, ErrNotExported):
		response.Conflict(w, r, "NOT_EXPORTED", "entry is not in a live export")
	case errors.Is(err, ErrNotApproved):
		response.Conflict(w, r, "NOT_APPROVED", "entry is not approved")
	case errors.Is(err, ErrAlreadyExported):
		response.Conflict(w, r, "ALREADY_EXPORTED", "entry already exported; reverse it first")
	case errors.Is(err, ErrNothingToExport):
		response.Error(w, r, http.StatusUnprocessableEntity, "NOTHING_TO_EXPORT", "no approved entries to export")
	case errors.Is(err, ErrTransferExists):
		response.Conflict(w, r, "TRANSFER_EXISTS", "the export already has an open or imported transfer")
	case errors.Is(err, ErrTransferState):
		response.Conflict(w, r, "TRANSFER_STATE", "the transfer is not in a state that allows this")
	case errors.Is(err, ErrTransferDriver):
		response.Error(w, r, http.StatusUnprocessableEntity, "TRANSFER_UNSUPPORTED", "exports of this program cannot be transferred")
	case errors.Is(err, ErrTransferReversed):
		response.Error(w, r, http.StatusUnprocessableEntity, "TRANSFER_REVERSED", "every entry of the export was reversed")
	case errors.Is(err, ErrAgentUnknown):
		response.Error(w, r, http.StatusUnprocessableEntity, "AGENT_UNKNOWN", "desktop agent not found or revoked")
	case errors.Is(err, ErrTransferInvalid):
		response.BadRequest(w, r, "INVALID_TRANSFER", err.Error())
	case errors.Is(err, accountingexport.ErrUnknownDriver), errors.Is(err, accountingexport.ErrTemplate):
		response.BadRequest(w, r, "UNKNOWN_DRIVER", err.Error())
	default:
		response.InternalErr(w, r, err, "journal operation failed")
	}
}

func issueField(is accountingexport.Issue) string {
	switch {
	case is.EntryNo != "" && is.Line > 0:
		return fmt.Sprintf("entry:%s/line:%d", is.EntryNo, is.Line)
	case is.EntryNo != "":
		return "entry:" + is.EntryNo
	}
	return ""
}

func issueMessage(is accountingexport.Issue) string {
	if len(is.Params) == 0 {
		return is.Severity
	}
	b, _ := json.Marshal(is.Params)
	return string(b)
}

// preview: GET .../journal-preview?period=YYYY-MM[&kind=…][&problems=true].
func (h *Handler) preview(w http.ResponseWriter, r *http.Request) {
	s := engagementctx.Must(r.Context())
	q := r.URL.Query()
	period := strings.TrimSpace(q.Get("period"))
	if !periodq.Valid(period) {
		response.Error(w, r, http.StatusBadRequest, periodq.CodeInvalid, "period (YYYY-MM) is required")
		return
	}
	kind := strings.TrimSpace(q.Get("kind"))
	if kind != "" && !slices.Contains(PreviewKinds, kind) {
		response.BadRequest(w, r, "INVALID_KIND", "kind must be one of "+strings.Join(PreviewKinds, ", "))
		return
	}
	f := PreviewFilter{Period: period, Kind: kind, Problems: q.Get("problems") == "true", Limit: PreviewMaxPage}
	if v, err := strconv.Atoi(q.Get("limit")); err == nil && v > 0 && v <= PreviewMaxPage {
		f.Limit = int32(v) //nolint:gosec // bounded
	}
	if v, err := strconv.Atoi(q.Get("offset")); err == nil && v >= 0 && v <= 1_000_000 {
		f.Offset = int32(v) //nolint:gosec // bounded
	}
	out, err := h.svc.Preview(r.Context(), s, f)
	if err != nil {
		response.InternalErr(w, r, err, "could not build the journal preview")
		return
	}
	response.JSON(w, r, http.StatusOK, out)
}

// setLineAccounts: POST .../journal-drafts/line-accounts
// {"account": "770.01", "lines": [{"draft": uuid, "line_no": 2}, …]}.
func (h *Handler) setLineAccounts(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Account string    `json:"account"`
		Lines   []LineRef `json:"lines"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&in); err != nil {
		response.BadRequest(w, r, "INVALID_BODY", "body must be {\"account\": \"770.01\", \"lines\": [{\"draft\": uuid, \"line_no\": 1}]}")
		return
	}
	res, err := h.svc.SetLineAccounts(r.Context(), engagementctx.Must(r.Context()), in.Lines, in.Account)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, res)
}

func pathUUID(w http.ResponseWriter, r *http.Request, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue(name))
	if err != nil {
		response.NotFound(w, r, "not found")
		return uuid.UUID{}, false
	}
	return id, true
}

func paging(l, o string) (limit, offset int32) {
	limit = 50
	if v, err := strconv.Atoi(l); err == nil && v > 0 && v <= 200 {
		limit = int32(v) //nolint:gosec // bounded
	}
	if v, err := strconv.Atoi(o); err == nil && v >= 0 && v <= 1_000_000 {
		offset = int32(v) //nolint:gosec // bounded
	}
	return limit, offset
}
