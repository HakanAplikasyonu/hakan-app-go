package helper

// Ekran tanıtmada açık sayfaların izlenmesi (Oğuz, beta.8): Luca'da firma
// seçildikten sonra menüden "Hesap planı"na geçilse de "Bu ekranı kaydet"
// firma seçme ekranını kaydediyordu. Hedef olayları (pages.go) yalnızca
// sayfanın adresi ya da başlığı değişince gelir; Luca'nın menü ekranları ise
// aynı adreste çerçeve içinde ya da AJAX ile açılır ve firma seçme penceresi
// gibi başka bir pencere "en yeni" kalır.
//
// Burada tanıtma açıkken her saniye (ve her kayıttan hemen önce) aday
// sayfalara salt okunur bir yoklama yapılır: sayfa görünür mü
// (document.visibilityState), odakta mı (document.hasFocus()) ve içerik
// imzası (sayfa ve aynı kökenli çerçevelerin yolu, başlığı, öğe sayısı;
// alan DEĞERİ okunmaz) değişti mi. Sayfa öne geçince ya da içeriği
// değişince sırası öne alınır; kayıt o an görünen ve odaklı ya da en son
// etkinleşen sayfayı okur. Yoklama hiçbir olay tetiklemez, odak değiştirmez.
// İmza yalnızca bellekte, karşılaştırma için tutulur.

import (
	"context"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/target"
	"github.com/chromedp/chromedp"
)

// pageProbe bir sayfaya yoklama için açılmış bağlantı.
type pageProbe struct {
	ctx    context.Context
	cancel context.CancelFunc
}

// probeResult yoklama betiğinin sonucu.
type probeResult struct {
	Sig     string `json:"sig"`
	Visible bool   `json:"visible"`
	Focused bool   `json:"focused"`
}

// Yoklama aralıkları (testte kısaltılır).
var (
	pageProbeEvery   = time.Second
	pageProbeTimeout = 2 * time.Second
)

// pageProbeJS sayfanın görünürlüğü, odağı ve içerik imzası. Değer, çerez,
// depolama okunmaz; olay tetiklenmez. Başka kökenli çerçevelerin yalnızca
// adresi imzaya girer.
const pageProbeJS = `(function(){
function d(doc,depth){var s="";try{s=String(doc.location.pathname)+"|"+String(doc.title)+"|"+doc.getElementsByTagName("*").length;
var f=doc.querySelectorAll("iframe,frame");for(var i=0;i<f.length&&i<50;i++){var c=null;try{c=f[i].contentDocument}catch(x){}
s+="["+(c&&depth<6?d(c,depth+1):String(f[i].getAttribute("src")||""))+"]"}}catch(x){}return s}
return {sig:d(document,0),visible:document.visibilityState==="visible",focused:document.hasFocus()}})()`

// probePages aday sayfaları bir kez yoklar ve sıralarını günceller.
func (h *Helper) probePages() {
	h.mu.Lock()
	tab, mainID := h.tab, h.mainID
	h.mu.Unlock()
	if tab == nil {
		return
	}
	// Tek yoklama turu aynı anda çalışır (izleyici ve Kaydet).
	h.probeMu.Lock()
	defer h.probeMu.Unlock()
	cands := captureCandidates(h.pageList(), h.CurrentMap().AllowedHosts)
	live := make(map[target.ID]bool, len(cands))
	for _, p := range cands {
		live[p.id] = true
		pctx := h.probeCtx(tab, mainID, p.id)
		if pctx == nil {
			continue
		}
		ctx, cancel := context.WithTimeout(pctx, pageProbeTimeout)
		res, err := chromedp.Run(ctx, chromedp.Evaluate[probeResult](pageProbeJS))
		cancel()
		if err != nil {
			if pctx.Err() != nil {
				h.dropProbe(p.id)
			}
			continue
		}
		h.noteProbe(p.id, res)
	}
	h.wmu.Lock()
	var stale []context.CancelFunc
	for id, pr := range h.probes {
		if !live[id] {
			stale = append(stale, pr.cancel)
			delete(h.probes, id)
		}
	}
	h.wmu.Unlock()
	for _, c := range stale {
		c()
	}
}

// probeCtx sayfanın yoklama bağlamı: ilk sekme için kendi bağlamı, başka
// pencereler için (sekmeyi kapatmayan) ayrı bir bağlantı.
func (h *Helper) probeCtx(tab context.Context, mainID, id target.ID) context.Context {
	if id == mainID {
		return tab
	}
	h.wmu.Lock()
	defer h.wmu.Unlock()
	if pr, ok := h.probes[id]; ok && pr.ctx.Err() == nil {
		return pr.ctx
	}
	if h.probes == nil {
		h.probes = map[target.ID]*pageProbe{}
	}
	ctx, cancel := attachPage(tab, id)
	if !attachReady(ctx, cancel, pageAttachTimeout) {
		return nil
	}
	h.probes[id] = &pageProbe{ctx: ctx, cancel: cancel}
	return ctx
}

// pageAttachTimeout bir sayfaya / çerçeveye bağlanma üst süresi.
var pageAttachTimeout = 5 * time.Second

// attachReady bağlantıyı zaman aşımı OLMAYAN bağlamla kurar (chromedp'de ilk
// Run bağlantının ömrünü o bağlama bağlar; zaman aşımlı bağlam bağlantıyı
// hemen koparırdı). Süre içinde kurulmazsa bağlantı bırakılır.
func attachReady(ctx context.Context, cancel context.CancelFunc, d time.Duration) bool {
	done := make(chan error, 1)
	go func() { done <- chromedp.Do(ctx) }()
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case err := <-done:
		if err != nil {
			cancel()
			return false
		}
		return true
	case <-t.C:
		cancel()
		return false
	}
}

func (h *Helper) dropProbe(id target.ID) {
	h.wmu.Lock()
	pr, ok := h.probes[id]
	delete(h.probes, id)
	h.wmu.Unlock()
	if ok {
		pr.cancel()
	}
}

// dropProbes bütün yoklama bağlantılarını bırakır (tarayıcı kapandı).
func (h *Helper) dropProbes() {
	h.wmu.Lock()
	old := h.probes
	h.probes = nil
	h.wmu.Unlock()
	if len(old) == 0 {
		return
	}
	go func() {
		for _, pr := range old {
			pr.cancel()
		}
	}()
}

// noteProbe yoklama sonucunu kaydeder. Sayfa görünür ya da odaklı oldu ya
// da içeriği değiştiyse sırası öne alınır (ilk yoklama sırayı değiştirmez).
func (h *Helper) noteProbe(id target.ID, res probeResult) {
	h.pmu.Lock()
	defer h.pmu.Unlock()
	p, ok := h.pages[id]
	if !ok {
		return
	}
	bump := p.probed && (p.sig != res.Sig || (res.Visible && !p.visible) || (res.Focused && !p.focused))
	p.probed, p.visible, p.focused, p.sig = true, res.Visible, res.Focused, res.Sig
	if bump {
		h.pageSeq++
		p.seq = h.pageSeq
	}
}

// StartPageWatch ekran tanıtma açıkken sayfaları düzenli yoklar. Açıksa
// bir şey yapmaz; StopPageWatch ya da tarayıcının kapanması durdurur.
func (h *Helper) StartPageWatch() {
	h.mu.Lock()
	tab := h.tab
	h.mu.Unlock()
	if tab == nil {
		return
	}
	h.wmu.Lock()
	if h.watchStop != nil {
		h.wmu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(tab)
	h.watchStop = cancel
	h.wmu.Unlock()
	go func() {
		defer func() {
			h.wmu.Lock()
			h.watchStop = nil
			h.wmu.Unlock()
			cancel()
		}()
		tick := time.NewTicker(pageProbeEvery)
		defer tick.Stop()
		for {
			h.probePages()
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			}
		}
	}()
}

// StopPageWatch yoklamayı durdurur ve bağlantıları bırakır (sekmeler
// kapanmaz).
func (h *Helper) StopPageWatch() {
	h.wmu.Lock()
	stop := h.watchStop
	h.wmu.Unlock()
	if stop != nil {
		stop()
	}
	h.dropProbes()
}

// attachFrame başka süreçte çalışan (başka siteden) bir iframe'e bağlanır:
// Chrome böyle çerçeveleri ayrı hedef olarak tutar ve hedef kimliği çerçeve
// kimliğiyle aynıdır. Bağlantı bırakılınca çerçeve kapanmaz.
func attachFrame(tab context.Context, id cdp.FrameID) (context.Context, context.CancelFunc) {
	return chromedp.NewContext(tab, chromedp.WithTargetID(target.ID(id)), chromedp.WithDetachOnCancel())
}

// StopDiscoveryLoginAndWatch ekran tanıtma kapanınca kayıtlı giriş
// denemesini ve sayfa izlemeyi durdurur.
func (h *Helper) StopDiscoveryLoginAndWatch() {
	h.stopDiscoveryLogin()
	h.StopPageWatch()
}

// findFrameTarget adresi tutan iframe hedefinin kimliği (#parça hariç).
func findFrameTarget(ctx context.Context, tab context.Context, u string) cdp.FrameID {
	u = stripFragment(u)
	if u == "" {
		return ""
	}
	tctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	infos, err := chromedp.Targets(tab)
	if err != nil || tctx.Err() != nil {
		return ""
	}
	for _, in := range infos {
		if in.Type == "iframe" && stripFragment(in.URL) == u {
			return cdp.FrameID(in.TargetID)
		}
	}
	return ""
}
