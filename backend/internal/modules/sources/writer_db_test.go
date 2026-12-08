package sources_test

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/model"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/ublmap"
	periodsrepository "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/periods/repository"
	periodsusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/periods/usecase"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/sources"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/testdb"
)

const (
	writerOwnVKN       = "1288331521"
	writerSourceSystem = "parasut"
)

type writerEnv struct {
	d    *testdb.DB
	sub  periodsusecase.Subject
	user int64
}

func setupWriter(t *testing.T) writerEnv {
	t.Helper()
	d := testdb.Open(t)
	org := d.Organization(t)
	tp := d.Taxpayer(t, "legal", writerOwnVKN)
	eng := d.Engagement(t, org, tp)
	return writerEnv{d: d, sub: periodsusecase.Subject{OrganizationID: org, EngagementID: eng, TaxpayerID: tp}, user: d.User(t)}
}

// sourceInvoice is an invoice as a pre-accounting program delivers it.
func sourceInvoice(t *testing.T) model.Invoice {
	t.Helper()
	b, err := os.ReadFile("../invoices/ublmap/testdata/temelfatura-satis.xml")
	if err != nil {
		t.Fatal(err)
	}
	r, err := ublmap.MapXML(b, ublmap.Options{OwnTaxID: writerOwnVKN})
	if err != nil {
		t.Fatal(err)
	}
	inv := r.Invoice
	inv.SourceSystem, inv.SourceID, inv.CaptureMethod = writerSourceSystem, "P-1", model.CaptureAPI
	inv.ContentHash = "1111111111111111111111111111111111111111111111111111111111111111"
	return inv
}

func (e writerEnv) lock(t *testing.T, period string) {
	t.Helper()
	if _, err := e.d.Pool.Exec(context.Background(), `
		INSERT INTO period_locks (organization_id, engagement_id, taxpayer_id, period, locked_by)
		VALUES ($1, $2, $3, $4, $5)`, e.sub.OrganizationID, e.sub.EngagementID, e.sub.TaxpayerID, period, e.user); err != nil {
		t.Fatalf("lock %s: %v", period, err)
	}
}

func (e writerEnv) count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := e.d.Pool.QueryRow(context.Background(), sql, append([]any{e.sub.TaxpayerID}, args...)...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return n
}

func (e writerEnv) write(t *testing.T, inv model.Invoice) sources.Report {
	t.Helper()
	rep, err := sources.Write(context.Background(), e.d.Pool, e.sub.TaxpayerID, writerSourceSystem, sources.Batch{Invoices: []model.Invoice{inv}})
	if err != nil {
		t.Fatal(err)
	}
	return rep
}

// #1053: a source invoice of a locked period writes nothing and waits in a
// change request; reading it again reuses the request, and after the office
// rejected it a later sync neither writes nor asks again. Applying a request
// writes the invoice.
func TestWriteLockedPeriodInvoiceBecomesChangeRequest(t *testing.T) {
	ctx := context.Background()
	e := setupWriter(t)
	inv := sourceInvoice(t)
	e.lock(t, inv.Period)

	rep := e.write(t, inv)
	if rep.InvoicesHeld != 1 || rep.InvoicesCreated != 0 || rep.InvoicesExisting != 0 {
		t.Fatalf("report %+v", rep)
	}
	if n := e.count(t, `SELECT count(*) FROM invoices WHERE taxpayer_id = $1`); n != 0 {
		t.Fatalf("invoices in the locked period = %d, want 0", n)
	}
	if n := e.count(t, `SELECT count(*) FROM invoice_sources WHERE taxpayer_id = $1`); n != 0 {
		t.Fatalf("invoice sources = %d, want 0", n)
	}
	if n := e.count(t, `SELECT count(*) FROM change_requests WHERE taxpayer_id = $1 AND status = 'open' AND period = $2`, inv.Period); n != 1 {
		t.Fatalf("open change requests = %d, want 1", n)
	}
	if n := e.count(t, `SELECT count(*) FROM data_warnings WHERE taxpayer_id = $1 AND code = 'LOCKED_PERIOD_CHANGE' AND status = 'open'`); n != 1 {
		t.Fatalf("LOCKED_PERIOD_CHANGE warnings = %d, want 1", n)
	}

	// The next sync reads the same invoice: still one request.
	if rep = e.write(t, inv); rep.InvoicesHeld != 1 {
		t.Fatalf("second report %+v", rep)
	}
	if n := e.count(t, `SELECT count(*) FROM change_requests WHERE taxpayer_id = $1`); n != 1 {
		t.Fatalf("change requests after second sync = %d, want 1", n)
	}

	// Rejected: later syncs leave the period alone and do not ask again.
	svc := periodsusecase.New(periodsrepository.New(e.d.Pool))
	var id uuid.UUID
	if err := e.d.Pool.QueryRow(ctx, `SELECT uuid FROM change_requests WHERE taxpayer_id = $1`, e.sub.TaxpayerID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Reject(ctx, e.sub, id, e.user); err != nil {
		t.Fatalf("reject: %v", err)
	}
	rep = e.write(t, inv)
	if rep.InvoicesHeld != 0 || rep.InvoicesCreated != 0 || rep.Excluded[sources.ExcludedLockedRejected] != 1 {
		t.Fatalf("report after reject %+v", rep)
	}
	if n := e.count(t, `SELECT count(*) FROM change_requests WHERE taxpayer_id = $1`); n != 1 {
		t.Fatalf("change requests after reject = %d, want 1", n)
	}
	if n := e.count(t, `SELECT count(*) FROM invoices WHERE taxpayer_id = $1`); n != 0 {
		t.Fatalf("invoices after reject = %d, want 0", n)
	}

	// Changed content is a new request; applying it writes the invoice.
	changed := inv
	changed.Notes = "changed at the source"
	changed.ContentHash = "2222222222222222222222222222222222222222222222222222222222222222"
	if rep = e.write(t, changed); rep.InvoicesHeld != 1 {
		t.Fatalf("report for changed content %+v", rep)
	}
	if err := e.d.Pool.QueryRow(ctx, `SELECT uuid FROM change_requests WHERE taxpayer_id = $1 AND status = 'open'`, e.sub.TaxpayerID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Apply(ctx, e.sub, id, e.user); err != nil {
		t.Fatalf("apply: %v", err)
	}
	if n := e.count(t, `SELECT count(*) FROM invoices WHERE taxpayer_id = $1 AND period = $2 AND source_system = $3`, inv.Period, writerSourceSystem); n != 1 {
		t.Fatalf("invoices after apply = %d, want 1", n)
	}
	// The applied invoice is now known by its source key: nothing more to hold.
	if rep = e.write(t, changed); rep.InvoicesExisting != 1 || rep.InvoicesHeld != 0 {
		t.Fatalf("report after apply %+v", rep)
	}
}

// #1053: an open period is written as before.
func TestWriteOpenPeriodInvoiceIsWritten(t *testing.T) {
	e := setupWriter(t)
	inv := sourceInvoice(t)
	other := "2019-01"
	if other == inv.Period {
		t.Fatal("fixture period collides with the locked month")
	}
	e.lock(t, other) // another month is locked; the invoice's own month is open

	rep := e.write(t, inv)
	if rep.InvoicesCreated != 1 || rep.InvoicesHeld != 0 || rep.InvoicesExisting != 0 {
		t.Fatalf("report %+v", rep)
	}
	if n := e.count(t, `SELECT count(*) FROM invoices WHERE taxpayer_id = $1 AND period = $2`, inv.Period); n != 1 {
		t.Fatalf("invoices = %d, want 1", n)
	}
	if n := e.count(t, `SELECT count(*) FROM change_requests WHERE taxpayer_id = $1`); n != 0 {
		t.Fatalf("change requests = %d, want 0", n)
	}
	if rep = e.write(t, inv); rep.InvoicesExisting != 1 || rep.InvoicesCreated != 0 {
		t.Fatalf("second report %+v", rep)
	}
}
