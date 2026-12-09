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

// #1130: office-side manual writes of expenses and Z reports leave a locked
// period unchanged: a manual expense, an expense's posting choice, a Z
// report correction (current or new month) are refused with
// ErrPeriodLocked; the office's direct sheet upload refuses the locked
// month's rows one by one and writes the rest.
func TestManualWritesRefuseLockedPeriodAgainstPostgres(t *testing.T) {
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
	res, err := svc.ImportExpensesDirect(ctx, sc, user, "m.csv", []byte("Tarih;Satıcı;Toplam\n"+
		"03.10.2026;Örnek Kırtasiye;120,00\n04.11.2026;Örnek Lokanta;80,00\n"))
	must(err)
	if res.Inserted != 2 || len(res.Errors) != 0 {
		t.Fatalf("open months: %+v", res)
	}
	res, err = svc.ImportRetailSalesDirect(ctx, sc, "z.csv", []byte("Tarih;ÖKC Seri No;Z No;Toplam\n"+
		"05.10.2026;XX00000001;0001;1.000,00\n06.11.2026;XX00000001;0002;900,00\n"))
	must(err)
	if res.Inserted != 2 || len(res.Errors) != 0 {
		t.Fatalf("open months, Z: %+v", res)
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

	// Manual expense: refused in the locked month, written in an open one.
	a := dd("50")
	_, err = svc.CreateManualExpense(ctx, sc, user, ManualExpenseInput{Date: "2026-10-20", Amount: &a})
	locked(err, "2026-10")
	if _, err := svc.CreateManualExpense(ctx, sc, user, ManualExpenseInput{Date: "2026-11-20", Amount: &a}); err != nil {
		t.Fatalf("open month: %v", err)
	}
	var n int
	must(pool.QueryRow(ctx, `SELECT count(*) FROM expenses WHERE taxpayer_id = $1 AND period = '2026-10'`, tp).Scan(&n))
	if n != 1 {
		t.Fatalf("locked month gained an expense: %d", n)
	}

	// Posting choice of an expense in the locked month.
	acct := "770.01"
	_, err = svc.SetExpensePosting(ctx, sc, expenses.Items[0].UUID, user, PostingInput{AccountCode: &acct})
	locked(err, "2026-10")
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
	// An open month's report is still corrected.
	if _, err := svc.UpdateRetailSale(ctx, sc, zsNov.Items[0].UUID, RetailInput{Total: &total}); err != nil {
		t.Fatalf("open month Z: %v", err)
	}

	// Direct sheet upload: the locked month's row is refused with its line,
	// the open month's row is written.
	res, err = svc.ImportExpensesDirect(ctx, sc, user, "m2.csv", []byte("Tarih;Satıcı;Toplam\n"+
		"10.10.2026;Örnek Kırtasiye;30,00\n11.11.2026;Örnek Kırtasiye;40,00\n"))
	must(err)
	if res.Inserted != 1 || len(res.Errors) != 1 || res.Errors[0].Line != 2 || res.Errors[0].Message != lockedRowMessage("2026-10") {
		t.Fatalf("expense upload: %+v", res)
	}
	res, err = svc.ImportRetailSalesDirect(ctx, sc, "z2.csv", []byte("Tarih;ÖKC Seri No;Z No;Toplam\n"+
		"07.10.2026;XX00000001;0003;500,00\n07.11.2026;XX00000001;0004;600,00\n"))
	must(err)
	if res.Inserted != 1 || len(res.Errors) != 1 || res.Errors[0].Line != 2 {
		t.Fatalf("Z upload: %+v", res)
	}
	must(pool.QueryRow(ctx, `SELECT count(*) FROM retail_sales WHERE taxpayer_id = $1 AND period = '2026-10'`, tp).Scan(&n))
	if n != 1 {
		t.Fatalf("locked month gained a Z report: %d", n)
	}
}
