package taxpayerportal

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking/statement"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/doctasks"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/authctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/uploadbody"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/pkg/response"
)

// "Ekstre gönder" (#780): the mükellef sends a bank statement from the
// mobile app instead of WhatsApp. The file goes through the panel's
// statement import (same parsers, saved layouts, account matching); the
// arrived statement requests close and the period is matched and booked as
// after a panel import. A file the import cannot read (unknown columns, a
// scanned PDF, a photo, an account the file does not name) is not lost: it
// lands in the office's task list as a document request with the file, and
// the office imports it from there.

// StatementImporter is the panel's statement import.
type StatementImporter interface {
	Import(ctx context.Context, req statement.Request) (statement.Report, error)
}

// StatementFollowUp matches and books the imported periods (best effort).
type StatementFollowUp interface {
	AfterImport(ctx context.Context, scope engagementctx.Scope, periods []string)
}

// UnrequestedSubmitter keeps a file the office did not ask for as a task.
type UnrequestedSubmitter interface {
	SubmitUnrequested(ctx context.Context, scope engagementctx.Scope, userID int64, title, fileName string, data []byte) (doctasks.UploadResult, error)
}

type statementDeps struct {
	importer StatementImporter
	arrived  statement.ArrivalCloser
	follow   StatementFollowUp
	tasks    UnrequestedSubmitter
}

// WithStatements enables "Ekstre gönder". arrived and follow may be nil.
// Without it the routes answer 503.
func (h *Handler) WithStatements(im StatementImporter, arrived statement.ArrivalCloser, follow StatementFollowUp, tasks UnrequestedSubmitter) *Handler {
	h.stmts = &statementDeps{importer: im, arrived: arrived, follow: follow, tasks: tasks}
	return h
}

// BankAccount is one of the company's bank accounts the statement is for.
type BankAccount struct {
	UUID     uuid.UUID `json:"uuid"`
	Name     string    `json:"name"`
	Type     string    `json:"type"`
	BankName string    `json:"bank_name,omitempty"`
	// IBANLast4: the end of the IBAN / account number, to tell accounts apart.
	IBANLast4 string `json:"iban_last4,omitempty"`
	Currency  string `json:"currency"`
}

// listBankAccounts: GET /v1/taxpayer/bank-accounts. The bank accounts and
// credit cards the office keeps for the company.
func (h *Handler) listBankAccounts(w http.ResponseWriter, r *http.Request) {
	scope, ok := h.activeScope(w, r)
	if !ok {
		return
	}
	var rows []db.CashBox
	err := forOffice(r.Context(), scope, func(ctx context.Context) error {
		var err error
		rows, err = h.q.ListCashBoxes(ctx, scope.TaxpayerID)
		return err
	})
	if err != nil {
		response.InternalErr(w, r, err, "could not list bank accounts")
		return
	}
	out := make([]BankAccount, 0, len(rows))
	for _, b := range rows {
		if b.Type != "bank_account" && b.Type != "credit_card" {
			continue
		}
		out = append(out, BankAccount{UUID: b.Uuid, Name: b.Name, Type: b.Type, BankName: banking.BankName(b.BankID.String),
			IBANLast4: last4(firstNonEmpty(b.Iban.String, b.BankAccountNumber.String)), Currency: b.Currency})
	}
	response.JSON(w, r, http.StatusOK, map[string]any{"items": out})
}

func last4(s string) string {
	s = strings.ReplaceAll(strings.TrimSpace(s), " ", "")
	if len(s) <= 4 {
		return s
	}
	return s[len(s)-4:]
}

// Statement send outcomes.
const (
	StatementImported = "imported"  // the movements are in the bank account
	StatementInReview = "in_review" // the office imports the file from the task
)

// StatementSent is what "Ekstre gönder" did.
type StatementSent struct {
	Status string `json:"status"`
	// Imported: lines read, new movements, and the movements already there.
	Lines    int `json:"lines"`
	Inserted int `json:"inserted"`
	Skipped  int `json:"skipped"`
	// Held: movements of a month the office has closed; they wait for the
	// office's approval (#1130).
	Held     int    `json:"held"`
	From     string `json:"from,omitempty"`
	To       string `json:"to,omitempty"`
	ImportID string `json:"import_id,omitempty"`
	// InReview: the office's task that holds the file, and why.
	TaskUUID string `json:"task_uuid,omitempty"`
	Reason   string `json:"reason,omitempty"`
}

// unreadable: errors after which the file goes to the office instead.
func unreadable(err error) (string, bool) {
	var ue *statement.UnknownAccountError
	switch {
	case errors.As(err, &ue):
		return "UNKNOWN_BANK_ACCOUNT", true
	case errors.Is(err, statement.ErrAccountRequired):
		return "BANK_ACCOUNT_REQUIRED", true
	case errors.Is(err, statement.ErrLayoutUnknown):
		return "STATEMENT_LAYOUT_UNKNOWN", true
	case errors.Is(err, statement.ErrScannedPDF):
		return "SCANNED_PDF", true
	case errors.Is(err, statement.ErrPDFUnreadable):
		return "PDF_UNREADABLE", true
	case errors.Is(err, statement.ErrPDFBalance):
		return "STATEMENT_BALANCE_MISMATCH", true
	case errors.Is(err, statement.ErrUnsupported):
		return "UNSUPPORTED_FILE", true
	case errors.Is(err, statement.ErrPhotoUnreadable):
		return "PHOTO_UNREADABLE", true
	}
	return "", false
}

// sendStatement: POST /v1/taxpayer/bank-statements (multipart: file,
// cash_box_uuid optional when the file names its IBAN). 201 imported; 202
// in_review when the office has to import the file from the task.
func (h *Handler) sendStatement(w http.ResponseWriter, r *http.Request) {
	if h.stmts == nil {
		response.Error(w, r, http.StatusServiceUnavailable, "STATEMENTS_UNAVAILABLE", "statement upload is not available")
		return
	}
	scope, ok := h.activeScope(w, r)
	if !ok {
		return
	}
	uploadbody.Extend(w)
	r.Body = http.MaxBytesReader(w, r.Body, doctasks.MaxUploadBytes+(1<<20))
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		if uploadbody.Status(err) == http.StatusRequestTimeout {
			response.Error(w, r, http.StatusRequestTimeout, uploadbody.TimeoutCode, uploadbody.TimeoutMessage)
			return
		}
		response.Error(w, r, http.StatusRequestEntityTooLarge, "UPLOAD_TOO_LARGE", "file is too large or the form is invalid")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		response.Error(w, r, http.StatusBadRequest, "FILE_REQUIRED", "multipart field \"file\" is required")
		return
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(io.LimitReader(file, doctasks.MaxUploadBytes+1))
	if err != nil {
		response.Error(w, r, http.StatusBadRequest, "FILE_UNREADABLE", "could not read the file")
		return
	}
	if len(data) == 0 {
		response.Error(w, r, http.StatusBadRequest, "FILE_EMPTY", "the file is empty")
		return
	}
	if len(data) > doctasks.MaxUploadBytes {
		response.Error(w, r, http.StatusRequestEntityTooLarge, "UPLOAD_TOO_LARGE", "file is too large")
		return
	}
	p, _ := authctx.PrincipalFrom(r.Context())
	var out StatementSent
	err = forOffice(r.Context(), scope, func(ctx context.Context) error {
		var err error
		out, err = h.importStatement(ctx, scope, p.UserInternal, strings.TrimSpace(r.FormValue("cash_box_uuid")), header.Filename, data)
		return err
	})
	switch {
	case errors.Is(err, errBoxNotFound):
		response.NotFound(w, r, "bank account not found")
	case errors.Is(err, doctasks.ErrUnsupported):
		response.Error(w, r, http.StatusUnsupportedMediaType, "UNSUPPORTED_FILE", "send a PDF, Excel, CSV or MT940 statement, or a photo of it")
	case errors.Is(err, doctasks.ErrTooLarge):
		response.Error(w, r, http.StatusRequestEntityTooLarge, "UPLOAD_TOO_LARGE", "file is too large")
	case err != nil:
		response.InternalErr(w, r, err, "statement upload failed")
	case out.Status == StatementInReview:
		response.JSON(w, r, http.StatusAccepted, out)
	default:
		response.JSON(w, r, http.StatusCreated, out)
	}
}

var errBoxNotFound = errors.New("taxpayerportal: bank account not found")

func (h *Handler) importStatement(ctx context.Context, scope engagementctx.Scope, userID int64, boxUUID, fileName string, data []byte) (StatementSent, error) {
	req := statement.Request{TaxpayerID: scope.TaxpayerID, OrganizationID: scope.OrganizationID, EngagementID: scope.ID,
		FileName: fileName, Data: data}
	boxName := ""
	if boxUUID != "" {
		id, err := uuid.Parse(boxUUID)
		if err != nil {
			return StatementSent{}, errBoxNotFound
		}
		box, err := h.q.GetCashBoxByUUID(ctx, db.GetCashBoxByUUIDParams{TaxpayerID: scope.TaxpayerID, Uuid: id})
		if errors.Is(err, pgx.ErrNoRows) {
			return StatementSent{}, errBoxNotFound
		}
		if err != nil {
			return StatementSent{}, err
		}
		req.CashBoxID, boxName = box.ID, box.Name
	}
	rep, err := h.stmts.importer.Import(ctx, req)
	if err != nil {
		reason, ok := unreadable(err)
		if !ok || h.stmts.tasks == nil {
			return StatementSent{}, err
		}
		title := "Mükelleften gelen banka ekstresi"
		if boxName != "" {
			title = boxName + " – mükelleften gelen banka ekstresi"
		}
		res, err := h.stmts.tasks.SubmitUnrequested(ctx, scope, userID, title, fileName, data)
		if err != nil {
			return StatementSent{}, err
		}
		return StatementSent{Status: StatementInReview, TaskUUID: res.Task.UUID.String(), Reason: reason}, nil
	}
	if h.stmts.arrived != nil {
		_ = database.BestEffort(ctx, "taxpayer_statement_close_requests", func(ctx context.Context) error {
			_, err := h.stmts.arrived.CloseArrived(ctx, scope)
			return err
		})
	}
	if h.stmts.follow != nil {
		h.stmts.follow.AfterImport(ctx, scope, statement.ImportPeriods(rep))
	}
	out := StatementSent{Status: StatementImported, ImportID: rep.ImportID.String()}
	for _, a := range rep.Accounts {
		out.Lines += a.Lines
		out.Inserted += a.Inserted
		out.Skipped += a.Skipped + a.Merged
		out.Held += a.Held
		if a.From != "" && (out.From == "" || a.From < out.From) {
			out.From = a.From
		}
		if a.To > out.To {
			out.To = a.To
		}
	}
	return out, nil
}
