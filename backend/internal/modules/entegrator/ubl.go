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

// linkHeld ties documents whose invoice waited in a change request (locked
// period, #1053) to the invoice once the office applied the request, and
// gives the invoice the integrator status the document has now.
func (j *job) linkHeld(ctx context.Context) error {
	_, err := j.s.q.LinkEntegratorHeldDocuments(ctx, db.LinkEntegratorHeldDocumentsParams{TaxpayerID: j.conn.TaxpayerID, ConnectionID: j.conn.ID})
	return err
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
	if held {
		j.cnt.UBLHeld++
	}
	return nil
}

// storeUBL maps and stores the downloaded payload; the row is marked ok in
// the same transaction as the invoice. held: the invoice's period is locked,
// so the content waits in a change request and no invoice was written.
func (j *job) storeUBL(ctx context.Context, d db.EntegratorDocument, payload []byte) (held bool, _ *ublFailure) {
	items, err := ublmap.Extract(d.Ettn+".xml", payload, ublmap.DefaultLimits)
	if err != nil {
		return false, &ublFailure{CodePayloadUnknown, err}
	}
	var xml []byte
	for _, it := range items {
		if it.Err == nil && it.Kind == ubltr.KindInvoice {
			xml = it.XML
			break
		}
	}
	if xml == nil {
		return false, &ublFailure{CodePayloadUnknown, errors.New("no invoice in the downloaded payload")}
	}
	dir := model.DirectionIncoming
	if d.Direction == "outgoing" {
		dir = model.DirectionOutgoing
	}
	mapped, err := ublmap.MapXML(xml, ublmap.Options{OwnTaxID: j.ownTaxID, Direction: dir, SourceSystem: j.conn.SourceSystem, CaptureMethod: model.CaptureAPI})
	var pm *ublmap.PartyMismatchError
	if errors.As(err, &pm) {
		return false, &ublFailure{CodePartyMismatch, errors.New("own VKN/TCKN is not on the invoice")}
	}
	if err != nil {
		return false, &ublFailure{CodeMapping, err}
	}
	inv := mapped.Invoice
	if !strings.EqualFold(strings.TrimSpace(inv.UUID), d.Ettn) {
		return false, &ublFailure{CodeUUIDMismatch, fmt.Errorf("UBL UUID %s differs from the listed ETTN", inv.UUID)}
	}
	held, err = j.save(ctx, d, inv, xml, mapped.Warnings)
	if err != nil {
		return false, &ublFailure{CodeStore, err}
	}
	return held, nil
}

// save writes the invoice. A locked period is left unchanged (02 §3.4,
// #1053): the content goes to a change request, whose LOCKED_PERIOD_CHANGE
// warning tells the office, and held is true. The document is then ok (its
// UBL is here, kept as attachment) without an invoice; linkHeld ties it to
// the invoice after the request is applied.
func (j *job) save(ctx context.Context, d db.EntegratorDocument, inv model.Invoice, xml []byte, warnings []model.Warning) (held bool, _ error) {
	sum := sha256.Sum256(xml)
	sha := hex.EncodeToString(sum[:])
	key := fmt.Sprintf("taxpayers/%d/ubl/%s.xml", d.TaxpayerID, sha)
	exists, err := j.s.store.Exists(ctx, key)
	if err != nil {
		return false, err
	}
	if !exists {
		if err := j.s.store.Upload(ctx, storage.File{Body: bytes.NewReader(xml), Size: int64(len(xml)), Filename: d.Ettn + ".xml", ContentType: "application/xml"}, key); err != nil {
			return false, err
		}
	}
	scope, err := j.scope(ctx, d.TaxpayerID)
	if err != nil {
		return false, err
	}
	inScope := rls.InScope(ctx)
	tx, err := database.Begin(ctx, j.s.pool)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if !inScope {
		// The document's writes run under the taxpayer and the office that
		// serves it now (issue #166).
		if err := rls.Apply(ctx, tx, scope); err != nil {
			return false, err
		}
	}
	q := db.New(tx)
	att, err := q.UpsertAttachment(ctx, db.UpsertAttachmentParams{
		TaxpayerID: d.TaxpayerID, Kind: "ubl_xml", StorageKey: key, Sha256: sha, SizeBytes: int64(len(xml)),
		ContentType: repository.Text("application/xml"), FileName: repository.Text(d.Ettn + ".xml"),
	})
	if err != nil {
		return false, err
	}
	saved, err := repository.SaveInvoiceGuarded(ctx, tx, d.TaxpayerID, inv, att.ID, j.s.guard)
	if err != nil {
		return false, err
	}
	if saved.Outcome == repository.OutcomeHeld {
		if _, err := q.SetEntegratorDocumentUBL(ctx, db.SetEntegratorDocumentUBLParams{
			TaxpayerID: d.TaxpayerID, ID: d.ID, UblStatus: "ok", UblAttachmentID: pgtype.Int8{Int64: att.ID, Valid: true},
		}); err != nil {
			return false, err
		}
		return true, tx.Commit(ctx)
	}
	if _, err := q.SetAttachmentOwner(ctx, db.SetAttachmentOwnerParams{TaxpayerID: d.TaxpayerID, ID: att.ID, OwnerType: repository.Text("invoice"), OwnerID: pgtype.Int8{Int64: saved.InvoiceID, Valid: true}}); err != nil {
		return false, err
	}
	// The integrator status decides whether the invoice counts (30 §8).
	if _, err := q.SetInvoiceStatusNormalized(ctx, db.SetInvoiceStatusNormalizedParams{TaxpayerID: d.TaxpayerID, ID: saved.InvoiceID, StatusNormalized: d.StatusNormalized}); err != nil {
		return false, err
	}
	if _, err := q.SetEntegratorDocumentUBL(ctx, db.SetEntegratorDocumentUBLParams{
		TaxpayerID: d.TaxpayerID, ID: d.ID, UblStatus: "ok",
		UblAttachmentID: pgtype.Int8{Int64: att.ID, Valid: true}, InvoiceID: pgtype.Int8{Int64: saved.InvoiceID, Valid: true},
	}); err != nil {
		return false, err
	}
	if saved.Written && !saved.Excluded {
		if err := j.warn(ctx, q, d, inv, saved, warnings); err != nil {
			return false, err
		}
	}
	return false, tx.Commit(ctx)
}

// warn records the mapping warnings for the office that serves the
// taxpayer now. Without an active engagement there is no office to warn;
// the invoice is still stored.
func (j *job) warn(ctx context.Context, q *db.Queries, d db.EntegratorDocument, inv model.Invoice, saved repository.SaveResult, warnings []model.Warning) error {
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
	eng, err := q.GetActiveEngagementForTaxpayer(ctx, d.TaxpayerID)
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
			OrganizationID: eng.OrganizationID, EngagementID: eng.ID, TaxpayerID: d.TaxpayerID,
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
