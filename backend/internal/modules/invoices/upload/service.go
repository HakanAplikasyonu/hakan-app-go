// Package upload is the UBL / ZIP upload channel (issue #11): the office
// uploads XML or ZIP files downloaded from an e-invoice portal; a background
// job validates (XSD + GİB Schematron), maps (`31`) and stores every invoice,
// then writes a report of added / duplicate / failed files.
package upload

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"path"
	"strings"
	"time"

	ubltr "github.com/furkanmeclis/go-ubltr"
	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/model"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/repository"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/ublmap"
	periodsrepository "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/periods/repository"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/dbtx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rls"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/storage"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/queue"
)

// MaxUploadBytes caps one uploaded file (a ZIP of many invoices).
const MaxUploadBytes = 200 << 20

// maxCandidates caps the invoice ids listed in a POSSIBLE_DUPLICATE warning.
const maxCandidates = 10

// Producer is the data_warning producer name for this channel (`05` §1).
const Producer = "ubl_parser"

var (
	ErrUnsupported = errors.New("upload: file is not XML, ZIP or base64")
	// ErrPDFWithoutUBL: a PDF that is only the printed image; its fields are
	// read from the receipts channel (alış faturası), not here.
	ErrPDFWithoutUBL = fmt.Errorf("%w: PDF without an embedded UBL", ErrUnsupported)
	ErrTooLarge      = errors.New("upload: file too large")
	ErrEmpty         = errors.New("upload: empty file")
	ErrNotFound      = errors.New("upload: job not found")
	ErrNoOwnTaxID    = errors.New("upload: taxpayer has no VKN/TCKN on record")
)

// DB is what the service needs from Postgres.
type DB interface {
	db.DBTX
	Begin(ctx context.Context) (pgx.Tx, error)
}

// Enqueuer is the Asynq client subset.
type Enqueuer interface {
	Enqueue(task *asynq.Task, opts ...asynq.Option) (*asynq.TaskInfo, error)
}

// Validator runs GİB validation; ubltrValidator is the real one.
type Validator interface {
	XSD(ctx context.Context, xml []byte) error
	Schematron(ctx context.Context, xml []byte, docType string) error
}

type ubltrValidator struct{}

func (ubltrValidator) XSD(ctx context.Context, b []byte) error { return ubltr.ValidateXSD(ctx, b) }
func (ubltrValidator) Schematron(ctx context.Context, b []byte, t string) error {
	return ubltr.ValidateSchematronType(ctx, b, t)
}

// ObjectStore is the storage.Driver subset the service uses.
type ObjectStore interface {
	Upload(ctx context.Context, file storage.File, path string) error
	Download(ctx context.Context, path string) (io.ReadCloser, int64, error)
	Exists(ctx context.Context, path string) (bool, error)
}

// Service runs uploads.
type Service struct {
	db        DB
	q         *db.Queries
	store     ObjectStore
	queue     Enqueuer // nil: process inline (tests, no Redis)
	validator Validator
	limits    ublmap.Limits
	log       *slog.Logger
	ownTaxID  func(ctx context.Context, taxpayerID int64) (string, error)
	guard     repository.PeriodGuard
	after     AfterProcess // nil: nothing runs after a job
}

// AfterProcess runs once a job has finished, with the invoices it added
// (not duplicates, not held ones). #319: account code suggestions.
type AfterProcess func(ctx context.Context, job db.UblUploadJob, added []uuid.UUID)

// WithAfterProcess sets what runs after a job (#319).
func (s *Service) WithAfterProcess(fn AfterProcess) *Service { s.after = fn; return s }

// New builds the service. enq may be nil. Content for a locked period becomes
// a change request (issue #32), in the API and in the worker alike.
func New(pool DB, store ObjectStore, enq Enqueuer, log *slog.Logger) *Service {
	if log == nil {
		log = slog.Default()
	}
	s := &Service{db: pool, q: database.QueriesFor(pool), store: store, queue: enq, validator: ubltrValidator{}, limits: ublmap.DefaultLimits, guard: periodsrepository.NewGuard(), log: log}
	s.ownTaxID = s.q.GetTaxpayerOwnTaxID
	return s
}

// WithOwnTaxIDResolver replaces how the taxpayer's own VKN/TCKN is read
// (tests).
func (s *Service) WithOwnTaxIDResolver(fn func(ctx context.Context, taxpayerID int64) (string, error)) *Service {
	s.ownTaxID = fn
	return s
}

// WithValidator swaps the validator (tests).
func (s *Service) WithValidator(v Validator) *Service { s.validator = v; return s }

// Job is the API view of an upload job.
type Job struct {
	UUID       uuid.UUID  `json:"uuid"`
	FileName   string     `json:"file_name"`
	SizeBytes  int64      `json:"size_bytes"`
	Status     string     `json:"status"`
	Report     *Report    `json:"report,omitempty"`
	Error      string     `json:"error,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	StartedAt  *time.Time `json:"started_at,omitempty"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
}

// Item statuses in a report.
const (
	ItemAdded     = "added"
	ItemDuplicate = "duplicate"
	ItemFailed    = "failed"
	// ItemHeld: the invoice belongs to a locked period; a change request
	// was opened and the invoice was not changed (issue #32).
	ItemHeld = "held"
)

// Report is the upload result (issue #11: eklenen / mükerrer / hatalı).
type Report struct {
	Total     int          `json:"total"`
	Added     int          `json:"added"`
	Duplicate int          `json:"duplicate"`
	Failed    int          `json:"failed"`
	Held      int          `json:"held"`
	Items     []ItemResult `json:"items"`
}

// ItemResult is one document of the upload.
type ItemResult struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	// Rows are the sheet rows of a makbuz read from an e-Müstahsil Excel
	// list (#1167); empty for XML.
	Rows          []int     `json:"rows,omitempty"`
	ETTN          string    `json:"ettn,omitempty"`
	InvoiceNumber string    `json:"invoice_number,omitempty"`
	InvoiceUUID   uuid.UUID `json:"invoice_uuid,omitempty"`
	// Outcome / MatchRule: how the invoice was matched (`01` §6, #12).
	Outcome   string   `json:"outcome,omitempty"`
	MatchRule string   `json:"match_rule,omitempty"`
	ErrorCode string   `json:"error_code,omitempty"`
	Error     string   `json:"error,omitempty"`
	Warnings  []string `json:"warnings,omitempty"`
	// ChangeRequestUUID is set when Status is held.
	ChangeRequestUUID *uuid.UUID `json:"change_request_uuid,omitempty"`
}

// Error codes in a report.
const (
	CodeUnreadable    = "unreadable"
	CodeUnsupported   = "unsupported_document"
	CodeXSD           = "xsd_invalid"
	CodePartyMismatch = model.WarnPartyMismatch
	CodeMapping       = "mapping_failed"
	CodeStore         = "store_failed"
	// An .xlsx that is not an e-Müstahsil makbuz list, or has no rows
	// (#1167). A bad row of a list carries the ublmap.ListRow* code.
	CodeListHeader = "list_no_header"
	CodeListEmpty  = "list_empty"
)

// Upload stores the file and queues the job.
func (s *Service) Upload(ctx context.Context, scope engagementctx.Scope, actorID int64, fileName string, data []byte) (Job, error) {
	if len(data) == 0 {
		return Job{}, ErrEmpty
	}
	if len(data) > MaxUploadBytes {
		return Job{}, ErrTooLarge
	}
	switch ublmap.Sniff(data) {
	case ublmap.PayloadXML, ublmap.PayloadZIP, ublmap.PayloadBase64:
	case ublmap.PayloadPDF:
		// Only a PDF that carries its UBL; said at once, not in the report.
		if _, err := ublmap.Extract(fileName, data, s.limits); errors.Is(err, ublmap.ErrPDFWithoutUBL) {
			return Job{}, ErrPDFWithoutUBL
		}
	default:
		return Job{}, ErrUnsupported
	}
	sum := sha256.Sum256(data)
	name := cleanName(fileName)
	key := fmt.Sprintf("ubl-uploads/%d/%s/%s", scope.TaxpayerID, uuid.NewString(), name)
	if err := s.store.Upload(ctx, storage.File{Body: bytes.NewReader(data), Size: int64(len(data)), Filename: name}, key); err != nil {
		return Job{}, fmt.Errorf("upload: store file: %w", err)
	}
	row, err := s.q.CreateUBLUploadJob(ctx, db.CreateUBLUploadJobParams{
		OrganizationID: scope.OrganizationID, EngagementID: scope.ID, TaxpayerID: scope.TaxpayerID, ActorID: actorID,
		FileName: name, FileKey: key, Sha256: hex.EncodeToString(sum[:]), SizeBytes: int64(len(data)),
	})
	if err != nil {
		return Job{}, err
	}
	if s.queue == nil {
		if err := s.Process(ctx, row.ID); err != nil {
			s.log.Warn("ubl_upload_failed", "job", row.Uuid, "error", err)
		}
		row, err = s.q.GetUBLUploadJob(ctx, db.GetUBLUploadJobParams{OrganizationID: scope.OrganizationID, EngagementID: scope.ID, Uuid: row.Uuid})
		if err != nil {
			return Job{}, err
		}
		return view(row), nil
	}
	task, err := queue.NewUBLUploadProcessTask(row.ID)
	if err != nil {
		return Job{}, err
	}
	opts := []asynq.Option{asynq.Queue(queue.QueueImports), asynq.MaxRetry(3)}
	if _, inTx := dbtx.Tx(ctx); inTx {
		// The job row is written in the request's transaction (#166) and is
		// invisible to the worker until it commits. Enqueued before the
		// commit, the worker can claim nothing, take the job as already
		// done and leave it "queued" for good (#710: smoke e2e saw one of
		// seven uploads stay queued). Enqueue once the transaction commits;
		// without commit hooks, delay the task instead.
		id := row.Uuid
		if dbtx.AfterCommit(ctx, func(ctx context.Context) {
			if _, err := s.queue.Enqueue(task, opts...); err != nil {
				s.log.ErrorContext(ctx, "ubl_upload_enqueue_after_commit_failed", "job", id, "error", err)
			}
		}) {
			return view(row), nil
		}
		opts = append(opts, asynq.ProcessIn(enqueueAfterCommit))
	}
	if _, err := s.queue.Enqueue(task, opts...); err != nil {
		return Job{}, err
	}
	return view(row), nil
}

// enqueueAfterCommit delays the task when the transaction owner runs no
// commit hooks, so the job row is committed before the worker claims it.
const enqueueAfterCommit = 2 * time.Second

// Get returns one job of the engagement.
func (s *Service) Get(ctx context.Context, scope engagementctx.Scope, id uuid.UUID) (Job, error) {
	row, err := s.q.GetUBLUploadJob(ctx, db.GetUBLUploadJobParams{OrganizationID: scope.OrganizationID, EngagementID: scope.ID, Uuid: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return Job{}, ErrNotFound
	}
	if err != nil {
		return Job{}, err
	}
	return view(row), nil
}

// List returns the engagement's jobs, newest first (reports omitted);
// period (YYYY-MM, #333) is the upload month, "" = any.
func (s *Service) List(ctx context.Context, scope engagementctx.Scope, period string, limit, offset int32) ([]Job, error) {
	rows, err := s.q.ListUBLUploadJobs(ctx, db.ListUBLUploadJobsParams{OrganizationID: scope.OrganizationID, EngagementID: scope.ID,
		Period: pgtype.Text{String: period, Valid: period != ""}, Lim: limit, Off: offset})
	if err != nil {
		return nil, err
	}
	out := make([]Job, 0, len(rows))
	for _, r := range rows {
		j := view(r)
		if j.Report != nil {
			j.Report.Items = nil
		}
		out = append(out, j)
	}
	return out, nil
}

// Process runs one job (worker entry point). It is safe to retry: invoices
// already stored are reported as duplicates.
func (s *Service) Process(ctx context.Context, jobID int64) error {
	job, err := s.q.ClaimUBLUploadJob(ctx, jobID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // already done or being processed
	}
	if err != nil {
		return err
	}
	rep, perr := s.run(ctx, job)
	status, msg := "done", pgtype.Text{}
	if perr != nil {
		status, msg = "failed", pgtype.Text{String: perr.Error(), Valid: true}
	}
	raw, _ := json.Marshal(rep)
	if err := s.q.FinishUBLUploadJob(ctx, db.FinishUBLUploadJobParams{ID: job.ID, Status: status, Report: raw, Error: msg}); err != nil {
		return err
	}
	if s.after != nil {
		var added []uuid.UUID
		for _, it := range rep.Items {
			if it.Status == ItemAdded && it.InvoiceUUID != uuid.Nil {
				added = append(added, it.InvoiceUUID)
			}
		}
		if len(added) > 0 {
			s.after(ctx, job, added)
		}
	}
	return perr
}

func (s *Service) run(ctx context.Context, job db.UblUploadJob) (Report, error) {
	rep := Report{Items: []ItemResult{}}
	own, err := s.ownTaxID(ctx, job.TaxpayerID)
	if err != nil {
		return rep, err
	}
	if model.DigitsOnly(own) == "" {
		return rep, ErrNoOwnTaxID
	}
	rc, _, err := s.store.Download(ctx, job.FileKey)
	if err != nil {
		return rep, fmt.Errorf("upload: download: %w", err)
	}
	data, err := io.ReadAll(io.LimitReader(rc, MaxUploadBytes+1))
	_ = rc.Close()
	if err != nil {
		return rep, err
	}
	if ublmap.IsWorkbook(data) {
		// e-Müstahsil makbuz list from the GİB portal (#1167).
		s.runList(ctx, job, own, data, &rep)
		return rep, nil
	}
	items, err := ublmap.Extract(job.FileName, data, s.limits)
	if err != nil {
		rep.add(ItemResult{Name: job.FileName, Status: ItemFailed, ErrorCode: CodeUnreadable, Error: err.Error()})
		return rep, nil
	}
	for _, it := range items {
		rep.add(s.processItem(ctx, job, own, it))
	}
	return rep, nil
}

// add counts one document of the report.
func (r *Report) add(res ItemResult) {
	r.Total++
	switch res.Status {
	case ItemAdded:
		r.Added++
	case ItemDuplicate:
		r.Duplicate++
	case ItemHeld:
		r.Held++
	default:
		r.Failed++
	}
	r.Items = append(r.Items, res)
}

// runList imports an e-Müstahsil makbuz list (.xlsx, #1167): every makbuz
// is stored like one read from its XML (same mapping, duplicate rules and
// warnings), without an XML attachment; a bad row is a failed item with
// its sheet rows and a row error code.
func (s *Service) runList(ctx context.Context, job db.UblUploadJob, own string, data []byte, rep *Report) {
	list, err := ublmap.MapMustahsilList(data, ublmap.Options{OwnTaxID: own, SourceSystem: "manual_upload", CaptureMethod: model.CaptureExcelImport})
	if err != nil {
		code := CodeUnreadable
		if errors.Is(err, ublmap.ErrNoListHeader) {
			code = CodeListHeader
		}
		rep.add(ItemResult{Name: job.FileName, Status: ItemFailed, ErrorCode: code, Error: err.Error()})
		return
	}
	if len(list) == 0 {
		rep.add(ItemResult{Name: job.FileName, Status: ItemFailed, ErrorCode: CodeListEmpty, Error: "the list has no makbuz rows"})
		return
	}
	for _, mk := range list {
		res := ItemResult{Name: job.FileName, Rows: mk.Rows, InvoiceNumber: mk.Number, Status: ItemFailed}
		if mk.Result == nil {
			res.ErrorCode, res.Error = mk.Code, mk.Detail
			rep.add(res)
			continue
		}
		rep.add(s.save(ctx, job, res, mk.Result.Invoice, nil, mk.Result.Warnings))
	}
}

func (s *Service) processItem(ctx context.Context, job db.UblUploadJob, own string, it ublmap.Item) ItemResult {
	res := ItemResult{Name: it.Name, Status: ItemFailed}
	fail := func(code string, err error) ItemResult {
		res.ErrorCode, res.Error = code, err.Error()
		return res
	}
	if it.Err != nil {
		return fail(CodeUnreadable, it.Err)
	}
	// e-Müstahsil makbuzu (#1167) is a CreditNote; other credit notes and
	// documents are not imported.
	if it.Kind != ubltr.KindInvoice && it.Kind != ubltr.KindCreditNote {
		return fail(CodeUnsupported, fmt.Errorf("document kind %s is not imported", it.Kind))
	}
	if err := s.validator.XSD(ctx, it.XML); err != nil {
		return fail(CodeXSD, summarize(err))
	}
	opt := ublmap.Options{OwnTaxID: own, SourceSystem: "manual_upload", CaptureMethod: model.CaptureUBLUpload}
	var mapped *ublmap.Result
	var err error
	if it.Kind == ubltr.KindCreditNote {
		mapped, err = ublmap.MapMustahsilXML(it.XML, opt)
		if errors.Is(err, ublmap.ErrNotMustahsil) {
			return fail(CodeUnsupported, err)
		}
	} else {
		mapped, err = ublmap.MapXML(it.XML, opt)
	}
	var pm *ublmap.PartyMismatchError
	if errors.As(err, &pm) {
		return fail(CodePartyMismatch, errors.New("own VKN/TCKN is not on the invoice"))
	}
	if err != nil {
		return fail(CodeMapping, err)
	}
	inv := mapped.Invoice
	res.ETTN, res.InvoiceNumber = inv.UUID, inv.InvoiceNumber

	// GİB Schematron: a failure is recorded as a warning, the invoice is kept
	// (docs/01 §1.1). e-Arşiv invoices use the earchive rule set.
	docType := ubltr.TypeEFatura
	if inv.ProfileRaw == model.ProfileEArsiv {
		docType = ubltr.TypeEArchive
	}
	warnings := mapped.Warnings
	// GİB publishes no Schematron for the e-Müstahsil CreditNote: only
	// invoices are checked.
	var serr error
	if it.Kind == ubltr.KindInvoice {
		serr = s.validator.Schematron(ctx, it.XML, docType)
	}
	if err := serr; err != nil {
		w := model.Warning{Code: model.WarnUBLSchematronFail, EntityType: model.EntityInvoice, Params: map[string]any{"type": docType}}
		if vs := ubltr.Violations(err); len(vs) > 0 {
			w.Params["count"] = len(vs)
			w.Params["messages"] = violationMessages(vs, 5)
		} else {
			w.Params["messages"] = []string{err.Error()}
		}
		warnings = append(warnings, w)
	}

	return s.save(ctx, job, res, inv, it.XML, warnings)
}

// save stores one mapped invoice (xml nil: none to keep, an Excel list
// row) and fills its report item.
func (s *Service) save(ctx context.Context, job db.UblUploadJob, res ItemResult, inv model.Invoice, xml []byte, warnings []model.Warning) ItemResult {
	if inv.UUID != "" {
		res.ETTN = inv.UUID
	}
	res.InvoiceNumber = inv.InvoiceNumber
	saved, warnings, err := s.store1(ctx, job, inv, xml, warnings)
	if err != nil {
		res.Status, res.ErrorCode, res.Error = ItemFailed, CodeStore, err.Error()
		return res
	}
	res.InvoiceUUID, res.Outcome, res.MatchRule = saved.InvoiceUUID, saved.Outcome, saved.MatchRule
	res.Status = ItemAdded
	switch {
	case saved.Outcome == repository.OutcomeHeld:
		res.Status = ItemHeld
		if saved.ChangeRequestUUID != uuid.Nil {
			id := saved.ChangeRequestUUID
			res.ChangeRequestUUID = &id
		}
	case saved.Duplicate():
		res.Status = ItemDuplicate
	}
	if saved.Written {
		for _, w := range warnings {
			res.Warnings = append(res.Warnings, w.Code)
		}
	}
	return res
}

// store1 keeps the XML as an attachment and writes the invoice and its
// warnings in one transaction. It returns the warnings actually recorded.
// A nil xml (a row of an Excel list) stores no attachment.
func (s *Service) store1(ctx context.Context, job db.UblUploadJob, inv model.Invoice, xml []byte, warnings []model.Warning) (repository.SaveResult, []model.Warning, error) {
	sum := sha256.Sum256(xml)
	sha := hex.EncodeToString(sum[:])
	key := fmt.Sprintf("taxpayers/%d/ubl/%s.xml", job.TaxpayerID, sha)
	if xml != nil {
		exists, err := s.store.Exists(ctx, key)
		if err != nil {
			return repository.SaveResult{}, nil, err
		}
		if !exists {
			if err := s.store.Upload(ctx, storage.File{Body: bytes.NewReader(xml), Size: int64(len(xml)), Filename: inv.UUID + ".xml", ContentType: "application/xml"}, key); err != nil {
				return repository.SaveResult{}, nil, err
			}
		}
	}
	inScope := rls.InScope(ctx)
	tx, err := database.Begin(ctx, s.db)
	if err != nil {
		return repository.SaveResult{}, nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if !inScope {
		// Worker: the item's writes run under the job's office and taxpayer
		// (issue #166). Inside a request the scope is already set.
		if err := rls.Apply(ctx, tx, rls.Job(job.OrganizationID, job.TaxpayerID)); err != nil {
			return repository.SaveResult{}, nil, err
		}
	}
	q := db.New(tx)
	var attID int64
	if xml != nil {
		att, err := q.UpsertAttachment(ctx, db.UpsertAttachmentParams{
			TaxpayerID: job.TaxpayerID, Kind: "ubl_xml", StorageKey: key, Sha256: sha, SizeBytes: int64(len(xml)),
			ContentType: repository.Text("application/xml"), FileName: repository.Text(inv.UUID + ".xml"),
		})
		if err != nil {
			return repository.SaveResult{}, nil, err
		}
		attID = att.ID
	}
	saved, err := repository.SaveInvoiceGuarded(ctx, tx, job.TaxpayerID, inv, attID, s.guard)
	if err != nil {
		return repository.SaveResult{}, nil, err
	}
	if saved.Outcome == repository.OutcomeHeld {
		// Locked period: nothing changes; the XML joins the invoice when the
		// change request is applied.
		return saved, nil, tx.Commit(ctx)
	}
	// The XML belongs to the invoice even when it only adds a source.
	if attID != 0 {
		if _, err := q.SetAttachmentOwner(ctx, db.SetAttachmentOwnerParams{TaxpayerID: job.TaxpayerID, ID: attID, OwnerType: repository.Text("invoice"), OwnerID: pgtype.Int8{Int64: saved.InvoiceID, Valid: true}}); err != nil {
			return repository.SaveResult{}, nil, err
		}
	}
	if !saved.Written || saved.Excluded {
		return saved, nil, tx.Commit(ctx)
	}
	if len(saved.PossibleDuplicates) > 0 {
		ids := make([]string, 0, maxCandidates)
		for i, id := range saved.PossibleDuplicates {
			if i == maxCandidates {
				break
			}
			ids = append(ids, id.String())
		}
		warnings = append(warnings, model.Warning{Code: model.WarnPossibleDuplicate, EntityType: model.EntityInvoice,
			Params: map[string]any{"candidates": ids, "count": len(saved.PossibleDuplicates)}})
	}
	recorded := make([]model.Warning, 0, len(warnings))
	for _, w := range warnings {
		setting, err := q.ResolveWarningSetting(ctx, db.ResolveWarningSettingParams{
			Fallback: model.Severity(w.Code), Code: w.Code, OrganizationID: job.OrganizationID,
			EngagementID: pgtype.Int8{Int64: job.EngagementID, Valid: true},
		})
		if err != nil {
			return repository.SaveResult{}, nil, fmt.Errorf("warning %s: %w", w.Code, err)
		}
		if !setting.Enabled {
			continue // the office switched this check off (#13)
		}
		entityID := saved.InvoiceID
		if w.EntityType == model.EntityInvoiceItem {
			if id, ok := saved.ItemIDs[w.LineNo]; ok {
				entityID = id
			}
		}
		params := w.Params
		if params == nil {
			params = map[string]any{}
		}
		if w.LineNo > 0 {
			params["line_no"] = w.LineNo
		}
		raw, _ := json.Marshal(params)
		if _, err := q.UpsertOpenDataWarning(ctx, db.UpsertOpenDataWarningParams{
			OrganizationID: job.OrganizationID, EngagementID: job.EngagementID, TaxpayerID: job.TaxpayerID,
			Period: repository.Text(inv.Period), EntityType: w.EntityType, EntityID: pgtype.Int8{Int64: entityID, Valid: true},
			Code: w.Code, Severity: setting.Severity, Params: raw, Producer: Producer,
		}); err != nil {
			return repository.SaveResult{}, nil, fmt.Errorf("warning %s: %w", w.Code, err)
		}
		recorded = append(recorded, w)
	}
	return saved, recorded, tx.Commit(ctx)
}

func summarize(err error) error {
	if vs := ubltr.Violations(err); len(vs) > 0 {
		return fmt.Errorf("%d violation(s): %s", len(vs), strings.Join(violationMessages(vs, 3), "; "))
	}
	return err
}

func violationMessages(vs []ubltr.Violation, n int) []string {
	out := make([]string, 0, n)
	for i, v := range vs {
		if i == n {
			break
		}
		out = append(out, v.Message)
	}
	return out
}

func cleanName(name string) string {
	name = path.Base(strings.ReplaceAll(strings.TrimSpace(name), "\\", "/"))
	if name == "" || name == "." || name == "/" {
		return "upload"
	}
	var b strings.Builder
	for _, r := range name {
		switch {
		case r < 0x20, r == '/', r == '\x7f':
			continue
		}
		b.WriteRune(r)
	}
	out := b.String()
	if len(out) > 200 {
		out = out[len(out)-200:]
	}
	return out
}

func view(r db.UblUploadJob) Job {
	j := Job{UUID: r.Uuid, FileName: r.FileName, SizeBytes: r.SizeBytes, Status: r.Status, CreatedAt: r.CreatedAt.Time}
	if r.Error.Valid {
		j.Error = r.Error.String
	}
	if r.StartedAt.Valid {
		t := r.StartedAt.Time
		j.StartedAt = &t
	}
	if r.FinishedAt.Valid {
		t := r.FinishedAt.Time
		j.FinishedAt = &t
	}
	if len(r.Report) > 2 {
		var rep Report
		if json.Unmarshal(r.Report, &rep) == nil {
			j.Report = &rep
		}
	}
	return j
}

// JobView maps a stored job to its API view (used by the mükellef panel).
func JobView(r db.UblUploadJob) Job { return view(r) }
