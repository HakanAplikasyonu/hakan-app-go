package helper

import (
	"sync"
	"testing"
	"time"

	"github.com/chromedp/cdproto/browser"
)

// stubWindow pencere durumu çağrılarını kaydeder (başsız testte pencere yok).
func stubWindow(t *testing.T) func() []browser.WindowState {
	t.Helper()
	var mu sync.Mutex
	var calls []browser.WindowState
	old := setWindowState
	setWindowState = func(_ *Helper, s browser.WindowState) error {
		mu.Lock()
		calls = append(calls, s)
		mu.Unlock()
		return nil
	}
	t.Cleanup(func() { setWindowState = old })
	return func() []browser.WindowState {
		mu.Lock()
		defer mu.Unlock()
		return append([]browser.WindowState{}, calls...)
	}
}

// Müşaviri gerektiren adımda pencere öne gelir; beklerken küçültülmez;
// bekleme bitince küçültülür.
func TestWindowShownOnWaitMinimizedAfter(t *testing.T) {
	calls := stubWindow(t)
	h := New(testMap(t, "http://127.0.0.1/"), Options{ProfileDir: t.TempDir()}, func(Event) {})

	h.setWaiting("login_otp", msgLoginOTP)
	deadline := time.Now().Add(2 * time.Second)
	for len(calls()) == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if got := calls(); len(got) != 1 || got[0] != browser.WindowStateNormal {
		t.Fatalf("kod ekranında pencere öne gelmeli: %v", got)
	}
	h.Minimize()
	if got := calls(); len(got) != 1 {
		t.Fatalf("müşavir beklenirken küçültülmemeli: %v", got)
	}
	h.setWaiting("", "Luca oturumu açık.")
	h.Minimize()
	if got := calls(); len(got) != 2 || got[1] != browser.WindowStateMinimized {
		t.Fatalf("giriş tamamlanınca küçültülmeli: %v", got)
	}
}

// "Luca girişi gerekiyor": yardımcı açıkken giriş beklemesi ya da görevde
// giriş / kod ekranı; yardımcı kapalıyken uyarı yok.
func TestLoginRequired(t *testing.T) {
	r := quietRunner(t, &fakeAPI{})
	r.Interval = time.Hour
	if r.Status().LoginRequired || r.HeartbeatState().LoginRequired {
		t.Fatal("başta giriş uyarısı olmamalı")
	}
	r.EnableBackground()
	t.Cleanup(r.Disable)
	r.setLoginWait(true)
	if !r.Status().LoginRequired || !r.HeartbeatState().LoginRequired {
		t.Fatal("giriş beklenirken uyarı olmalı")
	}
	r.setLoginWait(false)
	r.setCurrent(&CurrentTask{TaskUUID: "g1", Waiting: "login_otp"})
	if !r.Status().LoginRequired {
		t.Fatal("kod ekranında uyarı olmalı")
	}
	r.setCurrent(&CurrentTask{TaskUUID: "g1", Waiting: "upload"})
	if r.Status().LoginRequired {
		t.Fatal("başka beklemede giriş uyarısı olmamalı")
	}
	r.setCurrent(nil)
	r.setLoginWait(true)
	r.Disable()
	if r.Status().LoginRequired || r.HeartbeatState().LoginRequired {
		t.Fatal("yardımcı kapalıyken uyarı olmamalı")
	}
}
