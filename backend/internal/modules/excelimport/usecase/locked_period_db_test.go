package usecase

import (
	"context"
	"errors"
	"testing"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/testdb"
)

// lockedCSV has one sales row in October and one in November 2026.
const lockedCSV = "Rapor: Satışlar\n\nTarih;Belge No;Vergi No;Ünvan;KDV %20;Toplam;Plasiyer\n" +
	"15.10.2026;A-1;1234567890;Alıcı A;20,00;120,00;Ali\n" +
	"16.11.2026;A-2;9876543210;Alıcı B;200,00;1.200,00;Veli\n"

type lockedEnv struct {
	d    *testdb.DB
	svc  *Service
	sc   engagementctx.Scope
	user int64
}

func setupLocked(t *testing.T) lockedEnv {
	t.Helper()
	d := testdb.Open(t)
	org := d.Organization(t)
	tp := d.Taxpayer(t, "legal", "1288331521")
	eng := d.Engagement(t, org, tp)
	return lockedEnv{
		d: d, svc: New(d.Pool, &memStore{m: map[string][]byte{}}, &countingAI{answer: answer}, nil),
		sc: engagementctx.Scope{ID: eng, OrganizationID: org, TaxpayerID: tp}, user: d.User(t),
	}
}

func (e lockedEnv) lock(t *testing.T, period string) {
	t.Helper()
	if _, err := e.d.Pool.Exec(context.Background(), `
		INSERT INTO period_locks (organization_id, engagement_id, taxpayer_id, period, locked_by)
		VALUES ($1, $2, $3, $4, $5)`, e.sc.OrganizationID, e.sc.ID, e.sc.TaxpayerID, period, e.user); err != nil {
		t.Fatalf("lock %s: %v", period, err)
	}
}

func (e lockedEnv) count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := e.d.Pool.QueryRow(context.Background(), sql, append([]any{e.sc.TaxpayerID}, args...)...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return n
}

// preview uploads the file and takes it to the preview step.
func (e lockedEnv) preview(t *testing.T, file string) View {
	t.Helper()
	ctx := context.Background()
	v, err := e.svc.Upload(ctx, e.sc, e.user, "sales.csv", []byte(file), UploadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	in := MappingInput{}
	in.Columns = append(in.Columns, struct {
		Column string `json:"column"`
		Field  string `json:"field"`
	}{"E", "tax_summary[20].vat"})
	if v, err = e.svc.SetMapping(ctx, e.sc, v.UUID, e.user, in); err != nil {
		t.Fatal(err)
	}
	if v.Status != StatusPreview || v.Summary.OK != 2 {
		t.Fatalf("preview: %s %+v", v.Status, v.Summary)
	}
	return v
}

// #1053: committing rows of a locked period first asks for confirmation and
// writes nothing; the confirmed commit writes the open month's row and sends
// the locked month's row to a change request.
func TestCommitLockedPeriodRowsNeedConfirmationThenBecomeChangeRequests(t *testing.T) {
	ctx := context.Background()
	e := setupLocked(t)
	e.lock(t, "2026-10")
	v := e.preview(t, lockedCSV)

	_, err := e.svc.Commit(ctx, e.sc, v.UUID, e.user, "k1", false)
	var locked *LockedPeriodError
	if !errors.As(err, &locked) || locked.Rows != 1 || len(locked.Periods) != 1 || locked.Periods[0] != "2026-10" {
		t.Fatalf("unconfirmed commit: %v", err)
	}
	if n := e.count(t, `SELECT count(*) FROM invoices WHERE taxpayer_id = $1`); n != 0 {
		t.Fatalf("invoices after unconfirmed commit = %d, want 0", n)
	}
	if n := e.count(t, `SELECT count(*) FROM change_requests WHERE taxpayer_id = $1`); n != 0 {
		t.Fatalf("change requests after unconfirmed commit = %d, want 0", n)
	}
	if got, err := e.svc.Get(ctx, e.sc, v.UUID); err != nil || got.Status != StatusPreview {
		t.Fatalf("import after unconfirmed commit: %s %v", got.Status, err)
	}

	// Confirmed, with the same Idempotency-Key.
	v, err = e.svc.Commit(ctx, e.sc, v.UUID, e.user, "k1", true)
	if err != nil {
		t.Fatal(err)
	}
	if v.Status != StatusCommitted || v.Summary.Added != 1 || v.Summary.Held != 1 || v.Summary.Duplicates != 0 ||
		len(v.Summary.HeldPeriods) != 1 || v.Summary.HeldPeriods[0] != "2026-10" {
		t.Fatalf("confirmed commit: %s %+v", v.Status, v.Summary)
	}
	if n := e.count(t, `SELECT count(*) FROM invoices WHERE taxpayer_id = $1 AND period = '2026-10'`); n != 0 {
		t.Fatalf("invoices in the locked period = %d, want 0", n)
	}
	if n := e.count(t, `SELECT count(*) FROM invoices WHERE taxpayer_id = $1 AND period = '2026-11'`); n != 1 {
		t.Fatalf("invoices in the open period = %d, want 1", n)
	}
	if n := e.count(t, `SELECT count(*) FROM change_requests WHERE taxpayer_id = $1 AND status = 'open' AND period = '2026-10' AND entity_id IS NULL`); n != 1 {
		t.Fatalf("open change requests = %d, want 1", n)
	}
	if n := e.count(t, `SELECT count(*) FROM data_warnings WHERE taxpayer_id = $1 AND code = 'LOCKED_PERIOD_CHANGE' AND status = 'open'`); n != 1 {
		t.Fatalf("LOCKED_PERIOD_CHANGE warnings = %d, want 1", n)
	}
	rows, total, err := e.svc.Rows(ctx, e.sc, v.UUID, "", 50, 0)
	if err != nil || total != 2 {
		t.Fatalf("rows: %d %v", total, err)
	}
	written := 0
	for _, r := range rows {
		if r.Written {
			written++
		}
	}
	if written != 1 {
		t.Fatalf("rows marked written = %d, want 1", written)
	}
	// The same key returns the committed import; nothing is written twice.
	if again, err := e.svc.Commit(ctx, e.sc, v.UUID, e.user, "k1", false); err != nil || again.Summary.Held != 1 {
		t.Fatalf("idempotent commit: %+v %v", again.Summary, err)
	}
	if n := e.count(t, `SELECT count(*) FROM change_requests WHERE taxpayer_id = $1`); n != 1 {
		t.Fatalf("change requests after repeat = %d, want 1", n)
	}
}

// #1053: with no row in a locked period the commit needs no confirmation and
// writes every row, as before.
func TestCommitOpenPeriodRowsAreWritten(t *testing.T) {
	ctx := context.Background()
	e := setupLocked(t)
	e.lock(t, "2026-09") // another month
	v := e.preview(t, lockedCSV)

	v, err := e.svc.Commit(ctx, e.sc, v.UUID, e.user, "k1", false)
	if err != nil {
		t.Fatal(err)
	}
	if v.Status != StatusCommitted || v.Summary.Added != 2 || v.Summary.Held != 0 || len(v.Summary.HeldPeriods) != 0 {
		t.Fatalf("commit: %s %+v", v.Status, v.Summary)
	}
	if n := e.count(t, `SELECT count(*) FROM invoices WHERE taxpayer_id = $1`); n != 2 {
		t.Fatalf("invoices = %d, want 2", n)
	}
	if n := e.count(t, `SELECT count(*) FROM change_requests WHERE taxpayer_id = $1`); n != 0 {
		t.Fatalf("change requests = %d, want 0", n)
	}
}

// #1053: rolling back an import rejects the change requests of its
// locked-period rows, so approving one later cannot write an invoice from a
// withdrawn file; the open month's invoice is removed as before.
func TestRollbackRejectsHeldRowRequests(t *testing.T) {
	ctx := context.Background()
	e := setupLocked(t)
	e.lock(t, "2026-10")
	v := e.preview(t, lockedCSV)
	v, err := e.svc.Commit(ctx, e.sc, v.UUID, e.user, "k1", true)
	if err != nil || v.Summary.Held != 1 {
		t.Fatalf("commit: %+v %v", v.Summary, err)
	}
	if n := e.count(t, `SELECT count(*) FROM excel_import_rows r JOIN change_requests c ON c.uuid = r.change_request_uuid WHERE c.taxpayer_id = $1`); n != 1 {
		t.Fatalf("rows linked to a request = %d, want 1", n)
	}

	v, err = e.svc.Rollback(ctx, e.sc, v.UUID, e.user)
	if err != nil || v.Summary.RolledBack != 1 {
		t.Fatalf("rollback: %+v %v", v.Summary, err)
	}
	if n := e.count(t, `SELECT count(*) FROM change_requests WHERE taxpayer_id = $1 AND status = 'open'`); n != 0 {
		t.Fatalf("open change requests after rollback = %d, want 0", n)
	}
	if n := e.count(t, `SELECT count(*) FROM change_requests WHERE taxpayer_id = $1 AND status = 'rejected' AND decision = 'reject'`); n != 1 {
		t.Fatalf("rejected change requests = %d, want 1", n)
	}
	if n := e.count(t, `SELECT count(*) FROM data_warnings WHERE taxpayer_id = $1 AND code = 'LOCKED_PERIOD_CHANGE' AND status = 'open'`); n != 0 {
		t.Fatalf("open LOCKED_PERIOD_CHANGE after rollback = %d, want 0", n)
	}
	if n := e.count(t, `SELECT count(*) FROM invoices WHERE taxpayer_id = $1`); n != 0 {
		t.Fatalf("invoices after rollback = %d, want 0", n)
	}
}
