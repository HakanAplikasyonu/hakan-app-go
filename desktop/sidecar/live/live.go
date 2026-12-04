// Package live, sunucudaki değişiklikleri anında öğrenir (#1034): yardımcı,
// bu bilgisayarın kanalını (`agent:{uuid}`) dinler. Olay yalnız "değişti"
// der; veri her zaman API'den okunur.
//
// Anlık bağlantı tek yol değildir: yoksa (kurum ağı WebSocket'i engelliyor,
// sunucu yeniden başlıyor) yoklama bugünkü sıklığıyla sürer ve kullanıcıya
// hata gösterilmez.
package live

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math/rand/v2"
	"net/url"
	"sync"
	"sync/atomic"
	"time"

	centrifuge "github.com/centrifugal/centrifuge-go"
)

// Sunucunun olayları (backend/internal/modules/agents/live).
const (
	TasksChanged     = "desktop.tasks_changed"
	TransfersChanged = "desktop.transfers_changed"
	SettingsChanged  = "desktop.settings_changed"
	AgentsChanged    = "desktop.agents_changed"
	// Resync sunucudan gelmez: bağlantı yeni kuruldu, koptu ya da bilgisayar
	// uykudan uyandı. Arada kaçan olaylar için her şey bir kez okunur.
	Resync = "resync"
)

// Süreler (testte kısalır).
const (
	checkEvery = 5 * time.Second
	// wakeGap duvar saati bu kadar atladıysa bilgisayar uykudaydı.
	wakeGap  = 30 * time.Second
	retryMin = 5 * time.Second
	retryMax = 5 * time.Minute
	// disabledRetry sunucuda anlık bağlantı kapalıysa sonraki deneme.
	disabledRetry = 15 * time.Minute
	// dropSpread bağlantı kopunca yoklamaya dönüş bu süreye yayılır: sunucu
	// yeniden başlarken bütün bilgisayarlar aynı anda sormaz.
	dropSpread   = 10 * time.Second
	tokenTimeout = 20 * time.Second
)

// ErrDisabled sunucuda anlık bağlantı kapalı.
var ErrDisabled = errors.New("live: sunucuda kapalı")

// ErrDenied oturum yok ya da bu bilgisayarın kanalına yetki yok.
var ErrDenied = errors.New("live: yetki yok")

// API kısa ömürlü belirteçleri verir.
type API interface {
	RealtimeConnection(ctx context.Context) (token, wsURL string, err error)
	RealtimeSubscription(ctx context.Context, channel string) (token string, err error)
}

// Follower bu bilgisayarın kanalını dinler.
type Follower struct {
	API API
	// AgentUUID kayıtlı bilgisayar; oturum ya da kayıt yoksa boş.
	AgentUUID func() string
	// OnEvent olay türüyle çağrılır; hızlı dönmelidir.
	OnEvent func(event string)
	// OnState bağlantı kurulunca ya da kopunca çağrılır (isteğe bağlı).
	OnState func(connected bool)
	Log     *slog.Logger

	connected atomic.Bool

	// Testte kısalan süreler; sıfırsa paket değerleri.
	check, spread, retry time.Duration
	now                  func() time.Time
}

// Connected anlık bağlantı şu an kurulu mu (yoklama seyrekleşebilir).
func (f *Follower) Connected() bool { return f.connected.Load() }

func or(d, def time.Duration) time.Duration {
	if d > 0 {
		return d
	}
	return def
}

func (f *Follower) setConnected(on bool) {
	if f.connected.Swap(on) != on && f.OnState != nil {
		f.OnState(on)
	}
}

// Loop bağlam bitene kadar dinler.
func (f *Follower) Loop(ctx context.Context) {
	if f.Log == nil {
		f.Log = slog.New(slog.DiscardHandler)
	}
	if f.now == nil {
		f.now = time.Now
	}
	first := or(f.retry, retryMin)
	pause := first
	for ctx.Err() == nil {
		agent := f.AgentUUID()
		if agent == "" {
			pause = first
			if !sleep(ctx, or(f.check, checkEvery)) {
				return
			}
			continue
		}
		worked, err := f.follow(ctx, agent)
		if ctx.Err() != nil {
			return
		}
		if worked {
			pause = first
		}
		wait := pause
		pause = min(pause*2, retryMax)
		if errors.Is(err, ErrDisabled) {
			wait = disabledRetry
		}
		f.Log.Debug("anlık bağlantı yok, yoklama sürüyor", "err", err, "wait", wait.String())
		if !sleep(ctx, wait+rand.N(wait/2+1)) { //nolint:gosec // G404: sır değil
			return
		}
	}
}

// follow bağlanır ve bilgisayar kaydı, oturum ya da yetki değişene kadar
// dinler. worked: bu sürede bağlantı en az bir kez kuruldu. Geçici kopmaları
// istemci kendi artan aralığıyla yeniden dener.
func (f *Follower) follow(ctx context.Context, agent string) (worked bool, err error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	token, wsURL, err := f.connection(ctx)
	if err != nil {
		return false, err
	}
	if !safeURL(wsURL) {
		return false, errors.New("live: WebSocket adresi wss olmalı")
	}
	client := centrifuge.NewJsonClient(wsURL, centrifuge.Config{
		Token: token, Name: "hakan-desktop",
		GetToken: func(centrifuge.ConnectionTokenEvent) (string, error) {
			t, _, err := f.connection(ctx)
			return t, sdkError(err)
		},
		HandshakeTimeout: 15 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 5 * time.Second,
		MinReconnectDelay: time.Second, MaxReconnectDelay: time.Minute,
	})
	defer client.Close()
	defer f.setConnected(false)

	ended := make(chan error, 1)
	end := func(err error) {
		select {
		case ended <- err:
		default:
		}
	}
	client.OnDisconnected(func(e centrifuge.DisconnectedEvent) { end(errors.New("live: " + e.Reason)) })

	channel := "agent:" + agent
	sub, err := client.NewSubscription(channel, centrifuge.SubscriptionConfig{
		GetToken: func(centrifuge.SubscriptionTokenEvent) (string, error) {
			tctx, cancel := context.WithTimeout(ctx, tokenTimeout)
			defer cancel()
			t, err := f.API.RealtimeSubscription(tctx, channel)
			return t, sdkError(err)
		},
		MinResubscribeDelay: time.Second, MaxResubscribeDelay: time.Minute,
	})
	if err != nil {
		return false, err
	}
	var ok atomic.Bool
	sub.OnSubscribed(func(centrifuge.SubscribedEvent) {
		ok.Store(true)
		f.setConnected(true)
		f.OnEvent(Resync)
	})
	sub.OnSubscribing(func(centrifuge.SubscribingEvent) {
		if !f.connected.Load() {
			return
		}
		f.setConnected(false)
		// Uzun yoklama beklemesindeki döngüler kısa aralığa dönsün.
		go func() {
			if sleep(ctx, rand.N(or(f.spread, dropSpread))) && !f.connected.Load() { //nolint:gosec // G404: sır değil
				f.OnEvent(Resync)
			}
		}()
	})
	sub.OnUnsubscribed(func(e centrifuge.UnsubscribedEvent) { end(errors.New("live: " + e.Reason)) })
	sub.OnPublication(func(e centrifuge.PublicationEvent) {
		var ev struct {
			Type string `json:"type"`
		}
		if json.Unmarshal(e.Data, &ev) != nil {
			return
		}
		switch ev.Type {
		case TasksChanged, TransfersChanged, SettingsChanged, AgentsChanged:
			f.OnEvent(ev.Type)
		}
	})
	if err := sub.Subscribe(); err != nil {
		return false, err
	}
	// İlk deneme başarısız olsa da istemci yeniden dener.
	_ = client.Connect()

	tick := time.NewTicker(or(f.check, checkEvery))
	defer tick.Stop()
	last := f.now().Round(0)
	for {
		select {
		case <-ctx.Done():
			return ok.Load(), ctx.Err()
		case err := <-ended:
			return ok.Load(), err
		case <-tick.C:
		}
		if f.AgentUUID() != agent {
			return ok.Load(), nil
		}
		// Round(0): tek yönlü saat uykuda durur, duvar saati durmaz.
		now := f.now().Round(0)
		slept := now.Sub(last) > wakeGap
		last = now
		if slept {
			// Uykudan önceki bağlantı büyük olasılıkla ölü; yenisi kurulunca
			// Resync gelir, kurulamazsa yoklama zaten çalışır.
			f.OnEvent(Resync)
			return true, nil
		}
	}
}

func (f *Follower) connection(ctx context.Context) (token, wsURL string, err error) {
	ctx, cancel := context.WithTimeout(ctx, tokenTimeout)
	defer cancel()
	return f.API.RealtimeConnection(ctx)
}

// sdkError kalıcı ret istemciyi durdurur; diğer hatalar yeniden denenir.
func sdkError(err error) error {
	if errors.Is(err, ErrDenied) || errors.Is(err, ErrDisabled) {
		return centrifuge.ErrUnauthorized
	}
	return err
}

// safeURL uzak sunucuda yalnız şifreli bağlantı.
func safeURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return false
	}
	h := u.Hostname()
	return u.Scheme == "wss" || (u.Scheme == "ws" && (h == "localhost" || h == "127.0.0.1" || h == "::1"))
}

func sleep(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

// Nudge peş peşe gelen olayları birleştirir: fn, gap içinde en çok bir kez
// çalışır; aradaki çağrılar sonda bir kez daha çalıştırır.
type Nudge struct {
	Gap time.Duration
	Fn  func()

	mu      sync.Mutex
	last    time.Time
	waiting bool
}

// Call fn'i şimdi ya da aralık dolunca ayrı bir işte çalıştırır.
func (n *Nudge) Call() {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.waiting {
		return
	}
	n.waiting = true
	time.AfterFunc(max(0, n.Gap-time.Since(n.last)), func() {
		n.mu.Lock()
		n.waiting, n.last = false, time.Now()
		n.mu.Unlock()
		n.Fn()
	})
}
