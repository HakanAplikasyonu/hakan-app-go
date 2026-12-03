package helper

import "testing"

// Luca girişe sunucu hatası verirse temiz sayfada bir kez daha denenir; ikinci
// hatada durulur, parola üçüncü kez gönderilmez.
func TestServerErrorOnLoginRetriesOnce(t *testing.T) {
	for _, c := range []struct {
		fails, left int
		signedIn    bool
	}{{1, 0, true}, {3, 1, false}} {
		fl := newFakeLuca(t)
		fl.wantLogin, fl.failLogins = "s1", c.fails
		h := newTestHelper(t, fl, make(chan Event, 64))
		if err := h.SetCredentials(Credentials{User: "ali", Password: "s1"}); err != nil {
			t.Fatal(err)
		}
		if err := h.Open(); err != nil {
			t.Fatal(err)
		}
		_ = h.SignIn(testCtx(t))
		s := h.State()
		fl.mu.Lock()
		left := fl.failLogins
		fl.mu.Unlock()
		if s.SignedIn != c.signedIn || left != c.left || h.LoginInfo().Rejected || (!c.signedIn && s.Waiting != "login") {
			t.Errorf("%d hata: %+v, kalan %d", c.fails, s, left)
		}
		h.Close()
	}
}

// Kod kabul edilince Luca yüklenirken kullanıcıdan bir şey istenmez ve pencere
// değiştirilemez.
func TestWindowStaysWhileEntering(t *testing.T) {
	fl := newFakeLuca(t)
	events := make(chan Event, 64)
	h := newTestHelper(t, fl, events)
	r, _ := newTestRunner(t, h, &fakeAPI{}, events)
	if err := h.Open(); err != nil {
		t.Fatal(err)
	}
	h.setWaiting("login_code", msgLoginCaptcha)
	h.markEntering()
	if s := h.State(); !s.SigningIn || s.Waiting != "" {
		t.Fatalf("%+v", s)
	}
	if err := r.ShowLuca(testCtx(t), false, false); err != ErrBusy {
		t.Fatalf("giriş sürerken pencere değişmemeli: %v", err)
	}
	h.sessionSeen()
	if s := h.State(); s.SigningIn || !s.SignedIn {
		t.Fatalf("%+v", s)
	}
}
