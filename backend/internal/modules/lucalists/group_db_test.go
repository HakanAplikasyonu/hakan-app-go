package lucalists

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/authctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/orgctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rbac"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rls"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/testdb"
)

// Aylık toplu fiş (#1167) uçtan uca (uydurma veriler): ayar "monthly"
// iken giden faturalar ay sonu tarihli tek fişte gider, her fatura çift
// aktarım kaydına ayrı girer; ikinci gönderim boş kalır, yeni fatura yeni
// toplu fişle gider. Önizleme hiçbir şey kaydetmez. Varsayılan ayarda
// her fatura kendi fişinde kalır.
func TestMonthlyGroupsAgainstPostgres(t *testing.T) {
	ctx := context.Background()
	d := testdb.Open(t)
	pool := d.Pool
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	org := d.Organization(t)
	d.LucaOtherDocType(t, org)
	user := d.User(t)
	tp := d.Taxpayer(t, "legal", "1000001167")
	eng := d.Engagement(t, org, tp)
	sc := engagementctx.Scope{ID: eng, OrganizationID: org, TaxpayerID: tp}

	var imp int64
	must(pool.QueryRow(ctx, `INSERT INTO account_plan_imports (organization_id, engagement_id, source_format, source_kind, sha256)
		VALUES ($1, $2, 'xlsx', 'trial_balance', repeat('d', 64)) RETURNING id`, org, eng).Scan(&imp))
	_, err := pool.Exec(ctx, `INSERT INTO account_plan_accounts (organization_id, engagement_id, import_id, code, name, main_code, level, is_leaf) VALUES
		($1, $2, $3, '391.01', 'HESAPLANAN KDV %20', '391', 2, true),
		($1, $2, $3, '600.01', 'YURT İÇİ SATIŞLAR', '600', 2, true)`, org, eng, imp)
	must(err)

	invoice := func(number, date string) uuid.UUID {
		t.Helper()
		var id int64
		var u uuid.UUID
		must(pool.QueryRow(ctx, `
			INSERT INTO invoices (taxpayer_id, source_system, source_id, capture_method, invoice_number, direction, type,
				issue_date, period, currency, tax_summary_source, customer_name, customer_tax_number,
				tax_exclusive_amount, tax_amount, tax_inclusive_amount, payable_amount)
			VALUES ($1, 'upload', $2, 'api', $3, 'outgoing', 'SATIS', $4::date, '2026-10', 'TRY', 'items',
				'Örnek Karşı Taraf A.Ş.', '1000000001', 1000, 200, 1200, 1200)
			RETURNING id, uuid`, tp, uuid.NewString(), number, date).Scan(&id, &u))
		var item int64
		must(pool.QueryRow(ctx, `
			INSERT INTO invoice_items (taxpayer_id, invoice_id, line_no, name, tax_exclusive_amount, line_extension_amount,
				total_tax_amount, tax_rate)
			VALUES ($1, $2, 1, 'Kalem', 1000, 1000, 200, 20) RETURNING id`, tp, id).Scan(&item))
		_, err := pool.Exec(ctx, `
			INSERT INTO account_assignments (organization_id, engagement_id, taxpayer_id, target_type, target_id, field, account_code)
			VALUES ($1, $2, $3, 'invoice_item', $4, 'account_code', '600.01')`, org, eng, tp, item)
		must(err)
		return u
	}
	invoice("SAT2026000000002", "2026-10-12")
	invoice("SAT2026000000001", "2026-10-03")

	svc := New(pool)
	// The routes (and the transfer) run in the request's row level security
	// transaction: export_settings is enforced, so the setting is read and
	// written in one, as the scoped routes do.
	scoped := func(fn func(ctx context.Context, tx pgx.Tx) error) error {
		c := authctx.WithPrincipal(context.Background(), authctx.Principal{UserInternal: user})
		c = orgctx.WithScope(c, orgctx.Scope{ID: org, Permissions: []string{rbac.PermTenantEngagementsReadAll}})
		c = engagementctx.WithScope(c, sc)
		return rls.WithScope(c, pool, rls.FromRequest(c), fn)
	}
	export := func(in Input) (res Result, err error) {
		e := scoped(func(ctx context.Context, _ pgx.Tx) error {
			res, err = svc.Export(ctx, sc, user, OutgoingInvoices, in)
			return nil
		})
		must(e)
		return res, err
	}
	// Varsayılan: fatura başına bir fiş (kuru çalışma).
	res, err := export(Input{Period: "2026-10", DryRun: true})
	must(err)
	if res.Report.Exported != 2 || res.Report.Entries != 2 || res.Groups != nil {
		t.Fatalf("default dry run %+v %+v", res.Report, res.Groups)
	}

	// Önizleme: ayar seçilmeden de gruplar, kayıt yok.
	var pv GroupPreview
	must(scoped(func(ctx context.Context, _ pgx.Tx) (err error) {
		pv, err = svc.InvoiceGroups(ctx, sc, "2026-10")
		return err
	}))
	if pv.Mode != "vat_rate" || pv.Date != "2026-10-31" || len(pv.Groups) != 1 {
		t.Fatalf("preview %+v", pv)
	}
	g := pv.Groups[0]
	if g.Invoices != 2 || g.FirstNo != "SAT2026000000001" || g.LastNo != "SAT2026000000002" || !g.Balanced || !g.Debit.Equal(dd("2400")) {
		t.Fatalf("preview group %+v", g)
	}
	var recorded int
	must(pool.QueryRow(ctx, `SELECT count(*) FROM expense_export_documents WHERE engagement_id = $1`, eng).Scan(&recorded))
	if recorded != 0 {
		t.Fatalf("preview recorded %d documents", recorded)
	}
	if err := scoped(func(ctx context.Context, _ pgx.Tx) error { _, err := svc.InvoiceGroups(ctx, sc, "2026-13"); return err }); !errors.Is(err, ErrInvalid) {
		t.Fatalf("bad period: %v", err)
	}

	// Ayar: aylık toplu fiş.
	must(scoped(func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO export_settings (organization_id, engagement_id, luca_invoice_line_mode) VALUES ($1, $2, 'monthly')`, org, eng)
		return err
	}))
	res, err = export(Input{Period: "2026-10"})
	must(err)
	if res.Report.Exported != 2 || res.Report.Entries != 1 || len(res.Groups) != 1 {
		t.Fatalf("monthly export %+v", res.Report)
	}
	must(pool.QueryRow(ctx, `SELECT count(*) FROM expense_export_documents WHERE engagement_id = $1 AND source_kind = 'invoice'`, eng).Scan(&recorded))
	if recorded != 2 {
		t.Fatalf("recorded %d invoices, want 2", recorded)
	}
	// İkinci gönderim: hepsi gitti.
	if _, err := export(Input{Period: "2026-10"}); !errors.Is(err, ErrNothingToExport) {
		t.Fatalf("second export: %v", err)
	}
	// Yeni fatura yeni toplu fişle, yalnız kendisi.
	invoice("SAT2026000000003", "2026-10-20")
	res, err = export(Input{Period: "2026-10"})
	must(err)
	if res.Report.Exported != 1 || res.Report.Entries != 1 || len(res.Report.AlreadyExported) != 2 ||
		res.Groups[0].FirstNo != "SAT2026000000003" || res.Groups[0].Date != "2026-10-31" {
		t.Fatalf("third export %+v %+v", res.Report, res.Groups)
	}
	// Bad mode values stay refused by the database.
	if err := scoped(func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE export_settings SET luca_invoice_line_mode = 'weekly' WHERE engagement_id = $1`, eng)
		return err
	}); err == nil {
		t.Fatal("unknown mode stored")
	}
}
