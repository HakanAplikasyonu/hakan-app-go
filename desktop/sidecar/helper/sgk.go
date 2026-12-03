package helper

// SGK e-Borcu Yoktur yazısı (luca-ajan-sozlesme.md 1.7). Yardımcı SGK
// İşveren Sistemi'ni (uyg.sgk.gov.tr/IsverenSistemi) kendi tarayıcı
// profilinde açar, bu bilgisayarın şifre kasasındaki e-Bildirge bilgileriyle
// (kullanıcı adı, sistem şifresi, işyeri şifresi) formu doldurur.
//
// Güvenlik kodu ÇÖZÜLMEZ (OCR yok, dış çözücü yok): yardımcı yalnızca kod
// resminin (img öğesi) ekran görüntüsünü sunucuya yükler; kodu kullanıcı
// telefonda yazar, sunucu yardımcıya iletir. Şifre hatalıysa yardımcı İKİNCİ
// KEZ denemez (hesap kilitlenmesin); kullanıcı bilgileri yeniden kaydedene
// kadar o işyerinin görevi "SGK şifresini güncelleyin" ile biter.
//
// e-Bildirge bilgileri kabuktan (Rust, OS şifre kasası) yalnızca belleğe
// gelir (`helper.sgk_set_logins`); sunucuya, günlüğe, dosyaya ya da hata
// metnine yazılmaz.

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/notes"
	"github.com/chromedp/chromedp"
)

//go:embed maps/sgk.json
var sgkMapJSON []byte

// KindSGKDebt SGK e-Borcu Yoktur görevi.
const KindSGKDebt = "sgk_debt_clearance"

// SGK görevinin hata kodları (sözleşme 1.7). Türkçe mesajı sunucu yazar;
// yardımcı SGK'nın gerekçe metnini error_message'da taşır.
const (
	CodeSGKWrongPassword  = "SGK_WRONG_PASSWORD"
	CodeSGKNotActivated   = "SGK_NOT_ACTIVATED"
	CodeSGKDebtFound      = "SGK_DEBT_FOUND"
	CodeSGKRefused        = "SGK_DOCUMENT_REFUSED"
	CodeSGKNoLogin        = "SGK_LOGIN_MISSING"
	CodeSGKCaptchaExpired = "CAPTCHA_EXPIRED"
	CodeSGKCaptchaFailed  = "CAPTCHA_REJECTED"
)

// SGK sınırları.
const (
	sgkMaxCaptchaAttempts = 3
	sgkMaxCaptchaBytes    = 200 << 10
	sgkMaxPDFBytes        = 5 << 20
	sgkMaxSecretLen       = 256
	sgkMaxUserLen         = 128
)

// SGKMap SGK İşveren Sistemi'nin ekran haritası.
type SGKMap struct {
	Name         string      `json:"name"`
	Version      string      `json:"version"`
	Revision     int         `json:"revision"`
	Verified     bool        `json:"verified"`
	Placeholder  bool        `json:"placeholder"`
	CheckedAt    string      `json:"checked_at,omitempty"`
	AllowedHosts []string    `json:"allowed_hosts"`
	StartURL     string      `json:"start_url"`
	Login        SGKLoginMap `json:"login"`
	Debt         SGKDebtMap  `json:"debt"`
	Logout       LogoutMap   `json:"logout"`
	TODO         []string    `json:"todo,omitempty"`
}

// SGKLoginMap e-Bildirge giriş formu.
type SGKLoginMap struct {
	Form                   string `json:"form"`
	UserInput              string `json:"user_input"`
	SystemPasswordInput    string `json:"system_password_input"`
	WorkplacePasswordInput string `json:"workplace_password_input"`
	// CaptchaImage güvenlik kodu resmi: yalnızca bu öğenin ekran görüntüsü
	// sunucuya (oradan telefona) gider.
	CaptchaImage  string `json:"captcha_image"`
	CaptchaInput  string `json:"captcha_input"`
	Submit        string `json:"submit"`
	LoggedIn      string `json:"logged_in"`
	PasswordError string `json:"password_error"`
	CaptchaError  string `json:"captcha_error"`
	ErrorText     string `json:"error_text,omitempty"`
}

// SGKDebtMap e-Borcu Yoktur ekranı.
type SGKDebtMap struct {
	URL          string   `json:"url,omitempty"`
	Menu         []string `json:"menu,omitempty"`
	Ready        string   `json:"ready"`
	CreateButton string   `json:"create_button,omitempty"`
	PDFLink      string   `json:"pdf_link"`
	NotActivated string   `json:"not_activated,omitempty"`
	DebtFound    string   `json:"debt_found,omitempty"`
	Refused      string   `json:"refused,omitempty"`
	ReasonText   string   `json:"reason_text,omitempty"`
}

// DefaultSGKMap gömülü SGK haritası.
func DefaultSGKMap() (*SGKMap, error) { return ParseSGKMap(sgkMapJSON) }

// ParseSGKMap haritayı çözer ve denetler.
func ParseSGKMap(data []byte) (*SGKMap, error) {
	var m SGKMap
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("SGK ekran haritası okunamadı: %w", err)
	}
	if err := m.Validate(); err != nil {
		return nil, err
	}
	return &m, nil
}

// Validate zorunlu alanları denetler.
func (m *SGKMap) Validate() error {
	var missing []string
	need := func(name, v string) {
		if strings.TrimSpace(v) == "" {
			missing = append(missing, name)
		}
	}
	need("start_url", m.StartURL)
	l := m.Login
	need("login.form", l.Form)
	need("login.user_input", l.UserInput)
	need("login.system_password_input", l.SystemPasswordInput)
	need("login.workplace_password_input", l.WorkplacePasswordInput)
	need("login.captcha_image", l.CaptchaImage)
	need("login.captcha_input", l.CaptchaInput)
	need("login.submit", l.Submit)
	need("login.logged_in", l.LoggedIn)
	need("login.password_error", l.PasswordError)
	need("login.captcha_error", l.CaptchaError)
	need("debt.ready", m.Debt.Ready)
	need("debt.pdf_link", m.Debt.PDFLink)
	if len(m.AllowedHosts) == 0 {
		missing = append(missing, "allowed_hosts")
	}
	if len(missing) > 0 {
		return fmt.Errorf("SGK ekran haritası eksik: %s", strings.Join(missing, ", "))
	}
	u, err := url.Parse(m.StartURL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return errors.New("SGK ekran haritası: start_url geçerli bir adres değil")
	}
	if !hostAllowed(m.AllowedHosts, u.Hostname()) {
		return errors.New("SGK ekran haritası: start_url alan listesinde değil")
	}
	return nil
}

// BrowserMap yardımcı tarayıcının kullandığı alanlar (alan listesi, başlangıç
// adresi). Luca'ya özgü alanlar boştur; SGK akışı kendi haritasını okur.
func (m *SGKMap) BrowserMap() *Map {
	return &Map{
		Name: m.Name, Version: m.Version, Revision: m.Revision, Verified: m.Verified, Placeholder: m.Placeholder,
		AllowedHosts: m.AllowedHosts, StartURL: m.StartURL,
	}
}

// Info arayüz için harita sürümü.
func (m *SGKMap) Info() MapInfo {
	return MapInfo{Version: m.Version, Revision: m.Revision, Source: MapSourceEmbedded, Verified: m.Verified, Placeholder: m.Placeholder}
}

// --- e-Bildirge girişleri (yalnızca bellekte) --------------------------------

// SGKLogin bir işyerinin e-Bildirge girişi. Yalnızca bellekte tutulur.
type SGKLogin struct {
	EngagementUUID    string `json:"engagement_uuid"`
	RegistrySuffix    string `json:"sicil_suffix"`
	User              string `json:"user"`
	SystemPassword    string `json:"system_password"`
	WorkplacePassword string `json:"workplace_password"`
	// Rejected SGK bu bilgileri bir kez reddetti (kabuk saklar; uygulama
	// yeniden açılınca da yardımcı ikinci kez denemez).
	Rejected bool `json:"rejected,omitempty"`
}

func (l SGKLogin) sameValues(o SGKLogin) bool {
	return l.User == o.User && l.SystemPassword == o.SystemPassword && l.WorkplacePassword == o.WorkplacePassword
}

// String şifreleri asla göstermez.
func (l SGKLogin) String() string {
	return "SGKLogin{" + l.EngagementUUID + " …" + l.RegistrySuffix + " ***}"
}

// GoString %#v için de aynı.
func (l SGKLogin) GoString() string { return l.String() }

func (l SGKLogin) key() string { return SGKLoginKey(l.EngagementUUID, l.RegistrySuffix) }

// SGKLoginKey mükellef + işyeri sicil numarasının son haneleri.
func SGKLoginKey(engagementUUID, suffix string) string {
	return strings.ToLower(strings.TrimSpace(engagementUUID)) + "." + strings.TrimSpace(suffix)
}

var (
	sgkSuffixRe = regexp.MustCompile(`^[0-9]{4,8}$`)
	sgkUUIDRe   = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
)

// SGKLoginInfo arayüz için kayıtlı girişin durumu (değer içermez).
type SGKLoginInfo struct {
	EngagementUUID string `json:"engagement_uuid"`
	RegistrySuffix string `json:"sicil_suffix"`
	// Rejected SGK şifreyi kabul etmedi; bilgiler yeniden kaydedilene kadar
	// yardımcı bu işyerinde giriş denemez.
	Rejected bool `json:"rejected"`
}

// SGKLogins kayıtlı girişler.
type SGKLogins struct {
	mu       sync.Mutex
	m        map[string]SGKLogin
	rejected map[string]bool
}

// NewSGKLogins boş liste.
func NewSGKLogins() *SGKLogins {
	return &SGKLogins{m: map[string]SGKLogin{}, rejected: map[string]bool{}}
}

// Set kabuğun verdiği listeyle değiştirir. Değeri değişen girişin "şifre
// kabul edilmedi" işareti kalkar; değişmeyeninki kalır (tek deneme kuralı).
func (s *SGKLogins) Set(list []SGKLogin) error {
	next := make(map[string]SGKLogin, len(list))
	for _, l := range list {
		l.EngagementUUID = strings.ToLower(strings.TrimSpace(l.EngagementUUID))
		l.RegistrySuffix = strings.TrimSpace(l.RegistrySuffix)
		l.User = strings.TrimSpace(l.User)
		switch {
		case !sgkUUIDRe.MatchString(l.EngagementUUID):
			return errors.New("mükellef kimliği geçersiz")
		case !sgkSuffixRe.MatchString(l.RegistrySuffix):
			return errors.New("işyeri sicil numarasının son 4–8 hanesi gerekli")
		case l.User == "" || l.SystemPassword == "" || l.WorkplacePassword == "":
			return errors.New("kullanıcı adı, sistem şifresi ve işyeri şifresi gerekli")
		case len(l.User) > sgkMaxUserLen || len(l.SystemPassword) > sgkMaxSecretLen || len(l.WorkplacePassword) > sgkMaxSecretLen:
			return errors.New("giriş bilgisi çok uzun")
		}
		next[l.key()] = l
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rejected := map[string]bool{}
	for k, l := range next {
		if l.Rejected || s.rejected[k] && s.m[k].sameValues(l) {
			rejected[k] = true
		}
	}
	s.m, s.rejected = next, rejected
	return nil
}

// Get işyerinin girişi; rejected doğruysa SGK önceki denemede kabul etmedi.
func (s *SGKLogins) Get(engagementUUID, suffix string) (l SGKLogin, ok, rejected bool) {
	k := SGKLoginKey(engagementUUID, suffix)
	s.mu.Lock()
	defer s.mu.Unlock()
	l, ok = s.m[k]
	return l, ok, s.rejected[k]
}

// Reject tek deneme kuralı: bu giriş bir daha denenmez.
func (s *SGKLogins) Reject(engagementUUID, suffix string) {
	s.mu.Lock()
	s.rejected[SGKLoginKey(engagementUUID, suffix)] = true
	s.mu.Unlock()
}

// Info değer içermeyen liste.
func (s *SGKLogins) Info() []SGKLoginInfo {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]SGKLoginInfo, 0, len(s.m))
	for k, l := range s.m {
		out = append(out, SGKLoginInfo{EngagementUUID: l.EngagementUUID, RegistrySuffix: l.RegistrySuffix, Rejected: s.rejected[k]})
	}
	return out
}

// --- SGK sayfa akışı ---------------------------------------------------------

// SGKError SGK'nın verdiği sonuç (şifre hatalı, aktivasyon yok, borç var…).
// Reason SGK'nın ekrandaki gerekçe metnidir (giriş değeri içermez).
type SGKError struct {
	Code   string
	Reason string
}

func (e *SGKError) Error() string {
	if e.Reason == "" {
		return e.Code
	}
	return e.Code + ": " + e.Reason
}

// ErrCaptchaExpired kod 5 dakika içinde yazılmadı ya da görev kapandı.
var ErrCaptchaExpired = errors.New("güvenlik kodu zamanında yazılmadı; görevin süresi doldu")

// CaptchaFunc kod resmini (PNG) telefona iletir ve yazılan kodu bekler.
type CaptchaFunc func(ctx context.Context, image []byte, attempt int) (string, error)

var errSGKForm = errors.New("SGK giriş formu doldurulamadı")

// SGKDebtClearance girer ve e-Borcu Yoktur PDF'ini alır. Tek iş: tarayıcı
// açık olmalı (Open).
func (h *Helper) SGKDebtClearance(ctx context.Context, m *SGKMap, login SGKLogin, code CaptchaFunc) ([]byte, error) {
	var pdf []byte
	err := h.withOp(ctx, func(ctx context.Context) error {
		if err := h.sgkLogin(ctx, m, login, code); err != nil {
			return err
		}
		var err error
		pdf, err = h.sgkDocument(ctx, m)
		h.sgkLogout(ctx, m)
		return err
	})
	return pdf, err
}

func (h *Helper) sgkLogin(ctx context.Context, m *SGKMap, login SGKLogin, code CaptchaFunc) error {
	l := m.Login
	for attempt := 1; ; attempt++ {
		if err := h.visit(ctx, m.StartURL, ""); err != nil {
			return err
		}
		if err := h.sgkWaitAny(ctx, l.Form, l.LoggedIn); err != nil {
			return err
		}
		if ok, _ := exists(ctx, l.LoggedIn); ok {
			return nil
		}
		for _, f := range []struct{ sel, val string }{
			{l.UserInput, login.User}, {l.SystemPasswordInput, login.SystemPassword}, {l.WorkplacePasswordInput, login.WorkplacePassword},
		} {
			if err := fillField(ctx, f.sel, f.val, h.Opts.ReadyTimeout); err != nil {
				return errSGKForm
			}
		}
		if err := h.waitFor(ctx, l.CaptchaImage); err != nil {
			return err
		}
		img, err := chromedp.Run(ctx, chromedp.Screenshot(chromedp.CSS(l.CaptchaImage)))
		if err != nil || len(img) == 0 {
			return fmt.Errorf("%w (%s)", ErrScreenChanged, l.CaptchaImage)
		}
		if len(img) > sgkMaxCaptchaBytes {
			return fmt.Errorf("%w: güvenlik kodu resmi beklenenden büyük", ErrScreenChanged)
		}
		typed, err := code(ctx, img, attempt)
		if err != nil {
			return err
		}
		if err := fillField(ctx, l.CaptchaInput, typed, h.Opts.ReadyTimeout); err != nil {
			return errSGKForm
		}
		if err := h.pace(ctx); err != nil {
			return err
		}
		if err := clickJS(ctx, l.Submit); err != nil {
			return err
		}
		switch outcome, reason, err := h.sgkLoginOutcome(ctx, m); {
		case err != nil:
			return err
		case outcome == "ok":
			return nil
		case outcome == "password":
			return &SGKError{Code: CodeSGKWrongPassword, Reason: reason}
		case outcome == "captcha" && attempt < sgkMaxCaptchaAttempts:
			continue // yeni resim, aynı akış
		case outcome == "captcha":
			return &SGKError{Code: CodeSGKCaptchaFailed, Reason: notes.Say("sgk_code_rejected_twice")}
		default:
			return &SGKError{Code: CodeSGKRefused, Reason: reason}
		}
	}
}

// sgkLoginOutcome girişten sonra: ok | password | captcha | error.
func (h *Helper) sgkLoginOutcome(ctx context.Context, m *SGKMap) (string, string, error) {
	l := m.Login
	deadline := time.Now().Add(h.Opts.ReadyTimeout)
	for {
		if ok, _ := exists(ctx, l.LoggedIn); ok {
			return "ok", "", nil
		}
		if ok, _ := exists(ctx, l.PasswordError); ok {
			return "password", h.sgkText(ctx, l.PasswordError), nil
		}
		if ok, _ := exists(ctx, l.CaptchaError); ok {
			return "captcha", "", nil
		}
		if l.ErrorText != "" {
			if ok, _ := exists(ctx, l.ErrorText); ok {
				if t := h.sgkText(ctx, l.ErrorText); t != "" {
					return "error", t, nil
				}
			}
		}
		if ctx.Err() != nil {
			return "", "", ctx.Err()
		}
		if time.Now().After(deadline) {
			return "", "", fmt.Errorf("%w (%s)", ErrScreenChanged, l.LoggedIn)
		}
		if err := sleep(ctx, h.Opts.PollEvery); err != nil {
			return "", "", err
		}
	}
}

// sgkDocument e-Borcu Yoktur ekranına gider, belgeyi oluşturur ve PDF'i
// sayfanın kendi oturumuyla (aynı alan adı) okur.
func (h *Helper) sgkDocument(ctx context.Context, m *SGKMap) ([]byte, error) {
	d := m.Debt
	if d.URL != "" {
		if err := h.visit(ctx, d.URL, ""); err != nil {
			return nil, err
		}
	}
	for _, sel := range d.Menu {
		if err := h.waitFor(ctx, sel); err != nil {
			return nil, err
		}
		if err := h.pace(ctx); err != nil {
			return nil, err
		}
		if err := clickJS(ctx, sel); err != nil {
			return nil, err
		}
	}
	if err := h.sgkScreen(ctx, m, d.Ready); err != nil {
		return nil, err
	}
	if d.CreateButton != "" {
		if err := h.pace(ctx); err != nil {
			return nil, err
		}
		if err := clickJS(ctx, d.CreateButton); err != nil {
			return nil, err
		}
	}
	if err := h.sgkScreen(ctx, m, d.PDFLink); err != nil {
		return nil, err
	}
	href, err := chromedp.Run(ctx, chromedp.Evaluate[string](`(function(){var a=`+jsEl(d.PDFLink)+
		`;if(!a)return "";var h=a.getAttribute("href")||a.getAttribute("data-href")||"";return h?new URL(h,location.href).href:""})()`))
	if err != nil || href == "" {
		return nil, fmt.Errorf("%w (%s)", ErrScreenChanged, d.PDFLink)
	}
	if u, err := url.Parse(href); err != nil || !hostAllowed(m.AllowedHosts, u.Hostname()) || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, fmt.Errorf("%w (pdf bağlantısı alan listesinde değil)", ErrOutsideHost)
	}
	if err := h.pace(ctx); err != nil {
		return nil, err
	}
	b64, err := chromedp.Run(ctx, chromedp.Evaluate[string](`fetch(`+js(href)+`,{credentials:"include"}).then(function(r){`+
		`if(!r.ok)throw new Error("http "+r.status);return r.arrayBuffer()}).then(function(b){var u=new Uint8Array(b);`+
		`if(u.length>`+fmt.Sprint(sgkMaxPDFBytes)+`)throw new Error("too large");var s="";for(var i=0;i<u.length;i+=32768){`+
		`s+=String.fromCharCode.apply(null,u.subarray(i,i+32768))}return btoa(s)})`, chromedp.EvalAwaitPromise))
	if err != nil {
		return nil, fmt.Errorf("%w: belge indirilemedi", ErrScreenChanged)
	}
	pdf, err := base64.StdEncoding.DecodeString(b64)
	if err != nil || !bytes.HasPrefix(pdf, []byte("%PDF-")) {
		return nil, fmt.Errorf("%w: indirilen dosya PDF değil", ErrScreenChanged)
	}
	return pdf, nil
}

// sgkScreen hedef öğeyi bekler; bu sırada SGK'nın "aktivasyon yok", "borç
// var" ya da "belge verilmedi" işareti çıkarsa gerekçesiyle durur.
func (h *Helper) sgkScreen(ctx context.Context, m *SGKMap, target string) error {
	d := m.Debt
	deadline := time.Now().Add(h.Opts.ReadyTimeout)
	for {
		for _, s := range []struct{ sel, code string }{
			{d.NotActivated, CodeSGKNotActivated}, {d.DebtFound, CodeSGKDebtFound}, {d.Refused, CodeSGKRefused},
		} {
			if ok, _ := exists(ctx, s.sel); ok {
				reason := ""
				if d.ReasonText != "" {
					reason = h.sgkText(ctx, d.ReasonText)
				}
				if reason == "" {
					reason = h.sgkText(ctx, s.sel)
				}
				return &SGKError{Code: s.code, Reason: reason}
			}
		}
		if ok, _ := exists(ctx, target); ok {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("%w (%s)", ErrScreenChanged, target)
		}
		if err := sleep(ctx, h.Opts.PollEvery); err != nil {
			return err
		}
	}
}

func (h *Helper) sgkWaitAny(ctx context.Context, sels ...string) error {
	deadline := time.Now().Add(h.Opts.ReadyTimeout)
	for {
		for _, s := range sels {
			if ok, _ := exists(ctx, s); ok {
				return nil
			}
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("%w (%s)", ErrScreenChanged, strings.Join(sels, " | "))
		}
		if err := sleep(ctx, h.Opts.PollEvery); err != nil {
			return err
		}
	}
}

// sgkText SGK'nın ekrandaki metni (en çok 300 karakter).
func (h *Helper) sgkText(ctx context.Context, sel string) string {
	t, err := textOf(ctx, sel)
	if err != nil || t == nil {
		return ""
	}
	return clip(strings.Join(strings.Fields(*t), " "), 300)
}

func (h *Helper) sgkLogout(ctx context.Context, m *SGKMap) {
	if m.Logout.Button == "" {
		return
	}
	if ok, _ := exists(ctx, m.Logout.Button); ok {
		_ = clickJS(ctx, m.Logout.Button)
	}
}

func clickJS(ctx context.Context, sel string) error {
	ok, err := chromedp.Run(ctx, chromedp.Evaluate[bool](`(function(){var b=`+jsEl(sel)+
		`;if(!b)return false;b.click();return true})()`))
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("%w (%s)", ErrScreenChanged, sel)
	}
	return nil
}
