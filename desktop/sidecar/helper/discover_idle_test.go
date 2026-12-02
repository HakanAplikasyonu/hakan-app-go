package helper

import (
	"strings"
	"testing"
	"time"
)

// Ekran tanıtma işlemsiz kalınca kendiliğinden kapanır; gönderilmemiş
// ekranlar silinmez, tanıtma yeniden açılınca geri gelir; kapanış
// kullanıcıya bildirilir. Heartbeat durumu tanıtmayı gösterir.
func TestDiscoveryIdleClosesAndKeepsScreens(t *testing.T) {
	oldIdle, oldCheck := discoveryIdle, discoveryIdleCheck
	discoveryIdle, discoveryIdleCheck = 50*time.Millisecond, 10*time.Millisecond
	defer func() { discoveryIdle, discoveryIdleCheck = oldIdle, oldCheck }()

	m, err := DefaultLucaMap()
	if err != nil {
		t.Fatal(err)
	}
	r := NewRunner(New(m, Options{}, nil), TaskClient{}, nil, func() string { return "" }, t.TempDir(), nil)
	d := &discovery{active: true, site: SiteLuca, screens: map[string]Screen{"home": {Step: "home"}}, lastAct: time.Now()}
	r.mu.Lock()
	r.disc = d
	r.mu.Unlock()
	if _, disc, _, _ := r.HeartbeatState(); !disc {
		t.Fatal("heartbeat tanıtmayı göstermeli")
	}
	done := make(chan struct{})
	go func() {
		r.watchDiscoveryIdle(d)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("işlemsiz tanıtma kapanmadı")
	}
	st := r.Status()
	if st.Discovery != nil || !strings.Contains(st.DiscoveryNotice, "1 ekran") {
		t.Fatalf("durum = %+v", st)
	}
	if _, disc, _, _ := r.HeartbeatState(); disc {
		t.Fatal("kapanınca heartbeat tanıtmayı göstermemeli")
	}

	// Yeniden açılınca kaydedilen ekran geri gelir, bildirim silinir.
	if err := r.StartDiscovery(SiteLuca); err != nil {
		t.Fatal(err)
	}
	st = r.Status()
	if st.Discovery == nil || st.DiscoveryNotice != "" {
		t.Fatalf("yeniden açılış = %+v", st)
	}
	saved := false
	for _, s := range st.Discovery.Steps {
		if s.Key == "home" && s.Captured {
			saved = true
		}
	}
	if !saved {
		t.Fatalf("kaydedilen ekran geri gelmeli: %+v", st.Discovery.Steps)
	}
	r.StopDiscovery()
}

// İşlem yapılan tanıtma kapanmaz.
func TestDiscoveryActivityKeepsItOpen(t *testing.T) {
	oldIdle, oldCheck := discoveryIdle, discoveryIdleCheck
	discoveryIdle, discoveryIdleCheck = 80*time.Millisecond, 10*time.Millisecond
	defer func() { discoveryIdle, discoveryIdleCheck = oldIdle, oldCheck }()
	m, err := DefaultLucaMap()
	if err != nil {
		t.Fatal(err)
	}
	r := NewRunner(New(m, Options{}, nil), TaskClient{}, nil, func() string { return "" }, t.TempDir(), nil)
	d := &discovery{active: true, site: SiteLuca, screens: map[string]Screen{}, lastAct: time.Now()}
	r.mu.Lock()
	r.disc = d
	r.mu.Unlock()
	go r.watchDiscoveryIdle(d)
	for i := 0; i < 10; i++ {
		time.Sleep(20 * time.Millisecond)
		r.touchDiscovery()
	}
	if r.Status().Discovery == nil {
		t.Fatal("işlem yapılırken tanıtma kapanmamalı")
	}
	r.StopDiscovery()
}
