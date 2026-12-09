package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/engine"
	warnrepo "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/repository"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/testdb"
)

// #1130: office edits of existing expenses and Z reports leave a locked
// period unchanged: an expense's posting choice and a Z report correction
// (its own month or a new month) are refused with ErrPeriodLocked. New
// records of a locked month (a manual expense, a sheet upload) are still
// written: late document tracking (#780 C) takes them up.
func TestEditsRefuseLockedPeriodAgainstPostgres(t *testing.T) {
	ctx := context.Background()
	pool := testdb.Open(t).Pool
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	locked := func(err error, period string) {
		t.Helper()
		var pl *PeriodLockedError
		if !errors.Is(err, ErrPeriodLocked) || !errors.As(err, &pl) || pl.Period != period {
			t.Fatalf("want the period %s locked, got %v", period, err)
		}
	}
	var org, tp, eng, user int64
	tag := time.Now().Format("150405.000000")
	must(pool.QueryRow(ctx, `INSERT INTO organizations (slug, name) VALUES ($1, 'L') RETURNING id`, "pl-"+tag).Scan(&org))
	must(pool.QueryRow(ctx, `INSERT INTO taxpayers (kind, tax_id, title) VALUES ('legal', '4730074556', 'L') RETURNING id`).Scan(&tp))
	must(pool.QueryRow(ctx, `INSERT INTO engagements (organization_id, taxpayer_id) VALUES ($1, $2) RETURNING id`, org, tp).Scan(&eng))
	must(pool.QueryRow(ctx, `INSERT INTO users (email, password_hash, name, surname) VALUES ($1, 'x', 'A', 'B') RETURNING id`, tag+"@example.test").Scan(&user))
	q := db.New(pool)
	svc := New(pool, nopStore{}, &fakeReader{}, nil, engine.New(warnrepo.NewWarnings(q), warnrepo.NewConfig(q)), nil)
	sc := engagementctx.Scope{ID: eng, OrganizationID: org, TaxpayerID: tp}

	// Records of October and November while both are open.
	res, err := svc.ImportExpenses(ctx, sc, user, "m.csv", []byte("Tarih;Satıcı;Toplam\n"+
		"03.10.2026;Örnek Kırtasiye;120,00\n04.11.2026;Örnek Lokanta;80,00\n"))
	must(err)
	if res.Inserted != 2 || len(res.Errors) != 0 {
		t.Fatalf("expenses: %+v", res)
	}
	res, err = svc.ImportRetailSales(ctx, sc, "z.csv", []byte("Tarih;ÖKC Seri No;Z No;Toplam\n"+
		"05.10.2026;XX00000001;0001;1.000,00\n06.11.2026;XX00000001;0002;900,00\n"))
	must(err)
	if res.Inserted != 2 || len(res.Errors) != 0 {
		t.Fatalf("Z: %+v", res)
	}
	expenses, err := svc.Expenses(ctx, sc, ExpenseFilter{Period: "2026-10", Limit: 10})
	must(err)
	zs, err := svc.RetailSales(ctx, sc, RetailFilter{Period: "2026-10", Limit: 10})
	must(err)
	zsNov, err := svc.RetailSales(ctx, sc, RetailFilter{Period: "2026-11", Limit: 10})
	must(err)
	if len(expenses.Items) != 1 || len(zs.Items) != 1 || len(zsNov.Items) != 1 {
		t.Fatalf("records: %d expenses, %d + %d Z", len(expenses.Items), len(zs.Items), len(zsNov.Items))
	}

	_, err = pool.Exec(ctx, `INSERT INTO period_locks (organization_id, engagement_id, taxpayer_id, period) VALUES ($1, $2, $3, '2026-10')`, org, eng, tp)
	must(err)

	// Posting choice of an expense in the locked month.
	acct := "770.01"
	_, err = svc.SetExpensePosting(ctx, sc, expenses.Items[0].UUID, user, PostingInput{AccountCode: &acct})
	locked(err, "2026-10")
	var n int
	must(pool.QueryRow(ctx, `SELECT count(*) FROM receipt_postings p JOIN expenses e ON e.id = p.target_id
		WHERE p.engagement_id = $1 AND p.target_type = 'expense' AND e.uuid = $2`, eng, expenses.Items[0].UUID).Scan(&n))
	if n != 0 {
		t.Fatalf("locked expense got a posting: %d", n)
	}

	// Z report: its own month locked; moving an open month's report into
	// the locked month; both leave the reports unchanged.
	total := dd("1100")
	_, err = svc.UpdateRetailSale(ctx, sc, zs.Items[0].UUID, RetailInput{Total: &total})
	locked(err, "2026-10")
	into := "2026-10-30"
	_, err = svc.UpdateRetailSale(ctx, sc, zsNov.Items[0].UUID, RetailInput{Date: &into})
	locked(err, "2026-10")
	var oct, nov string
	must(pool.QueryRow(ctx, `SELECT total_amount::text FROM retail_sales WHERE uuid = $1`, zs.Items[0].UUID).Scan(&oct))
	must(pool.QueryRow(ctx, `SELECT period FROM retail_sales WHERE uuid = $1`, zsNov.Items[0].UUID).Scan(&nov))
	if dd(oct).String() != "1000" || nov != "2026-11" {
		t.Fatalf("Z changed: total %s, period %s", oct, nov)
	}
	// An open month's records are still edited.
	if _, err := svc.UpdateRetailSale(ctx, sc, zsNov.Items[0].UUID, RetailInput{Total: &total}); err != nil {
		t.Fatalf("open month Z: %v", err)
	}
	nov2, err := svc.Expenses(ctx, sc, ExpenseFilter{Period: "2026-11", Limit: 10})
	must(err)
	if _, err := svc.SetExpensePosting(ctx, sc, nov2.Items[0].UUID, user, PostingInput{AccountCode: &acct}); err != nil {
		t.Fatalf("open month expense: %v", err)
	}

	// New records of the locked month are written (late documents, #780 C).
	a := dd("50")
	if _, err := svc.CreateManualExpense(ctx, sc, user, ManualExpenseInput{Date: "2026-10-20", Amount: &a}); err != nil {
		t.Fatalf("manual expense in a locked month: %v", err)
	}
	res, err = svc.ImportExpenses(ctx, sc, user, "m2.csv", []byte("Tarih;Satıcı;Toplam\n10.10.2026;Örnek Kırtasiye;30,00\n"))
	must(err)
	if res.Inserted != 1 || len(res.Errors) != 0 {
		t.Fatalf("upload in a locked month: %+v", res)
	}
}
