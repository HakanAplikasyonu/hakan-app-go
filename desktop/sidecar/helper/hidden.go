package helper

// Gizli çalışma: Luca, ekranda pencere açılmadan çalışır. Müşavirin gördüğü
// tek şey HAKAN'dır; Luca kod isterse resim HAKAN'da çıkar (code.go).
//
// Pencere yalnız gerçekten gerektiğinde açılır: kullanıcı "Luca'yı göster"
// derse, giriş elle yapılacaksa, kılavuz ya da ekran tanıtma çalışıyorsa, ya da
// Luca'ya dosya yüklenecekse (onay ve kod Luca'nın kendi ekranındadır). Gizli ile
// görünür arasında geçerken tarayıcı yeniden başlar; açık Luca oturumu taşınır,
// kod ikinci kez sorulmaz.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/storage"
	"github.com/chromedp/chromedp"
)

// errNeedWindow giriş elle yapılacak ama tarayıcı gizli.
var errNeedWindow = fmt.Errorf("%w: giriş için Luca penceresi gerekiyor", ErrLoginTimeout)

// carry tarayıcı yeniden başlarken taşınan oturum.
type carry struct {
	cookies []*network.Cookie
	url     string
}

// SetHidden tercihi: Luca gizli mi çalışsın. Açık tarayıcıyı değiştirmez.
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

// windowless açık tarayıcının penceresi yok.
func (h *Helper) windowless() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.tab != nil && h.headless
}

// wantHeadless yeni açılacak tarayıcı gizli mi: yalnız kayıtlı hesapla girilebiliyorsa.
func (h *Helper) wantHeadless() bool {
	h.mu.Lock()
	want := h.hidden && !h.window
	h.mu.Unlock()
	if h.Opts.Headless || !want {
		return h.Opts.Headless
	}
	li := h.LoginInfo()
	return li.Saved && li.Supported && !li.Rejected
}

// NeedWindow bundan sonrası için görünür pencere ister. Tarayıcı gizliyse
// oturumuyla birlikte görünür olarak yeniden açılır. Sayfada iş sürerken
// çağrılmaz.
func (h *Helper) NeedWindow(ctx context.Context) error {
	if !h.windowless() || h.Opts.Headless {
		h.mu.Lock()
		h.window = true
		h.mu.Unlock()
		return nil
	}
	return h.switchWindow(ctx, true)
}

// ShowLuca "Luca'yı göster" / "Luca'yı gizle". Bir iş sayfayı kullanıyorsa ErrBusy.
func (h *Helper) ShowLuca(ctx context.Context, show bool) error {
	release, err := h.Hold(ctx, time.Second)
	if err != nil {
		return err
	}
	defer release()
	if show {
		if err := h.NeedWindow(ctx); err != nil {
			return err
		}
		if err := h.Open(); err != nil {
			return err
		}
		return nil
	}
	h.mu.Lock()
	open, headless := h.tab != nil, h.headless
	h.mu.Unlock()
	if !open || headless {
		h.mu.Lock()
		h.window = false
		h.mu.Unlock()
		return nil
	}
	return h.switchWindow(ctx, false)
}

// switchWindow tarayıcıyı öteki biçimde, aynı Luca oturumuyla yeniden açar.
func (h *Helper) switchWindow(ctx context.Context, window bool) error {
	var c carry
	err := h.withOp(ctx, func(ctx context.Context) error {
		res, err := chromedp.CallBrowser(ctx, storage.GetCookies, storage.GetCookiesParams{})
		if err != nil {
			return err
		}
		hosts := h.CurrentMap().AllowedHosts
		// Yarım kalmış giriş taşınmaz: Luca onunla ikinci girişte hata verir.
		in, err := h.loggedIn(ctx)
		if err != nil {
			return nil
		}
		if !in {
			if in, _ = exists(ctx, h.CurrentMap().Session.portal()); !in {
				return nil
			}
		}
		for _, k := range res.Cookies {
			if k != nil && hostAllowed(hosts, strings.TrimPrefix(k.Domain, ".")) {
				c.cookies = append(c.cookies, k)
			}
		}
		c.url, _ = chromedp.Run(ctx, chromedp.Location())
		return nil
	})
	if err != nil && !errors.Is(err, ErrOutsideHost) {
		return err
	}
	h.Close()
	h.mu.Lock()
	h.window, h.carried = window, &c
	h.mu.Unlock()
	// Eski tarayıcı profili bir an daha tutabilir.
	for start := time.Now(); ; {
		_, err = h.ensureOpen()
		if !errors.Is(err, ErrProfileLocked) || time.Since(start) > 10*time.Second {
			break
		}
		if serr := sleep(ctx, 300*time.Millisecond); serr != nil {
			return serr
		}
	}
	if err != nil {
		return err
	}
	if in, err := h.inLuca(ctx); err == nil && in {
		h.sessionSeen()
	}
	return nil
}

// startAt yeni tarayıcının ilk sayfası: taşınan oturum varsa kaldığı yer.
func (h *Helper) startAt(ctx context.Context, start string) string {
	h.mu.Lock()
	c := h.carried
	h.carried = nil
	h.mu.Unlock()
	if c == nil || len(c.cookies) == 0 {
		return start
	}
	params := make([]*network.CookieParam, 0, len(c.cookies))
	for _, k := range c.cookies {
		p := &network.CookieParam{Name: k.Name, Value: k.Value, Path: k.Path, Secure: k.Secure,
			HTTPOnly: k.HTTPOnly, SameSite: k.SameSite, Priority: k.Priority, SourceScheme: k.SourceScheme, SourcePort: k.SourcePort}
		// Yalnız kendi alanının çerezi öyle kalır: alan adıyla yazılırsa Luca
		// aynı adla ikinci bir oturum çerezi görür.
		if strings.HasPrefix(k.Domain, ".") {
			p.Domain = k.Domain
		} else {
			scheme := "http"
			if k.Secure || k.SourceScheme == network.CookieSourceSchemeSecure {
				scheme = "https"
			}
			p.URL = scheme + "://" + k.Domain + k.Path
		}
		if !k.Session {
			p.Expires = cdp.TimeSinceEpoch(k.Expires)
		}
		params = append(params, p)
	}
	if _, err := chromedp.CallBrowser(ctx, storage.SetCookies, storage.SetCookiesParams{Cookies: params}); err != nil {
		slog.Warn("Luca oturumu yeni pencereye taşınamadı", "err", ErrorDetail(err))
		return start
	}
	if c.url != "" && urlAllowed(h.CurrentMap().AllowedHosts, c.url) {
		return c.url
	}
	return start
}
