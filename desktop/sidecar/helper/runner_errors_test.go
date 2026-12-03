package helper

// Yardımcının hata yolları: ofis görevi iptal edince durma, takılı görevde
// deneme sınırı, tarayıcı yok / kapatıldı, üstlenme hatalarının notları.

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

// quietRunner tarayıcı açmadan çalıştırıcı (sahte sunucuyla).
func quietRunner(t *testing.T, api *fakeAPI) *Runner {
	t.Helper()
	h := New(testMap(t, "http://127.0.0.1/"), Options{ProfileDir: t.TempDir()}, func(Event) {})
	st, err := LoadLocalState(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return NewRunner(h, TaskClient{T: api}, st, func() string { return "ajan-1" }, t.TempDir(), nil)
}

func TestClaimProblem(t *testing.T) {
	cases := []struct {
		status        int
		code          string
		note, lastErr string
		ok            bool
	}{
		{409, "AGENT_BUSY", msgAgentBusy, "", true},
		{409, "CONSENT_REQUIRED", msgConsentRevoked, "", true},
		{404, "AGENT_UNKNOWN", "", msgAgentUnknown, true},
		{409, "TASK_NOT_READY", "", "", false},
		{404, "NOT_FOUND", "", "", false},
		{500, "", "", "", false},
	}
	for _, c := range cases {
		note, lastErr, ok := claimProblem(c.status, c.code)
		if note != c.note || lastErr != c.lastErr || ok != c.ok {
			t.Fatalf("%d %s: %q %q %v", c.status, c.code, note, lastErr, ok)
		}
	}
}

func TestTaskGone(t *testing.T) {
	if !taskGone(fakeErr{409, "TASK_STATE"}) || !taskGone(fakeErr{404, "NOT_FOUND"}) || !taskGone(fakeErr{404, "AGENT_UNKNOWN"}) {
		t.Fatal("iptal edilen ya da kapanan görev durdurulmalı")
	}
	if taskGone(nil) || taskGone(fakeErr{503, "UNAVAILABLE"}) || taskGone(errors.New("ağ yok")) || taskGone(fakeErr{409, "HELPER_DISABLED"}) {
		t.Fatal("geçici hata görevi durdurmamalı")
	}
}

// Ofis görevi iptal ederse (ilerleme bildirimine 409 TASK_STATE) görev
// bağlamı iptal olur; geçici hatada görev sürer.
func TestHeartbeatStopsCancelledTask(t *testing.T) {
	api := &fakeAPI{progressErr: fakeErr{503, "UNAVAILABLE"}}
	r := quietRunner(t, api)
	r.Heartbeat = 20 * time.Millisecond
	r.setCurrent(&CurrentTask{TaskUUID: "t1", Message: "Mükellef 1/1"})
	ctx, end := r.beginTask(context.Background(), "ajan-1", "t1")
	defer end()

	time.Sleep(150 * time.Millisecond)
	if ctx.Err() != nil || r.taskWasStopped() {
		t.Fatal("sunucuya ulaşılamaması görevi durdurmamalı")
	}
	api.mu.Lock()
	beats := len(api.progress)
	api.progress = nil
	api.progressErr = fakeErr{409, "TASK_STATE"}
	api.mu.Unlock()
	if beats == 0 {
		t.Fatal("çalışan görevin durumu düzenli bildirilmeli")
	}
	select {
	case <-ctx.Done():
	case <-time.After(3 * time.Second):
		t.Fatal("iptal edilen görevin bağlamı kapanmalı")
	}
	if !r.cancelled(Task{UUID: "t1", Kind: KindBulkExport}) {
		t.Fatal("görev iptal edildi olarak görünmeli")
	}
	if ev := r.Status().Recent; len(ev) != 1 || ev[0].Outcome != OutcomeCancelled || ev[0].Reason != msgTaskCancelled {
		t.Fatalf("geçmiş = %+v", ev)
	}
	api.mu.Lock()
	defer api.mu.Unlock()
	if len(api.progress) == 0 || api.progress[0].AgentUUID != "ajan-1" || api.progress[0].Status != StatusRunning {
		t.Fatalf("bildirim = %+v", api.progress)
	}
}

// Bekleyen kullanıcı adımı varsa durum waiting_user bildirilir.
func TestHeartbeatReportsWaiting(t *testing.T) {
	api := &fakeAPI{}
	r := quietRunner(t, api)
	r.Heartbeat = 20 * time.Millisecond
	r.setCurrent(&CurrentTask{TaskUUID: "t1", Waiting: "upload_code", Message: "Yükle'ye basın"})
	_, end := r.beginTask(context.Background(), "ajan-1", "t1")
	deadline := time.Now().Add(3 * time.Second)
	for {
		api.mu.Lock()
		n := len(api.progress)
		var st string
		if n > 0 {
			st = api.progress[0].Status
		}
		api.mu.Unlock()
		if n > 0 {
			if st != StatusWaitingUser {
				t.Fatalf("durum = %s", st)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("bildirim gelmedi")
		}
		time.Sleep(10 * time.Millisecond)
	}
	end()
	if r.taskWasStopped() {
		t.Fatal("görev durmamalı")
	}
}

func TestEnableWithoutBrowser(t *testing.T) {
	old := findBrowser
	findBrowser = func() (string, error) { return "", ErrNoBrowser }
	t.Cleanup(func() { findBrowser = old })
	r := quietRunner(t, &fakeAPI{})

	if err := r.Enable(); !errors.Is(err, ErrNoBrowser) {
		t.Fatalf("Edge / Chrome yoksa hemen hata dönmeli: %v", err)
	}
	st := r.Status()
	if st.Enabled || st.LastError != msgNoBrowser {
		t.Fatalf("durum = %+v", st)
	}
	// Yoklama notları uyarıyı silmez.
	r.setNote("Bekleyen Luca görevi yok.", "")
	if st := r.Status(); st.LastError != msgNoBrowser {
		t.Fatalf("uyarı silinmemeli: %q", st.LastError)
	}
}

// Edge penceresi kapanınca yardımcı kapanmaz: yoklama sürer, "Edge
// kapandı" notu ve heartbeat'teki son sorun görünür; çalışan görev durur.
// Yardımcıyı kapatmak notu siler.
func TestBrowserClosedKeepsRunner(t *testing.T) {
	r := quietRunner(t, &fakeAPI{})
	r.Interval = time.Hour
	r.EnableBackground()
	t.Cleanup(r.Disable)
	tctx, done := r.beginTask(context.Background(), "ajan-1", "gorev-1")
	defer done()
	r.onHelperEvent(Event{Kind: "closed", Message: "Yardımcı tarayıcı kapandı."})
	st := r.Status()
	if !st.Enabled || st.Note != msgBrowserClosed {
		t.Fatalf("durum = %+v", st)
	}
	if tctx.Err() == nil {
		t.Fatal("çalışan görev durmalı")
	}
	hb := r.HeartbeatState()
	if !hb.Enabled || hb.BrowserOpen || hb.LastError != msgBrowserClosed {
		t.Fatalf("heartbeat = %+v", hb)
	}
	r.setNote("Bekleyen Luca görevi yok.", "")
	if st := r.Status(); st.Note != msgBrowserClosed {
		t.Fatalf("not kalmalı: %q", st.Note)
	}
	r.Disable()
	if st := r.Status(); st.Enabled || st.Note == msgBrowserClosed {
		t.Fatalf("yardımcı kapatılınca not kalkmalı: %+v", st)
	}
	if hb := r.HeartbeatState(); hb.Enabled || hb.LastError == msgBrowserClosed {
		t.Fatalf("heartbeat = %+v", hb)
	}
}

// Yardımcı kapalıyken pencere kapanması (ör. tanıtma penceresi) not
// bırakmaz.
func TestBrowserClosedWhileOffNoNote(t *testing.T) {
	r := quietRunner(t, &fakeAPI{})
	r.onHelperEvent(Event{Kind: "closed"})
	if st := r.Status(); st.Note == msgBrowserClosed {
		t.Fatalf("not olmamalı: %+v", st)
	}
}

// Yükle beklenirken pencere kapanırsa görev BROWSER_CLOSED olur
// (kullanıcı vazgeçti sanılmaz).
func TestErrCodeBrowserClosedBeforeNotUploaded(t *testing.T) {
	r := quietRunner(t, &fakeAPI{})
	code, msg := errCode(ErrNotUploaded, r.Helper)
	if code != CodeBrowser || !strings.Contains(msg, "kapandı") {
		t.Fatalf("%s %s", code, msg)
	}
}

// --- Sahte Luca ile ---------------------------------------------------------

func trialBalanceTask() []Task {
	end := "2026-10"
	return []Task{{
		UUID: "task-mizan", Kind: KindTrialBalanceExport, Status: StatusQueued, Approved: true,
		Taxpayer: Taxpayer{Title: "Zeytin Gıda Ltd. Şti.", TaxID: "1234567890"}, Period: &end,
	}}
}

// Ofis görevi iptal ettiyse yardımcı Luca'da rapor almaz, HAKAN'a dosya ve
// sonuç göndermez.
func TestRunnerCancelledTaskDoesNothing(t *testing.T) {
	fl := newFakeLuca(t)
	fl.current = "1234567890"
	events := make(chan Event, 64)
	h := newTestHelper(t, fl, events)
	ctx := testCtx(t)
	api := &fakeAPI{tasks: trialBalanceTask(), progressErr: fakeErr{409, "TASK_STATE"}}
	r, _ := newTestRunner(t, h, api, events)
	autoUser(ctx, t, h, events, nil)
	r.RunOnce(ctx)

	if p := api.postsTo("/task-mizan/result"); len(p) != 0 {
		t.Fatalf("iptal edilen göreve sonuç gönderilmemeli: %+v", p)
	}
	api.mu.Lock()
	reports := len(api.reports)
	api.mu.Unlock()
	fl.mu.Lock()
	calls := len(fl.excelCalls)
	fl.mu.Unlock()
	if reports != 0 || calls != 0 {
		t.Fatalf("iptal edilen görevde rapor alınmamalı: %d yükleme, %d Excel", reports, calls)
	}
	if ev := r.Status().Recent; len(ev) != 1 || ev[0].Outcome != OutcomeCancelled {
		t.Fatalf("geçmiş = %+v", ev)
	}
}

// Sunucu raporu kesin olarak reddederse görev failed sonucuyla kapanır.
func TestRunnerReportRejectedClosesTask(t *testing.T) {
	fl := newFakeLuca(t)
	fl.current = "1234567890"
	events := make(chan Event, 64)
	h := newTestHelper(t, fl, events)
	ctx := testCtx(t)
	api := &fakeAPI{tasks: trialBalanceTask(), reportErr: fakeErr{422, "VALIDATION_ERROR"}}
	r, _ := newTestRunner(t, h, api, events)
	autoUser(ctx, t, h, events, nil)
	r.RunOnce(ctx)

	var res TaskResult
	lastBody(t, api, "/task-mizan/result", &res)
	// Sunucunun teknik kodu kullanıcı metnine girmez (denetim O9).
	if res.Outcome != OutcomeFailed || res.ErrorCode != "REPORT_REJECTED" || strings.Contains(res.ErrorMessage, "VALIDATION_ERROR") ||
		!strings.Contains(res.ErrorMessage, "kabul etmedi") {
		t.Fatalf("sonuç = %+v", res)
	}
}

// Rapor sunucuya gönderilemezse görev üç denemeden sonra kapanır; yardımcı
// aynı görevde sonsuza dek takılmaz. Önceki iki deneme sayaca yazılı.
func TestRunnerReportRetryLimit(t *testing.T) {
	fl := newFakeLuca(t)
	fl.current = "1234567890"
	events := make(chan Event, 64)
	h := newTestHelper(t, fl, events)
	ctx := testCtx(t)
	api := &fakeAPI{tasks: trialBalanceTask(), reportErr: fakeErr{503, "UNAVAILABLE"}}
	r, _ := newTestRunner(t, h, api, events)
	for i := 1; i < maxTaskRetries; i++ {
		if n := r.noteRetry("task-mizan"); n != i {
			t.Fatalf("deneme sayısı = %d", n)
		}
	}
	autoUser(ctx, t, h, events, nil)
	r.RunOnce(ctx)
	var res TaskResult
	lastBody(t, api, "/task-mizan/result", &res)
	if res.Outcome != OutcomeFailed || res.ErrorCode != "REPORT_SEND_FAILED" {
		t.Fatalf("sonuç = %+v", res)
	}
	api.mu.Lock()
	reports := len(api.reports)
	api.mu.Unlock()
	if reports != 0 {
		t.Fatalf("yükleme reddedildi: %d", reports)
	}
	r.mu.Lock()
	left := len(r.retries)
	r.mu.Unlock()
	if left != 0 {
		t.Fatal("kapanan görevin deneme sayacı silinmeli")
	}
}

// İlk denemede görev üstlenilmiş kalır ve not yeniden deneneceğini söyler.
func TestRunnerReportFirstFailureRetries(t *testing.T) {
	fl := newFakeLuca(t)
	fl.current = "1234567890"
	events := make(chan Event, 64)
	h := newTestHelper(t, fl, events)
	ctx := testCtx(t)
	api := &fakeAPI{tasks: trialBalanceTask(), reportErr: fakeErr{503, "UNAVAILABLE"}}
	r, _ := newTestRunner(t, h, api, events)
	autoUser(ctx, t, h, events, nil)
	r.RunOnce(ctx)
	if p := api.postsTo("/task-mizan/result"); len(p) != 0 {
		t.Fatalf("ilk denemede görev kapanmamalı: %+v", p)
	}
	if st := r.Status(); !strings.Contains(st.LastError, "yeniden denenecek (1/3)") {
		t.Fatalf("not = %q", st.LastError)
	}
}
