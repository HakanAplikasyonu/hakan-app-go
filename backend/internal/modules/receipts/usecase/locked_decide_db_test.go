package usecase

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	periodsrepository "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/periods/repository"
	periodsusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/periods/usecase"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/posting"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/engine"
	warnrepo "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/repository"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/testdb"
)

// #1130: the office's approve / reject of one expense or Z report of a
// locked period is refused like an edit (ErrPeriodLocked → 409
// PERIOD_LOCKED); the record stays pending. An open month is decided.
func TestDecideRefusesLockedPeriodAgainstPostgres(t *testing.T) {
	ctx := context.Background()
	d := testdb.Open(t)
	org := d.Organization(t)
	tp := d.Taxpayer(t, "legal", "1288331521")
	eng := d.Engagement(t, org, tp)
	user := d.User(t)
	pool := d.Pool
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	locked := func(err error) {
		t.Helper()
		var pl *PeriodLockedError
		if !errors.Is(err, ErrPeriodLocked) || !errors.As(err, &pl) || pl.Period != "2026-10" {
			t.Fatalf("want the period 2026-10 locked, got %v", err)
		}
	}
	q := db.New(pool)
	svc := New(pool, nopStore{}, &fakeReader{}, nil, engine.New(warnrepo.NewWarnings(q), warnrepo.NewConfig(q)), nil)
	sc := engagementctx.Scope{ID: eng, OrganizationID: org, TaxpayerID: tp}

	res, err := svc.ImportExpenses(ctx, sc, user, "m.csv", []byte("Tarih;Satıcı;Toplam\n"+
		"03.10.2026;Örnek Kırtasiye;120,00\n04.11.2026;Örnek Lokanta;80,00\n"))
	must(err)
	if res.Inserted != 2 {
		t.Fatalf("expenses: %+v", res)
	}
	res, err = svc.ImportRetailSales(ctx, sc, "z.csv", []byte("Tarih;ÖKC Seri No;Z No;Toplam\n05.10.2026;XX00000001;0001;1.000,00\n"))
	must(err)
	if res.Inserted != 1 {
		t.Fatalf("Z: %+v", res)
	}
	oct, err := svc.Expenses(ctx, sc, ExpenseFilter{Period: "2026-10", Limit: 10})
	must(err)
	nov, err := svc.Expenses(ctx, sc, ExpenseFilter{Period: "2026-11", Limit: 10})
	must(err)
	zs, err := svc.RetailSales(ctx, sc, RetailFilter{Period: "2026-10", Limit: 10})
	must(err)
	if len(oct.Items) != 1 || len(nov.Items) != 1 || len(zs.Items) != 1 {
		t.Fatalf("records: %d + %d expenses, %d Z", len(oct.Items), len(nov.Items), len(zs.Items))
	}
	_, err = pool.Exec(ctx, `INSERT INTO period_locks (organization_id, engagement_id, taxpayer_id, period) VALUES ($1, $2, $3, '2026-10')`, org, eng, tp)
	must(err)

	_, err = svc.DecideExpense(ctx, sc, oct.Items[0].UUID, user, true)
	locked(err)
	_, err = svc.DecideExpense(ctx, sc, oct.Items[0].UUID, user, false)
	locked(err)
	_, err = svc.DecideRetailSale(ctx, sc, zs.Items[0].UUID, user, true)
	locked(err)
	_, err = svc.DecideRetailSale(ctx, sc, zs.Items[0].UUID, user, false)
	locked(err)
	var pending int
	must(pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM expenses WHERE taxpayer_id = $1 AND period = '2026-10' AND approval_status = 'pending')
		+ (SELECT count(*) FROM retail_sales WHERE taxpayer_id = $1 AND period = '2026-10' AND approval_status = 'pending')`, tp).Scan(&pending))
	if pending != 2 {
		t.Fatalf("pending records of the locked month = %d, want 2", pending)
	}
	if _, err := svc.DecideExpense(ctx, sc, nov.Items[0].UUID, user, false); err != nil {
		t.Fatalf("open month decision: %v", err)
	}
}

// #1130: applying a held Excel expense / Z report runs the import's
// post-commit work: UNAPPROVED_EXPENSE for the expense, the ÖKC continuity
// check for the Z report's device.
func TestAppliedHeldRecordsRunImportHooksAgainstPostgres(t *testing.T) {
	ctx := context.Background()
	d := testdb.Open(t)
	org := d.Organization(t)
	tp := d.Taxpayer(t, "legal", "1288331521")
	eng := d.Engagement(t, org, tp)
	user := d.User(t)
	pool := d.Pool
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	count := func(sql string) int {
		t.Helper()
		var n int
		must(pool.QueryRow(ctx, sql, tp).Scan(&n))
		return n
	}
	q := db.New(pool)
	svc := New(pool, nopStore{}, &fakeReader{}, nil, engine.New(warnrepo.NewWarnings(q), warnrepo.NewConfig(q)), nil)
	sc := engagementctx.Scope{ID: eng, OrganizationID: org, TaxpayerID: tp}
	_, err := pool.Exec(ctx, `INSERT INTO period_locks (organization_id, engagement_id, taxpayer_id, period) VALUES ($1, $2, $3, '2026-10')`, org, eng, tp)
	must(err)

	res, err := svc.ImportExpensesGuarded(ctx, sc, user, "m.csv", []byte("Tarih;Satıcı;Toplam\n03.10.2026;Örnek Kırtasiye;120,00\n"), true)
	must(err)
	if res.Held != 1 || res.Inserted != 0 {
		t.Fatalf("expenses: %+v", res)
	}
	// November's report 0003 is written; October's 0001 waits.
	res, err = svc.ImportRetailSalesGuarded(ctx, sc, "z.csv", []byte("Tarih;ÖKC Seri No;Z No;Toplam\n"+
		"31.10.2026;XX00000009;0001;1.000,00\n01.11.2026;XX00000009;0003;900,00\n"), true)
	must(err)
	if res.Held != 1 || res.Inserted != 1 {
		t.Fatalf("Z: %+v", res)
	}
	if n := count(`SELECT count(*) FROM data_warnings WHERE taxpayer_id = $1 AND code = '` + posting.CodeZNumberGap + `' AND status = 'open'`); n != 0 {
		t.Fatalf("Z gap before apply = %d, want 0", n)
	}

	periods := periodsusecase.New(periodsrepository.New(pool).WithAppliers(HeldAppliers()))
	sub := periodsusecase.Subject{OrganizationID: org, EngagementID: eng, TaxpayerID: tp}
	request := func(entityType string) uuid.UUID {
		t.Helper()
		var id uuid.UUID
		must(pool.QueryRow(ctx, `SELECT uuid FROM change_requests WHERE taxpayer_id = $1 AND entity_type = $2 AND status = 'open'`, tp, entityType).Scan(&id))
		return id
	}
	if _, err := periods.Apply(ctx, sub, request(periodsrepository.EntityExpense), user); err != nil {
		t.Fatalf("apply expense: %v", err)
	}
	if n := count(`SELECT count(*) FROM data_warnings WHERE taxpayer_id = $1 AND code = 'UNAPPROVED_EXPENSE' AND entity_type = 'expense' AND period = '2026-10' AND status = 'open'`); n != 1 {
		t.Fatalf("UNAPPROVED_EXPENSE after apply = %d, want 1", n)
	}
	if _, err := periods.Apply(ctx, sub, request(periodsrepository.EntityRetailSale), user); err != nil {
		t.Fatalf("apply z: %v", err)
	}
	if n := count(`SELECT count(*) FROM data_warnings WHERE taxpayer_id = $1 AND code = '` + posting.CodeZNumberGap + `' AND status = 'open'`); n != 1 {
		t.Fatalf("Z gap after apply = %d, want 1", n)
	}
}
