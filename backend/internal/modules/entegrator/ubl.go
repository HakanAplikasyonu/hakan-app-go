package entegrator

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	ubltr "github.com/furkanmeclis/go-ubltr"
	"github.com/furkanmeclis/go-ubltr/provider"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/model"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/repository"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/ublmap"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rls"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/secrets"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/storage"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/pkg/intconv"
)

// UBL failure codes (entegrator_documents.ubl_error.code, 37 §5.4).
const (
	CodeFetch          = "FETCH_FAILED"
	CodePayloadUnknown = "PAYLOAD_UNKNOWN"
	CodeUUIDMismatch   = "UUID_MISMATCH"
	CodePartyMismatch  = model.WarnPartyMismatch
	CodeMapping        = "MAPPING_FAILED"
	CodeStore          = "STORE_FAILED"
)

// ublBatch is how many queue rows are read at a time.
const ublBatch = 50

// maxCandidates caps the invoice ids listed in a POSSIBLE_DUPLICATE warning.
const maxCandidates = 10

type ublFailure struct {
	code string
	err  error
}

func (f *ublFailure) Error() string { return f.code + ": " + f.err.Error() }

// ublQueue downloads the UBL of every queued document once per run, maps it
// (`31`) and stores the invoice with the XML as attachment. Invoice content
// always comes from the UBL, never from the listing header (30 §6).
func (j *job) ublQueue(ctx context.Context) error {
	if err := j.linkHeld(ctx); err != nil {
		return err
	}
	var after int64
	for {
		rows, err := j.s.q.ListEntegratorUBLQueue(ctx, db.ListEntegratorUBLQueueParams{
			TaxpayerID: j.conn.TaxpayerID, ConnectionID: j.conn.ID, AfterID: after,
			MaxAttempts: intconv.Int32(j.s.cfg.MaxUBLAttempts), Lim: ublBatch,
		})
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return nil
		}
		for _, d := range rows {
			after = d.ID
			if err := j.fetchUBL(ctx, d); err != nil {
				return err
			}
		}
	}
}

// linkHeld works the documents whose content waited for a locked period
// (ubl_status held, #1053, #1130):
//   - a document whose request the office applied is tied to the invoice
//     (applying normally does this already; this catches older documents);
//   - a document whose content was rejected (or opened no request) and whose
//     period is open again goes back to the queue, so its invoice is written
//     the normal way;
//   - integrator statuses not yet on their invoice (held or rejected while
//     the period was locked) are carried over, through the period guard.
func (j *job) linkHeld(ctx context.Context) error {
	p := db.LinkEntegratorHeldDocumentsParams{TaxpayerID: j.conn.TaxpayerID, ConnectionID: j.conn.ID}
	if _, err := j.s.q.LinkEntegratorHeldDocuments(ctx, p); err != nil {
		return err
	}
	n, err := j.s.q.RequeueEntegratorHeldDocuments(ctx, db.RequeueEntegratorHeldDocumentsParams{TaxpayerID: j.conn.TaxpayerID, ConnectionID: j.conn.ID})
	if err != nil {
		return err
	}
	j.cnt.UBLRequeued += int(n)
	return j.syncStatuses(ctx)
}

// syncStatuses carries the integrator status to the linked invoices that do
// not have it yet (30 §8).
func (j *job) syncStatuses(ctx context.Context) error {
	rows, err := j.s.q.ListEntegratorStatusMismatches(ctx, db.ListEntegratorStatusMismatchesParams{TaxpayerID: j.conn.TaxpayerID, ConnectionID: j.conn.ID})
	if err != nil {
		return err
	}
	for _, r := range rows {
		if err := j.carryStatus(ctx, r.InvoiceID, r.StatusNormalized); err != nil {
			return err
		}
	}
	return nil
}

// StatusGuard is the period guard of integrator status changes (#1130),
// implemented by periods/repository.Guard: held true means the invoice's
// period is locked and the status was not written (a change request carries
// it, or the office already rejected it).
type StatusGuard interface {
	HoldStatus(ctx context.Context, tx pgx.Tx, taxpayerID, invoiceID int64, status, sourceSystem string) (held bool, err error)
}

// carryStatus writes the integrator status to the invoice (30 §8). With a
// status guard a locked period is left unchanged: the status waits in a
// change request instead of being written silently (02 §3.4).
func (j *job) carryStatus(ctx context.Context, invoiceID int64, status string) error {
	sg, ok := j.s.guard.(StatusGuard)
	if !ok {
		_, err := j.s.q.SetInvoiceStatusNormalized(ctx, db.SetInvoiceStatusNormalizedParams{
			TaxpayerID: j.conn.TaxpayerID, ID: invoiceID, StatusNormalized: status,
		})
		return err
	}
	scope, err := j.scope(ctx, j.conn.TaxpayerID)
	if err != nil {
		return err
	}
	inScope := rls.InScope(ctx)
	tx, err := database.Begin(ctx, j.s.pool)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if !inScope {
		if err := rls.Apply(ctx, tx, scope); err != nil {
			return err
		}
	}
	held, err := sg.HoldStatus(ctx, tx, j.conn.TaxpayerID, invoiceID, status, j.conn.SourceSystem)
	if err != nil {
		return err
	}
	if held {
		j.cnt.StatusHeld++
	} else if _, err := db.New(tx).SetInvoiceStatusNormalized(ctx, db.SetInvoiceStatusNormalizedParams{
		TaxpayerID: j.conn.TaxpayerID, ID: invoiceID, StatusNormalized: status,
	}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// fetchUBL handles one queued document. Only errors that end the run are
// returned; a document-level failure is recorded on the row.
func (j *job) fetchUBL(ctx context.Context, d db.EntegratorDocument) error {
	mark := func(status string, f *ublFailure) error {
		var errJSON []byte
		if f != nil {
			m := map[string]any{"code": f.code, "message": f.err.Error()}
			if k := kindOf(f.err); k != "" {
				m["kind"] = string(k)
			}
			errJSON, _ = json.Marshal(m)
		}
		_, err := j.s.q.SetEntegratorDocumentUBL(ctx, db.SetEntegratorDocumentUBLParams{
			TaxpayerID: d.TaxpayerID, ID: d.ID, UblStatus: status, UblError: errJSON,
		})
		return err
	}
	kind, err := providerKind(d.DocKind)
	if err != nil {
		return err
	}
	if !j.c.Supports(kind, provider.OpFetch) {
		j.cnt.UBLMissing++
		return mark("not_available", nil)
	}
	if err := j.throttle(ctx); err != nil {
		return err
	}
	// The integrator gets the ETTN as it listed it (the index keeps it lower-case).
	ref := d.Ettn
	var listed provider.DocumentInfo
	if header, err := secrets.OpenField(secrets.PurposeEntegratorHeader, d.HeaderRaw); err == nil &&
		json.Unmarshal(header, &listed) == nil && strings.EqualFold(listed.UUID, d.Ettn) {
		ref = listed.UUID
	}
	cctx, cancel := context.WithTimeout(ctx, j.s.cfg.CallTimeout)
	defer cancel()
	res, err := j.c.Fetch(cctx, provider.FetchQuery{Kind: kind, Direction: providerDirection(d.Direction), UUID: ref, Format: provider.FormatUBL})
	if err != nil {
		if abortsRun(ctx, err) {
			return err
		}
		if kindOf(err) == provider.KindNotFound || kindOf(err) == provider.KindUnsupported {
			j.cnt.UBLMissing++
			return mark("not_available", &ublFailure{CodeFetch, err})
		}
		j.cnt.UBLFailed++
		return mark("failed", &ublFailure{CodeFetch, err})
	}
	held, f := j.storeUBL(ctx, d, res.Data)
	if f != nil {
		j.cnt.UBLFailed++
		return mark("failed", f)
	}
	j.cnt.UBLFetched++
	switch held {
	case heldInRequest:
		j.cnt.UBLHeld++
	case heldRejected:
		j.cnt.UBLHeldRejected++
	}
	return nil
}

// heldKind says why a fetched document wrote no invoice.
type heldKind int

const (
	notHeld heldKind = iota
	// heldInRequest: the period is locked; the content waits in a change request.
	heldInRequest
	// heldRejected: the period is locked and the office already rejected
	// this content; no request was opened (#1053, recurring guard).
	heldRejected
)

// storeUBL maps and stores the downloaded payload; the row is marked in the
// same transaction as the invoice. held: the invoice's period is locked, so
// no invoice was written (see heldKind).
func (j *job) storeUBL(ctx context.Context, d db.EntegratorDocument, payload []byte) (held heldKind, _ *ublFailure) {
	items, err := ublmap.Extract(d.Ettn+".xml", payload, ublmap.DefaultLimits)
	if err != nil {
		return notHeld, &ublFailure{CodePayloadUnknown, err}
	}
	var xml []byte
	for _, it := range items {
		if it.Err == nil && it.Kind == ubltr.KindInvoice {
			xml = it.XML
			break
		}
	}
	if xml == nil {
		return notHeld, &ublFailure{CodePayloadUnknown, errors.New("no invoice in the downloaded payload")}
	}
	dir := model.DirectionIncoming
	if d.Direction == "outgoing" {
		dir = model.DirectionOutgoing
	}
	mapped, err := ublmap.MapXML(xml, ublmap.Options{OwnTaxID: j.ownTaxID, Direction: dir, SourceSystem: j.conn.SourceSystem, CaptureMethod: model.CaptureAPI})
	var pm *ublmap.PartyMismatchError
	if errors.As(err, &pm) {
		return notHeld, &ublFailure{CodePartyMismatch, errors.New("own VKN/TCKN is not on the invoice")}
	}
	if err != nil {
		return notHeld, &ublFailure{CodeMapping, err}
	}
	inv := mapped.Invoice
	if !strings.EqualFold(strings.TrimSpace(inv.UUID), d.Ettn) {
		return notHeld, &ublFailure{CodeUUIDMismatch, fmt.Errorf("UBL UUID %s differs from the listed ETTN", inv.UUID)}
	}
	held, err = j.save(ctx, d, inv, xml, mapped.Warnings)
	if err != nil {
		return notHeld, &ublFailure{CodeStore, err}
	}
	return held, nil
}

// save writes the invoice. A locked period is left unchanged (02 §3.4,
// #1053): the content goes to a change request, whose LOCKED_PERIOD_CHANGE
// warning tells the office (or, rejected before, waits without a request).
// The document is then held (its UBL is here, kept as attachment) without an
// invoice: applying the request ties it to the invoice (ApplyHeld); after a
// rejection it is fetched again once the period is open (linkHeld).
func (j *job) save(ctx context.Context, d db.EntegratorDocument, inv model.Invoice, xml []byte, warnings []model.Warning) (heldKind, error) {
	sum := sha256.Sum256(xml)
	sha := hex.EncodeToString(sum[:])
	key := fmt.Sprintf("taxpayers/%d/ubl/%s.xml", d.TaxpayerID, sha)
	exists, err := j.s.store.Exists(ctx, key)
	if err != nil {
		return notHeld, err
	}
	if !exists {
		if err := j.s.store.Upload(ctx, storage.File{Body: bytes.NewReader(xml), Size: int64(len(xml)), Filename: d.Ettn + ".xml", ContentType: "application/xml"}, key); err != nil {
			return notHeld, err
		}
	}
	scope, err := j.scope(ctx, d.TaxpayerID)
	if err != nil {
		return notHeld, err
	}
	inScope := rls.InScope(ctx)
	tx, err := database.Begin(ctx, j.s.pool)
	if err != nil {
		return notHeld, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if !inScope {
		// The document's writes run under the taxpayer and the office that
		// serves it now (issue #166).
		if err := rls.Apply(ctx, tx, scope); err != nil {
			return notHeld, err
		}
	}
	q := db.New(tx)
	att, err := q.UpsertAttachment(ctx, db.UpsertAttachmentParams{
		TaxpayerID: d.TaxpayerID, Kind: "ubl_xml", StorageKey: key, Sha256: sha, SizeBytes: int64(len(xml)),
		ContentType: repository.Text("application/xml"), FileName: repository.Text(d.Ettn + ".xml"),
	})
	if err != nil {
		return notHeld, err
	}
	saved, err := repository.SaveInvoiceGuarded(ctx, tx, d.TaxpayerID, inv, att.ID, j.s.guard)
	if err != nil {
		return notHeld, err
	}
	if saved.Outcome == repository.OutcomeHeld {
		// The mapping warnings wait with the document: applying the request
		// writes them for the invoice (ApplyHeld).
		var held []byte
		if len(warnings) > 0 {
			if held, err = json.Marshal(warnings); err != nil {
				return notHeld, err
			}
		}
		if _, err := q.SetEntegratorDocumentHeld(ctx, db.SetEntegratorDocumentHeldParams{
			TaxpayerID: d.TaxpayerID, ID: d.ID, UblAttachmentID: pgtype.Int8{Int64: att.ID, Valid: true}, HeldWarnings: held,
		}); err != nil {
			return notHeld, err
		}
		kind := heldInRequest
		if saved.ChangeRequestUUID == uuid.Nil {
			kind = heldRejected
		}
		return kind, tx.Commit(ctx)
	}
	if _, err := q.SetAttachmentOwner(ctx, db.SetAttachmentOwnerParams{TaxpayerID: d.TaxpayerID, ID: att.ID, OwnerType: repository.Text("invoice"), OwnerID: pgtype.Int8{Int64: saved.InvoiceID, Valid: true}}); err != nil {
		return notHeld, err
	}
	// The integrator status decides whether the invoice counts (30 §8).
	if _, err := q.SetInvoiceStatusNormalized(ctx, db.SetInvoiceStatusNormalizedParams{TaxpayerID: d.TaxpayerID, ID: saved.InvoiceID, StatusNormalized: d.StatusNormalized}); err != nil {
		return notHeld, err
	}
	if _, err := q.SetEntegratorDocumentUBL(ctx, db.SetEntegratorDocumentUBLParams{
		TaxpayerID: d.TaxpayerID, ID: d.ID, UblStatus: "ok",
		UblAttachmentID: pgtype.Int8{Int64: att.ID, Valid: true}, InvoiceID: pgtype.Int8{Int64: saved.InvoiceID, Valid: true},
	}); err != nil {
		return notHeld, err
	}
	if saved.Written && !saved.Excluded {
		if err := warn(ctx, q, d.TaxpayerID, inv, saved, warnings); err != nil {
			return notHeld, err
		}
	}
	return notHeld, tx.Commit(ctx)
}

// ApplyHeld finishes the documents whose UBL waited in the change request
// the office just applied (#1053, #1130). It runs in the decision's
// transaction, after the invoice was written from the request's content
// (inv, its UBL attachment and the write's result): each such document is
// tied to the invoice, the invoice takes the document's integrator status
// (as on the normal path, 30 §8) and the warnings the normal path raises
// (the mapping's, POSSIBLE_DUPLICATE) are written. Without such a document
// (another source's request) it does nothing.
func ApplyHeld(ctx context.Context, tx pgx.Tx, taxpayerID int64, inv model.Invoice, attachmentID int64, saved repository.SaveResult) error {
	ettn := strings.ToLower(strings.TrimSpace(inv.UUID))
	if ettn == "" || attachmentID <= 0 || saved.InvoiceID <= 0 {
		return nil
	}
	q := db.New(tx)
	docs, err := q.ListEntegratorHeldDocumentsForApply(ctx, db.ListEntegratorHeldDocumentsForApplyParams{
		TaxpayerID: taxpayerID, Ettn: ettn, UblAttachmentID: pgtype.Int8{Int64: attachmentID, Valid: true},
	})
	if err != nil {
		return fmt.Errorf("entegrator: held documents: %w", err)
	}
	for i, d := range docs {
		if _, err := q.LinkEntegratorDocument(ctx, db.LinkEntegratorDocumentParams{
			TaxpayerID: taxpayerID, ID: d.ID, InvoiceID: pgtype.Int8{Int64: saved.InvoiceID, Valid: true},
		}); err != nil {
			return fmt.Errorf("entegrator: link held document: %w", err)
		}
		if _, err := q.SetInvoiceStatusNormalized(ctx, db.SetInvoiceStatusNormalizedParams{
			TaxpayerID: taxpayerID, ID: saved.InvoiceID, StatusNormalized: d.StatusNormalized,
		}); err != nil {
			return fmt.Errorf("entegrator: held document status: %w", err)
		}
		// The same content is one invoice: its warnings are written once.
		if i > 0 || !saved.Written || saved.Excluded {
			continue
		}
		var warnings []model.Warning
		if len(d.HeldWarnings) > 0 {
			if err := json.Unmarshal(d.HeldWarnings, &warnings); err != nil {
				return fmt.Errorf("entegrator: held warnings: %w", err)
			}
		}
		if err := warn(ctx, q, taxpayerID, inv, saved, warnings); err != nil {
			return err
		}
	}
	return nil
}

// warn records the mapping warnings for the office that serves the
// taxpayer now. Without an active engagement there is no office to warn;
// the invoice is still stored.
func warn(ctx context.Context, q *db.Queries, taxpayerID int64, inv model.Invoice, saved repository.SaveResult, warnings []model.Warning) error {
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
	if len(warnings) == 0 {
		return nil
	}
	eng, err := q.GetActiveEngagementForTaxpayer(ctx, taxpayerID)
	if err != nil {
		return nil //nolint:nilerr // no active office: nothing to warn
	}
	for _, w := range warnings {
		setting, err := q.ResolveWarningSetting(ctx, db.ResolveWarningSettingParams{
			Fallback: model.Severity(w.Code), Code: w.Code, OrganizationID: eng.OrganizationID,
			EngagementID: pgtype.Int8{Int64: eng.ID, Valid: true},
		})
		if err != nil {
			return fmt.Errorf("warning %s: %w", w.Code, err)
		}
		if !setting.Enabled {
			continue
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
			OrganizationID: eng.OrganizationID, EngagementID: eng.ID, TaxpayerID: taxpayerID,
			Period: repository.Text(inv.Period), EntityType: w.EntityType, EntityID: pgtype.Int8{Int64: entityID, Valid: true},
			Code: w.Code, Severity: setting.Severity, Params: raw, Producer: Producer,
		}); err != nil {
			return fmt.Errorf("warning %s: %w", w.Code, err)
		}
	}
	return nil
}

// scope is the worker scope for a taxpayer's document: the taxpayer and the
// office with its active engagement, if any. Which office serves a taxpayer
// is not a question of one tenant, so it is read through rls.System.
func (j *job) scope(ctx context.Context, taxpayerID int64) (rls.Scope, error) {
	var org int64
	err := rls.System(ctx, j.s.pool, "entegrator: office serving the taxpayer", func(ctx context.Context, tx pgx.Tx) error {
		eng, err := db.New(tx).GetActiveEngagementForTaxpayer(ctx, taxpayerID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		org = eng.OrganizationID
		return nil
	})
	if err != nil {
		return rls.Scope{}, err
	}
	return rls.Job(org, taxpayerID), nil
}
