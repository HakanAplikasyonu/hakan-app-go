package helper

// Kod kabul edildikten sonra Luca'nın açılması sürer: ortak sayfa gelir, Luca'nın
// düğmesine basılır, Luca yeni pencerede yüklenir. Bu arada kullanıcıdan bir şey
// istenmez ve pencere değiştirilmez; yarım oturumla ikinci giriş Luca'da sunucu
// hatası verir.

import (
	"context"
	"strings"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/notes"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/storage"
	"github.com/chromedp/chromedp"
)

var msgEntering = notes.Say("luca_opening")

// markEntering giriş kabul edildi, Luca açılıyor.
func (h *Helper) markEntering() {
	h.mu.Lock()
	h.enteringUntil = time.Now().Add(h.Opts.ReadyTimeout)
	h.mu.Unlock()
	h.setWaiting("", msgEntering)
}

func (h *Helper) entering() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.enteringLocked()
}

func (h *Helper) enteringLocked() bool {
	return h.tab != nil && !h.signedIn && time.Now().Before(h.enteringUntil)
}

// serverFailed Luca sayfa yerine sunucu hatası (5xx) gösterdi.
func serverFailed(ctx context.Context) bool {
	bad, err := chromedp.Run(ctx, chromedp.Evaluate[bool](
		`/^\s*(error\s+)?5\d\d\b|internal server error|bad gateway|service unavailable/i.test(document.title)`))
	return err == nil && bad
}

// restartLogin yarım kalmış oturumu bırakıp giriş sayfasını baştan açar.
func (h *Helper) restartLogin(ctx context.Context) error {
	res, err := chromedp.CallBrowser(ctx, storage.GetCookies, storage.GetCookiesParams{})
	if err != nil {
		return err
	}
	hosts := h.CurrentMap().AllowedHosts
	for _, k := range res.Cookies {
		if k == nil || !k.Session || !hostAllowed(hosts, strings.TrimPrefix(k.Domain, ".")) {
			continue
		}
		if _, err := chromedp.Call(ctx, network.DeleteCookies, network.DeleteCookiesParams{Name: k.Name, Domain: k.Domain, Path: k.Path}); err != nil {
			return err
		}
	}
	return h.goStart(ctx)
}
