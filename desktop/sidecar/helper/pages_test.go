package helper

// Sayfa hedefi seçimi, çerçeve eşleme ve "aynı ekran" uyarısı (tarayıcısız).

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/cdproto/target"
)

var lucaHosts = []string{"luca.com.tr", "*.luca.com.tr"}

func TestPickPagesFollowsNewWindow(t *testing.T) {
	h := &Helper{}
	h.notePage("ana", "https://agiris.luca.com.tr/LUCASSO/main.erp", "LUCA - Ortak Giriş Sayfası", "")
	if got := pickWorkPage(h.pageList(), lucaHosts); got != "ana" {
		t.Fatalf("tek sayfa: %q", got)
	}
	// Portal, paketi yeni pencerede açar.
	h.notePage("paket", "about:blank", "", "ana")
	h.notePage("paket", "https://web.luca.com.tr/Luca/main.do", "LUCA", "ana")
	if got := pickWorkPage(h.pageList(), lucaHosts); got != "paket" {
		t.Fatalf("yeni pencereye geçilmeli: %q", got)
	}
	if id, _, outside := pickCapturePage(h.pageList(), lucaHosts); id != "paket" || outside {
		t.Fatalf("kayıt yeni pencereden: %q %v", id, outside)
	}
	// Yalnızca bağlanma gibi değişiklik (adres / başlık aynı) sırayı değiştirmez.
	h.notePage("ana", "https://agiris.luca.com.tr/LUCASSO/main.erp", "LUCA - Ortak Giriş Sayfası", "")
	if got := pickWorkPage(h.pageList(), lucaHosts); got != "paket" {
		t.Fatalf("bağlanma sırayı değiştirmemeli: %q", got)
	}
	// Kullanıcı portalda gezinirse portal yeniden en yeni olur.
	h.notePage("ana", "https://agiris.luca.com.tr/LUCASSO/firma.erp", "Firma", "")
	if got := pickWorkPage(h.pageList(), lucaHosts); got != "ana" {
		t.Fatalf("gezinilen sayfa en yeni olmalı: %q", got)
	}
	// Pencere kapanınca listeden düşer.
	h.onBrowserEvent(&target.EventTargetDestroyed{TargetID: "paket"})
	for _, p := range h.pageList() {
		if p.id == "paket" {
			t.Fatal("kapanan pencere listede")
		}
	}
}

// Denetim O4: SSO portalı (ilk sekme) kapanınca Luca paketinin penceresi
// açıksa tarayıcı kapanmaz, görevler o pencereye geçer; izinli sayfa
// kalmayınca bekleme biter (tarayıcı kapanır).
func TestMainTabClosedKeepsLucaWindow(t *testing.T) {
	tab, cancel := context.WithCancel(context.Background())
	defer cancel()
	h := &Helper{Map: &Map{AllowedHosts: lucaHosts}}
	h.tab, h.mainID = tab, "ana"
	h.notePage("ana", "https://agiris.luca.com.tr/LUCASSO/main.erp", "Portal", "")
	if h.mainClosedKeepOthers(tab) {
		t.Fatal("yalnız portal açıkken tarayıcı kapanmalı")
	}
	h.notePage("paket", "https://web.luca.com.tr/Luca/main.do", "LUCA", "ana")
	h.notePage("yabanci", "https://ornek.com/", "Başka", "")
	if !otherWorkPage(h.pageList(), lucaHosts, "ana") || otherWorkPage(h.pageList()[:0], lucaHosts, "ana") {
		t.Fatal("otherWorkPage")
	}
	if !h.mainClosedKeepOthers(tab) {
		t.Fatal("paket penceresi açıkken tarayıcı açık kalmalı")
	}
	if h.mainID != "" || pickWorkPage(h.pageList(), lucaHosts) != "paket" {
		t.Fatalf("görevler paket penceresine geçmeli: main=%q", h.mainID)
	}
	if h.mainClosedKeepOthers(context.Background()) {
		t.Fatal("başka tarayıcının olayı bu tarayıcıyı tutmamalı")
	}

	old := pageWatchEvery
	pageWatchEvery = 10 * time.Millisecond
	defer func() { pageWatchEvery = old }()
	done := make(chan struct{})
	go func() {
		h.waitWorkPagesGone(tab)
		close(done)
	}()
	select {
	case <-done:
		t.Fatal("paket açıkken bekleme bitmemeli")
	case <-time.After(50 * time.Millisecond):
	}
	h.onBrowserEvent(&target.EventTargetDestroyed{TargetID: "paket"})
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("izinli sayfa kalmayınca bekleme bitmeli")
	}
}

func TestPickCapturePageOutsideHostWindow(t *testing.T) {
	h := &Helper{}
	h.notePage("ana", "https://agiris.luca.com.tr/LUCASSO/main.erp", "", "")
	// İzinli sayfanın açtığı başka alan adındaki pencere: kayıt reddedilmez.
	h.notePage("dis", "https://luca-paket.example.com/app", "", "ana")
	id, u, outside := pickCapturePage(h.pageList(), lucaHosts)
	if id != "dis" || !outside || hostOf(u) != "luca-paket.example.com" {
		t.Fatalf("dış pencere: %q %q %v", id, u, outside)
	}
	// Görevler izinli alan dışına geçmez.
	if got := pickWorkPage(h.pageList(), lucaHosts); got != "ana" {
		t.Fatalf("görev sayfası: %q", got)
	}
	// İzinli bir sayfanın açmadığı, ilgisiz sayfa aday değil.
	h.notePage("ilgisiz", "https://ornek.com/", "", "")
	if id, _, _ := pickCapturePage(h.pageList(), lucaHosts); id != "dis" {
		t.Fatalf("ilgisiz sayfa seçildi: %q", id)
	}
	// about:blank ve chrome:// sayfaları aday değil.
	h2 := &Helper{}
	h2.notePage("bos", "about:blank", "", "")
	if id, _, _ := pickCapturePage(h2.pageList(), lucaHosts); id != "" {
		t.Fatalf("boş sayfa seçildi: %q", id)
	}
}

func TestMatchFrames(t *testing.T) {
	node := func(id, name, u string) *page.FrameTree {
		return &page.FrameTree{Frame: &cdp.Frame{ID: cdp.FrameID(id), Name: name, URL: u}}
	}
	nodes := []*page.FrameTree{node("b", "icerik", "https://web.luca.com.tr/ekran"), node("a", "menu", "https://web.luca.com.tr/menu")}
	refs := []frameRef{{Name: "menu", URL: "https://web.luca.com.tr/menu"}, {Name: "icerik", URL: "https://web.luca.com.tr/ilk"}}
	got := matchFrames(refs, nodes)
	if len(got) != 2 || got[0].node.Frame.ID != "a" || got[1].node.Frame.ID != "b" {
		t.Fatalf("ada göre eşleme: %+v", got)
	}
	// Adsız çerçeve adrese göre; ağaçta olmayan (başka süreçteki) çerçeve
	// eşsiz kalır.
	refs = []frameRef{{URL: "https://dis.example/x#a"}, {URL: "https://web.luca.com.tr/menu"}}
	got = matchFrames(refs, []*page.FrameTree{node("a", "", "https://web.luca.com.tr/menu")})
	if len(got) != 2 || got[0].node != nil || got[1].node == nil {
		t.Fatalf("adrese göre eşleme: %+v", got)
	}
	// Ağaçta DOM'da bulunmayan çocuk sona eklenir.
	got = matchFrames(nil, []*page.FrameTree{node("z", "", "")})
	if len(got) != 1 || got[0].node == nil {
		t.Fatalf("eşsiz çocuk: %+v", got)
	}
}

func TestSameScreenWarning(t *testing.T) {
	at := time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)
	portal := Screen{URLPath: "agiris.luca.com.tr/LUCASSO/main.erp", Title: "LUCA - Ortak Giriş Sayfası",
		Frames: []ScreenFrame{{Path: "0", Accessible: true}}, Elements: []ScreenElement{{Frame: "0", Tag: "a", Text: "LUCA MALİ MÜŞAVİR PAKETİ"}}}
	other := portal
	other.URLPath = "web.luca.com.tr/Luca/firma.do"
	other.Labels = []ScreenLabel{{Frame: "0", Tag: "h1", Text: "Firma Listesi"}}

	fp1, fp2 := screenFingerprint(portal), screenFingerprint(other)
	if fp1 == fp2 {
		t.Fatal("farklı ekranlar aynı özeti verdi")
	}
	again := portal
	again.CapturedAt = at.Add(time.Hour)
	if screenFingerprint(again) != fp1 {
		t.Fatal("kayıt zamanı özeti değiştirmemeli")
	}

	mk := func(sc Screen, min int) Screen {
		sc.CapturedAt = at.Add(time.Duration(min) * time.Minute)
		sc.fp = screenFingerprint(sc)
		return sc
	}
	screens := map[string]Screen{"home": mk(portal, 0), "company": mk(portal, 1), "accounts": mk(other, 2), "import": mk(portal, 3)}
	rows := discoverySteps(SiteLuca, screens)
	byKey := map[string]DiscoveryStepStatus{}
	for _, r := range rows {
		byKey[r.Key] = r
	}
	if byKey["home"].Warning != "" || byKey["accounts"].Warning != "" {
		t.Fatalf("ilk kayıt ve farklı ekran uyarısız olmalı: %+v", byKey)
	}
	if byKey["company"].Warning != msgSameAsPrevious {
		t.Fatalf("bir önceki adımla aynı: %q", byKey["company"].Warning)
	}
	if w := byKey["import"].Warning; !strings.HasPrefix(w, "Ekran değişmedi") || !strings.Contains(w, "Giriş sonrası ana sayfa") {
		t.Fatalf("önceki başka adımla aynı: %q", w)
	}
	if byKey["accounts"].ScreenTitle != "LUCA - Ortak Giriş Sayfası" || byKey["accounts"].Heading != "Firma Listesi" {
		t.Fatalf("özet: %+v", byKey["accounts"])
	}
}
