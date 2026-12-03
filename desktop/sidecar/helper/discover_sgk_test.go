package helper

// "SGK ekranlarını tanıt" testleri: sahte SGK İşveren Sistemi sunucusunda
// yalnızca yapı okunur; güvenlik kodu resminin yalnızca seçicisi kaydedilir
// (adresi, alt metni ve içeriği yok); 23 haneli işyeri sicil numarası
// maskelenir; yardımcı hiçbir olay tetiklemez (sahte sunucunun tıklama
// sayacı 0); Luca sayfası SGK adımı olarak kaydedilmez.

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

// discSGK keşif için sahte SGK İşveren Sistemi. tiks sayfada tetiklenen her olay ve
// her GET dışı istek.
type discSGK struct {
	srv    *httptest.Server
	base   string
	mu     sync.Mutex
	clicks []string
}

// Güvenlik kodu resmi (1x1 GIF). Keşif bu resmi okumaz.
var discSGKGIF = []byte("GIF89a\x01\x00\x01\x00\x80\x00\x00\x00\x00\x00\xff\xff\xff!\xf9\x04\x01\x00\x00\x00\x00,\x00\x00\x00\x00\x01\x00\x01\x00\x00\x02\x02D\x01\x00;")

func newDiscSGK(t *testing.T) *discSGK {
	t.Helper()
	fs := &discSGK{}
	mux := http.NewServeMux()
	mux.HandleFunc("/IsverenSistemi", func(w http.ResponseWriter, _ *http.Request) {
		discSGKPage(w, discoveryWatch+`<h1>SGK İşveren Sistemi</h1>
<form id="girisFormu" action="/tik" method="post">
<label for="kullaniciAdi">Kullanıcı Adı</label><input id="kullaniciAdi" name="kullaniciAdi" value="12345678901">
<label for="isyeriKodu">İşyeri Kodu</label><input id="isyeriKodu" name="isyeriKodu">
<label for="sistemSifresi">Sistem Şifresi</label><input id="sistemSifresi" type="password" name="sistemSifresi">
<label for="isyeriSifresi">İşyeri Şifresi</label><input id="isyeriSifresi" type="password" name="isyeriSifresi">
<img id="guvenlikKoduResmi" src="/IsverenSistemi/kod.gif?oturum=KODRESMI77" alt="Kod 7XK2">
<label for="guvenlikKodu">Güvenlik Kodu</label><input id="guvenlikKodu" name="guvenlikKodu">
<button id="girisDugmesi" type="button" onclick="new Image().src='/tik?giris'">Giriş</button>
</form>`)
	})
	mux.HandleFunc("/IsverenSistemi/kod.gif", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/gif")
		_, _ = w.Write(discSGKGIF)
	})
	mux.HandleFunc("/IsverenSistemi/anasayfa", func(w http.ResponseWriter, _ *http.Request) {
		discSGKPage(w, discoveryWatch+`<h1>Hoş geldiniz</h1>
<h3>İşyeri Sicil No 12345678901234567890123</h3>
<table><tr><th>Sicil 46201 0101 1234567 034 1234</th></tr><tr><td>Örnek İşyeri</td></tr></table>
<nav><ul>
<li><a id="isyeri-12345678901234567890123" href="/IsverenSistemi/anasayfa">İşyeri</a></li>
<li><a id="menuBorcuYoktur" href="/IsverenSistemi/borcuYoktur">e-Borcu Yoktur</a></li>
</ul></nav>
<button id="cikis" type="button" onclick="new Image().src='/tik?cikis'">Güvenli Çıkış</button>`)
	})
	mux.HandleFunc("/IsverenSistemi/borcuYoktur", func(w http.ResponseWriter, _ *http.Request) {
		discSGKPage(w, discoveryWatch+`<h2>e-Borcu Yoktur Belgesi</h2>
<label for="belgeTuru">Belge Türü</label><select id="belgeTuru" name="belgeTuru"><option>İhale</option><option>Genel</option></select>
<button id="belgeOlustur" type="button" onclick="new Image().src='/tik?olustur'">Belge Oluştur</button>
<h3>Borcu yoktur yazısı oluşturuldu</h3>
<a id="pdfIndir" href="/IsverenSistemi/belge.pdf?no=98765432109">PDF indir</a>`)
	})
	mux.HandleFunc("/tik", func(w http.ResponseWriter, r *http.Request) {
		fs.mu.Lock()
		fs.clicks = append(fs.clicks, r.URL.RawQuery)
		fs.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	})
	fs.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			fs.mu.Lock()
			fs.clicks = append(fs.clicks, r.Method+" "+r.URL.Path)
			fs.mu.Unlock()
		}
		mux.ServeHTTP(w, r)
	}))
	t.Cleanup(fs.srv.Close)
	// Luca sahtesi 127.0.0.1'de; SGK sahtesi aynı sunucuya "localhost"
	// adıyla gelir: iki sitenin alan adları ayrı kalır.
	fs.base = strings.Replace(fs.srv.URL, "127.0.0.1", "localhost", 1)
	return fs
}

func discSGKPage(w http.ResponseWriter, body string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(`<!doctype html><html lang="tr"><head><meta charset="utf-8"><title>Sahte SGK</title></head><body>` + body + `</body></html>`))
}

func (fs *discSGK) clickCount() []string {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	return append([]string{}, fs.clicks...)
}

// sgkDiscHelper SGK yardımcısı: sgk.json biçimindeki sahte harita, alan
// adı "localhost" (Luca sahtesi 127.0.0.1'de kalır).
func sgkDiscHelper(t *testing.T, fs *discSGK) *Helper {
	t.Helper()
	path, err := FindBrowser()
	if err != nil {
		t.Skip("Chrome / Edge bulunamadı: tarayıcı testi atlandı")
	}
	dir, err := os.MkdirTemp("", "hakan-sgk-kesif-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	bm := fakeSGKMap(t, fs.srv.URL).BrowserMap()
	bm.AllowedHosts = []string{"localhost"}
	bm.StartURL = fs.base + "/IsverenSistemi"
	h := New(bm, Options{
		ProfileDir: dir, ExecPath: path, Headless: true, NoSandbox: true,
		ReadyTimeout: 5 * time.Second, PollEvery: 100 * time.Millisecond,
	}, nil)
	t.Cleanup(h.Close)
	return h
}

// captureSGK sayfa yüklenip id'li öğe görünene kadar okumayı yineler.
func captureSGK(ctx context.Context, t *testing.T, h *Helper, step, id string) Screen {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		sc, err := h.CaptureScreen(ctx, SiteSGK, step)
		if err == nil && findElement(sc, "0", id) != nil {
			return sc
		}
		if time.Now().After(deadline) {
			t.Fatalf("SGK ekranı okunamadı (%s): %v %+v", step, err, sc)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func assertNoSGKLeak(t *testing.T, sc Screen, host string) {
	t.Helper()
	rawJSON, err := json.Marshal(sc)
	if err != nil {
		t.Fatal(err)
	}
	raw := strings.ReplaceAll(string(rawJSON), host, "SUNUCU")
	for _, leak := range []string{
		"12345678901234567890123", "46201", "12345678901", "98765432109",
		"kod.gif", "KODRESMI", "7XK2", "oturum=", `"src"`, `"alt"`, `"value"`, "belge.pdf?",
	} {
		if strings.Contains(raw, leak) {
			t.Errorf("SGK raporu %q içeriyor: %s", leak, raw)
		}
	}
}

func TestSGKDiscoveryCapture(t *testing.T) {
	fs := newDiscSGK(t)
	fl := newFakeLuca(t)
	events := make(chan Event, 64)
	h := newTestHelper(t, fl, events)
	api := &fakeAPI{}
	r, _ := newTestRunner(t, h, api, events)
	ctx := testCtx(t)
	host := strings.TrimPrefix(fs.base, "http://")

	if err := r.StartDiscovery("sgk"); !errors.Is(err, ErrNoSGKHelper) {
		t.Fatalf("SGK yardımcısı yokken: %v", err)
	}
	sh := sgkDiscHelper(t, fs)
	r.SetSGKHelper(sh)
	if err := r.StartDiscovery("sgk"); err != nil {
		t.Fatal(err)
	}
	st := r.Status()
	if st.Discovery == nil || st.Discovery.Site != SiteSGK || len(st.Discovery.Steps) != len(SGKDiscoverySteps) {
		t.Fatalf("SGK kontrol listesi = %+v", st.Discovery)
	}
	var keys []string
	for _, s := range st.Discovery.Steps {
		keys = append(keys, s.Key)
	}
	if got := strings.Join(keys, ","); got != "login,home,debt_menu,debt_form,debt_result,logout" {
		t.Fatalf("SGK adımları = %s", got)
	}

	// Yardımcı tarayıcıyı SGK giriş sayfasında açar (tıklamadan, yazmadan).
	login := captureSGK(ctx, t, sh, "login", "guvenlikKoduResmi")
	if login.URLPath != host+"/IsverenSistemi" || login.Title != "Sahte SGK" {
		t.Fatalf("giriş = %q %q", login.URLPath, login.Title)
	}
	img := findElement(login, "0", "guvenlikKoduResmi")
	if img.Tag != "img" || img.Selector != "#guvenlikKoduResmi" || !img.Unique || img.Text != "" || img.Title != "" || img.AriaLabel != "" {
		t.Fatalf("güvenlik kodu resmi yalnızca seçiciyle kaydedilmeli: %+v", img)
	}
	for _, id := range []string{"kullaniciAdi", "isyeriKodu", "sistemSifresi", "isyeriSifresi", "guvenlikKodu", "girisDugmesi"} {
		if findElement(login, "0", id) == nil {
			t.Errorf("giriş alanı yok: %s", id)
		}
	}
	if e := findElement(login, "0", "sistemSifresi"); e == nil || e.Type != "password" {
		t.Fatalf("şifre alanı (yalnızca yapı) = %+v", e)
	}
	assertNoSGKLeak(t, login, host)
	if _, err := r.CaptureDiscovery(ctx, "login", ""); err != nil {
		t.Fatal(err)
	}

	// Kullanıcı girişi kendisi yaptı ve ana sayfayı açtı.
	userNavigate(t, sh, fs.base+"/IsverenSistemi/anasayfa")
	home := captureSGK(ctx, t, sh, "home", "menuBorcuYoktur")
	assertNoSGKLeak(t, home, host)
	labels := map[string]bool{}
	for _, l := range home.Labels {
		labels[l.Tag+":"+l.Text] = true
	}
	for _, want := range []string{"h3:İşyeri Sicil No <sicil>", "th:Sicil <sicil>"} {
		if !labels[want] {
			t.Errorf("sicil maskeli etiket yok: %s (%v)", want, labels)
		}
	}
	var registryID bool
	for _, e := range home.Elements {
		if e.ID == "isyeri-<sicil>" && e.Text == "İşyeri" {
			registryID = true
		}
	}
	if !registryID {
		t.Errorf("öznitelikteki sicil maskelenmedi: %+v", home.Elements)
	}
	for _, step := range []string{"home", "debt_menu", "logout"} {
		if _, err := r.CaptureDiscovery(ctx, step, ""); err != nil {
			t.Fatal(step, err)
		}
	}

	userNavigate(t, sh, fs.base+"/IsverenSistemi/borcuYoktur")
	form := captureSGK(ctx, t, sh, "debt_form", "belgeOlustur")
	assertNoSGKLeak(t, form, host)
	if e := findElement(form, "0", "pdfIndir"); e == nil || e.Text != "PDF indir" {
		t.Fatalf("PDF bağlantısı = %+v", e)
	}
	for _, step := range []string{"debt_form", "debt_result"} {
		if _, err := r.CaptureDiscovery(ctx, step, ""); err != nil {
			t.Fatal(step, err)
		}
	}

	// SGK yardımcısında Luca sayfası SGK adımı olarak kaydedilmez; Luca
	// yardımcısında da SGK sayfası Luca adımı olarak.
	userNavigate(t, sh, fl.srv.URL+"/kesif")
	if _, err := sh.CaptureScreen(ctx, SiteSGK, "home"); !errors.Is(err, ErrNotSGK) {
		t.Fatalf("Luca sayfası SGK diye okundu: %v", err)
	}
	if _, err := sh.CaptureScreen(ctx, SiteSGK, "import"); err == nil {
		t.Fatal("Luca adımı SGK listesinde kabul edildi")
	}
	if err := h.Open(); err != nil {
		t.Fatal(err)
	}
	userNavigate(t, h, fs.base+"/IsverenSistemi/anasayfa")
	if _, err := h.CaptureScreen(ctx, SiteLuca, "home"); !errors.Is(err, ErrNotLuca) {
		t.Fatalf("SGK sayfası Luca diye okundu: %v", err)
	}

	if _, err := r.SendDiscovery(ctx); err != nil {
		t.Fatal(err)
	}
	var body struct {
		Report ScreenReport `json:"report"`
	}
	lastBody(t, api, screenReportsPath, &body)
	if body.Report.Site != SiteSGK || body.Report.MapVersion != "test-1" || len(body.Report.Screens) != 6 || body.Report.Screens[0].Step != "login" {
		t.Fatalf("gönderilen SGK raporu = %+v", body.Report)
	}
	for _, sc := range body.Report.Screens {
		assertNoSGKLeak(t, sc, host)
	}

	// Başka siteye geçiş eski kayıtları bırakmaz.
	if err := r.StartDiscovery(SiteLuca); err != nil {
		t.Fatal(err)
	}
	if d := r.Status().Discovery; d == nil || d.Site != SiteLuca || d.Steps[0].Captured {
		t.Fatalf("site değişimi = %+v", d)
	}
	r.StopDiscovery()

	// Hiçbir tıklama, yazma, odak ya da form gönderimi olmadı.
	time.Sleep(500 * time.Millisecond)
	if clicks := fs.clickCount(); len(clicks) != 0 {
		t.Fatalf("SGK keşfi sayfada olay tetikledi: %v", clicks)
	}
	if clicks := fl.clickCount(); len(clicks) != 0 {
		t.Fatalf("keşif Luca sayfasında olay tetikledi: %v", clicks)
	}
}

func TestNormalizeSite(t *testing.T) {
	if _, err := NormalizeSite("gib"); !errors.Is(err, ErrUnknownSite) {
		t.Fatalf("bilinmeyen site: %v", err)
	}
	for in, want := range map[string]string{"": SiteLuca, "LUCA": SiteLuca, " sgk ": SiteSGK} {
		if got, err := NormalizeSite(in); err != nil || got != want {
			t.Errorf("NormalizeSite(%q) = %q, %v", in, got, err)
		}
	}
}
