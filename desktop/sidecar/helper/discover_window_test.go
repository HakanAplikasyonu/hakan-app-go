package helper

// Gerçek Luca'daki akış (Oğuz, beta.6): giriş ortak giriş (SSO) portalında
// yapılır; "LUCA MALİ MÜŞAVİR PAKETİ" YENİ PENCEREDE açılır; paket frameset
// ile çalışır ve içerik çerçevesinde başka kökenli bir iframe olabilir.
// Eskiden yardımcı hep ilk sekmeyi (portalı) okuyordu: 9 adımın hepsi aynı
// ekrandı. Bu test üç farklı ekranın üç farklı yapı verdiğini, yeni pencereye
// ve iç içe / başka kökenli çerçevelere inildiğini, görevlerin de yeni
// pencerede çalıştığını ve sayfada hiçbir olay tetiklenmediğini denetler.

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"
)

// fakeSSO portal + paket (frameset) sunucusu. Çerçevedeki iframe başka
// kökendedir (sahte Luca sunucusu, başka port).
type fakeSSO struct {
	srv   *httptest.Server
	other string // başka kökenli iframe sunucusu (sahte Luca)

	mu     sync.Mutex
	clicks []string
}

func newFakeSSO(t *testing.T, other string) *fakeSSO {
	t.Helper()
	fs := &fakeSSO{other: other}
	watch := discoveryWatch
	mux := http.NewServeMux()
	mux.HandleFunc("/sso", func(w http.ResponseWriter, _ *http.Request) {
		htmlPage(w, watch+`<h1>Ortak Giriş</h1><a id="paket" href="#" onclick="window.open('/paket','luca');return false">LUCA MALİ MÜŞAVİR PAKETİ</a>`)
	})
	mux.HandleFunc("/paket", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html><head><meta charset="utf-8"><title>LUCA Paket</title></head>` +
			`<frameset cols="200,*"><frame name="menu" src="/menu"><frame name="icerik" src="/ekran1"></frameset></html>`))
	})
	mux.HandleFunc("/menu", func(w http.ResponseWriter, _ *http.Request) {
		htmlPage(w, watch+`<ul role="menu"><li><a role="menuitem" href="/ekran1" target="icerik">Firma</a></li><li><a role="menuitem" href="/ekran2" target="icerik">Hesap Planı</a></li></ul>`)
	})
	mux.HandleFunc("/ekran1", func(w http.ResponseWriter, _ *http.Request) {
		htmlPage(w, watch+`<h1>Firma Listesi</h1><button id="firma-sec" type="button">Seç</button>`)
	})
	mux.HandleFunc("/ekran2", func(w http.ResponseWriter, _ *http.Request) {
		htmlPage(w, watch+`<h1>Hesap Planı</h1><input id="hesap-kod" name="hesap_kod" value="120.01">`+
			`<iframe name="liste" src="`+fs.other+`/kesif/cerceve"></iframe>`)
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
	return fs
}

func (fs *fakeSSO) clickCount() []string {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	return append([]string{}, fs.clicks...)
}

// userInPage "kullanıcının" adresi prefix ile başlayan sayfada yaptığı iş
// (kullanıcı hareketi sayılır: açılır pencere engellenmez).
func userInPage(t *testing.T, h *Helper, prefix, script string) {
	t.Helper()
	h.mu.Lock()
	tab := h.tab
	h.mu.Unlock()
	deadline := time.Now().Add(15 * time.Second)
	for {
		infos, err := chromedp.Targets(tab)
		if err == nil {
			for _, in := range infos {
				if in.Type != "page" || !strings.HasPrefix(in.URL, prefix) {
					continue
				}
				pctx, cancel := attachPage(tab, in.TargetID)
				ctx, cancel2 := context.WithTimeout(pctx, 5*time.Second)
				_, err = chromedp.Run(ctx, chromedp.Evaluate[chromedp.Void](script, func(p *runtime.EvaluateParams) {
					gesture := true
					p.UserGesture = &gesture
				}))
				cancel2()
				cancel()
				if err != nil {
					t.Fatalf("kullanıcı adımı: %v", err)
				}
				return
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("sayfa bulunamadı: %s", prefix)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// captureUntil okumayı, ekranda istenen öğe çıkana kadar yineler.
func captureUntil(ctx context.Context, t *testing.T, h *Helper, step, frame, id string) Screen {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		sc, err := h.CaptureScreen(ctx, SiteLuca, step)
		if err == nil && findElement(sc, frame, id) != nil {
			return sc
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s: %s/%s okunamadı: %v %+v", step, frame, id, err, sc)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func TestDiscoveryFollowsNewWindowFramesetAndCrossOriginFrame(t *testing.T) {
	fl := newFakeLuca(t)
	fs := newFakeSSO(t, fl.srv.URL)
	h := newTestHelper(t, fl, make(chan Event, 64))
	ctx := testCtx(t)
	if err := h.Open(); err != nil {
		t.Fatal(err)
	}

	// 1. Portal (ilk sekme).
	userNavigate(t, h, fs.srv.URL+"/sso")
	portal := captureUntil(ctx, t, h, "home", "0", "paket")
	if portal.window || portal.outside != "" || len(portal.Frames) != 1 {
		t.Fatalf("portal: pencere %v dış %q çerçeve %+v", portal.window, portal.outside, portal.Frames)
	}

	// 2. Kullanıcı paketi açar: yeni pencere, frameset.
	userInPage(t, h, fs.srv.URL+"/sso", `document.querySelector("#paket").click()`)
	company := captureUntil(ctx, t, h, "company", "0.1", "firma-sec")
	if !company.window {
		t.Fatal("ekran yeni pencereden okunmalı")
	}
	if len(company.Frames) != 3 || company.Frames[1].Name != "menu" || company.Frames[2].Name != "icerik" || !company.Frames[2].Accessible {
		t.Fatalf("frameset çerçeveleri: %+v", company.Frames)
	}
	menu := false
	for _, el := range company.Elements {
		menu = menu || (el.Frame == "0.0" && el.Role == "menuitem" && el.Text == "Hesap Planı")
	}
	if !menu {
		t.Fatalf("menü çerçevesi okunmadı: %+v", company.Elements)
	}

	// Görevler de yeni pencerede çalışır.
	var loc string
	if err := h.withOp(ctx, func(ctx context.Context) error {
		var err error
		loc, err = chromedp.Run(ctx, chromedp.Location())
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(loc, "/paket") {
		t.Fatalf("görev sayfası yeni pencere olmalı: %s", loc)
	}

	// 3. Kullanıcı menüden başka ekrana geçer (adres çubuğu değişmez):
	// içerik çerçevesinde başka kökenli bir iframe var.
	userInPage(t, h, fs.srv.URL+"/paket", `frames["menu"].document.querySelectorAll("a")[1].click()`)
	account := captureUntil(ctx, t, h, "accounts", "0.1.0", "listele")
	if e := findElement(account, "0.1", "hesap-kod"); e == nil || e.Name != "hesap_kod" {
		t.Fatalf("hesap planı ekranı: %+v", account.Elements)
	}
	var list *ScreenFrame
	for i := range account.Frames {
		if account.Frames[i].Path == "0.1.0" {
			list = &account.Frames[i]
		}
	}
	if list == nil || !list.Accessible || list.Name != "liste" {
		t.Fatalf("başka kökenli iframe okunmalı: %+v", account.Frames)
	}

	// Üç farklı ekran üç farklı yapı; aynı ekranı yeniden kaydetmek aynı yapı.
	fps := map[string]bool{screenFingerprint(portal): true, screenFingerprint(company): true, screenFingerprint(account): true}
	if len(fps) != 3 {
		t.Fatal("üç farklı ekran üç farklı yapı vermeli")
	}
	again := captureUntil(ctx, t, h, "accounts", "0.1.0", "listele")
	if screenFingerprint(again) != screenFingerprint(account) {
		t.Fatal("aynı ekranın iki kaydı aynı yapıyı vermeli")
	}

	// Alan değeri okunmaz; sayfada yardımcıdan gelen hiçbir olay yok. Tek
	// olaylar "kullanıcının" iki tıklamasıdır (portalda paket, pakette menü).
	rawJSON, err := json.Marshal(account)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(rawJSON), "120.01") {
		t.Fatalf("alan değeri okundu: %s", rawJSON)
	}
	time.Sleep(500 * time.Millisecond)
	clicks := fs.clickCount()
	if len(clicks) > 2 {
		t.Fatalf("keşif sayfada olay tetikledi: %v", clicks)
	}
	for _, tk := range clicks {
		if tk != "click" {
			t.Fatalf("keşif sayfada olay tetikledi: %v", clicks)
		}
	}
	if clicks := fl.clickCount(); len(clicks) != 0 {
		t.Fatalf("keşif iframe'de olay tetikledi: %v", clicks)
	}
}
