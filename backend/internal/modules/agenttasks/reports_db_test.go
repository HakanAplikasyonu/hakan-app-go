package agenttasks

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/accountplan/repository"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/accountplan/usecase"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/agents/documents"
	notifmodel "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/notifications/model"
)

// Luca'dan mizan / bordro çekme (sözleşme 1.6). Uydurma mizan; gerçek
// mükellef verisi yok.
const fakeMizan = "Hesap Kodu;Hesap Adı;Borç;Alacak;Borç Bakiye;Alacak Bakiye\n" +
	"100;KASA;1.000,00;400,00;600,00;0,00\n" +
	"320;SATICILAR;0,00;500,00;0,00;500,00\n" +
	"600;YURT İÇİ SATIŞLAR;0,00;100,00;0,00;100,00\n"

type fakeNotifier struct {
	mu  sync.Mutex
	got []notifmodel.EnqueueInput
}

func (f *fakeNotifier) Enqueue(_ context.Context, in notifmodel.EnqueueInput) ([]notifmodel.Notification, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.got = append(f.got, in)
	return nil, nil
}

func (f *fakeNotifier) last(t *testing.T) notifmodel.EnqueueInput {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.got) == 0 {
		t.Fatal("no notification")
	}
	return f.got[len(f.got)-1]
}

// withReports wires the real agent document import (mizan through the
// account plan import; no payroll importer: payroll is refused).
func (e env) withReports(t *testing.T) *fakeNotifier {
	t.Helper()
	plan := usecase.New(repository.New(e.d.Pool, db.New(e.d.Pool)))
	docs := documents.New(e.d.Pool, database.QueriesFor(e.d.Pool), e.store, nil, nil, plan, nil, nil)
	n := &fakeNotifier{}
	e.svc.WithReports(docs, n, "https://ofis.example.test", nil)
	return n
}

// ready turns the helper on with consent and a runner computer.
func (e env) ready(t *testing.T) uuid.UUID {
	t.Helper()
	e.enable(t)
	ag := e.agent(t, "machine-m-rapor")
	if err := e.svc.TouchHelper(context.Background(), e.sc, ag); err != nil {
		t.Fatal(err)
	}
	return ag
}

// Görev yalnızca yardımcısı açık, izinli ve aktarıcı bilgisayarı olan ofiste
// açılır; aynı mükellef + tür + dönemin ikinci açık görevi açılmaz.
func TestReportTaskOpenRules(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	in := ReportInput{EngagementUUID: e.engID, Period: "2026-10"}
	if _, err := e.svc.StartReport(ctx, e.sc, KindTrialBalanceExport, in); !errors.Is(err, ErrDisabled) {
		t.Fatalf("helper off = %v", err)
	}
	if _, err := e.svc.PutSettings(ctx, e.sc, Settings{LucaEnabled: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.StartReport(ctx, e.sc, KindTrialBalanceExport, in); !errors.Is(err, ErrConsentRequired) {
		t.Fatalf("no consent = %v", err)
	}
	if _, err := e.svc.GiveConsent(ctx, e.sc, ConsentInput{TextVersion: "1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.StartReport(ctx, e.sc, KindTrialBalanceExport, in); !errors.Is(err, ErrNoRunner) {
		t.Fatalf("no runner computer = %v", err)
	}
	ag := e.agent(t, "machine-m-kural")
	if err := e.svc.TouchHelper(ctx, e.sc, ag); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []ReportInput{
		{EngagementUUID: e.engID, Period: "2026-13"},
		{EngagementUUID: e.engID, Period: time.Now().AddDate(0, 2, 0).Format("2006-01")},
		{EngagementUUID: e.engID, Period: "2026-10", PeriodStart: "2025-12"},
		{EngagementUUID: e.engID, Period: "2026-03", PeriodStart: "2026-05"},
		{Period: "2026-10"},
	} {
		if _, err := e.svc.StartReport(ctx, e.sc, KindTrialBalanceExport, bad); !errors.Is(err, ErrInvalid) {
			t.Fatalf("bad input %+v = %v", bad, err)
		}
	}
	if _, err := e.svc.StartReport(ctx, e.sc, KindBulkExport, in); !errors.Is(err, ErrInvalid) {
		t.Fatalf("not a report kind = %v", err)
	}
	tb, err := e.svc.StartReport(ctx, e.sc, KindTrialBalanceExport, in)
	if err != nil {
		t.Fatal(err)
	}
	if tb.Kind != KindTrialBalanceExport || tb.Status != StatusQueued || !tb.Approved || tb.Period == nil || *tb.Period != "2026-10" ||
		tb.PeriodStart == nil || *tb.PeriodStart != "2026-01" || tb.EngagementUUID != e.engID {
		t.Fatalf("task %+v", tb)
	}
	// Çift görev açılmaz (409 REPORT_OPEN).
	if _, err := e.svc.StartReport(ctx, e.sc, KindTrialBalanceExport, ReportInput{EngagementUUID: e.engID, Period: "2026-10", PeriodStart: "2026-01"}); !errors.Is(err, ErrReportOpen) {
		t.Fatalf("second open trial balance = %v", err)
	}
	// Başka başlangıç ayı ya da bordro ayrı görevdir.
	if _, err := e.svc.StartReport(ctx, e.sc, KindTrialBalanceExport, ReportInput{EngagementUUID: e.engID, Period: "2026-10", PeriodStart: "2026-10"}); err != nil {
		t.Fatalf("one-month trial balance = %v", err)
	}
	pay, err := e.svc.StartReport(ctx, e.sc, KindPayrollExport, ReportInput{EngagementUUID: e.engID, Period: "2026-10", PeriodStart: "2026-01"})
	if err != nil || pay.PeriodStart != nil {
		t.Fatalf("payroll %+v %v", pay, err)
	}
	if _, err := e.svc.StartReport(ctx, e.sc, KindPayrollExport, ReportInput{EngagementUUID: e.engID, Period: "2026-10"}); !errors.Is(err, ErrReportOpen) {
		t.Fatalf("second open payroll = %v", err)
	}
	// Atanmamış kullanıcı mükellefi göremez.
	other := Scope{OrganizationID: e.sc.OrganizationID, UserID: e.d.User(t)}
	if _, err := e.svc.StartReport(ctx, other, KindPayrollExport, ReportInput{EngagementUUID: e.engID, Period: "2026-09"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unassigned user = %v", err)
	}
	// İptal edilen görevin yerine yenisi açılır.
	if _, err := e.svc.Cancel(ctx, e.sc, pay.UUID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.StartReport(ctx, e.sc, KindPayrollExport, ReportInput{EngagementUUID: e.engID, Period: "2026-10"}); err != nil {
		t.Fatalf("after cancel = %v", err)
	}
	page, err := e.svc.List(ctx, e.sc, Filter{Kind: KindPayrollExport, EngagementUUID: &e.engID, OpenOnly: true, Limit: 10})
	if err != nil || len(page.Items) != 1 {
		t.Fatalf("open payroll tasks %+v %v", page.Items, err)
	}
}

// Yardımcının yüklediği mizan mevcut içe aktarmayla okunur, görev biter ve
// isteyen kullanıcıya bildirim gider.
func TestReportUploadImportsTrialBalance(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	ag := e.ready(t)
	n := e.withReports(t)
	task, err := e.svc.StartReport(ctx, e.sc, KindTrialBalanceExport, ReportInput{EngagementUUID: e.engID, Period: "2026-10"})
	if err != nil {
		t.Fatal(err)
	}
	up := ReportUpload{AgentUUID: ag, FileName: "mizan.csv", Data: []byte(fakeMizan)}
	// Üstlenilmeden dosya alınmaz.
	if _, err := e.svc.UploadReport(ctx, e.sc, task.UUID, up); !errors.Is(err, ErrState) {
		t.Fatalf("upload before claim = %v", err)
	}
	if _, err := e.svc.Claim(ctx, e.sc, task.UUID, ag); err != nil {
		t.Fatal(err)
	}
	// Başka bilgisayar dosya gönderemez.
	other := e.agent(t, "machine-m-baska")
	if _, err := e.svc.UploadReport(ctx, e.sc, task.UUID, ReportUpload{AgentUUID: other, FileName: "mizan.csv", Data: []byte(fakeMizan)}); !errors.Is(err, ErrState) {
		t.Fatalf("upload from another agent = %v", err)
	}
	if _, err := e.svc.UploadReport(ctx, e.sc, task.UUID, ReportUpload{AgentUUID: ag, FileName: "bos.csv"}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("empty file = %v", err)
	}
	// Rapor görevi "done" sonucuyla bitirilemez; dosyayla biter.
	if _, err := e.svc.Finish(ctx, e.sc, task.UUID, ResultInput{AgentUUID: ag, Outcome: StatusDone}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("finish done without file = %v", err)
	}
	done, err := e.svc.UploadReport(ctx, e.sc, task.UUID, up)
	if err != nil {
		t.Fatal(err)
	}
	if done.Status != StatusDone || done.ResultUUID == nil || done.ErrorCode != "" || done.FinishedAt == nil {
		t.Fatalf("done %+v", done)
	}
	var period string
	var accounts int
	if err := e.d.Pool.QueryRow(ctx, `SELECT COALESCE(period, ''), account_count FROM account_plan_imports WHERE uuid = $1 AND engagement_id = $2`,
		*done.ResultUUID, e.eng.ID).Scan(&period, &accounts); err != nil {
		t.Fatal(err)
	}
	if period != "2026-10" || accounts != 3 {
		t.Fatalf("imported trial balance period=%q accounts=%d", period, accounts)
	}
	var docStatus, folder string
	if err := e.d.Pool.QueryRow(ctx, `SELECT d.status, d.folder FROM agent_tasks x JOIN agent_documents d ON d.id = x.agent_document_id WHERE x.uuid = $1`,
		task.UUID).Scan(&docStatus, &folder); err != nil {
		t.Fatal(err)
	}
	if docStatus != documents.StatusImported || folder != documents.TaskFolder {
		t.Fatalf("agent document %s %s", docStatus, folder)
	}
	got := n.last(t)
	if got.UserID == nil || *got.UserID != e.sc.UserID || got.Payload["kind"] != NoticeReportReady ||
		got.ActionURL == nil || !strings.HasSuffix(*got.ActionURL, "/engagements/"+e.engID.String()+"/trial-balance") ||
		!strings.Contains(got.Body, "Ocak–Ekim 2026 mizanı") {
		t.Fatalf("notification %+v", got)
	}
	// Biten göreve ikinci dosya gelmez.
	if _, err := e.svc.UploadReport(ctx, e.sc, task.UUID, up); !errors.Is(err, ErrState) {
		t.Fatalf("second upload = %v", err)
	}
	// Aynı içerik yeni görevde yeniden okunmaz; ilk içe aktarma geçerli.
	again, err := e.svc.StartReport(ctx, e.sc, KindTrialBalanceExport, ReportInput{EngagementUUID: e.engID, Period: "2026-10"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Claim(ctx, e.sc, again.UUID, ag); err != nil {
		t.Fatal(err)
	}
	same, err := e.svc.UploadReport(ctx, e.sc, again.UUID, up)
	if err != nil || same.Status != StatusDone || same.ResultUUID == nil || *same.ResultUUID != *done.ResultUUID {
		t.Fatalf("same content %+v %v", same, err)
	}
}

// İçe aktarma dosyayı reddederse görev hata ile biter; yardımcının hatası
// da isteyene bildirilir.
func TestReportRefusedAndHelperFailure(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	ag := e.ready(t)
	n := e.withReports(t)

	// Tutarı olmayan dosya mizan sayılmaz (hesap planını ezmez).
	tb, err := e.svc.StartReport(ctx, e.sc, KindTrialBalanceExport, ReportInput{EngagementUUID: e.engID, Period: "2026-09"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Claim(ctx, e.sc, tb.UUID, ag); err != nil {
		t.Fatal(err)
	}
	refused, err := e.svc.UploadReport(ctx, e.sc, tb.UUID, ReportUpload{AgentUUID: ag, FileName: "plan.csv", Data: []byte("Hesap Kodu;Hesap Adı\n100;KASA\n")})
	if err != nil {
		t.Fatal(err)
	}
	if refused.Status != StatusFailed || refused.ErrorCode != CodeImportFailed || !strings.Contains(refused.ErrorMessage, "mizan") || refused.ResultUUID != nil {
		t.Fatalf("refused %+v", refused)
	}
	if got := n.last(t); got.Payload["kind"] != NoticeReportFailed || !strings.Contains(got.Title, "alınamadı") {
		t.Fatalf("refused notification %+v", got)
	}

	// Bordro içe aktarıcısı bu kurulumda yok: görev hata ile biter.
	pay, err := e.svc.StartReport(ctx, e.sc, KindPayrollExport, ReportInput{EngagementUUID: e.engID, Period: "2026-10"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Claim(ctx, e.sc, pay.UUID, ag); err != nil {
		t.Fatal(err)
	}
	pf, err := e.svc.UploadReport(ctx, e.sc, pay.UUID, ReportUpload{AgentUUID: ag, FileName: "bordro.xlsx", Data: []byte("PK\x03\x04 uydurma bordro")})
	if err != nil {
		t.Fatal(err)
	}
	if pf.Status != StatusFailed || pf.ErrorCode != CodeImportFailed || pf.ErrorMessage == "" {
		t.Fatalf("payroll %+v", pf)
	}

	// Yardımcı firmayı bulamazsa failed; isteyen nedenini okur.
	pay2, err := e.svc.StartReport(ctx, e.sc, KindPayrollExport, ReportInput{EngagementUUID: e.engID, Period: "2026-09"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Claim(ctx, e.sc, pay2.UUID, ag); err != nil {
		t.Fatal(err)
	}
	fin, err := e.svc.Finish(ctx, e.sc, pay2.UUID, ResultInput{AgentUUID: ag, Outcome: StatusFailed, ErrorCode: "FIRM_NOT_FOUND"})
	if err != nil || fin.Status != StatusFailed || fin.ErrorCode != "FIRM_NOT_FOUND" {
		t.Fatalf("helper failure %+v %v", fin, err)
	}
	got := n.last(t)
	if got.Payload["kind"] != NoticeReportFailed || !strings.Contains(got.Body, "Eylül 2026 bordrosu") || !strings.Contains(got.Body, "Luca'da bulunamadı") {
		t.Fatalf("helper failure notification %+v", got)
	}
}
