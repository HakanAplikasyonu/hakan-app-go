package agent

// Denetim (masaüstü güvenilirlik) testleri:
// K1 eşzamanlı yenileme oturumu kapatmaz; K2 ağsız açılışta ajan başlar ve
// ağ gelince toparlanır; Y3 geçici yükleme hatasında dosya başına bekleme.

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestConcurrentRefreshIsSingleFlight(t *testing.T) {
	rt, api, srv, events := setup(t)
	ctx := context.Background()
	if _, err := rt.Login(ctx, srv.URL, "a@b.c", "dogru", ""); err != nil {
		t.Fatal(err)
	}
	for round, expire := range []func(){
		// Süresi doldu (istemci biliyor).
		func() {
			rt.Client.mu.Lock()
			rt.Client.expiry = time.Now().Add(-time.Second)
			rt.Client.mu.Unlock()
		},
		// Sunucu erişim belirtecini reddediyor (401).
		func() {
			api.mu.Lock()
			api.access = "eskimis"
			api.mu.Unlock()
		},
	} {
		api.mu.Lock()
		api.refreshes = 0
		api.mu.Unlock()
		expire()
		var wg sync.WaitGroup
		errs := make(chan error, 20)
		for range 20 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if _, err := rt.Client.Organizations(ctx); err != nil {
					errs <- err
				}
			}()
		}
		wg.Wait()
		close(errs)
		for err := range errs {
			t.Fatalf("tur %d: eşzamanlı istek hata aldı: %v", round, err)
		}
		api.mu.Lock()
		n := api.refreshes
		api.mu.Unlock()
		if n != 1 {
			t.Fatalf("tur %d: yenileme sayısı %d, 1 olmalı", round, n)
		}
		if !rt.Client.SignedIn() {
			t.Fatalf("tur %d: oturum kapanmamalı", round)
		}
	}
	for _, e := range *events {
		if strings.HasPrefix(e, "auth.signed_out") {
			t.Fatalf("oturum kapandı olayı: %v", *events)
		}
	}
}

func TestResumeOfflineStartsAndRecovers(t *testing.T) {
	api := &fakeAPI{reject: map[string]int{}}
	h := api.handler()
	var down atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if down.Load() {
			fail(w, http.StatusServiceUnavailable, "UNAVAILABLE")
			return
		}
		h.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	dir := t.TempDir()
	ctx := context.Background()

	rt, err := NewRuntime(dir, "0.1.0", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rt.Login(ctx, srv.URL, "a@b.c", "dogru", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := rt.UseOrganization(ctx, "atlas-ymm", "Ofis PC"); err != nil {
		t.Fatal(err)
	}
	rt.Stop()
	api.mu.Lock()
	rtok := api.refresh
	api.mu.Unlock()

	// Sunucu geçici hata veriyor: ajan yine başlar, bağlantı sorunu görünür.
	down.Store(true)
	rt2, err := NewRuntime(dir, "0.1.0", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(rt2.Stop)
	if err := rt2.Resume(ctx, rtok); err != nil {
		t.Fatalf("ağsız sürdürme hata vermemeli: %v", err)
	}
	if st := rt2.Status(); !st.Running || !st.SignedIn || st.BeatError == "" {
		t.Fatalf("ağsız açılış: %+v", st)
	}
	// Ağ geldi: heartbeat toparlanır.
	down.Store(false)
	rt2.Beat(ctx)
	if st := rt2.Status(); st.BeatError != "" || st.LastBeat == nil {
		t.Fatalf("toparlanma: %+v", st)
	}

	// Sunucuya hiç ulaşılamıyor (ağ hatası): ajan yine başlar.
	gone := httptest.NewServer(http.NotFoundHandler())
	goneURL := gone.URL
	gone.Close()
	rt3, err := NewRuntime(dir, "0.1.0", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(rt3.Stop)
	rt3.Client.SetBase(goneURL)
	if err := rt3.Resume(ctx, "herhangi"); err != nil {
		t.Fatalf("ulaşılamayan sunucu: %v", err)
	}
	if !rt3.Status().Running {
		t.Fatal("ulaşılamayan sunucuda ajan başlamalı")
	}

	// Kesin oturum reddi başlatmaz.
	rt4, err := NewRuntime(dir, "0.1.0", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(rt4.Stop)
	if err := rt4.Resume(ctx, "gecersiz"); err == nil {
		t.Fatal("geçersiz belirteç kabul edilmemeli")
	}
	if rt4.Status().Running {
		t.Fatal("reddedilen oturumda ajan başlamamalı")
	}

	// Ofis seçilmemiş bilgisayar ağsız açılışta başlamaz (önce ofis seçilmeli).
	rt5, err := NewRuntime(t.TempDir(), "0.1.0", nil)
	if err != nil {
		t.Fatal(err)
	}
	rt5.Client.SetBase(goneURL)
	if err := rt5.Resume(ctx, "herhangi"); err == nil || rt5.Status().Running {
		t.Fatalf("kayıtsız bilgisayar: %v %+v", err, rt5.Status())
	}
}

func TestRetryDelay(t *testing.T) {
	want := []time.Duration{30 * time.Second, time.Minute, 2 * time.Minute, 4 * time.Minute, 8 * time.Minute, 16 * time.Minute, 30 * time.Minute, 30 * time.Minute}
	for i, w := range want {
		if got := retryDelay(i + 1); got != w {
			t.Fatalf("retryDelay(%d) = %v, %v olmalı", i+1, got, w)
		}
	}
	if requestTimeout(0) != 2*time.Minute {
		t.Fatalf("küçük istek süresi: %v", requestTimeout(0))
	}
	if d := requestTimeout(MaxFileBytes); d < 30*time.Minute {
		t.Fatalf("200 MB yükleme süresi çok kısa: %v", d)
	}
}

func TestWatcherBacksOffOnTransientFailure(t *testing.T) {
	rt, _, srv, events := setup(t)
	ctx := context.Background()
	if _, err := rt.Login(ctx, srv.URL, "a@b.c", "dogru", ""); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if _, err := rt.AddWatch(dir, "eng-1", "", ""); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "fatura.xml")
	if err := os.WriteFile(p, []byte("<Invoice>9</Invoice>"), 0o600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Minute)
	if err := os.Chtimes(p, old, old); err != nil {
		t.Fatal(err)
	}
	srv.Close() // ağ yok

	failed := func() int {
		n := 0
		for _, e := range *events {
			if strings.HasPrefix(e, "upload ") && strings.Contains(e, `"outcome":"failed"`) {
				n++
			}
		}
		return n
	}
	now := time.Now()
	at := func(d time.Duration) { rt.Watcher.Scan(ctx, now.Add(d)) }
	at(0)
	at(15 * time.Second)
	if failed() != 1 {
		t.Fatalf("ilk deneme: %d", failed())
	}
	// 30 sn beklemede: her 15 sn'de yeniden denenmez.
	for _, d := range []time.Duration{30, 40, 44} {
		at(d * time.Second)
	}
	if failed() != 1 {
		t.Fatalf("bekleme sırasında denendi: %d", failed())
	}
	// Bekleme bitti: yerleşme taraması + deneme; sonraki bekleme 1 dk.
	at(46 * time.Second)
	at(61 * time.Second)
	if failed() != 2 {
		t.Fatalf("beklemeden sonra denenmedi: %d", failed())
	}
	last := (*events)[len(*events)-1]
	if !strings.Contains(last, "1 dk sonra yeniden denenecek") {
		t.Fatalf("bekleme iletisi: %s", last)
	}
	for _, d := range []time.Duration{76, 91, 106, 120} {
		at(d * time.Second)
	}
	if failed() != 2 {
		t.Fatalf("1 dk beklemede denendi: %d", failed())
	}
}
