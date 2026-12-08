package agenttasks

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	ae "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/accountingexport"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/agenttasks/caritrigger"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/journals"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/lucalists"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rls"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/storage"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/testdb"
)

// fakeLists answers the bank list with one file; the others have nothing.
type fakeLists struct {
	calls int
	// resent: file builds that asked for the already exported documents.
	resent int
	// invoices: the incoming invoice list answers with a file too.
	invoices bool
	// needs: accounts the bank documents post on; while Luca's chart (when
	// the build has one) does not have them as sub accounts they are asked.
	needs []ae.ChartNeed
	// charts: builds that came with Luca's chart.
	charts int
}

func (f *fakeLists) missing(in lucalists.Input) []ae.ChartNeed {
	if in.Chart == nil {
		return nil
	}
	f.charts++
	var out []ae.ChartNeed
	for _, n := range f.needs {
		if in.Chart.Resolve(n.Code).State != ae.ChartPostable {
			out = append(out, n)
		}
	}
	return out
}

func (f *fakeLists) Export(_ context.Context, _ engagementctx.Scope, _ int64, list lucalists.List, in lucalists.Input) (lucalists.Result, error) {
	if !in.DryRun {
		f.calls++
		if in.IncludeExported {
			f.resent++
		}
	}
	if list == lucalists.IncomingInvoices && f.invoices {
		rep := lucalists.Report{Exported: 1}
		if in.DryRun {
			return lucalists.Result{Report: rep}, nil
		}
		return lucalists.Result{
			File:   lucalists.File{Name: "gelen_fatura_2026-10.xlsx", ContentType: xlsxType, Data: []byte("sahte fatura dosyası")},
			Report: rep,
			Export: uuid.New(),
		}, nil
	}
	if list != lucalists.BankTransactions {
		return lucalists.Result{Report: lucalists.Report{AlreadyExported: []lucalists.Row{{DocumentNo: "Z-1", Reason: "DOCUMENT_ALREADY_EXPORTED"}}}}, lucalists.ErrNothingToExport
	}
	rep := lucalists.Report{Exported: 1}
	needs := f.missing(in)
	if in.DryRun {
		// The pre-check's count: the same answer, no file.
		return lucalists.Result{Report: rep, Needs: needs}, nil
	}
	return lucalists.Result{
		File:   lucalists.File{Name: "banka_2026-10.xlsx", ContentType: xlsxType, Data: []byte("sahte banka dosyası")},
		Report: rep,
		Export: uuid.New(),
		Needs:  needs,
	}, nil
}

type env struct {
	d      *testdb.DB
	svc    *Service
	lists  *fakeLists
	store  *storage.Memory
	sc     Scope
	eng    engagementctx.Scope
	engID  uuid.UUID
	taxpID int64
	actor  int64
}

func setup(t *testing.T) env {
	t.Helper()
	d := testdb.Open(t)
	org := d.Organization(t)
	user := d.User(t)
	tp := d.Taxpayer(t, "legal", "1288331521")
	eng := d.Engagement(t, org, tp)
	var engUUID, tpUUID uuid.UUID
	if err := d.Pool.QueryRow(context.Background(), `SELECT e.uuid, t.uuid FROM engagements e JOIN taxpayers t ON t.id = e.taxpayer_id WHERE e.id = $1`, eng).Scan(&engUUID, &tpUUID); err != nil {
		t.Fatal(err)
	}
	store := storage.NewMemory()
	lists := &fakeLists{}
	svc := New(d.Pool, &Builder{Lists: lists, Store: store})
	// The fake list exporter makes files without documents in the database;
	// TestNothingToExportBefore runs the real count.
	svc.candidates = func(context.Context, *db.Queries, db.CountLucaExportCandidatesParams) (int64, error) { return 1, nil }
	// The tests' Luca map reads the account plan (TestCariWithoutAccountList
	// covers the guard).
	svc.accountsKnown = func() bool { return true }
	// Same for the Fiş Kes step (TestAutoExportLocked covers the lock).
	svc.fisKesReady = func() bool { return true }
	return env{
		d: d, svc: svc, lists: lists, store: store, actor: user, engID: engUUID, taxpID: tp,
		sc:  Scope{OrganizationID: org, UserID: user, ReadAll: true},
		eng: engagementctx.Scope{ID: eng, UUID: engUUID, OrganizationID: org, TaxpayerID: tp, TaxpayerUUID: tpUUID, Status: "active"},
	}
}

func (e env) agent(t *testing.T, machine string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	err := rls.System(context.Background(), e.d.Pool, "test: desktop agent", func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx, `INSERT INTO desktop_agents (organization_id, machine_id, name, platform)
			VALUES ($1, $2, 'Ofis PC', 'windows') RETURNING uuid`, e.sc.OrganizationID, machine).Scan(&id)
	})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func (e env) enable(t *testing.T) {
	t.Helper()
	if _, err := e.svc.PutSettings(context.Background(), e.sc, Settings{LucaEnabled: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.GiveConsent(context.Background(), e.sc, ConsentInput{TextVersion: "1"}); err != nil {
		t.Fatal(err)
	}
}

// trigger runs the new counterparty trigger as invoice ingestion does.
func (e env) trigger(t *testing.T, c caritrigger.Counterparty) {
	t.Helper()
	ctx := context.Background()
	tx, err := e.d.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	caritrigger.Enqueue(ctx, tx, e.taxpID, c)
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
}

// invoice saves a fake invoice of the taxpayer and returns its id.
func (e env) invoice(t *testing.T, no, direction, taxID, period string) int64 {
	t.Helper()
	var id int64
	if err := e.d.Pool.QueryRow(context.Background(), `
		INSERT INTO invoices (taxpayer_id, source_system, source_id, capture_method, invoice_number, direction, type,
		                      issue_date, period, currency, customer_tax_number, customer_name, payable_amount, tax_summary_source)
		VALUES ($1, 'manual_upload', $2::text, 'ubl_upload', $2::text, $3, 'SATIS',
		        to_date($4::text || '-05', 'YYYY-MM-DD'), $4::text, 'TRY', $5, 'ORNEK FIRMA', 100, 'items')
		RETURNING id`, e.taxpID, no, direction, period, taxID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// legacyCari is a pending luca_cari_sync task opened before the cari step
// joined the export (the trigger no longer opens one).
func (e env) legacyCari(t *testing.T, rows ...[3]string) {
	t.Helper()
	ctx := context.Background()
	if err := rls.System(ctx, e.d.Pool, "test: legacy cari task", func(ctx context.Context, tx pgx.Tx) error {
		var id int64
		if err := tx.QueryRow(ctx, `INSERT INTO agent_tasks (organization_id, engagement_id, kind) VALUES ($1, $2, 'luca_cari_sync') RETURNING id`,
			e.sc.OrganizationID, e.eng.ID).Scan(&id); err != nil {
			return err
		}
		for _, r := range rows {
			if _, err := tx.Exec(ctx, `INSERT INTO agent_task_counterparties (organization_id, engagement_id, task_id, tax_id, main_code, title)
				VALUES ($1, $2, $3, $4, $5, $6)`, e.sc.OrganizationID, e.eng.ID, id, r[0], r[1], r[2]); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

// cariRows counts luca_cari_sync tasks and counterparty rows of the engagement.
func (e env) cariRows(t *testing.T) (tasks, counterparties int) {
	t.Helper()
	if err := e.d.Pool.QueryRow(context.Background(), `SELECT
		(SELECT count(*) FROM agent_tasks WHERE engagement_id = $1 AND kind = 'luca_cari_sync'),
		(SELECT count(*) FROM agent_task_counterparties WHERE engagement_id = $1)`, e.eng.ID).Scan(&tasks, &counterparties); err != nil {
		t.Fatal(err)
	}
	return tasks, counterparties
}

func (e env) pendingCari(t *testing.T) []Task {
	t.Helper()
	page, err := e.svc.List(context.Background(), e.sc, Filter{Kind: KindCariSync, Status: StatusQueued, Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	return page.Items
}

// Ayar varsayılan kapalı: görev açılmaz, ajan alamaz, tetik iş açmaz.
func TestHelperOffByDefault(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	st, err := e.svc.GetSettings(ctx, e.sc)
	if err != nil || st.LucaEnabled || st.SGKEnabled {
		t.Fatalf("default settings %+v %v", st, err)
	}
	if _, err := e.svc.startExport(ctx, e.sc, ExportInput{EngagementUUIDs: []uuid.UUID{e.engID}, Period: "2026-10"}); !errors.Is(err, ErrDisabled) {
		t.Fatalf("start while off = %v", err)
	}
	inv := e.invoice(t, "ORN2026000000010", "incoming", "1111111111", "2026-10")
	e.trigger(t, caritrigger.Counterparty{InvoiceID: inv, Direction: "incoming", TaxNumber: "1111111111", Name: "ORNEK FIRMA"})
	if tasks, rows := e.cariRows(t); tasks != 0 || rows != 0 {
		t.Fatalf("trigger while off: %d tasks, %d rows", tasks, rows)
	}
	if _, err := e.svc.Claim(ctx, e.sc, uuid.New(), e.agent(t, "machine-m-off")); !errors.Is(err, ErrDisabled) {
		t.Fatalf("claim while off = %v", err)
	}
}

// Fatura tetiği ayrı cari görevi açmaz: eksik karşı taraf, faturanın
// dönemini kapsayan ve yardımcının henüz almadığı aktarımın cari adımına
// girer. Aktarım yoksa hiçbir satır oluşmaz; aynı cari iki kez girmez,
// hafızadaki cari ve aktarımın kapsamadığı tür / dönem girmez.
func TestCariTriggerJoinsNextExport(t *testing.T) {
	e := setup(t)
	e.enable(t)
	ctx := context.Background()
	trig := func(no, dir, vkn, period string) {
		t.Helper()
		inv := e.invoice(t, no, dir, vkn, period)
		e.trigger(t, caritrigger.Counterparty{InvoiceID: inv, Direction: dir, TaxNumber: vkn, Name: "ORNEK FIRMA"})
	}
	// No export yet: nothing is opened (the next export collects it).
	trig("ORN2026000000011", "incoming", "1111111111", "2026-10")
	if tasks, rows := e.cariRows(t); tasks != 0 || rows != 0 {
		t.Fatalf("trigger without export: %d tasks, %d rows", tasks, rows)
	}
	run, err := e.svc.startExport(ctx, e.sc, ExportInput{EngagementUUIDs: []uuid.UUID{e.engID}, Period: "2026-10", Kinds: []string{FileBank, FileIncoming}})
	if err != nil || len(run.Items) != 1 || len(run.Items[0].Counterparties) != 1 {
		t.Fatalf("run %+v %v", run.Items, err)
	}
	bulk := run.Items[0].UUID
	if _, err := e.d.Pool.Exec(ctx, `INSERT INTO counterparty_accounts (organization_id, engagement_id, taxpayer_id, counterparty_tax_id, main_code, account_code)
		VALUES ($1, $2, $3, '3333333333', '320', '320.01.001')`, e.sc.OrganizationID, e.eng.ID, e.taxpID); err != nil {
		t.Fatal(err)
	}
	trig("ORN2026000000012", "incoming", "2222222222", "2026-10") // joins
	trig("ORN2026000000013", "incoming", "2222222222", "2026-10") // same cari: one row
	trig("ORN2026000000014", "outgoing", "2222222222", "2026-10") // outgoing not in the export
	trig("ORN2026000000015", "incoming", "3333333333", "2026-10") // in memory
	trig("ORN2026000000016", "incoming", "4444444444", "2026-11") // another period
	got, err := e.svc.Get(ctx, e.sc, bulk)
	if err != nil || len(got.Counterparties) != 2 {
		t.Fatalf("cari step %+v %v", got.Counterparties, err)
	}
	seen := map[string]bool{}
	for _, c := range got.Counterparties {
		seen[c.TaxID+"/"+c.MainCode] = true
	}
	if !seen["1111111111/320"] || !seen["2222222222/320"] {
		t.Fatalf("cari step rows %+v", got.Counterparties)
	}
	// Once the helper took the export, a new invoice waits for the next one.
	if _, err := e.svc.Claim(ctx, e.sc, bulk, e.agent(t, "machine-m-trigger")); err != nil {
		t.Fatal(err)
	}
	trig("ORN2026000000017", "incoming", "5555555555", "2026-10")
	if tasks, rows := e.cariRows(t); tasks != 0 || rows != 2 {
		t.Fatalf("after claim: %d cari tasks, %d rows", tasks, rows)
	}
}

// Tek satır: "Luca'ya aktar" ayrı cari görevi açmaz, çalıştırma yalnız
// aktarımdır ve ajan aynı anda tek görev alır. Daha önce açılmış (eski) bir
// cari görevi elle onaylanırsa sonucu hafızaya yazılır, farklı karar
// ezilmez (conflict).
func TestRunOrderAndCariWriteBack(t *testing.T) {
	e := setup(t)
	e.enable(t)
	ctx := context.Background()
	e.legacyCari(t, [3]string{"1111111111", "320", "Tedarikçi A"}, [3]string{"4444444444", "120", "Müşteri B"})
	run, err := e.svc.startExport(ctx, e.sc, ExportInput{EngagementUUIDs: []uuid.UUID{e.engID}, Period: "2026-10", Kinds: []string{FileBank, FileZ}})
	if err != nil {
		t.Fatal(err)
	}
	if len(run.Items) != 1 || run.Items[0].Kind != KindBulkExport || !run.Items[0].Approved || run.Items[0].DisplayStatus != DisplayWaitingHelper {
		t.Fatalf("run %+v", run.Items)
	}
	// İkinci tıklama aynı dönemi yeniden açmaz.
	if _, err := e.svc.startExport(ctx, e.sc, ExportInput{EngagementUUIDs: []uuid.UUID{e.engID}, Period: "2026-10"}); !errors.Is(err, ErrState) {
		t.Fatalf("second run = %v", err)
	}
	// The old cari task is not in the list (only asked by kind).
	page, err := e.svc.List(ctx, e.sc, Filter{Limit: 50})
	if err != nil || len(page.Items) != 1 || page.Items[0].Kind != KindBulkExport {
		t.Fatalf("list %+v %v", page.Items, err)
	}
	old := e.pendingCari(t)
	if len(old) != 1 {
		t.Fatalf("old cari tasks %+v", old)
	}
	if _, err := e.svc.Approve(ctx, e.sc, old[0].UUID); err != nil {
		t.Fatal(err)
	}
	cari, bulk := old[0], run.Items[0]
	ag := e.agent(t, "machine-m-run")
	c, err := e.svc.Claim(ctx, e.sc, cari.UUID, ag)
	if err != nil || c.Status != StatusClaimed || c.Agent == nil {
		t.Fatalf("claim cari %+v %v", c, err)
	}
	if again, err := e.svc.Claim(ctx, e.sc, cari.UUID, ag); err != nil || again.UUID != cari.UUID {
		t.Fatalf("re-claim %v", err)
	}
	if _, err := e.svc.Progress(ctx, e.sc, cari.UUID, ProgressInput{AgentUUID: ag, Status: StatusWaitingUser, Message: "Luca'ya giriş yapın"}); err != nil {
		t.Fatal(err)
	}
	// Meanwhile the office decided 120 for Müşteri B by hand.
	if _, err := e.d.Pool.Exec(ctx, `INSERT INTO counterparty_accounts (organization_id, engagement_id, taxpayer_id, counterparty_tax_id, main_code, account_code)
		VALUES ($1, $2, $3, '4444444444', '120', '120.01.007')`, e.sc.OrganizationID, e.eng.ID, e.taxpID); err != nil {
		t.Fatal(err)
	}
	done, err := e.svc.Finish(ctx, e.sc, cari.UUID, ResultInput{AgentUUID: ag, Outcome: StatusDone, Counterparties: []CounterpartyResult{
		{TaxID: "1111111111", MainCode: "320", Status: CariCreated, AccountCode: "320.01.E11", Title: "Tedarikçi A"},
		{TaxID: "4444444444", MainCode: "120", Status: CariFound, AccountCode: "120.01.009"},
		// D1b: tax ids the task did not ask for are ignored alike, whether
		// the id is a taxpayer on the platform or unknown.
		{TaxID: cari.Taxpayer.TaxID, MainCode: "320", Status: CariCreated, AccountCode: "320.01.E90"},
		{TaxID: "9876543210", MainCode: "320", Status: CariCreated, AccountCode: "320.01.E91"},
	}})
	if err != nil || done.Status != StatusDone {
		t.Fatalf("finish cari %+v %v", done, err)
	}
	byTax := map[string]CounterpartyView{}
	for _, cp := range done.Counterparties {
		byTax[cp.TaxID] = cp
	}
	if byTax["1111111111"].Status != CariCreated || byTax["4444444444"].Status != CariConflict || byTax["4444444444"].HakanAccountCode != "120.01.007" {
		t.Fatalf("counterparties %+v", done.Counterparties)
	}
	var code string
	if err := e.d.Pool.QueryRow(ctx, `SELECT account_code FROM counterparty_accounts WHERE engagement_id = $1 AND counterparty_tax_id = '1111111111' AND main_code = '320'`, e.eng.ID).Scan(&code); err != nil || code != "320.01.E11" {
		t.Fatalf("memory %q %v", code, err)
	}
	if err := e.d.Pool.QueryRow(ctx, `SELECT account_code FROM counterparty_accounts WHERE engagement_id = $1 AND counterparty_tax_id = '4444444444'`, e.eng.ID).Scan(&code); err != nil || code != "120.01.007" {
		t.Fatalf("decision overwritten: %q %v", code, err)
	}
	var stray int
	if err := e.d.Pool.QueryRow(ctx, `SELECT count(*) FROM counterparty_accounts WHERE engagement_id = $1 AND counterparty_tax_id IN ($2, '9876543210')`, e.eng.ID, cari.Taxpayer.TaxID).Scan(&stray); err != nil || stray != 0 {
		t.Fatalf("unasked tax ids written: %d %v", stray, err)
	}
	if len(done.Counterparties) != 2 {
		t.Fatalf("unasked tax ids listed: %+v", done.Counterparties)
	}
	// Now the export: files are built at claim.
	b, err := e.svc.Claim(ctx, e.sc, bulk.UUID, ag)
	if err != nil || b.Status != StatusClaimed || len(b.Files) != 1 || b.Files[0].Kind != FileBank || len(b.Files[0].SHA256) != 64 {
		t.Fatalf("claim bulk %+v %v", b, err)
	}
	if b.ServerReport == nil || len(b.ServerReport.AlreadyExported) != 1 || b.ServerReport.AlreadyExported[0].Kind != FileZ {
		t.Fatalf("server report %+v", b.ServerReport)
	}
	ref, err := e.svc.File(ctx, e.sc, bulk.UUID, b.Files[0].UUID)
	if err != nil || ref.SHA256 != b.Files[0].SHA256 {
		t.Fatalf("file %+v %v", ref, err)
	}
	if _, _, err := e.store.Download(ctx, ref.StorageKey); err != nil {
		t.Fatalf("stored file: %v", err)
	}
}

// "Yükle"den sonra sonuç okunamazsa görev needs_check olur ve asla kendi
// kendine yeniden denenmez; kullanıcı Luca'ya bakıp kapatır.
func TestNeedsCheckIsNeverRetried(t *testing.T) {
	e := setup(t)
	e.enable(t)
	ctx := context.Background()
	run, err := e.svc.startExport(ctx, e.sc, ExportInput{EngagementUUIDs: []uuid.UUID{e.engID}, Period: "2026-10", Kinds: []string{FileBank}})
	if err != nil || len(run.Items) != 1 {
		t.Fatalf("run %+v %v", run, err)
	}
	ag := e.agent(t, "machine-m-check")
	task, err := e.svc.Claim(ctx, e.sc, run.Items[0].UUID, ag)
	if err != nil || len(task.Files) != 1 {
		t.Fatalf("claim %+v %v", task, err)
	}
	other := e.agent(t, "machine-m-other")
	if _, err := e.svc.ReportFile(ctx, e.sc, task.UUID, task.Files[0].UUID, FileResultInput{AgentUUID: other, Status: FileOK}); !errors.Is(err, ErrState) {
		t.Fatalf("other agent file result = %v", err)
	}
	if _, err := e.svc.ReportFile(ctx, e.sc, task.UUID, task.Files[0].UUID, FileResultInput{AgentUUID: ag, Status: FileUnknown}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.ReportFile(ctx, e.sc, task.UUID, task.Files[0].UUID, FileResultInput{AgentUUID: ag, Status: FileOK}); !errors.Is(err, ErrState) {
		t.Fatalf("second file result = %v", err)
	}
	fin, err := e.svc.Finish(ctx, e.sc, task.UUID, ResultInput{AgentUUID: ag, Outcome: StatusDone})
	if err != nil || fin.Status != StatusNeedsCheck {
		t.Fatalf("finish %+v %v", fin, err)
	}
	for _, a := range []uuid.UUID{ag, other} {
		if _, err := e.svc.Claim(ctx, e.sc, task.UUID, a); !errors.Is(err, ErrState) {
			t.Fatalf("claim needs_check = %v", err)
		}
	}
	if _, err := e.svc.Cancel(ctx, e.sc, task.UUID); !errors.Is(err, ErrState) {
		t.Fatalf("cancel needs_check = %v", err)
	}
	no := false
	res, err := e.svc.Resolve(ctx, e.sc, task.UUID, ResolveInput{Imported: &no})
	if err != nil || res.Resolution == nil || *res.Resolution != "not_imported" || res.Status != StatusNeedsCheck {
		t.Fatalf("resolve %+v %v", res, err)
	}
	if _, err := e.svc.Resolve(ctx, e.sc, task.UUID, ResolveInput{Imported: &no}); !errors.Is(err, ErrState) {
		t.Fatalf("second resolve = %v", err)
	}
	// The agent is free again for the next task.
	run2, err := e.svc.startExport(ctx, e.sc, ExportInput{EngagementUUIDs: []uuid.UUID{e.engID}, Period: "2026-11", Kinds: []string{FileBank}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Claim(ctx, e.sc, run2.Items[0].UUID, ag); err != nil {
		t.Fatalf("next claim = %v", err)
	}
}

// Denetim K5: ajanı sessiz kalan görev sonsuza dek açık kalmaz. Çalışan
// görev ajan bildirdikçe iptal edilemez, 5 dakika sessizlikten sonra
// edilir; süpürme 15 dakika ilerlemeyen görevi bitirir, biten görevin dosyası
// yeniden indirilemez.
func TestSilentAgentTaskEnds(t *testing.T) {
	e := setup(t)
	e.enable(t)
	ctx := context.Background()
	sweep := func(at time.Time) int {
		t.Helper()
		var n int
		err := rls.System(ctx, e.d.Pool, "test: silent task sweep", func(ctx context.Context, _ pgx.Tx) error {
			var err error
			n, err = e.svc.SweepStaleTasks(ctx, at)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return n
	}

	// Running task: cancel refused while the agent reports, allowed after
	// 5 silent minutes.
	run, err := e.svc.startExport(ctx, e.sc, ExportInput{EngagementUUIDs: []uuid.UUID{e.engID}, Period: "2026-10", Kinds: []string{FileBank}})
	if err != nil || len(run.Items) != 1 {
		t.Fatalf("run %+v %v", run, err)
	}
	ag := e.agent(t, "machine-m-silent")
	task, err := e.svc.Claim(ctx, e.sc, run.Items[0].UUID, ag)
	if err != nil || len(task.Files) != 1 {
		t.Fatalf("claim %+v %v", task, err)
	}
	if _, err := e.svc.Progress(ctx, e.sc, task.UUID, ProgressInput{AgentUUID: ag, Status: StatusRunning, Message: "Dosya 1/1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Cancel(ctx, e.sc, task.UUID); !errors.Is(err, ErrState) {
		t.Fatalf("cancel of a reporting running task = %v, want ErrState", err)
	}
	e.svc.now = func() time.Time { return time.Now().Add(SilentAgentAfter + time.Minute) }
	got, err := e.svc.Cancel(ctx, e.sc, task.UUID)
	e.svc.now = nil
	if err != nil || got.Status != StatusCancelled {
		t.Fatalf("cancel of a silent running task %+v %v", got, err)
	}
	if _, err := e.svc.File(ctx, e.sc, task.UUID, task.Files[0].UUID); !errors.Is(err, ErrState) {
		t.Fatalf("file of an ended task = %v, want ErrState", err)
	}

	// Sweep: a running or claimed export that stopped for 15 minutes
	// becomes needs_check (it may have uploaded) and no longer blocks the
	// computer (AGENT_BUSY); a reporting task is left alone.
	run2, err := e.svc.startExport(ctx, e.sc, ExportInput{EngagementUUIDs: []uuid.UUID{e.engID}, Period: "2026-11", Kinds: []string{FileBank}})
	if err != nil {
		t.Fatal(err)
	}
	running, err := e.svc.Claim(ctx, e.sc, run2.Items[0].UUID, ag)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Progress(ctx, e.sc, running.UUID, ProgressInput{AgentUUID: ag, Status: StatusRunning}); err != nil {
		t.Fatal(err)
	}
	if n := sweep(time.Now().Add(StaleTaskAfter - time.Minute)); n != 0 {
		t.Fatalf("sweep ended %d reporting tasks", n)
	}
	if n := sweep(time.Now().Add(StaleTaskAfter + time.Minute)); n != 1 {
		t.Fatalf("sweep ended %d tasks, want 1", n)
	}
	swept, err := e.svc.Get(ctx, e.sc, running.UUID)
	if err != nil || swept.Status != StatusNeedsCheck || swept.ErrorCode != "AGENT_TIMEOUT" || swept.ErrorMessage == "" {
		t.Fatalf("swept running task %+v %v", swept, err)
	}

	run3, err := e.svc.startExport(ctx, e.sc, ExportInput{EngagementUUIDs: []uuid.UUID{e.engID}, Period: "2026-12", Kinds: []string{FileBank}})
	if err != nil {
		t.Fatal(err)
	}
	claimed, err := e.svc.Claim(ctx, e.sc, run3.Items[0].UUID, ag)
	if err != nil {
		t.Fatalf("the agent is free after the sweep: %v", err)
	}
	if n := sweep(time.Now().Add(StaleTaskAfter + time.Minute)); n != 1 {
		t.Fatalf("sweep ended %d tasks, want 1", n)
	}
	if c, err := e.svc.Get(ctx, e.sc, claimed.UUID); err != nil || c.Status != StatusNeedsCheck || c.ErrorCode != "AGENT_TIMEOUT" {
		t.Fatalf("swept claimed task %+v %v", c, err)
	}
}

// "Luca'ya aktar" with no document of the chosen kinds in the period opens
// no task; the real count sees a seeded (fake) Z report.
func TestNothingToExportBefore(t *testing.T) {
	e := setup(t)
	e.svc.candidates = nil
	e.enable(t)
	ctx := context.Background()
	_, err := e.svc.startExport(ctx, e.sc, ExportInput{EngagementUUIDs: []uuid.UUID{e.engID}, Period: "2026-10", Kinds: []string{FileZ, FileBank}})
	if !errors.Is(err, ErrNothingBefore) {
		t.Fatalf("empty period = %v, want ErrNothingBefore", err)
	}
	page, err := e.svc.List(ctx, e.sc, Filter{Limit: 50})
	if err != nil || len(page.Items) != 0 {
		t.Fatalf("tasks after an empty period %+v %v", page.Items, err)
	}
	if _, err := e.d.Pool.Exec(ctx, `
		INSERT INTO retail_sales (taxpayer_id, source_system, source_id, capture_method, sale_date, period, total_amount, approval_status)
		VALUES ($1, 'test', 'ORN-Z-1', 'manual', '2026-10-05', '2026-10', 118, 'approved')`, e.taxpID); err != nil {
		t.Fatal(err)
	}
	run, err := e.svc.startExport(ctx, e.sc, ExportInput{EngagementUUIDs: []uuid.UUID{e.engID}, Period: "2026-10", Kinds: []string{FileZ}})
	if err != nil || len(run.Items) != 1 {
		t.Fatalf("run with a Z report %+v %v", run.Items, err)
	}
}

// A queued task the helper does not take for 10 minutes becomes "Yardımcı
// almadı" with the runner's last known reason; Tekrar dene queues it
// again. "Eskileri temizle" hides it without deleting it.
func TestUntakenTaskAndHideOld(t *testing.T) {
	e := setup(t)
	e.enable(t)
	ctx := context.Background()
	sweep := func(at time.Time) int {
		t.Helper()
		var n int
		err := rls.System(ctx, e.d.Pool, "test: untaken task sweep", func(ctx context.Context, _ pgx.Tx) error {
			var err error
			n, err = e.svc.SweepUntakenTasks(ctx, at)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	run, err := e.svc.startExport(ctx, e.sc, ExportInput{EngagementUUIDs: []uuid.UUID{e.engID}, Period: "2026-10", Kinds: []string{FileBank}})
	if err != nil || len(run.Items) != 1 {
		t.Fatalf("run %+v %v", run.Items, err)
	}
	id := run.Items[0].UUID
	if n := sweep(time.Now().Add(UntakenTaskAfter - time.Minute)); n != 0 {
		t.Fatalf("sweep ended %d fresh tasks", n)
	}
	if n := sweep(time.Now().Add(UntakenTaskAfter + time.Minute)); n != 1 {
		t.Fatalf("sweep ended %d tasks, want 1", n)
	}
	got, err := e.svc.Get(ctx, e.sc, id)
	if err != nil || got.Status != StatusFailed || got.ErrorCode != CodeHelperDidNotTake ||
		!strings.Contains(got.ErrorMessage, "aktarıcı bilgisayar yok") {
		t.Fatalf("untaken task %+v %v", got, err)
	}
	// Tekrar dene: queued again, no files needed.
	again, err := e.svc.Retry(ctx, e.sc, id)
	if err != nil || again.Status != StatusQueued || again.ErrorCode != "" {
		t.Fatalf("retry %+v %v", again, err)
	}
	// At the sweep the helper polled 30 s ago and reports screen discovery
	// open (the sweep runs 11 minutes ahead).
	ag := e.agent(t, "machine-m-untaken")
	if err := rls.System(ctx, e.d.Pool, "test: helper heartbeat", func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE desktop_agents SET helper_seen_at = NOW() + INTERVAL '630 seconds',
			last_heartbeat = '{"helper":{"discovery_active":true}}' WHERE organization_id = $1 AND uuid = $2`, e.sc.OrganizationID, ag)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if n := sweep(time.Now().Add(UntakenTaskAfter + time.Minute)); n != 1 {
		t.Fatalf("second sweep ended %d tasks, want 1", n)
	}
	if got, _ := e.svc.Get(ctx, e.sc, id); !strings.Contains(got.ErrorMessage, "ekran tanıtma açık") {
		t.Fatalf("reason %q", got.ErrorMessage)
	}
	// Eskileri temizle: hidden from the list, the row stays.
	n, err := e.svc.HideOld(ctx, e.sc)
	if err != nil || n != 1 {
		t.Fatalf("hide old = %d %v", n, err)
	}
	page, err := e.svc.List(ctx, e.sc, Filter{Limit: 50})
	if err != nil || len(page.Items) != 0 {
		t.Fatalf("list after hide %+v %v", page.Items, err)
	}
	if kept, err := e.svc.Get(ctx, e.sc, id); err != nil || kept.Status != StatusFailed {
		t.Fatalf("hidden task is kept %+v %v", kept, err)
	}
}

// Rapor görevi (mizan) de 10 dakikada alınmazsa "Yardımcı almadı" olur ve
// "Tekrar dene" onu yeniden sıraya koyar.
func TestUntakenReportTaskRetry(t *testing.T) {
	e := setup(t)
	e.enable(t)
	ctx := context.Background()
	ag := e.agent(t, "machine-m-report-untaken")
	if err := e.svc.TouchHelper(ctx, e.sc, ag); err != nil {
		t.Fatal(err)
	}
	task, err := e.svc.StartReport(ctx, e.sc, KindTrialBalanceExport, ReportInput{EngagementUUID: e.engID, Period: "2026-10"})
	if err != nil {
		t.Fatal(err)
	}
	var n int
	if err := rls.System(ctx, e.d.Pool, "test: untaken task sweep", func(ctx context.Context, _ pgx.Tx) error {
		var err error
		n, err = e.svc.SweepUntakenTasks(ctx, time.Now().Add(UntakenTaskAfter+time.Minute))
		return err
	}); err != nil || n != 1 {
		t.Fatalf("sweep ended %d tasks %v", n, err)
	}
	got, err := e.svc.Get(ctx, e.sc, task.UUID)
	if err != nil || got.Status != StatusFailed || got.ErrorCode != CodeHelperDidNotTake {
		t.Fatalf("untaken report %+v %v", got, err)
	}
	again, err := e.svc.Retry(ctx, e.sc, task.UUID)
	if err != nil || again.Status != StatusQueued || again.ErrorCode != "" || again.Kind != KindTrialBalanceExport {
		t.Fatalf("retry %+v %v", again, err)
	}
	if c, err := e.svc.Claim(ctx, e.sc, task.UUID, ag); err != nil || c.Status != StatusClaimed {
		t.Fatalf("claim after retry %+v %v", c, err)
	}
}

// Yevmiye çıktısı yardımcıyla gidince luca_web aktarımı açılır; bir
// çıktının tek açık ya da aktarılmış görevi kuralı aynen geçerli, klasör
// ajanı bu görevi üstlenemez; dosya sonucu aktarımı kapatır.
func TestJournalExportTransferRule(t *testing.T) {
	e := setup(t)
	e.enable(t)
	e.importedBefore(t)
	ctx := context.Background()
	js := journals.New(e.d.Pool, e.store)
	oct := time.Date(2026, 10, 15, 0, 0, 0, 0, time.UTC)
	d, err := js.CreateDraft(ctx, e.eng, e.actor, journals.DraftInput{Date: oct, Description: "test", Lines: []journals.LineInput{
		{Account: "770.01", Debit: decimal.RequireFromString("100")}, {Account: "320.01", Credit: decimal.RequireFromString("100")},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if err := js.Approve(ctx, e.eng, e.actor, d.UUID); err != nil {
		t.Fatal(err)
	}
	batch, err := js.Export(ctx, e.eng, e.actor, journals.ExportInput{Driver: "luca", Period: "2026-10"})
	if err != nil {
		t.Fatal(err)
	}
	run, err := e.svc.startExport(ctx, e.sc, ExportInput{EngagementUUIDs: []uuid.UUID{e.engID}, Period: "2026-10", Kinds: []string{FileJournals}})
	if err != nil {
		t.Fatal(err)
	}
	ag := e.agent(t, "machine-m-journal")
	task, err := e.svc.Claim(ctx, e.sc, run.Items[0].UUID, ag)
	if err != nil || len(task.Files) != len(batch.Files) || task.Files[0].Kind != FileJournals {
		t.Fatalf("claim %+v %v", task, err)
	}
	if _, err := js.RequestTransfer(ctx, e.eng, e.actor, batch.UUID, journals.MethodAgentFolder); !errors.Is(err, journals.ErrTransferExists) {
		t.Fatalf("folder transfer while luca_web open = %v", err)
	}
	page, err := js.ListTransfers(ctx, e.eng, journals.TransferFilter{Limit: 10})
	if err != nil || len(page.Items) != 1 || page.Items[0].Method != "luca_web" || page.Items[0].Status != journals.TransferClaimed {
		t.Fatalf("transfers %+v %v", page.Items, err)
	}
	folder := e.agent(t, "machine-m-folder")
	if _, err := js.ClaimTransfer(ctx, e.eng, page.Items[0].UUID, folder); !errors.Is(err, journals.ErrTransferState) {
		t.Fatalf("folder agent claims luca_web = %v", err)
	}
	for _, f := range task.Files {
		if _, err := e.svc.ReportFile(ctx, e.sc, task.UUID, f.UUID, FileResultInput{AgentUUID: ag, Status: FileOK, LucaMessage: "1 fiş aktarıldı"}); err != nil {
			t.Fatal(err)
		}
	}
	tr, err := js.GetTransfer(ctx, e.eng, page.Items[0].UUID)
	if err != nil || tr.Status != journals.TransferImported {
		t.Fatalf("transfer after upload %+v %v", tr, err)
	}
	fin, err := e.svc.Finish(ctx, e.sc, task.UUID, ResultInput{AgentUUID: ag, Outcome: StatusDone})
	if err != nil || fin.Status != StatusDone {
		t.Fatalf("finish %+v %v", fin, err)
	}
	// Imported: the export never goes again, by any path.
	if _, err := js.RequestTransfer(ctx, e.eng, e.actor, batch.UUID, journals.MethodManual); !errors.Is(err, journals.ErrTransferExists) {
		t.Fatalf("request after import = %v", err)
	}
}

// Ofis izni (sözleşme 1.3): ayar açık olsa da izin yoksa ajan görev alamaz;
// izin kim / ne zaman ile saklanır, ayar kaydı izni silmez, geri alınabilir.
// Yardımcı yoklaması aktarıcı bilgisayarı çevrimiçi gösterir.
func TestLucaConsentAndRunner(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	if _, err := e.svc.PutSettings(ctx, e.sc, Settings{LucaEnabled: true}); err != nil {
		t.Fatal(err)
	}
	ag := e.agent(t, "machine-m-izin")
	if _, err := e.svc.Claim(ctx, e.sc, uuid.New(), ag); !errors.Is(err, ErrConsentRequired) {
		t.Fatalf("claim without consent = %v", err)
	}
	if _, err := e.svc.GiveConsent(ctx, e.sc, ConsentInput{AgentUUID: ag}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("consent without text version = %v", err)
	}
	if _, err := e.svc.GiveConsent(ctx, e.sc, ConsentInput{AgentUUID: uuid.New(), TextVersion: "1"}); !errors.Is(err, ErrAgentUnknown) {
		t.Fatalf("consent from unknown agent = %v", err)
	}
	st, err := e.svc.GiveConsent(ctx, e.sc, ConsentInput{AgentUUID: ag, TextVersion: "1"})
	if err != nil {
		t.Fatal(err)
	}
	if st.LucaConsent == nil || st.LucaConsent.TextVersion != "1" || st.LucaConsent.AgentName != "Ofis PC" || time.Since(st.LucaConsent.GivenAt) > time.Minute {
		t.Fatalf("consent = %+v", st.LucaConsent)
	}
	// Ayarı yeniden kaydetmek izni silmez.
	st, err = e.svc.PutSettings(ctx, e.sc, Settings{LucaEnabled: true, SGKEnabled: true})
	if err != nil || st.LucaConsent == nil {
		t.Fatalf("put keeps consent: %+v %v", st, err)
	}
	if _, err := e.svc.Claim(ctx, e.sc, uuid.New(), ag); errors.Is(err, ErrConsentRequired) {
		t.Fatal("claim after consent must pass the consent check")
	}
	if st.LucaRunner != nil {
		t.Fatalf("no poll yet, runner = %+v", st.LucaRunner)
	}
	if err := e.svc.TouchHelper(ctx, e.sc, ag); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.TouchHelper(ctx, e.sc, uuid.New()); err != nil {
		t.Fatal(err)
	}
	st, err = e.svc.GetSettings(ctx, e.sc)
	if err != nil || st.LucaRunner == nil || st.LucaRunner.AgentUUID != ag || !st.LucaRunner.Online || st.LucaRunner.LastSeenAt == nil {
		t.Fatalf("runner = %+v %v", st.LucaRunner, err)
	}
	st, err = e.svc.WithdrawConsent(ctx, e.sc)
	if err != nil || st.LucaConsent != nil {
		t.Fatalf("withdraw = %+v %v", st, err)
	}
	if _, err := e.svc.Claim(ctx, e.sc, uuid.New(), ag); !errors.Is(err, ErrConsentRequired) {
		t.Fatalf("claim after withdraw = %v", err)
	}
}

// While the live Luca map cannot read the account plan rows, "Luca'ya
// aktar" opens no cari task (the helper would see an empty plan and open
// every counterparty again): the run is the bulk export alone and carries
// a notice listing the invoices that need a new cari. A cari task opened
// earlier (before the cari step, approved by hand) still ends at claim without touching
// Luca.
func TestCariWithoutAccountList(t *testing.T) {
	e := setup(t)
	e.svc.accountsKnown = func() bool { return false }
	e.enable(t)
	ctx := context.Background()
	e.legacyCari(t, [3]string{"1111111111", "320", "Tedarikçi A"})
	if _, err := e.d.Pool.Exec(ctx, `
		INSERT INTO invoices (taxpayer_id, source_system, source_id, capture_method, invoice_number, direction, type,
		                      issue_date, period, currency, customer_tax_number, customer_name, payable_amount, tax_summary_source)
		VALUES ($1, 'manual_upload', 'ORN2026000000001', 'ubl_upload', 'ORN2026000000001', 'incoming', 'SATIS',
		        make_date(2026, 10, 5), '2026-10', 'TRY', '1111111111', 'ORNEK FIRMA', 100, 'items')`, e.taxpID); err != nil {
		t.Fatal(err)
	}
	run, err := e.svc.startExport(ctx, e.sc, ExportInput{EngagementUUIDs: []uuid.UUID{e.engID}, Period: "2026-10", Kinds: []string{FileBank}})
	if err != nil || len(run.Items) != 1 || run.Items[0].Kind != KindBulkExport {
		t.Fatalf("run %+v %v", run.Items, err)
	}
	n := run.CariNotice
	if n == nil || n.Message != msgCariNotice || len(n.Documents) != 1 || n.More {
		t.Fatalf("notice %+v", n)
	}
	if d := n.Documents[0]; d.DocumentNo != "ORN2026000000001" || d.Date != "2026-10-05" || d.Counterparty != "ORNEK FIRMA" || d.TaxpayerTitle == "" {
		t.Fatalf("document %+v", d)
	}
	// No cari task joined the run; the old cari task stays pending.
	page, err := e.svc.List(ctx, e.sc, Filter{Kind: KindCariSync, Limit: 50})
	if err != nil || len(page.Items) != 1 || page.Items[0].Approved || page.Items[0].RunUUID != nil {
		t.Fatalf("cari tasks %+v %v", page.Items, err)
	}
	ag := e.agent(t, "machine-m-noaccounts")
	if _, err := e.svc.Claim(ctx, e.sc, run.Items[0].UUID, ag); err != nil {
		t.Fatalf("bulk claim = %v", err)
	}
	// An old cari task approved by hand ends without touching Luca.
	old := page.Items[0]
	if _, err := e.svc.Approve(ctx, e.sc, old.UUID); err != nil {
		t.Fatal(err)
	}
	ag2 := e.agent(t, "machine-m-noaccounts-2")
	c, err := e.svc.Claim(ctx, e.sc, old.UUID, ag2)
	if err != nil || c.Status != StatusFailed || c.ErrorCode != "MAP_UNSUPPORTED" {
		t.Fatalf("claim old cari %+v %v", c, err)
	}
}

// The notice list stops at maxCariDocuments and says there is more.
func TestCariNoticeCap(t *testing.T) {
	n := &CariNotice{Message: msgCariNotice, Documents: []CariDocument{}}
	rows := make([]db.ListInvoicesNeedingCariRow, maxCariDocuments+1)
	n.add("ORNEK FIRMA", rows)
	if len(n.Documents) != maxCariDocuments || !n.More {
		t.Fatalf("cap: %d more=%v", len(n.Documents), n.More)
	}
}

// Cari açma aktarımın ilk adımıdır: hesap planı okunabiliyorsa ve fatura
// seçildiyse dönemin hafızada olmayan karşı tarafları aktarımın carileridir;
// ayrı cari görevi açılmaz. Adımı yürüten yardımcı henüz yok: faturalar
// dosyaya girmez (CARI_STEP_PENDING), diğer dosyalar gider.
func TestExportCariStep(t *testing.T) {
	e := setup(t)
	e.enable(t)
	ctx := context.Background()
	if _, err := e.d.Pool.Exec(ctx, `
		INSERT INTO invoices (taxpayer_id, source_system, source_id, capture_method, invoice_number, direction, type,
		                      issue_date, period, currency, customer_tax_number, customer_name, payable_amount, tax_summary_source)
		VALUES ($1, 'manual_upload', 'ORN2026000000002', 'ubl_upload', 'ORN2026000000002', 'incoming', 'SATIS',
		        make_date(2026, 10, 7), '2026-10', 'TRY', '1111111111', 'ORNEK FIRMA', 100, 'items')`, e.taxpID); err != nil {
		t.Fatal(err)
	}
	run, err := e.svc.startExport(ctx, e.sc, ExportInput{EngagementUUIDs: []uuid.UUID{e.engID}, Period: "2026-10", Kinds: []string{FileBank, FileIncoming}})
	if err != nil || len(run.Items) != 1 {
		t.Fatalf("run %+v %v", run.Items, err)
	}
	bulk := run.Items[0]
	if bulk.Kind != KindBulkExport || len(bulk.Counterparties) != 1 || bulk.Counterparties[0].TaxID != "1111111111" ||
		bulk.Counterparties[0].MainCode != "320" || bulk.Counterparties[0].Status != CariPending {
		t.Fatalf("cari step %+v", bulk)
	}
	if got, err := e.svc.List(ctx, e.sc, Filter{Kind: KindCariSync, Limit: 50}); err != nil || len(got.Items) != 0 {
		t.Fatalf("separate cari tasks %+v %v", got.Items, err)
	}
	ag := e.agent(t, "machine-m-caristep")
	b, err := e.svc.Claim(ctx, e.sc, bulk.UUID, ag)
	if err != nil || len(b.Files) != 1 || b.Files[0].Kind != FileBank {
		t.Fatalf("claim %+v %v", b, err)
	}
	held := false
	for _, r := range b.ServerReport.Skipped {
		held = held || (r.Kind == FileIncoming && r.Reason == ReasonCariStepPending)
	}
	if !held {
		t.Fatalf("invoices not held: %+v", b.ServerReport)
	}
	if b.DisplayStatus != DisplayPreparing {
		t.Fatalf("display %q", b.DisplayStatus)
	}
}
