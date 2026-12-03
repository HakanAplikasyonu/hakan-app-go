package helper

// Kayıtlı Luca girişi (Rahat Aktarım gibi). Kullanıcı Luca müşteri no,
// kullanıcı adı ve şifresini masaüstünde BİR KEZ girer; kabuk (Rust) bunları
// işletim sistemi şifre kasasında (Windows Credential Manager / macOS
// Keychain) saklar ve sidecar her açılışta yalnızca belleğe verir
// (`helper.set_login`, ön yüze kapalı). Şifre sunucuya, günlüğe, dosyaya ya
// da hata metnine yazılmaz; değer tarayıcıya CDP çağrısının argümanı olarak
// gider, sayfa koduna gömülmez.
//
// Luca giriş ekranında CAPTCHA / güvenlik kodu çıkarsa yardımcı kodu ÇÖZMEZ:
// alanları doldurur, kodu kullanıcı yazıp girişe basar. Kayıtlı bilgi Luca'da
// reddedilirse yardımcı bir daha denemez (hesap kilitlenmesin); kullanıcı
// bilgileri yeniden kaydedene kadar girişi kendisi yapar.
//
// Paroladan sonra iki aşamalı doğrulama (Google / Microsoft Authenticator)
// kodu istenirse de kodu kullanıcı yazar: yardımcı kod alanına yalnızca
// odaklanır, kodu asla okumaz, yazmaz ve saklamaz.

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/chromedp/chromedp"
)

// Credentials kayıtlı Luca girişi. Yalnızca bellekte tutulur.
type Credentials struct {
	Customer string `json:"customer"`
	User     string `json:"user"`
	Password string `json:"password"`
}

// String şifreyi asla göstermez (yanlışlıkla %v ile yazılırsa).
func (c Credentials) String() string { return "Credentials{***}" }

// GoString %#v için de aynı.
func (c Credentials) GoString() string { return c.String() }

// LoginInfo arayüz için kayıtlı girişin durumu (değer içermez).
type LoginInfo struct {
	// Saved bu bilgisayarda kayıtlı giriş var (kabuk belleğe verdi).
	Saved bool `json:"saved"`
	// Rejected Luca kayıtlı bilgiyi kabul etmedi; yeniden kaydedilene kadar
	// yardımcı otomatik giriş denemez.
	Rejected bool `json:"rejected"`
	// Supported ekran haritasında giriş formu tanımlı (keşiften sonra).
	Supported bool `json:"supported"`
}

// Giriş bilgisi sınırları.
const (
	maxCustomerLen = 64
	maxUserLen     = 128
	maxSecretLen   = 256
)

// errLoginForm giriş formu doldurulamadı. Alttaki hata bilerek taşınmaz:
// hata metnine hiçbir giriş değeri karışmasın.
var errLoginForm = errors.New("luca giriş formu doldurulamadı")

// SetCredentials kayıtlı girişi belleğe alır (kabuk çağırır).
func (h *Helper) SetCredentials(c Credentials) error {
	c.Customer = strings.TrimSpace(c.Customer)
	c.User = strings.TrimSpace(c.User)
	if c.User == "" || c.Password == "" {
		return errors.New("kullanıcı adı ve şifre gerekli")
	}
	if len(c.Customer) > maxCustomerLen || len(c.User) > maxUserLen || len(c.Password) > maxSecretLen {
		return errors.New("giriş bilgisi çok uzun")
	}
	h.mu.Lock()
	h.creds = &c
	h.credsRejected, h.credsHold = false, false
	h.mu.Unlock()
	return nil
}

// ClearCredentials kayıtlı girişi bellekten siler ("kayıtlı girişi sil" ya
// da "her seferinde kendim gireyim").
func (h *Helper) ClearCredentials() {
	h.mu.Lock()
	h.creds = nil
	h.credsRejected, h.credsHold = false, false
	h.mu.Unlock()
}

// LoginInfo kayıtlı girişin durumu.
func (h *Helper) LoginInfo() LoginInfo {
	h.mu.Lock()
	defer h.mu.Unlock()
	return LoginInfo{Saved: h.creds != nil, Rejected: h.credsRejected, Supported: h.CurrentMap().Session.Login.auto()}
}

func (h *Helper) credentials() (Credentials, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.creds == nil || h.credsRejected || h.credsHold {
		return Credentials{}, false
	}
	return *h.creds, true
}

// rejectCredentials Luca kayıtlı bilgiyi reddetti: yeniden kaydedilene kadar
// denenmez; kabuk işareti saklar (uygulama yeniden açılınca da geçerli).
func (h *Helper) rejectCredentials() {
	h.mu.Lock()
	first := h.creds != nil && !h.credsRejected
	h.credsRejected = true
	cb := h.OnCredsRejected
	h.mu.Unlock()
	if first && cb != nil {
		cb()
	}
}

// MarkCredentialsRejected kabukta saklanan ret işaretini geri yükler
// (uygulama açılışı): kayıtlı bilgi yeniden kaydedilene kadar denenmez.
func (h *Helper) MarkCredentialsRejected() {
	h.mu.Lock()
	if h.creds != nil {
		h.credsRejected = true
	}
	h.mu.Unlock()
}

// holdCredentials kayıtlı bilgiyle girişin sonucu okunamadı: Luca oturumu
// açık görülene kadar otomatik giriş yeniden denenmez.
func (h *Helper) holdCredentials() {
	h.mu.Lock()
	h.credsHold = true
	h.mu.Unlock()
}

// releaseCredentials Luca oturumu açık: tutulan kayıtlı giriş yeniden
// kullanılabilir.
func (h *Helper) releaseCredentials() {
	h.mu.Lock()
	h.credsHold = false
	h.mu.Unlock()
}

// followLogin kullanıcı girişi pencerede tamamlarken bakar: ortak giriş
// sayfası geldiyse Luca'ya geçer, oturum açıldıysa true döner.
func (h *Helper) followLogin(ctx context.Context, e *entry) (bool, error) {
	in := false
	err := h.tryOp(ctx, func(ctx context.Context) error {
		var err error
		in, err = h.loggedIn(ctx)
		switch {
		case err != nil:
			return err
		case in:
			h.sessionSeen()
		case h.enterPortal(ctx, e) || h.entering():
		case h.captchaShown(ctx):
			h.setWaiting("login_code", msgLoginCaptcha)
		case h.otpShown(ctx, false):
			h.setWaiting("login_otp", msgLoginOTP)
		case h.State().Waiting == "":
			h.setWaiting("login", msgLoginManual)
		}
		return nil
	})
	return in, err
}

// RetryLogin kullanıcı girişi yeniden istedi: sonucu okunamamış eski deneme
// engel olmaz. Luca'nın reddettiği bilgi yine denenmez.
func (h *Helper) RetryLogin() { h.releaseCredentials() }

// Bekleme metinleri.
const (
	msgLoginTrying   = "Luca'ya kayıtlı hesabınızla giriliyor."
	msgLoginManual   = "Luca'ya giriş yapın. Kullanıcı adı, şifre ve güvenlik kodunu siz yazarsınız; HAKAN bunları görmez ve saklamaz."
	msgLoginCaptcha  = "Luca güvenlik kodu istiyor. Resimdeki kodu HAKAN'da yazın; gerisini HAKAN yapar."
	msgLoginRejected = "Kayıtlı Luca bilgileri kabul edilmedi. Yardımcı pencerede kendiniz giriş yapın ya da ayarlardan bilgileri yeniden kaydedin."
	msgLoginOTP      = "Luca doğrulama kodunu istiyor. Telefonunuzdaki kodu HAKAN'da yazın; kod saklanmaz."
	// msgLoginUnconfirmed Luca girişe süre içinde yanıt vermedi (denetim O7).
	msgLoginUnconfirmed = "Luca girişe zamanında yanıt vermedi. Hesap kilitlenmesin diye kayıtlı bilgilerle yeniden denenmedi; yardımcı pencerede kendiniz giriş yapın."
)

type loginOutcome int

const (
	loginNoForm loginOutcome = iota
	loginOK
	loginCaptcha
	loginRejected
	loginOTP
	// loginUnconfirmed girişe basıldı ama süre içinde ne oturum ne hata
	// görüldü (Luca yavaş): ret sayılmaz, yeniden de denenmez.
	loginUnconfirmed
	// loginServerError Luca giriş yerine sunucu hatası gösterdi.
	loginServerError
)

// trySaved giriş formu görünüyorsa kayıtlı bilgiyle bir kez girmeyi dener.
// tried: deneme yapıldı (yinelenmez). in: oturum açıldı. reason/msg: girişi
// kullanıcı tamamlayacaksa neyin beklendiği.
func (h *Helper) trySaved(ctx context.Context) (tried, in bool, reason, msg string) {
	if !h.CurrentMap().Session.Login.auto() || !h.loginFormReady(ctx) {
		return false, false, "", ""
	}
	c, ok := h.credentials()
	if !ok {
		return false, false, "", ""
	}
	h.setSigningIn(true)
	defer h.setSigningIn(false)
	h.setWaiting("", msgLoginTrying)
	out := h.autoLogin(ctx, c)
	if out == loginServerError {
		// Luca girişi değerlendirmedi; temiz sayfada bir kez daha denenir.
		if h.restartLogin(ctx) == nil && h.waitFor(ctx, h.CurrentMap().Session.Login.PasswordInput) == nil {
			out = h.autoLogin(ctx, c)
		}
		if out == loginServerError {
			out = loginUnconfirmed
		}
	}
	switch out {
	case loginOK:
		return true, true, "", ""
	case loginCaptcha:
		return true, false, "login_code", msgLoginCaptcha
	case loginRejected:
		h.rejectCredentials()
		return true, false, "login", msgLoginRejected
	case loginUnconfirmed:
		h.holdCredentials()
		return true, false, "login", msgLoginUnconfirmed
	case loginOTP:
		return true, false, "login_otp", msgLoginOTP
	}
	return true, false, "login", msgLoginManual
}

func (h *Helper) setSigningIn(on bool) {
	h.mu.Lock()
	h.signingIn = on
	h.mu.Unlock()
	if on {
		h.Notify(Event{Kind: "running", Message: msgLoginTrying})
	}
}

// sessionSeen Luca oturumu açık görüldü.
func (h *Helper) sessionSeen() {
	h.releaseCredentials()
	h.mu.Lock()
	if !h.signedIn {
		h.signedIn, h.signedAt = true, time.Now()
	}
	h.mu.Unlock()
	h.setWaiting("", "Luca oturumu açık.")
}

// SignIn "Luca'yı aç": pencere açıldıktan sonra kayıtlı hesapla girer. Kayıtlı
// giriş yoksa ya da Luca kod isterse pencere kullanıcıya kalır; beklemez ki
// aynı pencereden iş alınabilsin.
func (h *Helper) SignIn(ctx context.Context) error {
	if _, ok := h.credentials(); !ok || !h.CurrentMap().Session.Login.auto() {
		return nil
	}
	h.setSigningIn(true)
	defer h.setSigningIn(false)
	return h.enterSession(ctx, &entry{})
}

// autoLogin kayıtlı bilgiyle giriş formunu doldurur ve (CAPTCHA yoksa)
// girişe basar. Bir EnsureSession çağrısında en çok bir kez çalışır.
func (h *Helper) autoLogin(ctx context.Context, c Credentials) loginOutcome {
	l := h.CurrentMap().Session.Login
	if !h.loginFormReady(ctx) {
		return loginNoForm
	}
	if err := h.pace(ctx); err != nil {
		return loginNoForm
	}
	if err := h.fillLogin(ctx, c); err != nil {
		return loginNoForm
	}
	if h.captchaShown(ctx) {
		return loginCaptcha
	}
	if err := h.pace(ctx); err != nil {
		return loginNoForm
	}
	var clicked bool
	err := h.act(ctx, ActPress, l.Submit, func() (err error) {
		clicked, err = chromedp.Run(ctx, chromedp.Evaluate[bool](`(function(){var b=`+jsEl(l.Submit)+
			`;if(!b)return false;b.click();return true})()`))
		return err
	})
	if err != nil || !clicked {
		return loginNoForm
	}
	deadline := time.Now().Add(h.Opts.ReadyTimeout)
	for {
		if h.guardErr() != nil || ctx.Err() != nil {
			return loginNoForm
		}
		if ok, _ := exists(ctx, h.CurrentMap().Session.LoggedIn); ok || h.pageMoved() {
			return loginOK
		}
		if ok, _ := exists(ctx, h.CurrentMap().Session.portal()); ok {
			return loginOK
		}
		if serverFailed(ctx) {
			return loginServerError
		}
		if ok, _ := exists(ctx, l.Error); ok {
			return loginRejected
		}
		if h.otpShown(ctx, true) {
			// Parola kabul edildi, Authenticator kodu isteniyor: kodu
			// kullanıcı yazar.
			return loginOTP
		}
		if h.captchaShown(ctx) {
			// Luca ilk denemeden sonra kod isteyebilir: alanlar yeniden
			// doldurulur, kodu kullanıcı yazar.
			if h.loginFormReady(ctx) {
				_ = h.fillLogin(ctx, c)
			}
			return loginCaptcha
		}
		if time.Now().After(deadline) {
			// Süre doldu, Luca ne oturum ne hata gösterdi (yavaş ya da
			// yanıtsız): bilgi reddedilmiş sayılmaz ama hesap kilitlenmesin
			// diye oturum açık görülene kadar yeniden denenmez (denetim O7).
			return loginUnconfirmed
		}
		if err := sleep(ctx, h.Opts.PollEvery); err != nil {
			return loginNoForm
		}
	}
}

// loginFormReady şifre alanı var ve gerçekten şifre alanı mı (başka bir alana
// değer yazılmaz).
func (h *Helper) loginFormReady(ctx context.Context) bool {
	sel := h.CurrentMap().Session.Login.PasswordInput
	ok, err := chromedp.Run(ctx, chromedp.Evaluate[bool](`(function(){var e=`+jsEl(sel)+
		`;return !!e&&e.tagName==="INPUT"&&e.type==="password"})()`))
	return err == nil && ok
}

func (h *Helper) captchaShown(ctx context.Context) bool {
	return focusShown(ctx, h.CurrentMap().Session.Login.captcha(), true)
}

// otpShown iki aşamalı doğrulama kod alanı görünüyor mu. Alanın değeri
// okunmaz; focus doğruysa yalnızca alana odaklanılır.
func (h *Helper) otpShown(ctx context.Context, focus bool) bool {
	return focusShown(ctx, h.CurrentMap().Session.Login.OTP, focus)
}

// focusShown seçici görünür mü; focus doğruysa alana odaklanır (şifre alanına
// değil). Değer okunmaz, yazılmaz.
func focusShown(ctx context.Context, sel string, focus bool) bool {
	if sel == "" {
		return false
	}
	ok, err := chromedp.Run(ctx, chromedp.Evaluate[bool](`(function(){var e=`+jsEl(sel)+
		`;if(!e)return false;if(e.offsetParent===null&&getComputedStyle(e).position!=="fixed")return false;`+
		`if(`+jsBool(focus)+`&&e.tagName==="INPUT"&&e.type!=="password")e.focus();return true})()`))
	return err == nil && ok
}

func jsBool(on bool) string {
	if on {
		return "true"
	}
	return "false"
}

func (h *Helper) fillLogin(ctx context.Context, c Credentials) error {
	l := h.CurrentMap().Session.Login
	fields := []struct{ sel, val string }{
		{l.CustomerInput, c.Customer},
		{l.UserInput, c.User},
		{l.PasswordInput, c.Password},
	}
	for _, f := range fields {
		if f.sel == "" || f.val == "" {
			continue
		}
		if err := h.act(ctx, ActFill, f.sel, func() error { return fillField(ctx, f.sel, f.val, h.Opts.ReadyTimeout) }); err != nil {
			return err
		}
	}
	return nil
}

// fillField değeri CDP argümanıyla alana yazar ve giriş olaylarını tetikler.
func fillField(ctx context.Context, sel, value string, timeout time.Duration) error {
	fctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if err := chromedp.Do(fctx, chromedp.SetValue(chromedp.CSS(sel), value)); err != nil {
		return errLoginForm
	}
	if _, err := chromedp.Run(fctx, chromedp.Evaluate[chromedp.Void](`(function(){var e=`+jsEl(sel)+
		`;if(e){e.dispatchEvent(new Event("input",{bubbles:true}));e.dispatchEvent(new Event("change",{bubbles:true}))}})()`)); err != nil {
		return errLoginForm
	}
	return nil
}
