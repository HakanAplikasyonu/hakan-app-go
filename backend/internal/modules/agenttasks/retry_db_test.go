package agenttasks

// Hata yönetimi (retry.go): "Tekrar dene" yalnız Luca'nın almadığı dosyaları
// yeniden gönderir; "Elle yap" sonrası görev ve belgeler bir daha gönderilmez.

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/journals"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rls"
)

// importedBefore records an earlier bulk export of the firm the office
// confirmed as imported, so the next upload is not the firm's first (the
// first always waits for the accountant's check, ReviewLucaFileResult).
func (e env) importedBefore(t *testing.T) {
	t.Helper()
	err := rls.System(context.Background(), e.d.Pool, "test: earlier luca import", func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO agent_tasks (organization_id, engagement_id, kind, run_uuid, period, status, resolution, finished_at)
			VALUES ($1, $2, 'luca_bulk_export', gen_random_uuid(), '2020-01', 'needs_check', 'imported', NOW())`, e.sc.OrganizationID, e.eng.ID)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func (e env) bankTask(t *testing.T, machine, period string) (Task, uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	run, err := e.svc.startExport(ctx, e.sc, ExportInput{EngagementUUIDs: []uuid.UUID{e.engID}, Period: period, Kinds: []string{FileBank}})
	if err != nil || len(run.Items) != 1 {
		t.Fatalf("run %+v %v", run, err)
	}
	ag := e.agent(t, machine)
	task, err := e.svc.Claim(ctx, e.sc, run.Items[0].UUID, ag)
	if err != nil || len(task.Files) != 1 {
		t.Fatalf("claim %+v %v", task, err)
	}
	return task, ag
}

// Firma doğrulanamadı → hiçbir dosya gitmedi; "Tekrar dene" aynı görevi
// yeniden sıraya koyar, ikinci turda dosya yüklenir. Biten görev bir daha
// denenmez.
func TestRetryResendsOnlyUntakenFiles(t *testing.T) {
	e := setup(t)
	e.enable(t)
	e.importedBefore(t)
	ctx := context.Background()
	task, ag := e.bankTask(t, "machine-r-1", "2026-10")
	fin, err := e.svc.Finish(ctx, e.sc, task.UUID, ResultInput{AgentUUID: ag, Outcome: StatusFailed, ErrorCode: "FIRM_MISMATCH",
		ErrorMessage: "Firma doğrulanamadı (Luca'da Vergi No 1111111111, HAKAN'da 1288331521); Luca'ya hiçbir şey yazılmadı."})
	if err != nil || fin.Status != StatusFailed {
		t.Fatalf("finish %+v %v", fin, err)
	}
	re, err := e.svc.Retry(ctx, e.sc, task.UUID)
	if err != nil || re.Status != StatusQueued || re.ErrorCode != "" || re.Agent != nil || re.Files[0].Status != FilePending {
		t.Fatalf("retry %+v %v", re, err)
	}
	if _, err := e.svc.Retry(ctx, e.sc, task.UUID); !errors.Is(err, ErrState) {
		t.Fatalf("retry of a queued task = %v", err)
	}
	if _, err := e.svc.Claim(ctx, e.sc, task.UUID, ag); err != nil {
		t.Fatalf("claim after retry = %v", err)
	}
	if _, err := e.svc.ReportFile(ctx, e.sc, task.UUID, task.Files[0].UUID, FileResultInput{AgentUUID: ag, Status: FileFailed, LucaMessage: "Hatalı satır", Entries: []EntryResult{{Row: 1, Status: "failed", Reason: "Hesap kodu bulunamadı"}}}); err != nil {
		t.Fatal(err)
	}
	if fin, err = e.svc.Finish(ctx, e.sc, task.UUID, ResultInput{AgentUUID: ag, Outcome: StatusDone}); err != nil || fin.Status != StatusPartial {
		t.Fatalf("finish 2 %+v %v", fin, err)
	}
	// Luca hiç almadı: dosya yeniden bekler.
	if re, err = e.svc.Retry(ctx, e.sc, task.UUID); err != nil || re.Files[0].Status != FilePending || re.Files[0].LucaMessage != "" {
		t.Fatalf("retry 2 %+v %v", re, err)
	}
	if _, err := e.svc.Claim(ctx, e.sc, task.UUID, ag); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.ReportFile(ctx, e.sc, task.UUID, task.Files[0].UUID, FileResultInput{AgentUUID: ag, Status: FileOK, LucaMessage: "1 fiş aktarıldı"}); err != nil {
		t.Fatal(err)
	}
	if fin, err = e.svc.Finish(ctx, e.sc, task.UUID, ResultInput{AgentUUID: ag, Outcome: StatusDone}); err != nil || fin.Status != StatusDone {
		t.Fatalf("finish 3 %+v %v", fin, err)
	}
	if _, err := e.svc.Retry(ctx, e.sc, task.UUID); !errors.Is(err, ErrState) {
		t.Fatalf("retry of a done task = %v", err)
	}
	if _, err := e.svc.ManualComplete(ctx, e.sc, task.UUID); !errors.Is(err, ErrState) {
		t.Fatalf("manual complete of a done task = %v", err)
	}
}

// Kısmi başarı: Luca dosyanın bir kısmını aldı (imported_count). Tekrar
// dene o dosyayı yeniden göndermez; elle tamamlanınca dosya "manual" olur,
// görev bir daha denenmez; dosya ofise yine indirilebilir.
func TestPartialFileIsNotResentAndManualComplete(t *testing.T) {
	e := setup(t)
	e.enable(t)
	e.importedBefore(t)
	ctx := context.Background()
	task, ag := e.bankTask(t, "machine-r-2", "2026-10")
	three := int32(3)
	if _, err := e.svc.ReportFile(ctx, e.sc, task.UUID, task.Files[0].UUID, FileResultInput{AgentUUID: ag, Status: FileOK, ImportedCount: &three}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("imported_count on an ok file = %v", err)
	}
	got, err := e.svc.ReportFile(ctx, e.sc, task.UUID, task.Files[0].UUID, FileResultInput{AgentUUID: ag, Status: FileFailed,
		LucaMessage: "3 satır aktarıldı, 1 satır reddedildi", Entries: []EntryResult{{Row: 4, Status: "failed", Reason: "Hesap kodu bulunamadı"}}, ImportedCount: &three})
	if err != nil || got.Files[0].ImportedCount == nil || *got.Files[0].ImportedCount != 3 {
		t.Fatalf("partial file %+v %v", got.Files, err)
	}
	if fin, err := e.svc.Finish(ctx, e.sc, task.UUID, ResultInput{AgentUUID: ag, Outcome: StatusDone}); err != nil || fin.Status != StatusPartial {
		t.Fatalf("finish %+v %v", fin, err)
	}
	if _, err := e.svc.Retry(ctx, e.sc, task.UUID); !errors.Is(err, ErrState) {
		t.Fatalf("retry with only a partly taken file = %v", err)
	}
	cur, err := e.svc.Get(ctx, e.sc, task.UUID)
	if err != nil || cur.Status != StatusPartial || cur.Files[0].Status != FileFailed || len(cur.Files[0].EntryResults) != 1 {
		t.Fatalf("after refused retry %+v %v", cur, err)
	}
	// Ajan biten görevin dosyasını indiremez; ofis "Elle yap" için indirir.
	if _, err := e.svc.File(ctx, e.sc, task.UUID, task.Files[0].UUID); !errors.Is(err, ErrState) {
		t.Fatalf("agent download of an ended task = %v", err)
	}
	if f, err := e.svc.OfficeFile(ctx, e.sc, task.UUID, task.Files[0].UUID); err != nil || f.Name != task.Files[0].Name {
		t.Fatalf("office download %+v %v", f, err)
	}
	if _, err := e.svc.OfficeFile(ctx, e.sc, task.UUID, uuid.New()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown file = %v", err)
	}
	done, err := e.svc.ManualComplete(ctx, e.sc, task.UUID)
	if err != nil || done.Resolution == nil || *done.Resolution != "manual" || done.ManualCompletedAt == nil || done.Files[0].Status != FileManual {
		t.Fatalf("manual complete %+v %v", done, err)
	}
	if _, err := e.svc.ManualComplete(ctx, e.sc, task.UUID); !errors.Is(err, ErrState) {
		t.Fatalf("second manual complete = %v", err)
	}
	if _, err := e.svc.Retry(ctx, e.sc, task.UUID); !errors.Is(err, ErrState) {
		t.Fatalf("retry after manual complete = %v", err)
	}
}

// Fiş dosyası: Luca reddedince aktarım "hata verdi" olur, tekrar dene onu
// yeniden açar; elle tamamlanınca aktarım "aktarıldı" olur ve aynı fişler
// hiçbir yoldan ikinci kez gönderilmez.
func TestManualCompleteClosesJournalTransfer(t *testing.T) {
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
	ag := e.agent(t, "machine-r-3")
	task, err := e.svc.Claim(ctx, e.sc, run.Items[0].UUID, ag)
	if err != nil || len(task.Files) == 0 {
		t.Fatalf("claim %+v %v", task, err)
	}
	for _, f := range task.Files {
		if _, err := e.svc.ReportFile(ctx, e.sc, task.UUID, f.UUID, FileResultInput{AgentUUID: ag, Status: FileFailed, LucaMessage: "Reddedildi", Entries: []EntryResult{{Row: 1, Status: "failed", Reason: "Hesap kodu bulunamadı"}}}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := e.svc.Finish(ctx, e.sc, task.UUID, ResultInput{AgentUUID: ag, Outcome: StatusDone}); err != nil {
		t.Fatal(err)
	}
	transfer := func() journals.Transfer {
		t.Helper()
		page, err := js.ListTransfers(ctx, e.eng, journals.TransferFilter{Limit: 10})
		if err != nil || len(page.Items) != 1 {
			t.Fatalf("transfers %+v %v", page.Items, err)
		}
		return page.Items[0]
	}
	if tr := transfer(); tr.Status != journals.TransferFailed {
		t.Fatalf("transfer after rejection = %s", tr.Status)
	}
	if _, err := e.svc.Retry(ctx, e.sc, task.UUID); err != nil {
		t.Fatal(err)
	}
	if tr := transfer(); tr.Status != journals.TransferClaimed {
		t.Fatalf("transfer after retry = %s", tr.Status)
	}
	if _, err := e.svc.Claim(ctx, e.sc, task.UUID, ag); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Finish(ctx, e.sc, task.UUID, ResultInput{AgentUUID: ag, Outcome: StatusFailed, ErrorCode: "SCREEN_CHANGED", ErrorMessage: "Luca ekranı değişmiş"}); err != nil {
		t.Fatal(err)
	}
	done, err := e.svc.ManualComplete(ctx, e.sc, task.UUID)
	if err != nil || done.ManualCompletedAt == nil {
		t.Fatalf("manual complete %+v %v", done, err)
	}
	if tr := transfer(); tr.Status != journals.TransferImported {
		t.Fatalf("transfer after manual complete = %s", tr.Status)
	}
	if _, err := js.RequestTransfer(ctx, e.eng, e.actor, batch.UUID, journals.MethodManual); !errors.Is(err, journals.ErrTransferExists) {
		t.Fatalf("request after manual complete = %v", err)
	}
}

// The firm's first Luca upload waits for the accountant's own check even
// when the helper read "ok": the file is unknown, the task needs_check and
// it is never sent again by itself. After the office confirms it as
// imported, a "failed" the helper only guessed from a failure word (no
// error row) is still not trusted: it is not resent (a duplicate in Luca).
func TestFirstLucaImportNeedsReview(t *testing.T) {
	e := setup(t)
	e.enable(t)
	ctx := context.Background()
	task, ag := e.bankTask(t, "machine-r-first", "2026-10")
	got, err := e.svc.ReportFile(ctx, e.sc, task.UUID, task.Files[0].UUID, FileResultInput{AgentUUID: ag, Status: FileOK, LucaMessage: "1 fiş aktarıldı"})
	if err != nil || got.Files[0].Status != FileUnknown || !strings.Contains(got.Files[0].LucaMessage, "ilk Luca aktarımı") || !strings.Contains(got.Files[0].LucaMessage, "1 fiş aktarıldı") {
		t.Fatalf("first upload %+v %v", got.Files, err)
	}
	fin, err := e.svc.Finish(ctx, e.sc, task.UUID, ResultInput{AgentUUID: ag, Outcome: StatusDone})
	if err != nil || fin.Status != StatusNeedsCheck {
		t.Fatalf("finish %+v %v", fin, err)
	}
	if _, err := e.svc.Retry(ctx, e.sc, task.UUID); !errors.Is(err, ErrState) {
		t.Fatalf("retry of a first upload under review = %v", err)
	}
	yes := true
	if _, err := e.svc.Resolve(ctx, e.sc, task.UUID, ResolveInput{Imported: &yes}); err != nil {
		t.Fatal(err)
	}
	var before bool
	err = rls.System(ctx, e.d.Pool, "test: imported before", func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM agent_tasks WHERE engagement_id = $1 AND resolution = 'imported')`, e.eng.ID).Scan(&before)
	})
	if err != nil || !before {
		t.Fatalf("resolution imported not stored: %v %v", before, err)
	}
}

func TestReviewLucaFileResult(t *testing.T) {
	cases := []struct {
		name                     string
		status, message          string
		entries                  int
		imported, before         bool
		wantStatus, wantContains string
	}{
		{"ok read, imported before", FileOK, "2 fiş aktarıldı", 0, false, true, FileOK, "2 fiş"},
		{"ok without text", FileOK, "  ", 0, false, true, FileUnknown, "anlaşılamadı"},
		{"failed with error rows", FileFailed, "hata", 1, false, true, FileFailed, "hata"},
		{"failed with imported count", FileFailed, "hata", 0, true, true, FileFailed, "hata"},
		{"failed from a word only", FileFailed, "hata", 0, false, true, FileUnknown, "anlaşılamadı"},
		{"first upload ok", FileOK, "2 fiş aktarıldı", 0, false, false, FileUnknown, "ilk Luca aktarımı"},
		{"first upload failed", FileFailed, "hata", 1, false, false, FileUnknown, "ilk Luca aktarımı"},
		{"unknown stays", FileUnknown, "", 0, false, false, FileUnknown, ""},
	}
	for _, c := range cases {
		st, msg := ReviewLucaFileResult(c.status, c.message, c.entries, c.imported, c.before)
		if st != c.wantStatus || !strings.Contains(msg, c.wantContains) {
			t.Errorf("%s: %s %q", c.name, st, msg)
		}
	}
}

// Luca otomatik aktarımı henüz açık değil: bekleyen (üstlenilmemiş) aktarımın
// dosyaları ofis için hazırlanır, elle yüklenince görev "done/manual" kapanır.
// Fiş aktarımı "aktarıldı" olur, aynı fişler ikinci kez gönderilmez, yardımcı
// kapanmış görevi üstlenemez.
func TestManualCompleteQueuedExport(t *testing.T) {
	e := setup(t)
	e.enable(t)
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
	if err != nil || len(run.Items) != 1 {
		t.Fatalf("run %+v %v", run, err)
	}
	id := run.Items[0].UUID
	// Dosyalar hazırlanmadan (indirilmeden) elle kapatılamaz.
	if _, err := e.svc.ManualComplete(ctx, e.sc, id); !errors.Is(err, ErrState) {
		t.Fatalf("manual complete before files = %v", err)
	}
	prep, err := e.svc.PrepareManual(ctx, e.sc, id)
	if err != nil || prep.Status != StatusQueued || len(prep.Files) == 0 {
		t.Fatalf("prepare %+v %v", prep, err)
	}
	again, err := e.svc.PrepareManual(ctx, e.sc, id)
	if err != nil || len(again.Files) != len(prep.Files) || again.Files[0].UUID != prep.Files[0].UUID {
		t.Fatalf("second prepare builds again: %+v %v", again, err)
	}
	if f, err := e.svc.OfficeFile(ctx, e.sc, id, prep.Files[0].UUID); err != nil || f.Name != prep.Files[0].Name {
		t.Fatalf("office download %+v %v", f, err)
	}
	done, err := e.svc.ManualComplete(ctx, e.sc, id)
	if err != nil || done.Status != StatusDone || done.Resolution == nil || *done.Resolution != "manual" ||
		done.ManualCompletedAt == nil || done.Files[0].Status != FileManual {
		t.Fatalf("manual complete of a queued export %+v %v", done, err)
	}
	page, err := js.ListTransfers(ctx, e.eng, journals.TransferFilter{Limit: 10})
	if err != nil || len(page.Items) != 1 || page.Items[0].Status != journals.TransferImported {
		t.Fatalf("transfer after manual complete %+v %v", page.Items, err)
	}
	// Yarış: yardımcı elle kapanan görevi üstlenemez.
	ag := e.agent(t, "machine-q-1")
	if _, err := e.svc.Claim(ctx, e.sc, id, ag); !errors.Is(err, ErrState) {
		t.Fatalf("claim of a manually closed task = %v", err)
	}
	if _, err := e.svc.ManualComplete(ctx, e.sc, id); !errors.Is(err, ErrState) {
		t.Fatalf("second manual complete = %v", err)
	}
	// Aynı fişler hiçbir yoldan yeniden kuyruğa girmez.
	if _, err := js.RequestTransfer(ctx, e.eng, e.actor, batch.UUID, journals.MethodManual); !errors.Is(err, journals.ErrTransferExists) {
		t.Fatalf("request after manual complete = %v", err)
	}
	if run2, err := e.svc.startExport(ctx, e.sc, ExportInput{EngagementUUIDs: []uuid.UUID{e.engID}, Period: "2026-10", Kinds: []string{FileJournals}}); err == nil {
		if len(run2.Items) != 1 {
			t.Fatalf("run 2 %+v", run2)
		}
		got, err := e.svc.Claim(ctx, e.sc, run2.Items[0].UUID, ag)
		if err != nil || got.Status != StatusDone || len(got.Files) != 0 {
			t.Fatalf("the same documents went again: %+v %v", got, err)
		}
	}
}

// Ofis dosyaları hazırladıktan sonra yardımcı üstlenirse aynı dosyalarla
// çalışır (ikinci kez kurulmaz); yardımcının üzerindeki görev elle
// kapatılamaz (TASK_RUNNING).
func TestManualRefusedWhileHelperHoldsTask(t *testing.T) {
	e := setup(t)
	e.enable(t)
	ctx := context.Background()
	run, err := e.svc.startExport(ctx, e.sc, ExportInput{EngagementUUIDs: []uuid.UUID{e.engID}, Period: "2026-09", Kinds: []string{FileBank}})
	if err != nil || len(run.Items) != 1 {
		t.Fatalf("run %+v %v", run, err)
	}
	id := run.Items[0].UUID
	prep, err := e.svc.PrepareManual(ctx, e.sc, id)
	if err != nil || len(prep.Files) != 1 {
		t.Fatalf("prepare %+v %v", prep, err)
	}
	ag := e.agent(t, "machine-q-2")
	task, err := e.svc.Claim(ctx, e.sc, id, ag)
	if err != nil || task.Status != StatusClaimed || len(task.Files) != 1 || task.Files[0].UUID != prep.Files[0].UUID {
		t.Fatalf("claim after prepare %+v %v", task, err)
	}
	if _, err := e.svc.ManualComplete(ctx, e.sc, id); !errors.Is(err, ErrTaskRunning) {
		t.Fatalf("manual complete while the helper holds the task = %v", err)
	}
	if _, err := e.svc.PrepareManual(ctx, e.sc, id); !errors.Is(err, ErrTaskRunning) {
		t.Fatalf("prepare while the helper holds the task = %v", err)
	}
}
