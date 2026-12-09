package statement

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking/periodlock"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/excelimport/mapping"
	excelusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/excelimport/usecase"
	periodsrepository "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/periods/repository"
	periodsusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/periods/usecase"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
)

// lockedFixture is setupImport with the period guard on (#1130) and
// 2026-09 locked.
type lockedFixture struct {
	fixture
	user    int64
	periods *periodsusecase.Service
	sub     periodsusecase.Subject
}

func setupLocked(t *testing.T) lockedFixture {
	t.Helper()
	f := setupImport(t)
	f.bank = banking.NewService(f.d.Pool, nil).WithLockGuard(periodlock.New())
	f.im = NewImporter(f.d.Pool, f.bank)
	user := f.d.User(t)
	lf := lockedFixture{fixture: f, user: user,
		periods: periodsusecase.New(periodsrepository.New(f.d.Pool).WithAppliers(periodlock.HeldAppliers())),
		sub:     periodsusecase.Subject{OrganizationID: f.org, EngagementID: f.eng, TaxpayerID: f.tp}}
	lf.lock(t, "2026-09")
	return lf
}

func (f lockedFixture) lock(t *testing.T, period string) {
	t.Helper()
	if _, err := f.d.Pool.Exec(context.Background(), `INSERT INTO period_locks (organization_id, engagement_id, taxpayer_id, period, locked_by)
		VALUES ($1, $2, $3, $4, $5)`, f.org, f.eng, f.tp, period, f.user); err != nil {
		t.Fatal(err)
	}
}

func (f lockedFixture) n(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := f.d.Pool.QueryRow(context.Background(), sql, append([]any{f.tp}, args...)...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (f lockedFixture) openRequests(t *testing.T) int {
	t.Helper()
	return f.n(t, `SELECT count(*) FROM change_requests WHERE taxpayer_id = $1 AND entity_type = 'bank_transaction' AND status = 'open'`)
}

func (f lockedFixture) request(t *testing.T) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := f.d.Pool.QueryRow(context.Background(), `SELECT uuid FROM change_requests
		WHERE taxpayer_id = $1 AND entity_type = 'bank_transaction' AND status = 'open'`, f.tp).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// A statement across a locked (2026-09) and an open month (2026-10): the
// opening balance 1000, +100 on 30 September, -50 on 1 October, closing 1050.
const straddleMT940 = ":20:S9\n:25:" + ibanZiraat + "\n:60F:C260930TRY1000,00\n" +
	":61:2609300930C100,00NTRFNONREF//R0\n:86:FAST GELEN ORNEK GIDA\n" +
	":61:2610011001D50,00NTRFNONREF//R1\n:86:EFT GIDEN KIRA\n" +
	":62F:C261001TRY1050,00\n"

// #1130: a statement file writes the open month's movements and holds the
// locked month's in a change request; the balance checks see the whole file
// (no false BNK_GAP); the same file again reuses the request; the office's
// approval writes the movement once; undoing an upload with a movement in a
// locked month is refused.
func TestStatementImportHoldsLockedPeriodMovements(t *testing.T) {
	f := setupLocked(t)
	ctx := context.Background()
	req := Request{TaxpayerID: f.tp, OrganizationID: f.org, EngagementID: f.eng, FileName: "eylul-ekim.sta", Data: []byte(straddleMT940)}

	// Preview: the same counts, nothing kept (no request either).
	pr := req
	pr.Preview = true
	rep, err := f.im.Import(ctx, pr)
	if err != nil {
		t.Fatal(err)
	}
	if a := rep.Accounts[0]; a.Inserted != 1 || a.Held != 1 || len(a.HeldPeriods) != 1 || a.HeldPeriods[0] != "2026-09" {
		t.Fatalf("preview: %+v", a)
	}
	if f.count(t, f.box) != 0 || f.openRequests(t) != 0 {
		t.Fatalf("preview wrote: rows=%d requests=%d", f.count(t, f.box), f.openRequests(t))
	}

	rep, err = f.im.Import(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	a := rep.Accounts[0]
	if a.Lines != 2 || a.Inserted != 1 || a.Held != 1 || len(a.Gaps) != 0 {
		t.Fatalf("import: %+v", a)
	}
	if f.count(t, f.box) != 1 || f.n(t, `SELECT count(*) FROM bank_transactions WHERE taxpayer_id = $1 AND period = '2026-09'`) != 0 {
		t.Fatalf("rows: %d", f.count(t, f.box))
	}
	if f.openRequests(t) != 1 {
		t.Fatalf("open requests = %d, want 1", f.openRequests(t))
	}
	if n := f.n(t, `SELECT count(*) FROM change_requests WHERE taxpayer_id = $1 AND entity_type = 'bank_transaction'
		AND period = '2026-09' AND entity_id IS NULL AND new_payload ->> 'applier' = 'banking.bank_transaction'
		AND jsonb_typeof(new_payload -> 'content' -> 'params') = 'object'
		AND new_payload -> 'content' -> 'source' -> 'import_id' = 'null'::jsonb`); n != 1 {
		t.Fatalf("request payload rows = %d, want 1", n)
	}
	if n := f.n(t, `SELECT count(*) FROM data_warnings WHERE taxpayer_id = $1 AND code = 'LOCKED_PERIOD_CHANGE' AND status = 'open'`); n != 1 {
		t.Fatalf("LOCKED_PERIOD_CHANGE = %d, want 1", n)
	}
	if n := f.n(t, `SELECT count(*) FROM data_warnings WHERE taxpayer_id = $1 AND code = 'BNK_GAP'`); n != 0 {
		t.Fatalf("BNK_GAP = %d, want 0 (the held movement is part of the file's balance)", n)
	}

	// The same file again: the October movement is a duplicate, the
	// September one reuses the open request.
	again, err := f.im.Import(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if a := again.Accounts[0]; a.Inserted != 0 || a.Skipped != 1 || a.Held != 1 || len(a.Gaps) != 0 {
		t.Fatalf("again: %+v", a)
	}
	if f.openRequests(t) != 1 || f.count(t, f.box) != 1 {
		t.Fatalf("again: requests=%d rows=%d", f.openRequests(t), f.count(t, f.box))
	}

	// The office applies it: written once, in its own month, unclassified
	// rows are the classifier's next run.
	if _, err := f.periods.Apply(ctx, f.sub, f.request(t), f.user); err != nil {
		t.Fatalf("apply: %v", err)
	}
	if n := f.n(t, `SELECT count(*) FROM bank_transactions WHERE taxpayer_id = $1 AND period = '2026-09'`); n != 1 {
		t.Fatalf("applied movements = %d, want 1", n)
	}
	if n := f.n(t, `SELECT count(*) FROM bank_transaction_sources s JOIN bank_transactions b ON b.id = s.bank_transaction_id
		WHERE b.taxpayer_id = $1 AND b.period = '2026-09' AND s.import_id IS NULL`); n != 1 {
		t.Fatalf("applied movement's source rows = %d, want 1 without an upload", n)
	}
	if n := f.n(t, `SELECT count(*) FROM data_warnings WHERE taxpayer_id = $1 AND code = 'LOCKED_PERIOD_CHANGE' AND status = 'open'`); n != 0 {
		t.Fatalf("LOCKED_PERIOD_CHANGE after apply = %d, want 0", n)
	}
	// Once more: everything is there; nothing new is held.
	third, err := f.im.Import(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if a := third.Accounts[0]; a.Inserted != 0 || a.Skipped != 2 || a.Held != 0 || f.openRequests(t) != 0 || f.count(t, f.box) != 2 {
		t.Fatalf("third: %+v requests=%d rows=%d", a, f.openRequests(t), f.count(t, f.box))
	}

	// Undo: the October upload is in an open month and goes; once October
	// is locked an upload with an October movement is refused.
	f.lock(t, "2026-10")
	_, err = f.bank.UndoImport(ctx, f.tp, rep.ImportID)
	var locked *banking.PeriodLockedError
	if !errors.As(err, &locked) || locked.Period != "2026-10" || !errors.Is(err, banking.ErrPeriodLocked) {
		t.Fatalf("undo in a locked month: %v", err)
	}
	if f.count(t, f.box) != 2 {
		t.Fatalf("undo refused but rows = %d", f.count(t, f.box))
	}
}

// #1130: the bank API channel holds a new movement of a locked month; once
// the office rejects it the next sync does not ask again. A movement already
// in the locked month that arrives through another channel is left as it is.
func TestBankSyncHoldsLockedPeriodMovements(t *testing.T) {
	f := setupLocked(t)
	ctx := context.Background()
	bal := "1100"
	mv := []banking.Transaction{{SourceSystem: "bank_ziraat", SourceID: "Z9", CaptureMethod: banking.CaptureAPI,
		TransactionDate: day(1).AddDate(0, 0, -1), Direction: banking.DirIn, Amount: "100", BalanceAfter: &bal, Description: "FAST GELEN"}}
	res, err := f.bank.IngestSync(ctx, f.tp, f.box, mv)
	if err != nil || res.Held != 1 || res.Inserted != 0 || f.count(t, f.box) != 0 {
		t.Fatalf("sync: %+v %v rows=%d", res, err, f.count(t, f.box))
	}
	if res, err = f.bank.IngestSync(ctx, f.tp, f.box, mv); err != nil || res.Held != 1 || f.openRequests(t) != 1 {
		t.Fatalf("sync again: %+v %v requests=%d", res, err, f.openRequests(t))
	}
	if _, err := f.periods.Reject(ctx, f.sub, f.request(t), f.user); err != nil {
		t.Fatal(err)
	}
	res, err = f.bank.IngestSync(ctx, f.tp, f.box, mv)
	if err != nil || res.Held != 0 || res.LockedRejected != 1 || f.openRequests(t) != 0 || f.count(t, f.box) != 0 {
		t.Fatalf("sync after reject: %+v %v requests=%d", res, err, f.openRequests(t))
	}

	// A movement written before its month (2026-08) was locked: the same
	// movement from another channel adds no source row and changes nothing.
	before := []banking.Transaction{{SourceSystem: "bank_akbank", SourceID: "A1", CaptureMethod: banking.CaptureAPI,
		TransactionDate: day(1).AddDate(0, 0, -40), Direction: banking.DirOut, Amount: "5", BalanceAfter: &bal, Description: "MASRAF"}}
	if res, err := f.bank.Ingest(ctx, f.tp, f.other, nil, before); err != nil || res.Inserted != 1 {
		t.Fatalf("before the lock: %+v %v", res, err)
	}
	f.lock(t, "2026-08")
	dup := before
	dup[0].SourceSystem, dup[0].SourceID, dup[0].CaptureMethod = "bank_file", "F1", banking.CaptureMT940
	res, err = f.bank.Ingest(ctx, f.tp, f.other, nil, dup)
	if err != nil || res.Merged != 0 || res.Skipped != 1 || res.Held != 0 {
		t.Fatalf("merge into a locked month: %+v %v", res, err)
	}
	if n := f.n(t, `SELECT count(*) FROM bank_transaction_sources WHERE taxpayer_id = $1 AND cash_box_id = $2`, f.other); n != 1 {
		t.Fatalf("source rows of the locked movement = %d, want 1", n)
	}
}

// #1130: in the common Excel import a bank movement of a locked month needs
// the same confirmation as an invoice row; unconfirmed, no account is
// written; confirmed, the open month is written and the locked one held.
func TestExcelImportBankMovementsOfALockedPeriod(t *testing.T) {
	f := setupLocked(t)
	ctx := context.Background()
	sc := engagementctx.Scope{ID: f.eng, OrganizationID: f.org, TaxpayerID: f.tp}
	imp := excelusecase.New(f.d.Pool, &memFiles{m: map[string][]byte{}}, nil, nil).
		WithTarget(mapping.BankTransactions, f.im.ExcelTarget())
	// Accounts are imported in IBAN order, Ziraat (TR76…) first; the
	// locked row is in the later Akbank block: nothing may be written
	// before the check.
	file := "Hesap;İşlem Tarihi;Açıklama;Borç;Alacak;Bakiye\n" +
		ibanZiraat + ";01.10.2026;EFT GELEN DEMIR GIDA;;1.250,00;11.250,00\n" +
		ibanZiraat + ";02.10.2026;KIRA ODEMESI;3.000,00;;8.250,00\n" +
		ibanAkbank + ";30.09.2026;SWIFT GELEN;;100,00;\n"
	v, err := imp.Upload(ctx, sc, f.user, "hareketler.csv", []byte(file), excelusecase.UploadOptions{DataType: mapping.BankTransactions})
	if err != nil || v.Status != excelusecase.StatusPreview {
		t.Fatalf("upload: %v %+v", err, v)
	}
	_, err = imp.Commit(ctx, sc, v.UUID, f.user, "k1", false)
	var locked *excelusecase.LockedPeriodError
	if !errors.As(err, &locked) || locked.Rows != 1 || len(locked.Periods) != 1 || locked.Periods[0] != "2026-09" {
		t.Fatalf("unconfirmed commit: %v", err)
	}
	if f.count(t, f.box) != 0 || f.count(t, f.other) != 0 || f.openRequests(t) != 0 {
		t.Fatalf("unconfirmed commit wrote: ziraat=%d akbank=%d requests=%d", f.count(t, f.box), f.count(t, f.other), f.openRequests(t))
	}
	v, err = imp.Commit(ctx, sc, v.UUID, f.user, "k1", true)
	if err != nil {
		t.Fatal(err)
	}
	if v.Summary.Added != 2 || v.Summary.Held != 1 || len(v.Summary.HeldPeriods) != 1 || v.Summary.HeldPeriods[0] != "2026-09" {
		t.Fatalf("confirmed commit: %+v", v.Summary)
	}
	if f.count(t, f.box) != 2 || f.count(t, f.other) != 0 || f.openRequests(t) != 1 {
		t.Fatalf("confirmed: ziraat=%d akbank=%d requests=%d", f.count(t, f.box), f.count(t, f.other), f.openRequests(t))
	}
}

// The Excel target's refusal maps to target.LockedError.
func TestLockedRowsOfAReport(t *testing.T) {
	if err := lockedRows(Report{Accounts: []AccountResult{{Inserted: 3}}}); err != nil {
		t.Fatal(err)
	}
	err := lockedRows(Report{Accounts: []AccountResult{
		{Held: 2, HeldPeriods: []string{"2026-09"}}, {Held: 1, HeldPeriods: []string{"2026-08", "2026-09"}},
	}})
	var l *LockedRowsError
	if !errors.As(err, &l) || l.Rows != 3 || len(l.Periods) != 2 || l.Periods[0] != "2026-08" {
		t.Fatalf("%v", err)
	}
}
