package entegrator_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/furkanmeclis/go-ubltr/provider"
	"github.com/google/uuid"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/entegrator"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/model"
	invoicerepo "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/repository"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/ublmap"
)

func (e *lockedEnv) openRequest(t *testing.T) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := e.d.Pool.QueryRow(context.Background(),
		`SELECT uuid FROM change_requests WHERE taxpayer_id = $1 AND status = 'open' ORDER BY id DESC LIMIT 1`, e.tp).Scan(&id); err != nil {
		t.Fatalf("open change request: %v", err)
	}
	return id
}

func (e *lockedEnv) unlock(t *testing.T, period string) {
	t.Helper()
	if _, err := e.periods.Unlock(context.Background(), e.subject(), period, "test: reopened", e.user); err != nil {
		t.Fatalf("unlock %s: %v", period, err)
	}
}

func (e *lockedEnv) docStatus(t *testing.T, ettn string) (ublStatus string, hasInvoice bool) {
	t.Helper()
	if err := e.d.Pool.QueryRow(context.Background(),
		`SELECT ubl_status, invoice_id IS NOT NULL FROM entegrator_documents WHERE taxpayer_id = $1 AND ettn = $2`, e.tp, ettn).Scan(&ublStatus, &hasInvoice); err != nil {
		t.Fatal(err)
	}
	return ublStatus, hasInvoice
}

// #1130: a document whose request the office rejected stays held while the
// period is locked (fetched again it opens no request and counts as
// rejected, not as waiting), and is fetched and written the normal way once
// the period is open again.
func TestRejectedHeldDocumentIsFetchedAgainAfterUnlock(t *testing.T) {
	ctx := context.Background()
	e := setupLocked(t)
	ettn, period := e.deliver(t, 1, provider.StatusReceived)
	e.lock(t, period)
	if _, err := e.svc.Run(ctx, e.tp, e.conn.Uuid, entegrator.RunBackfill); err != nil {
		t.Fatal(err)
	}
	if _, err := e.periods.Reject(ctx, e.subject(), e.openRequest(t), e.user); err != nil {
		t.Fatalf("reject: %v", err)
	}

	// Still locked: nothing is fetched again by itself.
	rep, err := e.svc.Run(ctx, e.tp, e.conn.Uuid, entegrator.RunIncremental)
	if err != nil || rep.Counters.UBLFetched != 0 || rep.Counters.UBLRequeued != 0 {
		t.Fatalf("locked run: %+v %v", rep.Counters, err)
	}
	if s, inv := e.docStatus(t, ettn); s != "held" || inv {
		t.Fatalf("document = %s invoice %v, want held without invoice", s, inv)
	}
	// Fetched again while locked (a retry): the rejected content opens no
	// request and is not counted as waiting in one.
	if _, err := e.d.Pool.Exec(ctx, `UPDATE entegrator_documents SET ubl_status = 'pending' WHERE taxpayer_id = $1 AND ettn = $2`, e.tp, ettn); err != nil {
		t.Fatal(err)
	}
	rep, err = e.svc.Run(ctx, e.tp, e.conn.Uuid, entegrator.RunIncremental)
	if err != nil || rep.Counters.UBLFetched != 1 || rep.Counters.UBLHeld != 0 || rep.Counters.UBLHeldRejected != 1 {
		t.Fatalf("refetch while locked: %+v %v", rep.Counters, err)
	}
	if n := e.count(t, `SELECT count(*) FROM change_requests WHERE taxpayer_id = $1`); n != 1 {
		t.Fatalf("change requests = %d, want 1", n)
	}

	// The period is reopened: the next run queues the document again and
	// writes its invoice.
	e.unlock(t, period)
	rep, err = e.svc.Run(ctx, e.tp, e.conn.Uuid, entegrator.RunIncremental)
	if err != nil || rep.Counters.UBLRequeued != 1 || rep.Counters.UBLFetched != 1 || rep.Counters.UBLHeld+rep.Counters.UBLHeldRejected != 0 {
		t.Fatalf("run after unlock: %+v %v", rep.Counters, err)
	}
	if s, inv := e.docStatus(t, ettn); s != "ok" || !inv {
		t.Fatalf("document = %s invoice %v, want ok with invoice", s, inv)
	}
	if n := e.count(t, `SELECT count(*) FROM invoices WHERE taxpayer_id = $1 AND ettn::text = $2 AND period = $3`, ettn, period); n != 1 {
		t.Fatalf("invoices = %d, want 1", n)
	}
}

// #1130: the period summary counts a held document in its own bucket, so
// listed = in_panel + missing + pending + held.
func TestCompletenessCountsHeldDocuments(t *testing.T) {
	ctx := context.Background()
	e := setupLocked(t)
	_, period := e.deliver(t, 1, provider.StatusReceived)
	e.lock(t, period)
	if _, err := e.svc.Run(ctx, e.tp, e.conn.Uuid, entegrator.RunBackfill); err != nil {
		t.Fatal(err)
	}
	conns := entegrator.NewConnections(e.d.Pool, nil, nil).WithClock(func() time.Time { return lockedTime(t, "2026-11-11T10:00:00+03:00") })
	sum, err := conns.Completeness(ctx, e.tp, e.conn.Uuid, period)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Listed != 1 || sum.Held != 1 || sum.InPanel != 0 || sum.Pending != 0 || sum.Missing != 0 {
		t.Fatalf("summary %+v", sum.CompletenessMonth)
	}
	if sum.Listed != sum.InPanel+sum.Missing+sum.Pending+sum.Held {
		t.Fatalf("buckets do not add up: %+v", sum.CompletenessMonth)
	}
}

// #1130: applying the request writes the warnings the normal path raises
// (the held mapping warnings) for the new invoice.
func TestAppliedHeldDocumentRaisesItsWarnings(t *testing.T) {
	ctx := context.Background()
	e := setupLocked(t)
	ettn, period := e.deliver(t, 1, provider.StatusReceived)
	e.lock(t, period)
	if _, err := e.svc.Run(ctx, e.tp, e.conn.Uuid, entegrator.RunBackfill); err != nil {
		t.Fatal(err)
	}
	held, err := json.Marshal([]model.Warning{{Code: model.WarnUnknownTaxCode, EntityType: model.EntityInvoice, Params: map[string]any{"code": "9999"}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.d.Pool.Exec(ctx, `UPDATE entegrator_documents SET held_warnings = $3 WHERE taxpayer_id = $1 AND ettn = $2`, e.tp, ettn, held); err != nil {
		t.Fatal(err)
	}
	if _, err := e.periods.Apply(ctx, e.subject(), e.openRequest(t), e.user); err != nil {
		t.Fatalf("apply: %v", err)
	}
	if n := e.count(t, `
		SELECT count(*) FROM data_warnings w
		JOIN invoices i ON i.taxpayer_id = w.taxpayer_id AND i.id = w.entity_id
		WHERE w.taxpayer_id = $1 AND w.entity_type = 'invoice' AND w.code = $2 AND w.producer = $3 AND w.status = 'open'
		  AND i.ettn::text = $4`, model.WarnUnknownTaxCode, entegrator.Producer, ettn); n != 1 {
		t.Fatalf("held warnings written = %d, want 1", n)
	}
	if s, inv := e.docStatus(t, ettn); s != "ok" || !inv {
		t.Fatalf("document = %s invoice %v, want ok with invoice", s, inv)
	}
}

// #1130: a held document is not tied to an invoice with the same ETTN while
// its own request is still open.
func TestHeldDocumentWithOpenRequestIsNotLinked(t *testing.T) {
	ctx := context.Background()
	e := setupLocked(t)
	info, xml, period := lockedDocument(t, 1, provider.StatusReceived)
	e.fake.Deliver(info, xml)
	ettn := strings.ToLower(info.UUID)
	e.lock(t, period)
	if _, err := e.svc.Run(ctx, e.tp, e.conn.Uuid, entegrator.RunBackfill); err != nil {
		t.Fatal(err)
	}
	// An invoice with the same ETTN appears: another channel wrote it
	// without the guard.
	mapped, err := ublmap.MapXML(xml, ublmap.Options{OwnTaxID: lockedOwnVKN, Direction: model.DirectionIncoming,
		SourceSystem: "excel_import", CaptureMethod: model.CaptureManual})
	if err != nil {
		t.Fatal(err)
	}
	tx, err := e.d.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := invoicerepo.SaveInvoice(ctx, tx, e.tp, mapped.Invoice, 0); err != nil {
		_ = tx.Rollback(ctx)
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if n := e.count(t, `SELECT count(*) FROM invoices WHERE taxpayer_id = $1 AND ettn::text = $2`, ettn); n != 1 {
		t.Fatalf("other channel's invoice = %d, want 1", n)
	}
	if _, err := e.svc.Run(ctx, e.tp, e.conn.Uuid, entegrator.RunIncremental); err != nil {
		t.Fatal(err)
	}
	if s, inv := e.docStatus(t, ettn); s != "held" || inv {
		t.Fatalf("document = %s invoice %v, want held without invoice while the request is open", s, inv)
	}
}

// #1130: an integrator status change of an invoice in a locked period is
// not written silently: it waits in a change request; applying it writes it.
func TestStatusChangeInLockedPeriodBecomesChangeRequest(t *testing.T) {
	ctx := context.Background()
	e := setupLocked(t)
	info, xml, period := lockedDocument(t, 1, provider.StatusReceived)
	e.fake.Deliver(info, xml)
	ettn := strings.ToLower(info.UUID)
	if _, err := e.svc.Run(ctx, e.tp, e.conn.Uuid, entegrator.RunBackfill); err != nil {
		t.Fatal(err)
	}
	invoiceStatus := `SELECT count(*) FROM invoices WHERE taxpayer_id = $1 AND ettn::text = $2 AND status_normalized = $3`
	if n := e.count(t, invoiceStatus, ettn, "active"); n != 1 {
		t.Fatalf("active invoice = %d, want 1", n)
	}
	e.lock(t, period)

	// The integrator cancels it after the period was closed.
	info.Status = provider.StatusCancelled
	e.fake.Deliver(info, xml)
	rep, err := e.svc.Run(ctx, e.tp, e.conn.Uuid, entegrator.RunFullScan)
	if err != nil || rep.Counters.StatusChanged != 1 || rep.Counters.StatusHeld < 1 {
		t.Fatalf("status run: %+v %v", rep.Counters, err)
	}
	if n := e.count(t, invoiceStatus, ettn, "active"); n != 1 {
		t.Fatalf("invoice of the locked period changed status")
	}
	if n := e.count(t, `
		SELECT count(*) FROM change_requests cr JOIN invoices i ON i.taxpayer_id = cr.taxpayer_id AND i.id = cr.entity_id
		WHERE cr.taxpayer_id = $1 AND cr.status = 'open' AND cr.entity_type = 'invoice' AND i.ettn::text = $2
		  AND cr.new_payload->'status'->>'status_normalized' = 'cancelled'`, ettn); n != 1 {
		t.Fatalf("status change requests = %d, want 1", n)
	}
	if n := e.count(t, `SELECT count(*) FROM data_warnings WHERE taxpayer_id = $1 AND code = 'LOCKED_PERIOD_CHANGE' AND status = 'open'`); n != 1 {
		t.Fatalf("LOCKED_PERIOD_CHANGE warnings = %d, want 1", n)
	}
	// Another run reuses the open request.
	if _, err := e.svc.Run(ctx, e.tp, e.conn.Uuid, entegrator.RunIncremental); err != nil {
		t.Fatal(err)
	}
	if n := e.count(t, `SELECT count(*) FROM change_requests WHERE taxpayer_id = $1`); n != 1 {
		t.Fatalf("change requests = %d, want 1", n)
	}

	if _, err := e.periods.Apply(ctx, e.subject(), e.openRequest(t), e.user); err != nil {
		t.Fatalf("apply: %v", err)
	}
	if n := e.count(t, invoiceStatus, ettn, "cancelled"); n != 1 {
		t.Fatalf("cancelled invoice after apply = %d, want 1", n)
	}
}
