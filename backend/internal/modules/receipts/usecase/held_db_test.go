package usecase

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/excelimport/mapping"
	excelusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/excelimport/usecase"
	periodsrepository "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/periods/repository"
	periodsusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/periods/usecase"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/engine"
	warnrepo "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/repository"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/testdb"
)

// #1130: expense and Z report rows of a locked period in the common Excel
// import ask for the same confirmation as invoice rows; confirmed, they wait
// in change requests and the office's approval writes them.
func TestExcelImportLockedPeriodExpensesAndZBecomeChangeRequests(t *testing.T) {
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
	imp := excelusecase.New(pool, &memFiles{m: map[string][]byte{}}, nil, nil).
		WithTarget(mapping.Expenses, svc.ExpenseTarget()).
		WithTarget(mapping.RetailSales, svc.RetailSaleTarget())
	_, err := pool.Exec(ctx, `INSERT INTO period_locks (organization_id, engagement_id, taxpayer_id, period, locked_by)
		VALUES ($1, $2, $3, '2026-10', $4)`, org, eng, tp, user)
	must(err)

	file := "Fiş Tarihi;Firma;Belge No;Tutar\n" +
		"03.10.2026;Örnek Market;0042;120,00\n" +
		"04.11.2026;Örnek Lokanta;0007;55,00\n"
	v, err := imp.Upload(ctx, sc, user, "masraf.csv", []byte(file), excelusecase.UploadOptions{DataType: mapping.Expenses})
	must(err)
	if v.Status != excelusecase.StatusPreview {
		t.Fatalf("upload: %s %+v", v.Status, v.Mapping)
	}
	_, err = imp.Commit(ctx, sc, v.UUID, user, "k1", false)
	var locked *excelusecase.LockedPeriodError
	if !errors.As(err, &locked) || locked.Rows != 1 || len(locked.Periods) != 1 || locked.Periods[0] != "2026-10" {
		t.Fatalf("unconfirmed commit: %v", err)
	}
	if n := count(`SELECT count(*) FROM expenses WHERE taxpayer_id = $1`); n != 0 {
		t.Fatalf("expenses after unconfirmed commit = %d, want 0", n)
	}
	if n := count(`SELECT count(*) FROM change_requests WHERE taxpayer_id = $1`); n != 0 {
		t.Fatalf("change requests after unconfirmed commit = %d, want 0", n)
	}
	v, err = imp.Commit(ctx, sc, v.UUID, user, "k1", true)
	must(err)
	if v.Status != excelusecase.StatusCommitted || v.Summary.Added != 1 || v.Summary.Held != 1 ||
		len(v.Summary.HeldPeriods) != 1 || v.Summary.HeldPeriods[0] != "2026-10" {
		t.Fatalf("confirmed commit: %s %+v", v.Status, v.Summary)
	}
	if n := count(`SELECT count(*) FROM expenses WHERE taxpayer_id = $1 AND period = '2026-10'`); n != 0 {
		t.Fatalf("expenses in the locked period = %d, want 0", n)
	}
	if n := count(`SELECT count(*) FROM data_warnings WHERE taxpayer_id = $1 AND code = 'LOCKED_PERIOD_CHANGE' AND status = 'open'`); n != 1 {
		t.Fatalf("LOCKED_PERIOD_CHANGE warnings = %d, want 1", n)
	}

	z := "Tarih;Cihaz;Z No;Tutar Toplam\n" +
		"01.10.2026;TEST01;0101;1.200,00\n"
	v, err = imp.Upload(ctx, sc, user, "z.csv", []byte(z), excelusecase.UploadOptions{DataType: mapping.RetailSales})
	must(err)
	if v.Status == excelusecase.StatusMappingReview {
		in := excelusecase.MappingInput{}
		for _, c := range [][2]string{{"B", "okc"}, {"D", "total"}} {
			in.Columns = append(in.Columns, struct {
				Column string `json:"column"`
				Field  string `json:"field"`
			}{c[0], c[1]})
		}
		v, err = imp.SetMapping(ctx, sc, v.UUID, user, in)
		must(err)
	}
	if v, err = imp.Commit(ctx, sc, v.UUID, user, "k2", true); err != nil || v.Summary.Held != 1 || v.Summary.Added != 0 {
		t.Fatalf("z commit: %+v %v", v.Summary, err)
	}
	if n := count(`SELECT count(*) FROM change_requests WHERE taxpayer_id = $1 AND status = 'open' AND entity_id IS NULL`); n != 2 {
		t.Fatalf("open change requests = %d, want 2", n)
	}

	periods := periodsusecase.New(periodsrepository.New(pool).WithAppliers(HeldAppliers()))
	sub := periodsusecase.Subject{OrganizationID: org, EngagementID: eng, TaxpayerID: tp}
	request := func(entityType string) uuid.UUID {
		t.Helper()
		var id uuid.UUID
		must(pool.QueryRow(ctx, `SELECT uuid FROM change_requests WHERE taxpayer_id = $1 AND entity_type = $2`, tp, entityType).Scan(&id))
		return id
	}
	if _, err := periods.Apply(ctx, sub, request(periodsrepository.EntityExpense), user); err != nil {
		t.Fatalf("apply expense: %v", err)
	}
	if _, err := periods.Reject(ctx, sub, request(periodsrepository.EntityRetailSale), user); err != nil {
		t.Fatalf("reject z: %v", err)
	}
	if n := count(`SELECT count(*) FROM expenses WHERE taxpayer_id = $1 AND period = '2026-10' AND capture_method = 'excel_import'`); n != 1 {
		t.Fatalf("applied expense = %d, want 1", n)
	}
	if n := count(`SELECT count(*) FROM retail_sales WHERE taxpayer_id = $1`); n != 0 {
		t.Fatalf("z reports after reject = %d, want 0", n)
	}
	if n := count(`SELECT count(*) FROM data_warnings WHERE taxpayer_id = $1 AND code = 'LOCKED_PERIOD_CHANGE' AND status = 'open'`); n != 0 {
		t.Fatalf("LOCKED_PERIOD_CHANGE warnings after the decisions = %d, want 0", n)
	}

	// The office's own sheet upload is unchanged (manual path, own checks).
	res, err := svc.ImportExpenses(ctx, sc, user, "masraf.csv", []byte("Tarih;Açıklama;Toplam\n10.10.2026;kırtasiye;30,00\n"))
	must(err)
	if res.Inserted != 1 || res.Held != 0 {
		t.Fatalf("sheet upload %+v", res)
	}
}
