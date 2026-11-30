package usecase

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/journals"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/extract"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/engine"
	warnrepo "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/repository"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/testdb"
)

// #780 binek otomobil: araç listesinde binek işaretli plakanın akaryakıt
// fişi onaylanınca giderin %30'u mizandaki KKEG hesabına ayrılır.
func TestPassengerCarKKEGAgainstPostgres(t *testing.T) {
	ctx := context.Background()
	pool := testdb.Open(t).Pool
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	var org, tp, eng, user int64
	tag := time.Now().Format("150405.000000")
	must(pool.QueryRow(ctx, `INSERT INTO organizations (slug, name) VALUES ($1, 'R') RETURNING id`, "bk-"+tag).Scan(&org))
	must(pool.QueryRow(ctx, `INSERT INTO taxpayers (kind, tax_id, title) VALUES ('legal', '4730074556', 'T') RETURNING id`).Scan(&tp))
	must(pool.QueryRow(ctx, `INSERT INTO engagements (organization_id, taxpayer_id) VALUES ($1, $2) RETURNING id`, org, tp).Scan(&eng))
	must(pool.QueryRow(ctx, `INSERT INTO users (email, password_hash, name, surname) VALUES ($1, 'x', 'A', 'B') RETURNING id`, tag+"@example.test").Scan(&user))
	var imp int64
	must(pool.QueryRow(ctx, `INSERT INTO account_plan_imports (organization_id, engagement_id, source_format, source_kind, sha256)
		VALUES ($1, $2, 'xlsx', 'trial_balance', repeat('b', 64)) RETURNING id`, org, eng).Scan(&imp))
	_, err := pool.Exec(ctx, `INSERT INTO account_plan_accounts (organization_id, engagement_id, import_id, code, name, main_code, level, is_leaf) VALUES
		($1, $2, $3, '770', 'GENEL YÖNETİM GİDERLERİ', '770', 1, false),
		($1, $2, $3, '770.02', 'AKARYAKIT GİDERLERİ', '770', 2, true),
		($1, $2, $3, '770.99', 'KKEG BİNEK OTO GİDERLERİ', '770', 2, true),
		($1, $2, $3, '191.01', 'İNDİRİLECEK KDV %20', '191', 2, true),
		($1, $2, $3, '100.01', 'MERKEZ KASA', '100', 2, true)`, org, eng, imp)
	must(err)

	q := db.New(pool)
	svc := New(pool, nopStore{}, &fakeReader{answer: fuel}, nil, engine.New(warnrepo.NewWarnings(q), warnrepo.NewConfig(q)), nil).WithJournals(journals.New(pool, nopStore{}))
	sc := engagementctx.Scope{ID: eng, OrganizationID: org, TaxpayerID: tp}
	car, err := svc.AddVehicle(ctx, sc, user, VehicleInput{Plate: "34 ABC 123"})
	must(err)
	if car.PassengerCar {
		t.Fatal("a new vehicle is not a passenger car by default")
	}
	car, err = svc.SetVehiclePassengerCar(ctx, sc, car.UUID, true)
	must(err)
	if !car.PassengerCar {
		t.Fatal("mark not saved")
	}

	_, err = svc.Capture(ctx, sc, user, "fis.png", png("bk-a"), extract.KindFuel)
	must(err)
	page, err := svc.Expenses(ctx, sc, ExpenseFilter{Limit: 50})
	must(err)
	if len(page.Items) != 1 {
		t.Fatalf("page %+v", page)
	}
	v, err := svc.DecideExpense(ctx, sc, page.Items[0].UUID, user, true)
	must(err)
	if v.Journal == nil {
		t.Fatalf("no draft %+v", v)
	}
	rows, err := pool.Query(ctx, `SELECT l.account_code, l.debit::text, l.credit::text, l.description
		FROM journal_draft_lines l JOIN journal_drafts d ON d.id = l.journal_draft_id WHERE d.uuid = $1 ORDER BY l.line_no`, v.Journal.UUID)
	must(err)
	var got []string
	var kkegNote bool
	for rows.Next() {
		var a, dr, cr, desc string
		must(rows.Scan(&a, &dr, &cr, &desc))
		got = append(got, a+" "+dr+" "+cr)
		if a == "770.99" && strings.Contains(desc, "KKEG") {
			kkegNote = true
		}
	}
	want := "770.02 700.0000 0.0000|770.99 300.0000 0.0000|191.01 200.0000 0.0000|100.01 0.0000 1200.0000"
	if strings.Join(got, "|") != want || !kkegNote {
		t.Fatalf("lines %v (note %v)", got, kkegNote)
	}
}
