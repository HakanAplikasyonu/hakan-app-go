package agenttasks

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/lucalists"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rls"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/storage"
)

// Tür başına tek açık aktarım (göç 000301): ayın faturaları açıkken bankası
// gidebilir; aynı tür açıkken ikinci kez açılmaz.
func TestExportKindsRunInParallel(t *testing.T) {
	e := setup(t)
	e.enable(t)
	ctx := context.Background()
	start := func(kinds ...string) (Run, error) {
		return e.svc.startExport(ctx, e.sc, ExportInput{EngagementUUIDs: []uuid.UUID{e.engID}, Period: "2026-11", Kinds: kinds})
	}
	inv, err := start(FileIncoming, FileOutgoing)
	if err != nil || len(inv.Items) != 1 {
		t.Fatalf("invoice run %+v %v", inv, err)
	}
	bank, err := start(FileBank)
	if err != nil || len(bank.Items) != 1 {
		t.Fatalf("bank run while the invoices are open = %+v %v", bank, err)
	}
	// The same kind, alone or with a free one, waits for the open export.
	for _, kinds := range [][]string{{FileBank}, {FileIncoming}, {FileZ, FileOutgoing}, nil} {
		if _, err := start(kinds...); !errors.Is(err, ErrState) {
			t.Fatalf("run %v while open = %v, want ErrState", kinds, err)
		}
	}
	// The pre-check: the open kind is a red row, a free kind is not held.
	pf, err := e.svc.Preflight(ctx, e.sc, PreflightInput{Period: "2026-11", EngagementUUIDs: []uuid.UUID{e.engID}, Kinds: []string{FileBank}})
	if err != nil {
		t.Fatal(err)
	}
	if c := checkOf(t, pf, CheckOpenTask); c.Status != CheckError {
		t.Fatalf("open_task row %+v", c)
	}
	pf, err = e.svc.Preflight(ctx, e.sc, PreflightInput{Period: "2026-11", EngagementUUIDs: []uuid.UUID{e.engID}, Kinds: []string{FileExpenses}})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range pf.Checks {
		if c.Key == CheckOpenTask {
			t.Fatalf("open_task row for a free kind: %+v", c)
		}
	}
	exp, err := start(FileExpenses)
	if err != nil || len(exp.Items) != 1 {
		t.Fatalf("expenses run %+v %v", exp, err)
	}
	// Once the bank export ends the bank may go again.
	if _, err := e.svc.Cancel(ctx, e.sc, bank.Items[0].UUID); err != nil {
		t.Fatal(err)
	}
	if again, err := start(FileBank); err != nil || len(again.Items) != 1 {
		t.Fatalf("bank after the first ended = %+v %v", again, err)
	}
	page, err := e.svc.List(ctx, e.sc, Filter{Period: "2026-11", OpenOnly: true, Limit: 50})
	if err != nil || len(page.Items) != 3 {
		t.Fatalf("open exports %+v %v", page.Items, err)
	}
}

// The database keeps the rule on every path (a direct insert, a requeue):
// an open export overlapping an open kind is a unique violation, another
// kind is not.
func TestExportKindSlotInDatabase(t *testing.T) {
	e := setup(t)
	e.enable(t)
	ctx := context.Background()
	if _, err := e.svc.startExport(ctx, e.sc, ExportInput{EngagementUUIDs: []uuid.UUID{e.engID}, Period: "2026-11", Kinds: []string{FileBank, FileZ}}); err != nil {
		t.Fatal(err)
	}
	insert := func(kinds string) error {
		return rls.System(ctx, e.d.Pool, "test: direct bulk export", func(ctx context.Context, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `INSERT INTO agent_tasks (organization_id, engagement_id, kind, run_uuid, period, kinds)
				VALUES ($1, $2, 'luca_bulk_export', gen_random_uuid(), '2026-11', $3::text[])`, e.sc.OrganizationID, e.eng.ID, kinds)
			return err
		})
	}
	var pe *pgconn.PgError
	if err := insert("{z,expenses}"); !errors.As(err, &pe) || pe.Code != "23505" {
		t.Fatalf("overlapping open export = %v, want 23505", err)
	}
	if err := insert("{expenses}"); err != nil {
		t.Fatalf("another kind = %v", err)
	}
	// A finished bank export is not requeued while the bank is open again.
	e.sys(t, "test: finished bank export",
		`INSERT INTO agent_tasks (organization_id, engagement_id, kind, run_uuid, period, kinds, status, error_code, finished_at)
		 VALUES ($1, $2, 'luca_bulk_export', gen_random_uuid(), '2026-11', '{bank}', 'failed', 'HELPER_DID_NOT_TAKE', NOW())`,
		e.sc.OrganizationID, e.eng.ID)
	err := rls.System(ctx, e.d.Pool, "test: requeue", func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE agent_tasks SET status = 'queued', finished_at = NULL
			WHERE engagement_id = $1 AND status = 'failed' AND kinds = '{bank}'`, e.eng.ID)
		return err
	})
	if !isUniqueViolation(err) {
		t.Fatalf("requeue over an open bank export = %v, want 23505", err)
	}
}

// Çift aktarım koruması türler paralel giderken de sürer: Z raporu açık
// aktarımdayken banka gider; Z bittikten sonra yeniden açılan Z aktarımı
// aynı belgeyi ikinci kez göndermez.
func TestParallelKindsKeepDoubleExportGuard(t *testing.T) {
	e := setup(t)
	e.svc.builder = &Builder{Lists: lucalists.New(e.d.Pool), Store: storage.NewMemory()}
	a := readyAuto(t, e)
	ctx := context.Background()
	var imp int64
	if err := a.d.Pool.QueryRow(ctx, `INSERT INTO account_plan_imports (organization_id, engagement_id, source_format, source_kind, sha256)
		VALUES ($1, $2, 'xlsx', 'trial_balance', repeat('e', 64)) RETURNING id`, a.sc.OrganizationID, a.eng.ID).Scan(&imp); err != nil {
		t.Fatal(err)
	}
	if _, err := a.d.Pool.Exec(ctx, `INSERT INTO account_plan_accounts (organization_id, engagement_id, import_id, code, name, main_code, level, is_leaf) VALUES
		($1, $2, $3, '391.01', 'HESAPLANAN KDV %20', '391', 2, true),
		($1, $2, $3, '100.01', 'MERKEZ KASA', '100', 2, true),
		($1, $2, $3, '600.01', 'YURT İÇİ SATIŞLAR', '600', 2, true)`, a.sc.OrganizationID, a.eng.ID, imp); err != nil {
		t.Fatal(err)
	}
	if _, err := a.d.Pool.Exec(ctx, `UPDATE retail_sales SET z_report_number = '0001', okc_serial_number = 'AB00000001', tax_amount = 20, total_amount = 120
		WHERE taxpayer_id = $1`, a.taxpID); err != nil {
		t.Fatal(err)
	}
	if _, err := a.d.Pool.Exec(ctx, `INSERT INTO retail_sale_vat_lines (taxpayer_id, retail_sale_id, tax_rate, tax_base, tax_amount)
		SELECT taxpayer_id, id, 20, 100, 20 FROM retail_sales WHERE taxpayer_id = $1`, a.taxpID); err != nil {
		t.Fatal(err)
	}
	start := func(kind string) (Run, error) {
		return a.svc.startExport(ctx, a.sc, ExportInput{EngagementUUIDs: []uuid.UUID{a.engID}, Period: a.period, Kinds: []string{kind}})
	}
	hasZ := func(task Task) bool {
		for _, f := range task.Files {
			if f.Kind == FileZ {
				return true
			}
		}
		return false
	}
	zRun, err := start(FileZ)
	if err != nil || len(zRun.Items) != 1 {
		t.Fatalf("z run %+v %v", zRun, err)
	}
	if bank, err := start(FileBank); err != nil || len(bank.Items) != 1 {
		t.Fatalf("bank run beside the open Z export = %+v %v", bank, err)
	}
	first, err := a.svc.Claim(ctx, a.sc, zRun.Items[0].UUID, a.agent)
	if err != nil || !hasZ(first) {
		t.Fatalf("first Z export %+v %v", first, err)
	}
	a.sys(t, "test: z export done", `UPDATE agent_tasks SET status = 'done', finished_at = NOW() WHERE uuid = $1`, first.UUID)
	again, err := start(FileZ)
	if err != nil || len(again.Items) != 1 {
		t.Fatalf("second Z run %+v %v", again, err)
	}
	second, err := a.svc.Claim(ctx, a.sc, again.Items[0].UUID, a.agent)
	if err != nil {
		t.Fatal(err)
	}
	if hasZ(second) {
		t.Fatalf("the Z report went to Luca twice: %+v", second.Files)
	}
	if second.ServerReport == nil || len(second.ServerReport.AlreadyExported) == 0 || second.ServerReport.AlreadyExported[0].Kind != FileZ {
		t.Fatalf("server report %+v", second.ServerReport)
	}
}
