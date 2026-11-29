package helper

// Yardımcı tarayıcıdaki sayfa hedeflerinin (sekme / pencere) izlenmesi.
//
// Gerçek Luca'da giriş, ortak giriş (SSO) portalında yapılır
// (agiris.luca.com.tr); "LUCA MALİ MÜŞAVİR PAKETİ"ne basınca paket YENİ
// PENCEREDE açılır. chromedp ise yalnızca ilk sekmeye bağlıdır: yardımcı
// hep portalı okur, kullanıcının açtığı ekranları göremez. Burada tarayıcının
// hedef olayları (Target.targetCreated / targetInfoChanged / targetDestroyed)
// dinlenir; her sayfanın son değişme sırası tutulur. Görevler (op) ve "Bu
// ekranı kaydet" en son açılan ya da gezinilen izinli sayfaya geçer; pencere
// kapanınca ilk sekmeye dönülür.

import (
	"context"
	"net/url"
	"strings"
	"time"

	"github.com/chromedp/cdproto/target"
	"github.com/chromedp/chromedp"
)

// pageInfo bir sayfa hedefinin bilinen son hâli.
type pageInfo struct {
	url    string
	title  string
	opener target.ID
	// seq son açılma ya da gezinme sırası (büyük olan daha yeni).
	seq uint64
}

// onBrowserEvent tarayıcının olay döngüsünde çalışır: komut çalıştırmaz,
// yalnızca sayfa listesini günceller.
func (h *Helper) onBrowserEvent(ev any) {
	var info *target.Info
	switch e := ev.(type) {
	case *target.EventTargetCreated:
		info = e.TargetInfo
	case *target.EventTargetInfoChanged:
		info = e.TargetInfo
	case *target.EventTargetDestroyed:
		h.pmu.Lock()
		delete(h.pages, e.TargetID)
		h.pmu.Unlock()
		return
	default:
		return
	}
	if info == nil || info.Type != "page" {
		return
	}
	h.notePage(info.TargetID, info.URL, info.Title, info.OpenerID)
}

// notePage bir sayfanın adresini ve başlığını kaydeder; yeni sayfa ya da
// adres / başlık değiştiyse sırası öne alınır (yalnızca bağlanma gibi
// değişiklikler sırayı değiştirmez).
func (h *Helper) notePage(id target.ID, rawURL, title string, opener target.ID) {
	h.pmu.Lock()
	defer h.pmu.Unlock()
	if h.pages == nil {
		h.pages = map[target.ID]*pageInfo{}
	}
	p, ok := h.pages[id]
	if !ok {
		p = &pageInfo{opener: opener}
		h.pages[id] = p
	}
	if !ok || p.url != rawURL || p.title != title {
		h.pageSeq++
		p.seq = h.pageSeq
	}
	p.url, p.title = rawURL, title
	if opener != "" {
		p.opener = opener
	}
}

// resetPages tarayıcı kapanınca sayfa listesini siler.
func (h *Helper) resetPages() {
	h.pmu.Lock()
	h.pages = nil
	h.pmu.Unlock()
}

// pageCandidate seçim için bir sayfanın anlık kopyası.
type pageCandidate struct {
	id     target.ID
	url    string
	opener target.ID
	seq    uint64
}

func (h *Helper) pageList() []pageCandidate {
	h.pmu.Lock()
	defer h.pmu.Unlock()
	out := make([]pageCandidate, 0, len(h.pages))
	for id, p := range h.pages {
		out = append(out, pageCandidate{id: id, url: p.url, opener: p.opener, seq: p.seq})
	}
	return out
}

// webPage http(s) sayfası mı (about:blank, chrome:// ve hata sayfası değil).
func webPage(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

// pickWorkPage görevlerin çalışacağı sayfa: izinli alan adındaki en yeni
// sayfa. Yoksa boş (ilk sekme kullanılır).
func pickWorkPage(pages []pageCandidate, hosts []string) target.ID {
	var best pageCandidate
	for _, p := range pages {
		if !webPage(p.url) || !urlAllowed(hosts, p.url) {
			continue
		}
		if best.id == "" || p.seq > best.seq {
			best = p
		}
	}
	return best.id
}

// otherWorkPage ilk sekme dışında izinli alan adında açık bir sayfa var mı
// (denetim O4: SSO portalı kapansa da Luca paketinin penceresi açık).
func otherWorkPage(pages []pageCandidate, hosts []string, mainID target.ID) bool {
	others := make([]pageCandidate, 0, len(pages))
	for _, p := range pages {
		if p.id != mainID {
			others = append(others, p)
		}
	}
	return pickWorkPage(others, hosts) != ""
}

// mainClosedKeepOthers ilk sekme kapandı: başka izinli sayfa açıksa
// tarayıcı açık kalır ve görevler o sayfaya geçer (true).
func (h *Helper) mainClosedKeepOthers(tab context.Context) bool {
	h.mu.Lock()
	mainID, same := h.mainID, h.tab == tab
	h.mu.Unlock()
	if !same || !otherWorkPage(h.pageList(), h.Map.AllowedHosts, mainID) {
		return false
	}
	h.pmu.Lock()
	delete(h.pages, mainID)
	h.pmu.Unlock()
	h.mu.Lock()
	if h.tab == tab {
		h.mainID = ""
	}
	h.mu.Unlock()
	return true
}

// pageWatchEvery ilk sekme kapandıktan sonra açık sayfaların denetim aralığı.
var pageWatchEvery = time.Second

// waitWorkPagesGone izinli sayfa kalmayana, tarayıcı kapanana ya da
// yardımcı tarayıcıyı başka yoldan kapatana kadar bekler.
func (h *Helper) waitWorkPagesGone(tab context.Context) {
	tick := time.NewTicker(pageWatchEvery)
	defer tick.Stop()
	for {
		select {
		case <-tab.Done():
			return
		case <-tick.C:
		}
		h.mu.Lock()
		same := h.tab == tab
		h.mu.Unlock()
		if !same || pickWorkPage(h.pageList(), h.Map.AllowedHosts) == "" {
			return
		}
	}
}

// pickCapturePage "Bu ekranı kaydet"in okuyacağı sayfa: en son açılan ya da
// gezinilen sayfa. İzinli alan adındaki sayfalar ve izinli bir sayfanın
// açtığı pencereler (başka alan adında olsa da: kayıt reddedilmez, raporda
// alan adı görünür) aday olur. outside: seçilen sayfa izinli alan adı
// dışında.
func pickCapturePage(pages []pageCandidate, hosts []string) (id target.ID, pageURL string, outside bool) {
	byID := make(map[target.ID]pageCandidate, len(pages))
	for _, p := range pages {
		byID[p.id] = p
	}
	// openedByAllowed sayfa, izinli bir sayfanın (doğrudan ya da zincirle)
	// açtığı pencere mi.
	openedByAllowed := func(p pageCandidate) bool {
		seen := map[target.ID]bool{}
		for cur := p; cur.opener != "" && !seen[cur.opener]; {
			seen[cur.opener] = true
			op, ok := byID[cur.opener]
			if !ok {
				return false
			}
			if webPage(op.url) && urlAllowed(hosts, op.url) {
				return true
			}
			cur = op
		}
		return false
	}
	var best pageCandidate
	for _, p := range pages {
		if !webPage(p.url) {
			continue
		}
		if !urlAllowed(hosts, p.url) && !openedByAllowed(p) {
			continue
		}
		if best.id == "" || p.seq > best.seq {
			best = p
		}
	}
	if best.id == "" {
		return "", "", false
	}
	return best.id, best.url, !urlAllowed(hosts, best.url)
}

// attachPage var olan bir sayfa hedefine bağlanır. Bağlam iptal edilince
// sekme KAPANMAZ, yalnızca bağlantı bırakılır.
func attachPage(tab context.Context, id target.ID) (context.Context, context.CancelFunc) {
	return chromedp.NewContext(tab, chromedp.WithTargetID(id), chromedp.WithDetachOnCancel())
}

// workPage görevlerin bağlamı: izinli alan adındaki en yeni sayfa (Luca
// paketinin açıldığı yeni pencere dahil). Gerekirse o sayfaya bağlanır,
// alan dışı gezinme koruyucusunu ve Yükle / Fiş Kes bildirimini kurar. Bağlanamazsa
// ilk sekmede kalır. ops kilidi tutulurken çağrılır.
func (h *Helper) workPage() context.Context {
	h.mu.Lock()
	tab, cur, curID, mainID := h.tab, h.page, h.pageID, h.mainID
	h.mu.Unlock()
	if tab == nil {
		return nil
	}
	want := pickWorkPage(h.pageList(), h.CurrentMap().AllowedHosts)
	if want == "" || want == mainID {
		if cur != nil {
			h.clearWorkPage()
		}
		return tab
	}
	if want == curID && cur != nil && cur.Err() == nil {
		return cur
	}
	pctx, cancel := attachPage(tab, want)
	if err := chromedp.Listen(pctx, h.onEvent); err != nil {
		cancel()
		return h.fallbackPage(tab, cur)
	}
	if err := chromedp.Do(pctx, chromedp.ExposeFunc(exposeName, h.exposed)); err != nil {
		cancel()
		return h.fallbackPage(tab, cur)
	}
	h.setWorkPage(pctx, want, cancel)
	return pctx
}

// fallbackPage yeni sayfaya bağlanılamadı: eski sayfa hâlâ açıksa onda, değilse ilk sekmede kalınır.
func (h *Helper) fallbackPage(tab, cur context.Context) context.Context {
	if cur != nil && cur.Err() == nil {
		return cur
	}
	h.clearWorkPage()
	return tab
}

// setWorkPage çalışılan sayfayı değiştirir; eski bağlantı bırakılır (sekme
// kapanmaz).
func (h *Helper) setWorkPage(ctx context.Context, id target.ID, cancel context.CancelFunc) {
	h.mu.Lock()
	old := h.pageCancel
	h.page, h.pageID, h.pageCancel = ctx, id, cancel
	h.mu.Unlock()
	if old != nil {
		old()
	}
}

// clearWorkPage ilk sekmeye döner; başka pencereye bağlantı bırakılır.
func (h *Helper) clearWorkPage() {
	h.mu.Lock()
	old := h.pageCancel
	h.page, h.pageID, h.pageCancel = nil, "", nil
	h.mu.Unlock()
	if old != nil {
		old()
	}
}

// hostOf adresin alan adı (raporda ve iletide).
func hostOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Hostname())
}
