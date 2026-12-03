package helper

// Arka planda aktarım (tasarım: Luca aktarım akışı §7). Müşavir günde bir
// kez Luca'ya girer; giriş tamamlanınca yardımcı penceresi küçültülür ve
// görevler pencere öne gelmeden işlenir. Pencere yalnız müşaviri gerektiren
// bir durumda (Luca girişi, doğrulama kodu, Yükle'deki kod) öne gelir.
//
// Pencere durumu yalnız görünüşü değiştirir: Luca'ya yazan adımlar (Yükle,
// Fiş Kes) burada yoktur. Küçültülmüş pencerede sayfa yavaşlamasın diye
// tarayıcı arka plan kısıtlaması kapalı açılır (launchFlags).

import (
	"context"
	"log/slog"

	"github.com/chromedp/cdproto/browser"
	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
)

// backgroundFlags küçültülmüş pencerede zamanlayıcılar ve çizim
// yavaşlamasın (Luca'nın ekranları arka planda da hazır olsun).
var backgroundFlags = []chromedp.ExecAllocatorOption{
	chromedp.Flag("disable-background-timer-throttling", true),
	chromedp.Flag("disable-renderer-backgrounding", true),
	chromedp.Flag("disable-backgrounding-occluded-windows", true),
}

// setWindowState yardımcı penceresini küçültür ya da geri açar (testte
// değişir: başsız tarayıcıda pencere yoktur).
var setWindowState = func(h *Helper, state browser.WindowState) error {
	h.mu.Lock()
	tab, main := h.tab, h.mainID
	work := h.page
	h.mu.Unlock()
	if tab == nil || h.Opts.Headless || h.windowless() {
		return nil
	}
	ctx, cancel := context.WithTimeout(tab, aliveTimeout)
	defer cancel()
	w, err := chromedp.CallBrowser(ctx, browser.GetWindowForTarget, browser.GetWindowForTargetParams{TargetID: main})
	if err != nil {
		return err
	}
	if _, err := chromedp.CallBrowser(ctx, browser.SetWindowBounds, browser.SetWindowBoundsParams{
		WindowID: w.WindowID, Bounds: &browser.Bounds{WindowState: state},
	}); err != nil {
		return err
	}
	if state != browser.WindowStateNormal {
		return nil
	}
	// Görevin çalıştığı sayfa (Luca paketi ayrı pencerede olabilir) öne.
	target := tab
	if work != nil && work.Err() == nil {
		target = work
	}
	fctx, fcancel := context.WithTimeout(target, aliveTimeout)
	defer fcancel()
	_, err = chromedp.Call(fctx, page.BringToFront, cdp.Empty{})
	return err
}

// Minimize görev sırasında Luca oturumu açıkken pencereyi küçültür (arka
// planda aktarım). Kullanıcıyı bekleyen bir adım varsa dokunulmaz.
func (h *Helper) Minimize() {
	h.mu.Lock()
	waiting := h.waiting
	h.mu.Unlock()
	// Gösteride pencere izlenir: küçültülmez.
	if waiting != "" || h.showing() != nil {
		return
	}
	if err := setWindowState(h, browser.WindowStateMinimized); err != nil {
		slog.Debug("yardımcı penceresi küçültülemedi", "err", err)
	}
}

// showWindow müşaviri gerektiren adımda pencereyi geri açıp öne getirir.
func (h *Helper) showWindow() {
	if err := setWindowState(h, browser.WindowStateNormal); err != nil {
		slog.Debug("yardımcı penceresi öne getirilemedi", "err", err)
	}
}

// PlaceWindow açık yardımcı penceresini verilen yere koyar ve öne getirir
// (canlı izleme: uygulamanın yanında). Pencere sonra açılırsa yine orada açılır.
func (h *Helper) PlaceWindow(r *Rect) {
	if r == nil || r.Width <= 0 || r.Height <= 0 {
		return
	}
	if err := h.NeedWindow(context.Background()); err != nil {
		slog.Warn("Luca penceresi açılamadı", "err", ErrorDetail(err))
		return
	}
	h.mu.Lock()
	h.Opts.Window = r
	tab, main := h.tab, h.mainID
	h.mu.Unlock()
	if tab == nil || h.Opts.Headless || h.windowless() {
		return
	}
	h.showWindow()
	ctx, cancel := context.WithTimeout(tab, aliveTimeout)
	defer cancel()
	w, err := chromedp.CallBrowser(ctx, browser.GetWindowForTarget, browser.GetWindowForTargetParams{TargetID: main})
	if err == nil {
		left, top := int64(r.X), int64(r.Y)
		_, err = chromedp.CallBrowser(ctx, browser.SetWindowBounds, browser.SetWindowBoundsParams{
			WindowID: w.WindowID,
			Bounds:   &browser.Bounds{Left: &left, Top: &top, Width: int64(r.Width), Height: int64(r.Height)},
		})
	}
	if err != nil {
		slog.Debug("yardımcı penceresi yerleştirilemedi", "err", err)
	}
}
