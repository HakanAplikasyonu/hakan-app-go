package helper

// Gizli çalışma: Luca gerçek tarayıcıda açılır ama penceresi ekrana çıkmaz.
// Müşavirin gördüğü tek şey HAKAN'dır; Luca kod isterse resim HAKAN'da çıkar
// (code.go). Penceresiz (headless) tarayıcı kullanılmaz: Luca'nın giriş sunucusu
// onda 500 veriyor (3 Aralık 2026'da gerçek Luca'da görüldü).
//
// Pencere yalnız gerçekten gerektiğinde görünür: kullanıcı "Luca'yı göster"
// derse, kılavuz ya da ekran tanıtma çalışıyorsa, ya da Luca'nın kendi ekranında
// insanın işi varsa (elle giriş, yükleme onayı). İşi bitince yeniden gizlenir.

import (
	"context"
	"log/slog"
	"time"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/target"
	"github.com/chromedp/chromedp"
)

// concealWindows pid'in pencerelerini gizli tutar; dönen işlev gösterir (show)
// ya da yalnız bırakır. raised: pencere kendiliğinden öne çıktı, yeniden gizlendi.
// Testte değişir.
var concealWindows = platformConceal

// SetHidden tercihi: Luca gizli mi çalışsın. Açık pencereyi değiştirmez.
func (h *Helper) SetHidden(on bool) {
	h.mu.Lock()
	h.hidden, h.window = on, false
	h.mu.Unlock()
}

// Hidden tercih.
func (h *Helper) Hidden() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.hidden
}

// concealed pencere şu an gizli.
func (h *Helper) concealed() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.tab != nil && h.uncover != nil
}

// wantHidden pencere gizlenmeli mi: kullanıcı görmek istemedi ve giriş kayıtlı
// hesapla yapılabiliyor.
func (h *Helper) wantHidden() bool {
	h.mu.Lock()
	want := h.hidden && !h.window
	h.mu.Unlock()
	if !want {
		return false
	}
	li := h.LoginInfo()
	return li.Saved && li.Supported && !li.Rejected
}

// conceal pencereyi gizler (gizliyse bir şey yapmaz).
func (h *Helper) conceal() {
	h.viewMu.Lock()
	defer h.viewMu.Unlock()
	h.mu.Lock()
	tab := h.tab
	if tab == nil || h.uncover != nil || h.Opts.Headless {
		h.mu.Unlock()
		return
	}
	c := chromedp.FromContext(tab)
	if c == nil || c.Browser == nil || c.Browser.Process() == nil {
		h.mu.Unlock()
		return
	}
	h.uncover = concealWindows(c.Browser.Process().Pid, h.raised)
	h.mu.Unlock()
	h.emulateFocus(true)
}

// reveal gizli pencereyi gösterir; gizliydiyse true.
func (h *Helper) reveal() bool {
	h.viewMu.Lock()
	defer h.viewMu.Unlock()
	return h.revealLocked()
}

// revealLocked viewMu tutulurken.
func (h *Helper) revealLocked() bool {
	h.mu.Lock()
	uncover := h.uncover
	h.uncover = nil
	h.mu.Unlock()
	if uncover == nil {
		return false
	}
	h.emulateFocus(false)
	uncover(true)
	return true
}

// emulateFocus gizli sayfanın tıklamaları alması ve çizilmesi için. Pencere
// görünürken kapalıdır: ekran tanıtma gerçek odağa bakar.
func (h *Helper) emulateFocus(on bool) {
	h.mu.Lock()
	pages := []context.Context{h.tab, h.page}
	h.mu.Unlock()
	for _, p := range pages {
		if p != nil && p.Err() == nil {
			focusPage(p, on)
		}
	}
}

func focusPage(page context.Context, on bool) {
	ctx, cancel := context.WithTimeout(page, aliveTimeout)
	defer cancel()
	if _, err := chromedp.Call(ctx, emulation.SetFocusEmulationEnabled, emulation.SetFocusEmulationEnabledParams{Enabled: on}); err != nil {
		slog.Debug("sayfa odağı ayarlanamadı", "err", err)
	}
}

// NeedWindow pencere görünür kalsın (kılavuz, ekran tanıtma, kullanıcının isteği).
func (h *Helper) NeedWindow() {
	h.mu.Lock()
	h.window = true
	h.mu.Unlock()
	h.reveal()
}

// ShowLuca "Luca'yı göster" / "Luca'yı gizle". Çalışan işi ve oturumu etkilemez.
func (h *Helper) ShowLuca(show bool) error {
	if show {
		h.NeedWindow()
		if _, err := h.ensureOpen(); err != nil {
			return err
		}
		h.showWindow()
		return nil
	}
	h.mu.Lock()
	h.window = false
	h.mu.Unlock()
	h.conceal()
	return nil
}

// ReleaseWindow pencereyi isteyen iş bitti: tercih gizliyse yeniden gizlenir.
func (h *Helper) ReleaseWindow() {
	h.mu.Lock()
	h.window = false
	h.mu.Unlock()
	h.settleWindow()
}

// settleWindow insanın Luca'daki işi bitti: pencere yeniden gizlenir.
func (h *Helper) settleWindow() {
	if h.wantHidden() && h.showing() == nil {
		h.conceal()
	}
}

// quietAfterPage yeni bir Luca sayfası açılırken pencerenin öne çıkması olağandır.
const quietAfterPage = 3 * time.Second

// raised gizli pencere kendiliğinden öne çıktı. Luca yeni sayfa açmadıysa
// kullanıcı kendi tarayıcısını açmak istemiştir (aynı program olduğu için sistem
// bizimkini öne getirir): onunki açılır.
func (h *Helper) raised() {
	time.Sleep(700 * time.Millisecond)
	h.mu.Lock()
	path := h.browserPath
	quiet := h.tab == nil || time.Since(h.pageBorn) < quietAfterPage+time.Second
	h.mu.Unlock()
	if !quiet {
		openUserBrowser(path, "")
	}
}

// strayPage gizli tarayıcıya dışarıdan gelen sayfa (başka programda tıklanan
// bağlantı): kullanıcının kendi tarayıcısına aktarılır.
func (h *Helper) strayPage(info *target.Info) bool {
	if info.OpenerID != "" || !webPage(info.URL) || urlAllowed(h.CurrentMap().AllowedHosts, info.URL) || !h.concealed() {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.mainID != "" && info.TargetID != h.mainID
}

func (h *Helper) handOver(info *target.Info) {
	h.mu.Lock()
	tab, path := h.tab, h.browserPath
	h.mu.Unlock()
	if tab == nil || !openUserBrowser(path, info.URL) {
		return
	}
	ctx, cancel := context.WithTimeout(tab, aliveTimeout)
	defer cancel()
	_, _ = chromedp.CallBrowser(ctx, target.CloseTarget, target.CloseTargetParams{TargetID: info.TargetID})
}
