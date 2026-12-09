package entegrator_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/furkanmeclis/go-ubltr/provider"
	"github.com/furkanmeclis/go-ubltr/provider/providertest"
	"github.com/google/uuid"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/entegrator"
	periodsrepository "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/periods/repository"
	periodsusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/periods/usecase"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/storage"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/testdb"
)

// The guard lives in periods/repository, which imports this package, so the
// locked period tests are an external test package.

const lockedOwnVKN = "1288331521"

var (
	lockedUUIDRe = regexp.MustCompile(`(<UUID[^>]*>)[^<]+(</UUID>)`)
	lockedIDRe   = regexp.MustCompile(`(<ID xmlns="urn:oasis:names:specification:ubl:schema:xsd:CommonBasicComponents-2">)GIB2026[0-9]{9}(</ID>)`)
)

type lockedEnv struct {
	d       *testdb.DB
	q       *db.Queries
	org     int64
	eng     int64
	tp      int64
	user    int64
	conn    db.SourceConnection
	fake    *providertest.Fake
	svc     *entegrator.Service
	periods *periodsusecase.Service
}

func (e *lockedEnv) subject() periodsusecase.Subject {
	return periodsusecase.Subject{OrganizationID: e.org, EngagementID: e.eng, TaxpayerID: e.tp}
}

func lockedTime(t *testing.T, s string) time.Time {
	t.Helper()
	v, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// setupLocked builds the service the way the worker does: with the period guard.
func setupLocked(t *testing.T) *lockedEnv {
	t.Helper()
	d := testdb.Open(t)
	e := &lockedEnv{d: d, q: db.New(d.Pool), fake: providertest.NewFake()}
	e.org = d.Organization(t)
	e.tp = d.Taxpayer(t, "legal", lockedOwnVKN)
	e.eng = d.Engagement(t, e.org, e.tp)
	e.user = d.User(t)
	conn, err := e.q.CreateSourceConnection(context.Background(), db.CreateSourceConnectionParams{
		TaxpayerID: e.tp, SourceSystem: "entegrator_fake", SetupState: "active", Meta: []byte(`{}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	e.conn = conn
	e.fake.SetClock(func() time.Time { return lockedTime(t, "2026-11-10T09:00:00+03:00") })
	e.svc = entegrator.New(d.Pool, nil, storage.NewMemory(), entegrator.Config{RequestGap: -1}, nil).
		WithOpener(func(_ context.Context, c db.SourceConnection, own string) (*entegrator.Client, error) {
			if c.ID != conn.ID || own != lockedOwnVKN {
				return nil, errors.New("unexpected connection")
			}
			return entegrator.Wrap(e.fake), nil
		}).
		WithClock(func() time.Time { return lockedTime(t, "2026-11-11T10:00:00+03:00") }).
		WithPeriodGuard(periodsrepository.NewRecurringGuard())
	e.periods = periodsusecase.New(periodsrepository.New(d.Pool))
	return e
}

// deliver puts one incoming invoice in the fake integrator's inbox and
// returns its ETTN and period.
func (e *lockedEnv) deliver(t *testing.T, n int, status provider.Status) (ettn, period string) {
	t.Helper()
	info, b, period := lockedDocument(t, n, status)
	e.fake.Deliver(info, b)
	return strings.ToLower(info.UUID), period
}

// lockedDocument builds incoming invoice n: its listing header, UBL and period.
func lockedDocument(t *testing.T, n int, status provider.Status) (provider.DocumentInfo, []byte, string) {
	t.Helper()
	b, err := os.ReadFile("testdata/temelfatura-satis.xml")
	if err != nil {
		t.Fatal(err)
	}
	ettn := uuid.NewString()
	b = lockedUUIDRe.ReplaceAll(b, []byte("${1}"+ettn+"${2}"))
	b = lockedIDRe.ReplaceAll(b, []byte(fmt.Sprintf("${1}TST2026%09d${2}", n)))
	b = bytes.ReplaceAll(b, []byte(`schemeID="VKN">`+lockedOwnVKN), []byte(`schemeID="VKN">4840847211`))
	b = bytes.ReplaceAll(b, []byte(`schemeID="TCKN">12345678901`), []byte(`schemeID="VKN">`+lockedOwnVKN))
	issue := regexp.MustCompile(`<IssueDate[^>]*>(\d{4}-\d{2})-\d{2}</`).FindSubmatch(b)
	if issue == nil {
		t.Fatal("fixture has no IssueDate")
	}
	info := provider.DocumentInfo{Kind: provider.EInvoice, UUID: strings.ToUpper(ettn), ID: fmt.Sprintf("TST2026%09d", n),
		Profile: "TEMELFATURA", Status: status, IssueDate: string(issue[1]) + "-01",
		CreatedAt: lockedTime(t, "2026-11-10T09:00:00+03:00")}
	return info, b, string(issue[1])
}

func (e *lockedEnv) lock(t *testing.T, period string) {
	t.Helper()
	if _, err := e.d.Pool.Exec(context.Background(), `
		INSERT INTO period_locks (organization_id, engagement_id, taxpayer_id, period, locked_by)
		VALUES ($1, $2, $3, $4, $5)`, e.org, e.eng, e.tp, period, e.user); err != nil {
		t.Fatalf("lock %s: %v", period, err)
	}
}

func (e *lockedEnv) count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := e.d.Pool.QueryRow(context.Background(), sql, append([]any{e.tp}, args...)...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return n
}

// #1053: a document pulled for a locked period writes no invoice; it waits
// in a change request with the blocking warning that tells the office.
// Applying the request writes the invoice, the next run ties the document to
// it with the integrator status, and the invoice shows as a late document.
func TestPulledDocumentOfLockedPeriodBecomesChangeRequest(t *testing.T) {
	ctx := context.Background()
	e := setupLocked(t)
	ettn, period := e.deliver(t, 1, provider.StatusRejected)
	e.lock(t, period)

	rep, err := e.svc.Run(ctx, e.tp, e.conn.Uuid, entegrator.RunBackfill)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Status != "success" || rep.Counters.UBLFetched != 1 || rep.Counters.UBLHeld != 1 || rep.Counters.UBLFailed != 0 {
		t.Fatalf("report %+v", rep)
	}
	if n := e.count(t, `SELECT count(*) FROM invoices WHERE taxpayer_id = $1`); n != 0 {
		t.Fatalf("invoices in the locked period = %d, want 0", n)
	}
	if n := e.count(t, `SELECT count(*) FROM invoice_sources WHERE taxpayer_id = $1`); n != 0 {
		t.Fatalf("invoice sources = %d, want 0", n)
	}
	if n := e.count(t, `SELECT count(*) FROM change_requests WHERE taxpayer_id = $1 AND status = 'open' AND period = $2 AND entity_id IS NULL`, period); n != 1 {
		t.Fatalf("open change requests = %d, want 1", n)
	}
	if n := e.count(t, `SELECT count(*) FROM data_warnings WHERE taxpayer_id = $1 AND code = 'LOCKED_PERIOD_CHANGE' AND status = 'open' AND severity = 'blocker'`); n != 1 {
		t.Fatalf("LOCKED_PERIOD_CHANGE warnings = %d, want 1", n)
	}
	// The document is held (its UBL is kept) and has no invoice yet.
	if n := e.count(t, `SELECT count(*) FROM entegrator_documents WHERE taxpayer_id = $1 AND ettn = $2 AND ubl_status = 'held' AND ubl_attachment_id IS NOT NULL AND invoice_id IS NULL`, ettn); n != 1 {
		t.Fatalf("held document rows = %d, want 1", n)
	}

	// A second run does not fetch it again and opens no second request.
	if rep, err = e.svc.Run(ctx, e.tp, e.conn.Uuid, entegrator.RunIncremental); err != nil || rep.Counters.UBLFetched != 0 {
		t.Fatalf("second run: %+v %v", rep, err)
	}
	if n := e.count(t, `SELECT count(*) FROM change_requests WHERE taxpayer_id = $1`); n != 1 {
		t.Fatalf("change requests after second run = %d, want 1", n)
	}

	// The office applies the request: the invoice is written.
	var id uuid.UUID
	if err := e.d.Pool.QueryRow(ctx, `SELECT uuid FROM change_requests WHERE taxpayer_id = $1`, e.tp).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if _, err := e.periods.Apply(ctx, e.subject(), id, e.user); err != nil {
		t.Fatalf("apply: %v", err)
	}
	if n := e.count(t, `SELECT count(*) FROM invoices WHERE taxpayer_id = $1 AND ettn::text = $2 AND period = $3`, ettn, period); n != 1 {
		t.Fatalf("invoices after apply = %d, want 1", n)
	}
	if n := e.count(t, `SELECT count(*) FROM attachments WHERE taxpayer_id = $1 AND kind = 'ubl_xml' AND owner_type = 'invoice'`); n != 1 {
		t.Fatalf("UBL attachments owned by the invoice = %d, want 1", n)
	}

	// Applying ties the document to the invoice, with the integrator's
	// status, at once (#1130); the next run leaves it so.
	linked := `
		SELECT count(*) FROM entegrator_documents d
		JOIN invoices i ON i.taxpayer_id = d.taxpayer_id AND i.id = d.invoice_id
		WHERE d.taxpayer_id = $1 AND d.ettn = $2 AND d.ubl_status = 'ok' AND i.status_normalized = 'cancelled'`
	if n := e.count(t, linked, ettn); n != 1 {
		t.Fatalf("document linked at apply = %d, want 1", n)
	}
	if _, err = e.svc.Run(ctx, e.tp, e.conn.Uuid, entegrator.RunIncremental); err != nil {
		t.Fatal(err)
	}
	if n := e.count(t, `
		SELECT count(*) FROM entegrator_documents d
		JOIN invoices i ON i.taxpayer_id = d.taxpayer_id AND i.id = d.invoice_id
		WHERE d.taxpayer_id = $1 AND d.ettn = $2 AND i.status_normalized = d.status_normalized AND i.status_normalized = 'cancelled'`, ettn); n != 1 {
		t.Fatalf("document linked with status = %d, want 1", n)
	}
}

// #1053: the invoice written by applying the request is a late document
// ("geç gelen"): it arrived after its period was closed.
func TestAppliedChangeRequestIsLateDocument(t *testing.T) {
	ctx := context.Background()
	e := setupLocked(t)
	ettn, period := e.deliver(t, 1, provider.StatusReceived)
	// The period was closed before the document came in.
	if _, err := e.d.Pool.Exec(ctx, `
		INSERT INTO period_locks (organization_id, engagement_id, taxpayer_id, period, locked_by, locked_at)
		VALUES ($1, $2, $3, $4, $5, NOW() - INTERVAL '1 hour')`, e.org, e.eng, e.tp, period, e.user); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Run(ctx, e.tp, e.conn.Uuid, entegrator.RunBackfill); err != nil {
		t.Fatal(err)
	}
	var id uuid.UUID
	if err := e.d.Pool.QueryRow(ctx, `SELECT uuid FROM change_requests WHERE taxpayer_id = $1 AND status = 'open'`, e.tp).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if _, err := e.periods.Apply(ctx, e.subject(), id, e.user); err != nil {
		t.Fatalf("apply: %v", err)
	}
	if _, err := e.q.ScanLateDocuments(ctx, db.ScanLateDocumentsParams{OrganizationID: e.org}); err != nil {
		t.Fatal(err)
	}
	if n := e.count(t, `
		SELECT count(*) FROM late_documents ld
		JOIN invoices i ON i.id = ld.document_id AND i.taxpayer_id = $1
		WHERE ld.document_type = 'invoice' AND ld.period = $3 AND ld.close_reason = 'lock' AND i.ettn::text = $2`, ettn, period); n != 1 {
		t.Fatalf("late documents = %d, want 1", n)
	}
}

// #1053: an open period is written as before, guard or not.
func TestPulledDocumentOfOpenPeriodIsWritten(t *testing.T) {
	ctx := context.Background()
	e := setupLocked(t)
	ettn, period := e.deliver(t, 1, provider.StatusReceived)
	// Another month is locked; the document's own month is open.
	other := "2019-01"
	if other == period {
		t.Fatal("fixture period collides with the locked month")
	}
	e.lock(t, other)

	rep, err := e.svc.Run(ctx, e.tp, e.conn.Uuid, entegrator.RunBackfill)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Counters.UBLFetched != 1 || rep.Counters.UBLHeld != 0 {
		t.Fatalf("report %+v", rep)
	}
	if n := e.count(t, `SELECT count(*) FROM invoices WHERE taxpayer_id = $1 AND ettn::text = $2`, ettn); n != 1 {
		t.Fatalf("invoices = %d, want 1", n)
	}
	if n := e.count(t, `SELECT count(*) FROM entegrator_documents WHERE taxpayer_id = $1 AND ubl_status = 'ok' AND invoice_id IS NOT NULL`); n != 1 {
		t.Fatalf("documents with invoice = %d, want 1", n)
	}
	if n := e.count(t, `SELECT count(*) FROM change_requests WHERE taxpayer_id = $1`); n != 0 {
		t.Fatalf("change requests = %d, want 0", n)
	}
}
