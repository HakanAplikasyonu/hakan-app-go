package agenttasks

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/lucalists"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rls"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/storage"
)

// autoEnv is an office ready for the background auto export on fake data:
// helper on with consent, a polling helper, belge türü codes, the firm's
// first export confirmed and an approved Z report this month. The setting
// itself stays off.
type autoEnv struct {
	env
	period string
	agent  uuid.UUID
}

func (e env) sys(t *testing.T, reason, sql string, args ...any) {
	t.Helper()
	if err := rls.System(context.Background(), e.d.Pool, reason, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, sql, args...)
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func readyAuto(t *testing.T, e env) autoEnv {
	t.Helper()
	e.enable(t)
	a := autoEnv{env: e, period: time.Now().Format("2006-01"), agent: e.agent(t, "machine-m-auto")}
	a.seen(t, 0)
	e.sys(t, "test: office belge türü codes",
		`UPDATE organizations SET settings = settings || '{"luca_document_type_codes":{"z_raporu":"ZR","diger":"DG"}}'::jsonb WHERE id = $1`, e.sc.OrganizationID)
	// The firm's first export, confirmed in the panel ("aktarıldı").
	e.sys(t, "test: confirmed first export",
		`INSERT INTO agent_tasks (organization_id, engagement_id, kind, period, kinds, status, resolution)
		 VALUES ($1, $2, 'luca_bulk_export', '2020-01', '{z}', 'needs_check', 'imported')`, e.sc.OrganizationID, e.eng.ID)
	a.z(t, "ORN-Z-AUTO-1")
	return a
}

// seen sets the helper's last poll ago before now.
func (a autoEnv) seen(t *testing.T, ago time.Duration) {
	t.Helper()
	a.sys(t, "test: helper poll",
		`UPDATE desktop_agents SET helper_seen_at = NOW() - make_interval(secs => $3), last_heartbeat = '{}' WHERE organization_id = $1 AND uuid = $2`,
		a.sc.OrganizationID, a.agent, ago.Seconds())
}

// z adds an approved fake Z report of this month.
func (a autoEnv) z(t *testing.T, src string) int64 {
	t.Helper()
	var id int64
	if err := a.d.Pool.QueryRow(context.Background(), `
		INSERT INTO retail_sales (taxpayer_id, source_system, source_id, capture_method, sale_date, period, total_amount, approval_status)
		VALUES ($1, 'test', $2::text, 'manual', to_date($3::text || '-01', 'YYYY-MM-DD'), $3::text, 118, 'approved') RETURNING id`,
		a.taxpID, src, a.period).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func (a autoEnv) on(t *testing.T, enabled bool) AutoExport {
	t.Helper()
	got, err := a.svc.SetAutoExport(context.Background(), a.sc, a.engID, AutoExportInput{Enabled: enabled})
	if err != nil || got.Enabled != enabled || got.Paused {
		t.Fatalf("set auto export %+v %v", got, err)
	}
	return got
}

func (a autoEnv) sweep(t *testing.T) int {
	t.Helper()
	var n int
	if err := rls.System(context.Background(), a.d.Pool, "test: auto export sweep", func(ctx context.Context, _ pgx.Tx) error {
		var err error
		n, err = a.svc.SweepAutoExports(ctx, time.Now())
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return n
}

// autoTasks are the auto exports of the engagement, newest first.
func (a autoEnv) autoTasks(t *testing.T) []Task {
	t.Helper()
	page, err := a.svc.List(context.Background(), a.sc, Filter{Kind: KindBulkExport, Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	var out []Task
	for _, x := range page.Items {
		if x.Auto {
			out = append(out, x)
		}
	}
	return out
}

func (a autoEnv) state(t *testing.T) AutoExport {
	t.Helper()
	items, err := a.svc.ListAutoExports(context.Background(), a.sc)
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range items {
		if x.EngagementUUID == a.engID {
			return x
		}
	}
	return AutoExport{}
}

// Ayar kapalıyken görev açılmaz; açıkken onaylı tek otomatik aktarım açılır,
// dönemin açık görevi varken ikincisi açılmaz, yeni belge gelmeden de yeni
// görev açılmaz.
func TestAutoExportOffAndOn(t *testing.T) {
	a := readyAuto(t, setup(t))
	if n := a.sweep(t); n != 0 || len(a.autoTasks(t)) != 0 {
		t.Fatalf("setting off opened %d", n)
	}
	a.on(t, true)
	if n := a.sweep(t); n != 1 {
		t.Fatalf("sweep opened %d, want 1", n)
	}
	got := a.autoTasks(t)
	if len(got) != 1 || !got[0].Approved || got[0].Period == nil || *got[0].Period != a.period ||
		!hasKind(got[0].Kinds, FileIncoming) || got[0].Status != StatusQueued {
		t.Fatalf("auto task %+v", got)
	}
	// Tek açık görev kuralı.
	a.z(t, "ORN-Z-AUTO-2")
	if n := a.sweep(t); n != 0 {
		t.Fatalf("second sweep with an open export opened %d", n)
	}
	// The helper takes the export (its files hold every approved document
	// so far, the second Z too) and it ends; without a new document
	// nothing opens.
	if _, err := a.svc.Claim(context.Background(), a.sc, got[0].UUID, a.agent); err != nil {
		t.Fatal(err)
	}
	a.sys(t, "test: export done", `UPDATE agent_tasks SET status = 'done', finished_at = NOW() WHERE uuid = $1`, got[0].UUID)
	if n := a.sweep(t); n != 0 {
		t.Fatalf("sweep without new documents opened %d", n)
	}
	a.z(t, "ORN-Z-AUTO-3")
	if n := a.sweep(t); n != 1 {
		t.Fatalf("sweep with a new document opened %d", n)
	}
	if st := a.state(t); st.DisplayReason != "" || st.Paused {
		t.Fatalf("state %+v", st)
	}
}

// Yardımcı son bir dakikada yoklamadıysa görev açılmaz.
func TestAutoExportHelperOffline(t *testing.T) {
	a := readyAuto(t, setup(t))
	a.on(t, true)
	a.seen(t, 5*time.Minute)
	if n := a.sweep(t); n != 0 {
		t.Fatalf("offline helper: opened %d", n)
	}
	a.seen(t, 0)
	if n := a.sweep(t); n != 1 {
		t.Fatalf("online helper: opened %d", n)
	}
}

// İlk gerçek aktarım onaylanmadan otomatik mod başlamaz.
func TestAutoExportWaitsForFirstImport(t *testing.T) {
	a := readyAuto(t, setup(t))
	a.sys(t, "test: no confirmed export", `UPDATE agent_tasks SET resolution = 'not_imported' WHERE engagement_id = $1`, a.eng.ID)
	a.on(t, true)
	if n := a.sweep(t); n != 0 {
		t.Fatalf("before the first import: opened %d", n)
	}
	if st := a.state(t); !strings.HasPrefix(st.DisplayReason, todoPrefix) || st.TodoAction != ActionFirstImport {
		t.Fatalf("state %+v", st)
	}
}

// Hesap planı okunamıyorsa otomatik aktarım faturaları dışarıda bırakır.
func TestAutoExportSkipsInvoicesWithoutAccountPlan(t *testing.T) {
	e := setup(t)
	e.svc.accountsKnown = func() bool { return false }
	a := readyAuto(t, e)
	a.on(t, true)
	if n := a.sweep(t); n != 1 {
		t.Fatalf("opened %d", n)
	}
	got := a.autoTasks(t)
	if len(got) != 1 || hasKind(got[0].Kinds, FileIncoming) || hasKind(got[0].Kinds, FileOutgoing) || !hasKind(got[0].Kinds, FileZ) {
		t.Fatalf("kinds %+v", got)
	}
}

// Ön kontrolde kırmızı satır varsa görev açılmaz, "Yapılacak: …" kalır.
func TestAutoExportRedPrecheck(t *testing.T) {
	a := readyAuto(t, setup(t))
	a.sys(t, "test: no belge türü codes", `UPDATE organizations SET settings = settings - 'luca_document_type_codes' WHERE id = $1`, a.sc.OrganizationID)
	a.on(t, true)
	if n := a.sweep(t); n != 0 || len(a.autoTasks(t)) != 0 {
		t.Fatalf("red pre-check opened %d", n)
	}
	st := a.state(t)
	if !strings.HasPrefix(st.DisplayReason, todoPrefix) || st.TodoAction != ActionDocTypes || st.CheckedAt == nil {
		t.Fatalf("state %+v", st)
	}
}

// Otomatik görev "Kontrol gerekli" ya da firma tutmadı ile biterse o
// mükellefte otomatik mod askıya alınır; ayarı yeniden açmak sürdürür.
func TestAutoExportPause(t *testing.T) {
	for _, c := range []struct{ status, code, want string }{
		{StatusNeedsCheck, "", msgAutoPausedCheck},
		{StatusFailed, "FIRM_MISMATCH", msgAutoPausedFirm},
		{StatusFailed, "FIRM_NOT_IN_LUCA", msgAutoPausedFirm},
		{StatusFailed, "UPLOAD_RESULT_UNREAD", msgAutoPausedUnread},
	} {
		t.Run(c.status+c.code, func(t *testing.T) {
			a := readyAuto(t, setup(t))
			a.on(t, true)
			if n := a.sweep(t); n != 1 {
				t.Fatalf("opened %d", n)
			}
			task := a.autoTasks(t)[0]
			a.sys(t, "test: auto export ends", `UPDATE agent_tasks SET status = $2, error_code = NULLIF($3, ''), finished_at = NOW() WHERE uuid = $1`,
				task.UUID, c.status, c.code)
			a.z(t, "ORN-Z-AUTO-NEW")
			if n := a.sweep(t); n != 0 {
				t.Fatalf("stopped auto mode opened %d", n)
			}
			st := a.state(t)
			if !st.Paused || st.PausedReason != c.want || st.PausedTaskUUID == nil || *st.PausedTaskUUID != task.UUID {
				t.Fatalf("paused state %+v", st)
			}
			if n := a.sweep(t); n != 0 {
				t.Fatalf("paused sweep opened %d", n)
			}
			a.on(t, true)
			if n := a.sweep(t); n != 1 {
				t.Fatalf("resumed sweep opened %d", n)
			}
		})
	}
	// A failure with another reason (the helper did not take it) does not stop it.
	a := readyAuto(t, setup(t))
	a.on(t, true)
	a.sweep(t)
	a.sys(t, "test: untaken", `UPDATE agent_tasks SET status = 'failed', error_code = 'HELPER_DID_NOT_TAKE' WHERE auto AND engagement_id = $1`, a.eng.ID)
	a.sweep(t)
	if st := a.state(t); st.Paused {
		t.Fatalf("paused by an untaken task %+v", st)
	}
}

// Çift yükleme koruması: otomatik aktarım aynı belgeyi ikinci kez
// göndermez; aktarıldı işareti (gerçek Luca liste çıktısı) onu dışarıda
// bırakır.
func TestAutoExportNoDoubleUpload(t *testing.T) {
	e := setup(t)
	e.svc.builder = &Builder{Lists: lucalists.New(e.d.Pool), Store: storage.NewMemory()}
	a := readyAuto(t, e)
	ctx := context.Background()
	// Hesap planı ve KDV satırı: Z raporu fişe dönüşür.
	var imp int64
	if err := a.d.Pool.QueryRow(ctx, `INSERT INTO account_plan_imports (organization_id, engagement_id, source_format, source_kind, sha256)
		VALUES ($1, $2, 'xlsx', 'trial_balance', repeat('d', 64)) RETURNING id`, a.sc.OrganizationID, a.eng.ID).Scan(&imp); err != nil {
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
	a.on(t, true)
	claim := func() Task {
		t.Helper()
		if n := a.sweep(t); n != 1 {
			t.Fatalf("opened %d", n)
		}
		task, err := a.svc.Claim(ctx, a.sc, a.autoTasks(t)[0].UUID, a.agent)
		if err != nil {
			t.Fatal(err)
		}
		a.sys(t, "test: export done", `UPDATE agent_tasks SET status = 'done', finished_at = NOW() WHERE uuid = $1`, task.UUID)
		return task
	}
	first := claim()
	hasZ := func(task Task) bool {
		for _, f := range task.Files {
			if f.Kind == FileZ {
				return true
			}
		}
		return false
	}
	if !hasZ(first) {
		t.Fatalf("first auto export has no Z file: %+v %+v", first.Files, first.ServerReport)
	}
	// The Z report changes (a new approval): a new auto export opens, but
	// the document already went to Luca and is not sent again.
	if _, err := a.d.Pool.Exec(ctx, `UPDATE retail_sales SET approval_status = 'approved' WHERE taxpayer_id = $1`, a.taxpID); err != nil {
		t.Fatal(err)
	}
	second := claim()
	if hasZ(second) {
		t.Fatalf("second auto export sends the Z report again: %+v", second.Files)
	}
	if second.ServerReport == nil || len(second.ServerReport.AlreadyExported) == 0 || second.ServerReport.AlreadyExported[0].Kind != FileZ {
		t.Fatalf("server report %+v", second.ServerReport)
	}
}

// Fiş Kes adımı bilinmezken (#1031) ayar açılamaz; açık olan mükellef
// nedeniyle askıya alınır, görev açılmaz. Kapatmak serbesttir.
func TestAutoExportLocked(t *testing.T) {
	a := readyAuto(t, setup(t))
	a.on(t, true)
	a.svc.fisKesReady = func() bool { return false }
	if n := a.sweep(t); n != 0 || len(a.autoTasks(t)) != 0 {
		t.Fatalf("locked sweep opened %d", n)
	}
	if st := a.state(t); !st.Paused || st.PausedReason != msgAutoLocked || st.PausedTaskUUID != nil {
		t.Fatalf("state %+v", st)
	}
	if _, err := a.svc.SetAutoExport(context.Background(), a.sc, a.engID, AutoExportInput{Enabled: true}); !errors.Is(err, ErrAutoExportLocked) {
		t.Fatalf("turned on while locked: %v", err)
	}
	a.on(t, false)
	if n := a.sweep(t); n != 0 || a.svc.AutoExportLock() == "" {
		t.Fatalf("off and locked: %d", n)
	}
	// Adım doğrulanınca kilit kalkar.
	a.svc.fisKesReady = nil
	if a.svc.AutoExportLock() == "" {
		t.Fatal("the served map does not know the Fiş Kes step yet")
	}
	a.svc.fisKesReady = func() bool { return true }
	a.on(t, true)
	if n := a.sweep(t); n != 1 {
		t.Fatalf("unlocked sweep opened %d", n)
	}
}
