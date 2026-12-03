package helper

import (
	"testing"
	"time"
)

// Luca kodu isterse pencere kullanıcıya kalır; kod yazılınca uyarı kalkar ve
// oturum açık görünür. Görev gerekmez.
func TestUserTypesCodeAtStart(t *testing.T) {
	fl := newFakeLuca(t)
	fl.wantLogin, fl.twoFactor = "s1", true
	events := make(chan Event, 64)
	h := newTestHelper(t, fl, events)
	h.Map.Session.Login.OTP = "#authenticator"
	r, _ := newTestRunner(t, h, &fakeAPI{}, events)
	if err := h.SetCredentials(Credentials{User: "ali", Password: "s1"}); err != nil {
		t.Fatal(err)
	}
	ctx := testCtx(t)
	if err := r.ReopenLuca(ctx); err != nil {
		t.Fatal(err)
	}
	wait(t, h, "kod istenmeli", func(s State) bool { return s.Waiting == "login_otp" })
	userJS(t, h, `document.getElementById("authenticator").value="4821";document.getElementById("dogrulama-gonder").click()`)
	wait(t, h, "oturum görülmeli", func(s State) bool { return s.SignedIn && s.Waiting == "" })
}

func wait(t *testing.T, h *Helper, name string, ok func(State) bool) {
	t.Helper()
	for end := time.Now().Add(20 * time.Second); !ok(h.State()); time.Sleep(50 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("%s: %+v", name, h.State())
		}
	}
}

// Gerçek Luca'nın sırası: parola, resimdeki kod, ortak giriş sayfası, yeni
// pencerede Luca. Kodu kullanıcı yazar; haritada alan yoksa da tanınır.
func TestPictureCodeLeadsToLuca(t *testing.T) {
	fl := newFakeLuca(t)
	fl.wantLogin, fl.codePage, fl.sso = "s1", true, true
	events := make(chan Event, 64)
	h := newTestHelper(t, fl, events)
	h.Map.Session.Login.Captcha = ""
	r, _ := newTestRunner(t, h, &fakeAPI{}, events)
	if err := h.SetCredentials(Credentials{User: "ali", Password: "s1"}); err != nil {
		t.Fatal(err)
	}
	if err := r.ReopenLuca(testCtx(t)); err != nil {
		t.Fatal(err)
	}
	wait(t, h, "kod istenmeli", func(s State) bool { return s.Waiting == "login_code" })
	userJS(t, h, `document.getElementById("captcha-input").value="4821";document.querySelector("input[type=button]").click()`)
	wait(t, h, "oturum görülmeli", func(s State) bool { return s.SignedIn && s.Waiting == "" })
}

// Reddedilen hesapla pencere her açıldığında yeniden denenmez (hesap
// kilitlenmesin).
func TestRejectedLoginNotRetried(t *testing.T) {
	fl := newFakeLuca(t)
	fl.wantLogin = "s1"
	h := newTestHelper(t, fl, make(chan Event, 64))
	if err := h.SetCredentials(Credentials{User: "ali", Password: "s2"}); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := h.Open(); err != nil {
			t.Fatal(err)
		}
		if err := h.SignIn(testCtx(t)); err != nil {
			t.Fatal(err)
		}
	}
	fl.mu.Lock()
	n := len(fl.passwords)
	fl.mu.Unlock()
	if n != 1 || !h.LoginInfo().Rejected || h.State().SignedIn {
		t.Fatalf("%d deneme, %+v, %+v", n, h.LoginInfo(), h.State())
	}
}

// Girişten sonra gelen ortak giriş sayfasından Luca'ya geçilir; Luca yeni
// pencerede açılır ve iş orada sürer. Yeniden "Luca'ya gir" açık oturumu
// bırakmaz, parolayı yinelemez.
func TestPortalLeadsToLuca(t *testing.T) {
	fl := newFakeLuca(t)
	fl.wantLogin, fl.sso = "s1", true
	h := newTestHelper(t, fl, make(chan Event, 64))
	if err := h.SetCredentials(Credentials{User: "ali", Password: "s1"}); err != nil {
		t.Fatal(err)
	}
	ctx := testCtx(t)
	if err := h.Open(); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := h.SignIn(ctx); err != nil || !h.State().SignedIn {
			t.Fatalf("%v %+v", err, h.State())
		}
		if err := h.EnsureSession(ctx); err != nil {
			t.Fatal(err)
		}
		if err := h.Reopen(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if in, err := h.SessionOpen(ctx); err != nil || !in {
		t.Fatalf("açık oturum bırakıldı: %v %v", in, err)
	}
	fl.mu.Lock()
	defer fl.mu.Unlock()
	if len(fl.passwords) != 1 {
		t.Fatalf("parola %d kez yazıldı", len(fl.passwords))
	}
}
