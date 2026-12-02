package helper

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

// "Luca penceresini yeniden aç" görev çalışırken reddedilir (ErrBusy);
// sayfa işi ops kilidini tutarken de.
func TestReopenRefusedWhileBusy(t *testing.T) {
	m, err := DefaultLucaMap()
	if err != nil {
		t.Fatal(err)
	}
	h := New(m, Options{}, nil)
	r := NewRunner(h, TaskClient{}, nil, func() string { return "" }, t.TempDir(), nil)
	r.setCurrent(&CurrentTask{TaskUUID: "t1", Kind: "luca_bulk_export"})
	if err := r.ReopenLuca(context.Background()); !errors.Is(err, ErrBusy) {
		t.Fatalf("görev çalışırken ErrBusy beklenir: %v", err)
	}
	h.ops.Lock()
	defer h.ops.Unlock()
	if err := h.Reopen(context.Background()); !errors.Is(err, ErrBusy) {
		t.Fatalf("ops kilidi tutulurken ErrBusy beklenir: %v", err)
	}
}

// Kilitli profil: ikinci tarayıcı örneği hemen çıkınca sade ileti.
func TestProfileLockedMessage(t *testing.T) {
	dir := t.TempDir()
	if profileLocked(dir) {
		t.Fatal("boş profil kilitli sayılmamalı")
	}
	if err := os.WriteFile(filepath.Join(dir, "SingletonLock"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !profileLocked(dir) {
		t.Fatal("SingletonLock varken kilitli sayılmalı")
	}
	if discoveryOpenMessage(ErrProfileLocked) != msgProfileLocked {
		t.Fatal("keşif iletisi")
	}
	r := &Runner{}
	r.setBrowserErr(ErrProfileLocked)
	if r.browserErr != msgProfileLocked {
		t.Fatalf("uyarı = %q", r.browserErr)
	}
}

// Sekme kayıtlı ama tarayıcı ölü (bağlam bitmiş): Open eski durumu
// temizler ve yeni pencere açar.
func TestOpenDeadTabReopens(t *testing.T) {
	fl := newFakeLuca(t)
	h := newTestHelper(t, fl, make(chan Event, 64))
	dead, cancel := context.WithCancel(context.Background())
	cancel()
	var cancels int
	h.mu.Lock()
	h.tab = dead
	h.tabCancel = func() { cancels++ }
	h.allocCancel = func() { cancels++ }
	h.page, h.pageID = dead, "eski"
	h.mu.Unlock()
	if err := h.Open(); err != nil {
		t.Fatal(err)
	}
	h.mu.Lock()
	tab, pageID := h.tab, h.pageID
	h.mu.Unlock()
	if tab == nil || tab == dead || tab.Err() != nil {
		t.Fatal("yeni pencere açılmalı")
	}
	if cancels != 2 || pageID != "" {
		t.Fatalf("eski durum temizlenmeli: cancels=%d page=%q", cancels, pageID)
	}
<<<<<<< HEAD
	if loc := location(t, tab); !onLuca(h, loc) {
=======
	if loc := location(t, tab); !urlAllowed(h.CurrentMap().AllowedHosts, loc) {
>>>>>>> refs/remotes/origin/main
		t.Fatalf("yeni pencere Luca'ya gitmeli: %q", loc)
	}

	// Canlı ama yanıt vermiyor: yine yeniden açılır.
	old := tabAlive
	tabAlive = func(context.Context) bool { return false }
	if err := h.Open(); err != nil {
		tabAlive = old
		t.Fatal(err)
	}
	tabAlive = old
	h.mu.Lock()
	again := h.tab
	h.mu.Unlock()
	if again == nil || again == tab || tab.Err() == nil {
		t.Fatal("yanıt vermeyen tarayıcı kapatılıp yeni pencere açılmalı")
	}
}

// Pencere canlı ama Luca sekmesi yok: Open (keşif / görev başı) ve
// "Luca penceresini yeniden aç" başlangıç adresine gider.
func TestOpenLiveWithoutLucaTabNavigates(t *testing.T) {
	fl := newFakeLuca(t)
	h := newTestHelper(t, fl, make(chan Event, 64))
	if err := h.Open(); err != nil {
		t.Fatal(err)
	}
	h.mu.Lock()
	tab := h.tab
	h.mu.Unlock()
	blank := func() {
		ctx, cancel := context.WithTimeout(tab, 5*time.Second)
		defer cancel()
		if err := chromedp.Do(ctx, chromedp.Navigate("about:blank")); err != nil {
			t.Fatal(err)
		}
<<<<<<< HEAD
		if loc := location(t, tab); webPage(loc) {
=======
		if loc := location(t, tab); urlAllowed(h.CurrentMap().AllowedHosts, loc) {
>>>>>>> refs/remotes/origin/main
			t.Fatalf("sekme Luca dışında olmalı: %q", loc)
		}
	}
	blank()
	if err := h.Open(); err != nil {
		t.Fatal(err)
	}
	h.mu.Lock()
	same := h.tab == tab
	h.mu.Unlock()
	if !same {
		t.Fatal("canlı pencere yeniden açılmamalı")
	}
<<<<<<< HEAD
	if loc := location(t, tab); !onLuca(h, loc) {
=======
	if loc := location(t, tab); !urlAllowed(h.CurrentMap().AllowedHosts, loc) {
>>>>>>> refs/remotes/origin/main
		t.Fatalf("Open Luca'ya gitmeli: %q", loc)
	}

	blank()
	if err := h.Reopen(testCtx(t)); err != nil {
		t.Fatal(err)
	}
<<<<<<< HEAD
	if loc := location(t, tab); !onLuca(h, loc) {
=======
	if loc := location(t, tab); !urlAllowed(h.CurrentMap().AllowedHosts, loc) {
>>>>>>> refs/remotes/origin/main
		t.Fatalf("Reopen Luca'ya gitmeli: %q", loc)
	}
}

func location(t *testing.T, tab context.Context) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(tab, 5*time.Second)
	defer cancel()
	loc, err := chromedp.Run(ctx, chromedp.Location())
	if err != nil {
		t.Fatal(err)
	}
	return loc
}
<<<<<<< HEAD

// onLuca adres izinli bir web sayfası mı (about:blank sayılmaz).
func onLuca(h *Helper, loc string) bool {
	return webPage(loc) && urlAllowed(h.CurrentMap().AllowedHosts, loc)
}
=======
>>>>>>> refs/remotes/origin/main
