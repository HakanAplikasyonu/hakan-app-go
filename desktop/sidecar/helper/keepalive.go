package helper

// Luca oturumu yaklaşık 30 dakika işlem yapılmazsa biter; bitmeden iki dakika
// önce "Yenile" düğmeli bir pencere çıkar. Yardımcı o düğmeye basar ki müşavir
// gün içinde kodu bir kez yazsın. Bir iş günüyle sınırlıdır: unutulan bilgisayar
// Luca'da günlerce açık kalmaz.

import (
	"context"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/notes"
	"github.com/chromedp/chromedp"
)

// Luca iki pencereyi de üst sayfada değil, çalışma ekranının çerçevesinde açar
// (gerçek Luca, Aralık 2026); üst sayfa yalnız yedektir.
const (
	lucaRenew = "iframe >> #yenile_window button:text('Yenile') || frame >> #yenile_window button:text('Yenile') || " +
		"#yenile_window button:text('Yenile') || #yenile_window input[type='button']:text('Yenile')"
	lucaExpired = "iframe >> #parola_yenile_window || frame >> #parola_yenile_window || #parola_yenile_window"
	// keepAliveMax girişten sonra oturumun en çok uzatıldığı süre.
	keepAliveMax = 10 * time.Hour
)

// keepAliveEvery yoklama aralığı (testte kısalır).
var keepAliveEvery = 30 * time.Second

// expired Luca parolayı yeniden istiyor ya da sunucu oturumu tanımadı:
// arkadaki ekran dursa da oturum bitti.
func (h *Helper) expired(ctx context.Context) bool {
	h.mu.Lock()
	gone := h.serverOut
	h.mu.Unlock()
	return gone || focusShown(ctx, lucaExpired, false)
}

// sessionEnded oturumun bittiği görüldü; arayüz "girildi" demeyi bırakır.
// server: ekran açık görünse de Luca'nın sunucusu oturumu tanımıyor. Giriş
// sayfasına dönülünce (goStart) unutulur.
func (h *Helper) sessionEnded(server bool) {
	h.mu.Lock()
	was := h.signedIn
	h.signedIn = false
	h.serverOut = h.serverOut || server
	h.mu.Unlock()
	if was {
		h.Notify(Event{Kind: "running", Message: notes.Say("session_expired")})
	}
}

// loggedIn oturum açık mı.
func (h *Helper) loggedIn(ctx context.Context) (bool, error) {
	in, err := exists(ctx, h.CurrentMap().Session.LoggedIn)
	if err != nil || !in {
		return in, err
	}
	return !h.expired(ctx), nil
}

// goStart Luca'nın giriş adresine gider.
func (h *Helper) goStart(ctx context.Context) error {
	m := h.CurrentMap()
	start, err := m.Resolve(m.StartURL)
	if err != nil {
		return err
	}
	nctx, cancel := context.WithTimeout(ctx, h.Opts.ReadyTimeout)
	defer cancel()
	_ = chromedp.Do(nctx, chromedp.Navigate(start))
	h.mu.Lock()
	h.serverOut = false
	h.mu.Unlock()
	return ctx.Err()
}

func (h *Helper) keepAlive(tab context.Context) {
	tick := time.NewTicker(keepAliveEvery)
	defer tick.Stop()
	for {
		select {
		case <-tab.Done():
			return
		case <-tick.C:
		}
		h.mu.Lock()
		same, in, at := h.tab == tab, h.signedIn, h.signedAt
		h.mu.Unlock()
		if !same {
			return
		}
		if !in {
			continue
		}
		// Meşgulse (görev sürüyor) oturum zaten kullanılıyor.
		_ = h.tryOp(tab, func(ctx context.Context) error {
			if h.expired(ctx) {
				h.sessionEnded(false)
				return nil
			}
			if time.Since(at) < keepAliveMax && focusShown(ctx, lucaRenew, false) {
				return clickJS(ctx, lucaRenew)
			}
			return nil
		})
	}
}
