package helper

import (
	"sync/atomic"
	"testing"

	"github.com/chromedp/cdproto/target"
)

// Gizli çalışma yalnız kayıtlı hesapla girilebiliyorsa; pencere istenince kalkar.
func TestWantHidden(t *testing.T) {
	m := &Map{}
	m.Session.Login = LoginMap{UserInput: "#a", PasswordInput: "#b", Submit: "#c"}
	h := New(m, Options{}, nil)
	h.SetHidden(true)
	if h.wantHidden() {
		t.Fatal("kayıtlı giriş yokken elle giriş için pencere gerekir")
	}
	if err := h.SetCredentials(Credentials{User: "ali", Password: "s1"}); err != nil {
		t.Fatal(err)
	}
	if !h.wantHidden() {
		t.Fatal("kayıtlı girişle gizli çalışmalı")
	}
	h.NeedWindow()
	if h.wantHidden() {
		t.Fatal("pencere istendi")
	}
	h.SetHidden(true)
	h.MarkCredentialsRejected()
	if h.wantHidden() {
		t.Fatal("reddedilen hesapta giriş elle yapılır")
	}
}

// Pencere giriş kodunda gizli kalır, insanın Luca'da işi varsa görünür ve işi
// bitince yeniden gizlenir. Tarayıcı bu arada yeniden başlamaz.
func TestWindowShownOnlyWhenNeeded(t *testing.T) {
	var covered atomic.Int32
	old := concealWindows
	t.Cleanup(func() { concealWindows = old })
	concealWindows = func(int, func()) func(bool) {
		covered.Add(1)
		return func(bool) { covered.Add(-1) }
	}
	fl := newFakeLuca(t)
	h := newTestHelper(t, fl, make(chan Event, 64))
	if err := h.SetCredentials(Credentials{User: "ali", Password: "s1"}); err != nil {
		t.Fatal(err)
	}
	if err := h.Open(); err != nil {
		t.Fatal(err)
	}
	h.Opts.Headless = false // sayfa yine başsız; yalnız pencere kararları denenir
	h.SetHidden(true)
	h.conceal()
	h.conceal()
	job := func(name string, hidden bool) {
		t.Helper()
		want := map[bool]int32{true: 1}[hidden]
		wait(t, h, name, func(s State) bool { return s.Hidden == hidden && covered.Load() == want })
	}
	job("gizli", true)
	tab := h.tab
	h.setWaiting("login_code", msgLoginCaptcha)
	if !h.concealed() {
		t.Fatal("kod HAKAN'da yazılır; pencere açılmamalı")
	}
	h.setWaiting("upload_confirm", "")
	job("onay Luca'da", false)
	h.setWaiting("", "")
	job("iş bitti", true)
	if err := h.ShowLuca(true); err != nil {
		t.Fatal(err)
	}
	job("kullanıcı istedi", false)
	h.setWaiting("upload_confirm", "")
	h.setWaiting("", "")
	h.settleWindow()
	job("kullanıcı istediyse kalır", false)
	if err := h.ShowLuca(false); err != nil {
		t.Fatal(err)
	}
	job("gizlendi", true)
	if h.tab != tab {
		t.Fatal("tarayıcı yeniden başlamamalı")
	}
	h.showFor("upload_confirm")
	if !h.concealed() {
		t.Fatal("geç kalan istek gizlenen pencereyi açmamalı")
	}
	stray := &target.Info{TargetID: "x", Type: "page", URL: "https://ornek.com/"}
	if !h.strayPage(stray) {
		t.Error("dışarıdan gelen bağlantı kullanıcının tarayıcısına gitmeli")
	}
	stray.OpenerID = h.mainID
	if h.strayPage(stray) {
		t.Error("Luca'nın açtığı sayfa aktarılmaz")
	}
	h.Close()
	if covered.Load() != 0 {
		t.Error("tarayıcı kapanınca gizleyici bırakılmalı")
	}
}
