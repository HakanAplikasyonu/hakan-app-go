package helper

// Oğuz, beta.8: "Luca ekranlarını tanıt" açıkken "Bu ekranı kaydet"
// "Luca yardımcısı şu an bir görev yürütüyor" diyordu. Harita yer tutucuyken
// görev alınmıyordu; kilidi keşfin kendi kayıtlı giriş denemesi
// (DiscoveryLogin) tutuyordu. Ayrıca firma seçildikten sonra menüden başka
// ekrana geçilse de kayıt firma penceresini okuyordu: içerik aynı adreste
// çerçevede değişiyor, firma penceresi "en yeni" kalıyordu.

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func lockTestHelper(t *testing.T) *Helper {
	t.Helper()
	m, err := DefaultLucaMap()
	if err != nil {
		t.Fatal(err)
	}
	return New(m, Options{}, nil)
}

// Keşifteki kayıtlı giriş denemesi kilidi tutarken Kaydet onu durdurur ve
// beklemez: ErrBusy gelmez (tarayıcı yok, ErrNotOpen gelir).
func TestCaptureStopsDiscoveryLoginLock(t *testing.T) {
	h := lockTestHelper(t)
	held, released := make(chan struct{}), make(chan struct{})
	go func() {
		ctx, cancel := context.WithCancel(context.Background())
		h.mu.Lock()
		h.discLoginCancel = cancel
		h.mu.Unlock()
		h.ops.Lock()
		close(held)
		<-ctx.Done()
		h.ops.Unlock()
		close(released)
	}()
	<-held
	start := time.Now()
	_, err := h.CaptureScreen(context.Background(), SiteLuca, "home")
	if errors.Is(err, ErrBusy) || !errors.Is(err, ErrNotOpen) {
		t.Fatalf("kayıt giriş denemesini durdurup sürmeli: %v", err)
	}
	if time.Since(start) > 2*time.Second {
		t.Fatalf("kayıt giriş denemesini beklememeli: %v", time.Since(start))
	}
	<-released
}

// Gerçek bir görev kilidi tutuyorsa görev iptal edilmez, ErrBusy döner ve
// görev bitince kayıt yeniden çalışır.
func TestCaptureBusyWithTaskThenFree(t *testing.T) {
	h := lockTestHelper(t)
	old := captureWait
	captureWait = 100 * time.Millisecond
	t.Cleanup(func() { captureWait = old })
	h.ops.Lock()
	if _, err := h.CaptureScreen(context.Background(), SiteLuca, "home"); !errors.Is(err, ErrBusy) {
		t.Fatalf("görev sürerken ErrBusy beklenir: %v", err)
	}
	h.ops.Unlock()
	if _, err := h.CaptureScreen(context.Background(), SiteLuca, "home"); errors.Is(err, ErrBusy) {
		t.Fatalf("görev bitince kilit serbest olmalı: %v", err)
	}
}

// DiscoveryLogin hata yolunda da kilidi ve iptal işlevini bırakır.
func TestDiscoveryLoginReleasesLockOnError(t *testing.T) {
	h := lockTestHelper(t)
	if !h.CurrentMap().Session.Login.auto() {
		t.Skip("varsayılan haritada giriş formu tanımlı değil")
	}
	if err := h.SetCredentials(Credentials{User: "deneme", Password: "deneme-sifre"}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.DiscoveryLogin(context.Background()); !errors.Is(err, ErrNotOpen) {
		t.Fatalf("tarayıcı yokken ErrNotOpen beklenir: %v", err)
	}
	if !h.ops.TryLock() {
		t.Fatal("hata yolunda kilit bırakılmalı")
	}
	h.ops.Unlock()
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.discLoginCancel != nil {
		t.Fatal("iptal işlevi temizlenmeli")
	}
}

// Ekran tanıtma açıkken çalıştırıcı görev almaz; kapanınca yine alır.
func TestRunnerDiscoveryPausesTasks(t *testing.T) {
	m, err := DefaultLucaMap()
	if err != nil {
		t.Fatal(err)
	}
	m.Placeholder = false // yalnızca keşif duraklatmasını denetle
	api := &fakeAPI{tasks: []Task{{UUID: "t1", Kind: KindPartySync, Status: StatusQueued, Approved: true}}}
	st, _ := LoadLocalState(t.TempDir())
	r := NewRunner(New(m, Options{ExecPath: "/olmayan/tarayici"}, nil), TaskClient{T: api}, st, func() string { return "ajan" }, t.TempDir(), nil)
	r.mu.Lock()
	r.disc = &discovery{active: true, site: SiteLuca, screens: map[string]Screen{}}
	r.mu.Unlock()
	r.RunOnce(context.Background())
	if len(api.openPaths) != 0 || len(api.posts) != 0 {
		t.Fatalf("tanıtma açıkken sunucudan görev istenmemeli: %v %v", api.openPaths, api.posts)
	}
	if !strings.Contains(r.Status().Note, "görevler duraklatıldı") {
		t.Fatalf("not: %q", r.Status().Note)
	}
}

// Yer tutucu haritada hiçbir Luca görev türü (cari, toplu aktarım, mizan,
// bordro) üstlenilmez.
func TestRunnerPlaceholderMapClaimsNoKind(t *testing.T) {
	m, err := DefaultLucaMap()
	if err != nil {
		t.Fatal(err)
	}
	if !m.Placeholder {
		t.Skip("varsayılan harita artık yer tutucu değil")
	}
	var tasks []Task
	for _, k := range []string{KindPartySync, KindBulkExport, KindTrialBalanceExport, KindPayrollExport} {
		tasks = append(tasks, Task{UUID: k, Kind: k, Status: StatusQueued, Approved: true})
	}
	api := &fakeAPI{tasks: tasks}
	st, _ := LoadLocalState(t.TempDir())
	r := NewRunner(New(m, Options{ExecPath: "/olmayan/tarayici"}, nil), TaskClient{T: api}, st, func() string { return "ajan" }, t.TempDir(), nil)
	r.RunOnce(context.Background())
	// Yoklanır (panel aktarıcıyı görsün) ama hiçbir görev üstlenilmez.
	if len(api.posts) != 0 {
		t.Fatalf("yer tutucu haritayla görev üstlenilmemeli: %v", api.posts)
	}
	for _, tk := range api.tasks {
		if tk.Status != StatusQueued {
			t.Fatalf("görev üstlenildi: %+v", tk)
		}
	}
}

// Seçim: görünmediği bilinen sayfa seçilmez; adresi değişmeden içeriği
// değişen (ya da öne geçen) eski pencere, daha yeni pencerenin önüne geçer.
func TestPickCapturePageVisibleAndChanged(t *testing.T) {
	h := &Helper{}
	h.notePage("paket", "https://web.luca.com.tr/Luca/main.do", "LUCA", "")
	h.notePage("firma", "https://web.luca.com.tr/Luca/firma.do", "Firma Seçimi", "paket")
	if id, _, _ := pickCapturePage(h.pageList(), lucaHosts); id != "firma" {
		t.Fatalf("yeni pencere: %q", id)
	}
	// İlk yoklama sırayı değiştirmez.
	h.noteProbe("paket", probeResult{Sig: "a", Visible: true})
	h.noteProbe("firma", probeResult{Sig: "b", Visible: true, Focused: true})
	if id, _, _ := pickCapturePage(h.pageList(), lucaHosts); id != "firma" {
		t.Fatalf("ilk yoklama: %q", id)
	}
	// Kullanıcı paket penceresinde menüden Hesap planı'nı açtı (çerçeve).
	h.noteProbe("paket", probeResult{Sig: "a2", Visible: true, Focused: true})
	h.noteProbe("firma", probeResult{Sig: "b", Visible: true})
	if id, _, _ := pickCapturePage(h.pageList(), lucaHosts); id != "paket" {
		t.Fatalf("içeriği değişen pencere seçilmeli: %q", id)
	}
	// Paket penceresi arka sekmeye düştü: görünen firma penceresi okunur.
	h.noteProbe("paket", probeResult{Sig: "a2", Visible: false})
	if id, _, _ := pickCapturePage(h.pageList(), lucaHosts); id != "firma" {
		t.Fatalf("görünmeyen sayfa seçilmemeli: %q", id)
	}
}

// Gerçek tarayıcı: paket penceresinden firma penceresi açılır (en yeni
// pencere), sonra kullanıcı paket penceresinde menüden Hesap planı'na geçer
// (adres değişmez, içerik çerçevesi değişir). Kayıt Hesap planını okur ve
// rapora hangi pencere / çerçeveden okunduğunu yazar. Hesap planındaki
// iframe başka sitededir (localhost / 127.0.0.1): ayrı süreçte olsa da okunur.
func TestDiscoveryCapturesVisibleScreenAcrossWindowsAndFrames(t *testing.T) {
	fl := newFakeLuca(t)
	other := strings.Replace(fl.srv.URL, "127.0.0.1", "localhost", 1)
	fs := newFakeSSO(t, other)
	h := newTestHelper(t, fl, make(chan Event, 64))
	ctx := testCtx(t)
	if err := h.Open(); err != nil {
		t.Fatal(err)
	}
	userNavigate(t, h, fs.srv.URL+"/sso")
	captureUntil(ctx, t, h, "home", "0", "paket")
	userInPage(t, h, fs.srv.URL+"/sso", `document.querySelector("#paket").click()`)
	captureUntil(ctx, t, h, "home", "0.1", "firma-sec")

	// Firma penceresi (yeni, en son açılan; ayrı pencere, paket penceresi
	// görünür kalır).
	userInPage(t, h, fs.srv.URL+"/paket", `window.open("/ekran1","firma","popup,width=480,height=360");void 0`)
	company := captureUntil(ctx, t, h, "company", "0", "firma-sec")
	if company.Source == nil || company.Source.Pages < 2 {
		t.Fatalf("teşhis bilgisi: %+v", company.Source)
	}

	// Paket penceresinde menüden Hesap planı (adres çubuğu değişmez).
	userInPage(t, h, fs.srv.URL+"/paket", `frames["menu"].document.querySelectorAll("a")[1].click()`)
	deadline := time.Now().Add(20 * time.Second)
	var account Screen
	for {
		sc, err := h.CaptureScreen(ctx, SiteLuca, "accounts")
		if err == nil && findElement(sc, "0.1", "hesap-kod") != nil {
			account = sc
			// İçteki çerçeve sayfadan sonra yüklenir; boşken okunan ekran
			// sonuç sayılmaz.
			if f := frameNamed(sc, "liste"); f != nil && findElement(sc, f.Path, "listele") != nil {
				break
			}
		}
		if time.Now().After(deadline) {
			if account.Source != nil {
				break // hesap planı okundu, çerçevesi okunamadı: aşağıda düşer
			}
			var src ScreenSource
			if sc.Source != nil {
				src = *sc.Source
			}
			pages := h.pageList()
			t.Fatalf("hesap planı okunamadı: %v kaynak %+v sayfalar %+v", err, src, pages)
		}
		time.Sleep(200 * time.Millisecond)
	}
	src := account.Source
	if src == nil || !src.Window || src.FrameDepth < 1 || !strings.HasSuffix(src.URLPath, "/paket") {
		t.Fatalf("teşhis bilgisi: %+v", src)
	}
	list := frameNamed(account, "liste")
	if list == nil {
		t.Fatalf("başka siteden iframe kaydedilmeli: %+v", account.Frames)
	}
	if !list.Accessible || findElement(account, list.Path, "listele") == nil {
		t.Fatalf("başka siteden iframe okunmalı (ayrı bağlantı %d, okunamayan %d): %+v", src.Separate, src.Unreadable, account.Frames)
	}
	t.Logf("ayrı süreçten okunan çerçeve: %d", src.Separate)
}

func frameNamed(sc Screen, name string) *ScreenFrame {
	for i := range sc.Frames {
		if sc.Frames[i].Name == name {
			return &sc.Frames[i]
		}
	}
	return nil
}
