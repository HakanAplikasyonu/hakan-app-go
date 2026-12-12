package statement

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/middleware"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/jwt"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/orgctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rbac"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/pkg/response"
)

// MaxFileBytes: bank statements are small; 20 MB like other attachments.
const MaxFileBytes = 20 << 20

// Handler serves /v1/tenant/engagements/{engagementUuid}/bank-statements.
type Handler struct {
	im      *Importer
	bank    *banking.Service
	q       *db.Queries
	arrived ArrivalCloser
	matcher PeriodMatcher
}

// ArrivalCloser completes the open statement requests whose statement has
// now arrived (banking/coverage).
type ArrivalCloser interface {
	CloseArrived(ctx context.Context, scope engagementctx.Scope) (int, error)
}

// PeriodMatcher matches a period's movements to invoices and refreshes the
// bank controls (banking/matching).
type PeriodMatcher interface {
	MatchPeriod(ctx context.Context, scope engagementctx.Scope, period string) error
}

// WithMatcher runs the invoice matching for the imported periods after an
// import, so the movements arrive with their suggestions (and the account
// suggestion that follows sees the matched invoice's cari).
func (h *Handler) WithMatcher(m PeriodMatcher) *Handler {
	h.matcher = m
	return h
}

// ImportPeriods: the months (YYYY-MM, at most 12 per account) in which the
// import added movements.
func ImportPeriods(rep Report) []string {
	seen := map[string]bool{}
	var out []string
	for _, a := range rep.Accounts {
		if a.Inserted == 0 {
			continue
		}
		from, err1 := time.Parse("2006-01-02", a.From)
		to, err2 := time.Parse("2006-01-02", a.To)
		if err1 != nil || err2 != nil || to.Before(from) {
			continue
		}
		m := time.Date(from.Year(), from.Month(), 1, 0, 0, 0, 0, time.UTC)
		for i := 0; i < 12 && !m.After(to); i++ {
			if p := m.Format("2006-01"); !seen[p] {
				seen[p] = true
				out = append(out, p)
			}
			m = m.AddDate(0, 1, 0)
		}
	}
	sort.Strings(out)
	return out
}

// NewHandler builds the handler.
func NewHandler(im *Importer, bank *banking.Service, q *db.Queries) *Handler {
	return &Handler{im: im, bank: bank, q: q}
}

// WithArrivals closes the open statement requests after an import (the
// taxpayer is not reminded of a statement the office already has).
func (h *Handler) WithArrivals(c ArrivalCloser) *Handler {
	h.arrived = c
	return h
}

// RegisterRoutes mounts the statement routes behind the active-engagement
// chain. A nil resolver (tenancy off) or nil handler registers nothing.
func RegisterRoutes(mux *http.ServeMux, tokens *jwt.Manager, loader middleware.IdentityLoader,
	orgResolver orgctx.Resolver, engResolver engagementctx.Resolver, h *Handler,
) {
	if orgResolver == nil || engResolver == nil || h == nil {
		return
	}
	authn := middleware.Authenticate(tokens, loader)
	org := middleware.RequireOrganization(orgResolver)
	eng := middleware.RequireEngagement(engResolver)
	read := middleware.RequireTenantPermission(rbac.PermTenantBankRead)
	write := middleware.RequireTenantPermission(rbac.PermTenantBankWrite)
	base := "/v1/tenant/engagements/{" + engagementctx.PathParam + "}/bank-statements"
	mux.Handle("POST "+base, middleware.Chain(http.HandlerFunc(h.upload), authn, org, write, eng))
	// Fotoğraf / taranmış ekstre (#1167): sayfalar okunur, kontrol için döner.
	mux.Handle("POST "+base+"/photo-read", middleware.Chain(http.HandlerFunc(h.photoRead), authn, org, write, eng))
	mux.Handle("DELETE "+base+"/{importId}", middleware.Chain(http.HandlerFunc(h.undo), authn, org, write, eng))
	// WhatsApp'tan gelip kontrol bekleyen ekstreler (#1167).
	mux.Handle("GET "+base+"/reviews", middleware.Chain(http.HandlerFunc(h.listReviews), authn, org, read, eng))
	mux.Handle("GET "+base+"/reviews/{reviewUuid}/file", middleware.Chain(http.HandlerFunc(h.reviewFile), authn, org, read, eng))
	mux.Handle("POST "+base+"/reviews/{reviewUuid}/dismiss", middleware.Chain(http.HandlerFunc(h.dismissReview), authn, org, write, eng))
	boxes := "/v1/tenant/engagements/{" + engagementctx.PathParam + "}/cash-boxes"
	mux.Handle("GET "+boxes, middleware.Chain(http.HandlerFunc(h.listCashBoxes), authn, org, read, eng))
	mux.Handle("POST "+boxes, middleware.Chain(http.HandlerFunc(h.createCashBox), authn, org, write, eng))
	mux.Handle("PATCH "+boxes+"/{cashBoxUuid}", middleware.Chain(http.HandlerFunc(h.updateCashBox), authn, org, write, eng))
	txs := "/v1/tenant/engagements/{" + engagementctx.PathParam + "}/bank-transactions"
	mux.Handle("GET "+txs, middleware.Chain(http.HandlerFunc(h.listTransactions), authn, org, read, eng))
	mux.Handle("GET "+txs+"/export", middleware.Chain(http.HandlerFunc(h.exportTransactions), authn, org, read, eng))
	// Ekstre bakiye kontrolü (#570): açılış + giriş − çıkış = kapanış mı.
	mux.Handle("GET /v1/tenant/engagements/{"+engagementctx.PathParam+"}/bank-balance-check", middleware.Chain(http.HandlerFunc(h.balanceChecks), authn, org, read, eng))
	// Hesap kartları (#53 denetim): yılın ayları, kapanış ve bakiye kontrolü.
	mux.Handle("GET /v1/tenant/engagements/{"+engagementctx.PathParam+"}/bank-account-cards", middleware.Chain(http.HandlerFunc(h.accountCards), authn, org, read, eng))
	// Luca "Banka Ekstreleri" CSV (#465): file, history and mapping guide.
	luca := "/v1/tenant/engagements/{" + engagementctx.PathParam + "}/bank-statement-exports"
	mux.Handle("POST "+luca, middleware.Chain(http.HandlerFunc(h.lucaExport), authn, org, read, eng))
	mux.Handle("GET "+luca, middleware.Chain(http.HandlerFunc(h.lucaExports), authn, org, read, eng))
	mux.Handle("GET "+luca+"/guide", middleware.Chain(http.HandlerFunc(h.lucaGuide), authn, org, read, eng))
	// Office statement templates (#383): no engagement, the office's layouts.
	tpl := "/v1/tenant/bank-statement-templates"
	mux.Handle("GET "+tpl, middleware.Chain(http.HandlerFunc(h.listTemplates), authn, org, read))
	mux.Handle("POST "+tpl, middleware.Chain(http.HandlerFunc(h.saveTemplate), authn, org, write))
	mux.Handle("POST "+tpl+"/analyze", middleware.Chain(http.HandlerFunc(h.analyze), authn, org, write))
	mux.Handle("DELETE "+tpl+"/{templateUuid}", middleware.Chain(http.HandlerFunc(h.deleteTemplate), authn, org, write))
}

// upload: multipart "file", optional "cash_box_uuid" (when the file names no
// account) and ?preview=true for the dry run (23 §2 step 4).
func (h *Handler) upload(w http.ResponseWriter, r *http.Request) {
	scope := engagementctx.Must(r.Context())
	r.Body = http.MaxBytesReader(w, r.Body, MaxFileBytes+(1<<20))
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		response.Error(w, r, http.StatusRequestEntityTooLarge, "UPLOAD_TOO_LARGE", "file is too large or the form is invalid")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		response.Error(w, r, http.StatusBadRequest, "FILE_REQUIRED", "multipart field \"file\" is required")
		return
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(io.LimitReader(file, MaxFileBytes+1))
	if err != nil || len(data) == 0 {
		response.Error(w, r, http.StatusBadRequest, "FILE_UNREADABLE", "could not read the file")
		return
	}
	if len(data) > MaxFileBytes {
		response.Error(w, r, http.StatusRequestEntityTooLarge, "UPLOAD_TOO_LARGE", "file is too large")
		return
	}
	req := Request{
		TaxpayerID: scope.TaxpayerID, OrganizationID: scope.OrganizationID, EngagementID: scope.ID,
		FileName: header.Filename, Data: data,
	}
	req.Preview, _ = strconv.ParseBool(r.URL.Query().Get("preview"))
	req.ReviewScanned, _ = strconv.ParseBool(r.FormValue("review_scanned"))
	// Önizlemede müşavirin kararı (#669 ekstre): kolon eşlemesi, dışarıda
	// bırakılan satırlar, düzeltilen hücreler.
	if v := r.FormValue("overrides"); v != "" {
		var o Overrides
		if err := json.Unmarshal([]byte(v), &o); err != nil {
			response.BadRequest(w, r, "INVALID_OVERRIDES", "overrides must be JSON {columns, skip_rows, edits}")
			return
		}
		if len(o.SkipRows) > MaxPreviewRows*5 || len(o.Edits) > 2000 {
			response.BadRequest(w, r, "INVALID_OVERRIDES", "too many skipped rows or edits")
			return
		}
		req.Overrides = &o
	}
	if v := r.FormValue("cash_box_uuid"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			response.BadRequest(w, r, "INVALID_CASH_BOX", "cash_box_uuid is not a uuid")
			return
		}
		box, err := h.q.GetCashBoxByUUID(r.Context(), db.GetCashBoxByUUIDParams{TaxpayerID: scope.TaxpayerID, Uuid: id})
		if errors.Is(err, pgx.ErrNoRows) {
			response.NotFound(w, r, "cash box not found")
			return
		} else if err != nil {
			response.InternalErr(w, r, err, "upload failed")
			return
		}
		req.CashBoxID = box.ID
	}
	// review_uuid (#1167): the import saves a statement that waited for
	// the office; it stops waiting once the import is kept.
	var review *uuid.UUID
	if v := r.FormValue("review_uuid"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			response.BadRequest(w, r, response.CodeValidationError, "review_uuid is not a uuid")
			return
		}
		review = &id
	}
	rep, err := h.im.Import(r.Context(), req)
	if err != nil {
		writeError(w, r, err, h.trackingOn(r.Context(), scope.OrganizationID))
		return
	}
	if review != nil && !req.Preview {
		// Best effort: the import is committed; a review left open is
		// dismissed by hand.
		_ = database.BestEffort(r.Context(), "bank_statement_review_close", func(ctx context.Context) error {
			err := h.im.CloseReview(ctx, scope.OrganizationID, scope.ID, *review, ReviewImported, &rep.ImportID)
			if errors.Is(err, ErrReviewNotFound) {
				return nil
			}
			return err
		})
	}
	status := http.StatusCreated
	if req.Preview {
		status = http.StatusOK
	} else if h.arrived != nil {
		// Best effort: the import is committed; a failure only leaves the
		// request open (the office closes it by hand).
		_ = database.BestEffort(r.Context(), "bank_statement_close_requests", func(ctx context.Context) error {
			_, err := h.arrived.CloseArrived(ctx, scope)
			return err
		})
	}
	if !req.Preview && h.matcher != nil {
		// Best effort too: a failed match leaves the movements unmatched;
		// the office runs it again from the movement screen.
		for _, p := range ImportPeriods(rep) {
			_ = database.BestEffort(r.Context(), "bank_statement_match", func(ctx context.Context) error {
				return h.matcher.MatchPeriod(ctx, scope, p)
			})
		}
	}
	response.JSON(w, r, status, rep)
}

func (h *Handler) undo(w http.ResponseWriter, r *http.Request) {
	scope := engagementctx.Must(r.Context())
	id, err := uuid.Parse(r.PathValue("importId"))
	if err != nil {
		response.NotFound(w, r, "import not found")
		return
	}
	n, err := h.bank.UndoImport(r.Context(), scope.TaxpayerID, id)
	var locked *banking.PeriodLockedError
	if errors.As(err, &locked) {
		// #1130: the upload's movements of a locked period stay.
		writePeriodLocked(w, r, locked.Period)
		return
	}
	if err != nil {
		response.InternalErr(w, r, err, "undo failed")
		return
	}
	response.JSON(w, r, http.StatusOK, map[string]any{"import_id": id, "deleted": n})
}

// trackingOn: the office has the missing statement follow-up on (the
// "Listeye ekle" suggestion is part of it). Unreadable settings count as on.
func (h *Handler) trackingOn(ctx context.Context, organizationID int64) bool {
	if organizationID <= 0 || h.q == nil {
		return false
	}
	org, err := h.q.GetOrganizationByID(ctx, organizationID)
	if err != nil {
		return true
	}
	return banking.StatementTrackingEnabled(org.Settings)
}

// suggestionDetails carries the "Listeye ekle" pre-fill as error details
// (code ADD_ACCOUNT): field iban, bank_id and currency, message the value.
func suggestionDetails(s *AccountSuggestion) []response.Detail {
	if s == nil {
		return nil
	}
	var out []response.Detail
	for _, kv := range [][2]string{{"iban", s.IBAN}, {"bank_id", s.BankID}, {"currency", s.Currency}} {
		if kv[1] != "" {
			out = append(out, response.Detail{Field: kv[0], Message: kv[1], Code: "ADD_ACCOUNT"})
		}
	}
	return out
}

// WriteImportError answers a failed import outside this handler (the
// WhatsApp extension's "Banka ekstresi olarak kaydet", #780), with the same
// codes and without the "Listeye ekle" pre-fill.
func WriteImportError(w http.ResponseWriter, r *http.Request, err error) {
	writeError(w, r, err, false)
}

// writeError answers a failed import. suggest adds the "Listeye ekle"
// pre-fill of an unknown account (office setting bank_statement_tracking).
func writeError(w http.ResponseWriter, r *http.Request, err error, suggest bool) {
	var ue *UnknownAccountError
	var re *AccountRequiredError
	switch {
	case errors.As(err, &ue):
		details := make([]response.Detail, len(ue.Accounts))
		for i, a := range ue.Accounts {
			details[i] = response.Detail{Field: "account", Message: maskAccount(a)}
		}
		if suggest {
			details = append(details, suggestionDetails(ue.Suggestion)...)
		}
		response.ErrorWithDetails(w, r, http.StatusUnprocessableEntity, "UNKNOWN_BANK_ACCOUNT",
			"the file names a bank account that is not defined for this taxpayer; add it first with POST .../cash-boxes", details)
	case errors.As(err, &re) && suggest && re.Suggestion != nil:
		response.ErrorWithDetails(w, r, http.StatusUnprocessableEntity, "BANK_ACCOUNT_REQUIRED",
			"the file names no account; send cash_box_uuid or add the bank's account", suggestionDetails(re.Suggestion))
	case errors.Is(err, ErrAccountRequired):
		response.Error(w, r, http.StatusUnprocessableEntity, "BANK_ACCOUNT_REQUIRED", "the file names no account; send cash_box_uuid")
	case errors.Is(err, ErrLegacyXLS):
		response.Error(w, r, http.StatusUnsupportedMediaType, "STATEMENT_XLS_LEGACY", "the Excel 97-2003 (.xls) file cannot be read (damaged or password protected); save it again in Excel or download CSV")
	case errors.Is(err, ErrUnsupported):
		response.Error(w, r, http.StatusUnsupportedMediaType, "UNSUPPORTED_FILE", "upload MT940, .xlsx, .xls, CSV or a text PDF statement")
	case errors.Is(err, ErrScannedPDF):
		response.Error(w, r, http.StatusUnprocessableEntity, "SCANNED_PDF", "the PDF has no text layer and its scanned pages could not be read; download the statement as Excel or CSV")
	case errors.Is(err, ErrPDFUnreadable):
		response.Error(w, r, http.StatusUnprocessableEntity, "PDF_UNREADABLE", "the PDF cannot be read; download the statement as Excel or CSV")
	case errors.Is(err, ErrInvalidOverrides):
		response.BadRequest(w, r, "INVALID_OVERRIDES", err.Error())
	case errors.Is(err, ErrLayoutUnknown):
		response.Error(w, r, http.StatusUnprocessableEntity, "STATEMENT_LAYOUT_UNKNOWN",
			"the columns of this file are not known; analyse it with POST /v1/tenant/bank-statement-templates/analyze and save a template")
	case errors.Is(err, ErrScannedNeedsReview):
		response.Error(w, r, http.StatusUnprocessableEntity, "SCANNED_PDF_REVIEW", "the PDF is scanned; read it with POST .../bank-statements/photo-read and send the reviewed table")
	case errors.Is(err, ErrPDFBalance):
		response.ErrorWithDetails(w, r, http.StatusUnprocessableEntity, "STATEMENT_BALANCE_MISMATCH", err.Error(), balanceDetails(err))
	case errors.Is(err, ErrPhotoUnreadable):
		response.Error(w, r, http.StatusUnprocessableEntity, "PHOTO_UNREADABLE", "the statement photo could not be read; upload the bank's PDF, Excel or CSV")
	case errors.Is(err, banking.ErrInvalidTransaction):
		response.Error(w, r, http.StatusUnprocessableEntity, "STATEMENT_INVALID_ROW", err.Error())
	default:
		var pe parseError
		if errors.As(err, &pe) {
			response.Error(w, r, http.StatusUnprocessableEntity, "STATEMENT_UNREADABLE", err.Error())
			return
		}
		response.InternalErr(w, r, err, "statement import failed")
	}
}

// writePeriodLocked is 409 PERIOD_LOCKED as the other manual paths of a
// locked period (#1130); the detail names the period for the screen.
func writePeriodLocked(w http.ResponseWriter, r *http.Request, period string) {
	response.ErrorWithDetails(w, r, http.StatusConflict, "PERIOD_LOCKED", "the period "+period+" is locked",
		[]response.Detail{{Field: "period", Message: period, Code: "PERIOD_LOCKED"}})
}

// balanceDetails names the movement at which the balance breaks (#1167):
// details with code BALANCE_BREAK, field row / page / date / amount /
// direction / expected / actual, the value in message. The description is
// left out (it may name a person).
func balanceDetails(err error) []response.Detail {
	var be *BalanceBreakError
	if !errors.As(err, &be) {
		return nil
	}
	kv := [][2]string{{"check", be.Gap.Code}, {"expected", be.Gap.Expected.StringFixed(2)}, {"actual", be.Gap.Actual.StringFixed(2)}}
	row := be.Row
	if be.Origin != nil {
		row = be.Origin.Row
		kv = append(kv, [2]string{"page", strconv.Itoa(be.Origin.Page)})
	}
	if row > 0 {
		kv = append(kv, [2]string{"row", strconv.Itoa(row)})
	}
	if be.Line != nil {
		kv = append(kv, [2]string{"date", be.Line.TransactionDate.Format("2006-01-02")},
			[2]string{"amount", be.Line.Amount}, [2]string{"direction", string(be.Line.Direction)})
	}
	out := make([]response.Detail, len(kv))
	for i, p := range kv {
		out[i] = response.Detail{Field: p[0], Message: p[1], Code: "BALANCE_BREAK"}
	}
	return out
}

// MaxPhotoBodyBytes bounds a photo-read request: up to MaxPhotoPages phone
// photos.
const MaxPhotoBodyBytes = 40 << 20

// photoRead: POST .../bank-statements/photo-read (#1167). Multipart "file"
// (1-10 photos of one statement in page order, or one scanned PDF) is read
// page by page; or "pages" (JSON, the reviewed pages) is only checked
// again. Nothing is written; the answer is the review (pages, summary and
// the row at which the balance breaks).
func (h *Handler) photoRead(w http.ResponseWriter, r *http.Request) {
	scope := engagementctx.Must(r.Context())
	r.Body = http.MaxBytesReader(w, r.Body, MaxPhotoBodyBytes)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		response.Error(w, r, http.StatusRequestEntityTooLarge, "UPLOAD_TOO_LARGE", "the photos are too large or the form is invalid")
		return
	}
	tpls, err := h.im.PhotoTemplates(r.Context(), scope.OrganizationID)
	if err != nil {
		response.InternalErr(w, r, err, "could not read the statement photos")
		return
	}
	var pages [][][]string
	if v := r.FormValue("pages"); v != "" {
		if err := json.Unmarshal([]byte(v), &pages); err != nil {
			response.BadRequest(w, r, "INVALID_OVERRIDES", "pages must be JSON [[[cell]]]")
			return
		}
	} else {
		var files [][]byte
		if r.MultipartForm != nil {
			for _, fh := range r.MultipartForm.File["file"] {
				if fh.Size > MaxFileBytes {
					response.Error(w, r, http.StatusRequestEntityTooLarge, "UPLOAD_TOO_LARGE", "a photo is too large")
					return
				}
				f, err := fh.Open()
				if err != nil {
					response.Error(w, r, http.StatusBadRequest, "FILE_UNREADABLE", "could not read the file")
					return
				}
				data, err := io.ReadAll(io.LimitReader(f, MaxFileBytes+1))
				_ = f.Close()
				if err != nil || len(data) == 0 {
					response.Error(w, r, http.StatusBadRequest, "FILE_UNREADABLE", "could not read the file")
					return
				}
				files = append(files, data)
			}
		}
		if len(files) == 0 {
			response.Error(w, r, http.StatusBadRequest, "FILE_REQUIRED", "multipart field \"file\" is required")
			return
		}
		if len(files) > MaxPhotoPages {
			response.BadRequest(w, r, "TOO_MANY_FILES", "send at most "+strconv.Itoa(MaxPhotoPages)+" photos of one statement")
			return
		}
		pages, err = h.im.ReadPhotoPages(r.Context(), PhotoReadRequest{
			OrganizationID: scope.OrganizationID, TaxpayerID: scope.TaxpayerID, Files: files})
		if err != nil {
			writeError(w, r, err, false)
			return
		}
	}
	rev, err := ReviewPhotoPages(pages, tpls)
	if errors.Is(err, ErrInvalidOverrides) {
		response.BadRequest(w, r, "INVALID_OVERRIDES", err.Error())
		return
	}
	if err != nil {
		response.Error(w, r, http.StatusUnprocessableEntity, "PHOTO_UNREADABLE", "no movement table was found in the photos; take them again or upload the bank's PDF, Excel or CSV")
		return
	}
	response.JSON(w, r, http.StatusOK, rev)
}

// listReviews: GET .../bank-statements/reviews (#1167): the statements that
// arrived (WhatsApp) and wait for the office, each with its read pages and
// the check of the review step.
func (h *Handler) listReviews(w http.ResponseWriter, r *http.Request) {
	scope := engagementctx.Must(r.Context())
	items, err := h.im.PendingReviews(r.Context(), scope.OrganizationID, scope.ID)
	if err != nil {
		response.InternalErr(w, r, err, "could not list the statements to check")
		return
	}
	response.JSON(w, r, http.StatusOK, map[string]any{"items": items, "total": len(items)})
}

// reviewFile: GET .../bank-statements/reviews/{reviewUuid}/file (#1167):
// the kept file of a statement that could not be read (reason UNREADABLE),
// to read it again from the panel. Always a download.
func (h *Handler) reviewFile(w http.ResponseWriter, r *http.Request) {
	scope := engagementctx.Must(r.Context())
	id, err := uuid.Parse(r.PathValue("reviewUuid"))
	if err != nil {
		response.NotFound(w, r, "review not found")
		return
	}
	f, err := h.im.ReviewFileOf(r.Context(), scope.OrganizationID, scope.ID, id)
	if errors.Is(err, ErrReviewNotFound) {
		response.NotFound(w, r, "review file not found")
		return
	}
	if err != nil {
		response.InternalErr(w, r, err, "could not read the statement file")
		return
	}
	w.Header().Set("Content-Type", f.ContentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Length", strconv.Itoa(len(f.Data)))
	ext := ".jpg"
	switch f.ContentType {
	case "image/png":
		ext = ".png"
	case "image/webp":
		ext = ".webp"
	case "application/pdf":
		ext = ".pdf"
	}
	w.Header().Set("Content-Disposition", `attachment; filename="ekstre`+ext+`"`)
	_, _ = w.Write(f.Data)
}

// dismissReview: POST .../bank-statements/reviews/{reviewUuid}/dismiss
// (#1167): the office drops a waiting statement; nothing was imported.
func (h *Handler) dismissReview(w http.ResponseWriter, r *http.Request) {
	scope := engagementctx.Must(r.Context())
	id, err := uuid.Parse(r.PathValue("reviewUuid"))
	if err != nil {
		response.NotFound(w, r, "review not found")
		return
	}
	err = h.im.CloseReview(r.Context(), scope.OrganizationID, scope.ID, id, ReviewDismissed, nil)
	if errors.Is(err, ErrReviewNotFound) {
		response.NotFound(w, r, "review not found")
		return
	}
	if err != nil {
		response.InternalErr(w, r, err, "could not dismiss the statement")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
