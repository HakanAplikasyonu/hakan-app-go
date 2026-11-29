package helper

// "Görevi iptal et" (ekran tanıtma kartı): çalışan görev bu bilgisayardan
// iptal edilir; ofis iptaliyle aynı yol (görev bağlamı kapanır, tarayıcı
// açık kalır), sunucuya USER_CANCELLED ile başarısız bildirilir.

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestCancelCurrentTask(t *testing.T) {
	api := &fakeAPI{}
	r := quietRunner(t, api)
	if err := r.CancelCurrent(); !errors.Is(err, ErrNoTask) {
		t.Fatalf("görev yokken: %v", err)
	}

	task := Task{UUID: "t1", Kind: KindTrialBalanceExport}
	task.Taxpayer.Title = "Zeytin Gıda Ltd. Şti."
	r.setCurrent(&CurrentTask{TaskUUID: "t1", Kind: task.Kind, Title: TaskTitle(task.Kind), Taxpayer: task.Taxpayer.Title, Waiting: "login"})
	if c := r.Status().Current; c == nil || c.Title != "Luca'dan mizan çekme" {
		t.Fatalf("çalışan görevin adı = %+v", c)
	}
	// Görev bağlamı kurulmadan (beginTask öncesi) iptal edilecek bir şey yok.
	if err := r.CancelCurrent(); !errors.Is(err, ErrNoTask) {
		t.Fatalf("bağlamsız görev: %v", err)
	}
	ctx, end := r.beginTask(context.Background(), "ajan-1", "t1")
	defer end()
	if err := r.CancelCurrent(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("görev bağlamı kapanmalı")
	}
	if c := r.Status().Current; c == nil || c.Waiting != "" || c.Message == "" {
		t.Fatalf("iptal ediliyor durumu = %+v", c)
	}
	// Ofis iptali sayılmaz: sonuç sunucuya gider.
	if r.taskWasStopped() || r.cancelled(task) {
		t.Fatal("kullanıcı iptali ofis iptali gibi sessiz kalmamalı")
	}

	res := r.userStopResult(failure(context.Canceled, r.Helper))
	if res.Outcome != OutcomeFailed || res.ErrorCode != CodeCancelled || res.ErrorMessage != msgTaskUserCancelled {
		t.Fatalf("iptal sonucu = %+v", res)
	}
	// Biten ya da "kontrol gerekli" sonuç korunur.
	if got := r.userStopResult(TaskResult{Outcome: OutcomeNeedsCheck, ErrorCode: CodeUnread}); got.Outcome != OutcomeNeedsCheck || got.ErrorCode != CodeUnread {
		t.Fatalf("kontrol gerekli korunmalı: %+v", got)
	}
	if got := r.userStopResult(TaskResult{Outcome: OutcomeDone}); got.Outcome != OutcomeDone || got.ErrorCode != "" {
		t.Fatalf("biten görev korunmalı: %+v", got)
	}
	// İndirme sorunu gibi boş sonuç da iptal olur (yeniden denenmez).
	if got := r.userStopResult(TaskResult{}); got.ErrorCode != CodeCancelled {
		t.Fatalf("boş sonuç = %+v", got)
	}

	// Görev bağlamı kapalıyken de sonuç sunucuya gider.
	r.finish(ctx, "ajan-1", task, res)
	var body TaskResult
	lastBody(t, api, "/t1/result", &body)
	if body.AgentUUID != "ajan-1" || body.Outcome != OutcomeFailed || body.ErrorCode != CodeCancelled {
		t.Fatalf("sunucuya giden = %+v", body)
	}
	if ev := r.Status().Recent; len(ev) != 1 || ev[0].Outcome != OutcomeCancelled || ev[0].Reason != msgTaskUserCancelled {
		t.Fatalf("geçmiş = %+v", ev)
	}
	// Tarayıcıya dokunulmaz (kapatılmaz, yoklama kapanmaz).
	if r.Helper.State().Open || r.Status().Enabled {
		t.Fatal("iptal tarayıcıyı ya da yoklamayı değiştirmemeli")
	}

	// Yeni görev bağlamı iptal işaretini sıfırlar.
	_, end2 := r.beginTask(context.Background(), "ajan-1", "t2")
	defer end2()
	if r.userCancelled() {
		t.Fatal("yeni görevde iptal işareti kalmamalı")
	}
}

func TestTaskTitles(t *testing.T) {
	want := map[string]string{
		KindCariSync:           "Cari aktarımı",
		KindBulkExport:         "Luca'ya aktarım",
		KindTrialBalanceExport: "Luca'dan mizan çekme",
		KindPayrollExport:      "Luca'dan bordro çekme",
		"bilinmeyen":           "Luca görevi",
	}
	for kind, title := range want {
		if got := TaskTitle(kind); got != title {
			t.Fatalf("%s: %q", kind, got)
		}
		if codeLike.MatchString(TaskTitle(kind)) {
			t.Fatalf("%s: teknik ad", kind)
		}
	}
}
