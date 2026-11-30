package helper

// Ekran haritası (tasarım notu §1.4): Luca ekranlarının seçicileri, adresleri
// ve beklenen metinleri kodda değil, maps/luca.json veri dosyasındadır. Luca
// ekranı değişince yalnızca bu dosya güncellenir. Beklenen öğe bulunamazsa
// yardımcı tahmin etmez, tıklamaz: görevi ErrScreenChanged ile durdurur.

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
)

//go:embed maps/luca.json
var lucaMapJSON []byte

// Map bir web uygulamasının (Luca) ekran haritasıdır.
type Map struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	// Revision her harita değişikliğinde artar; sunucudan gelen harita
	// yalnızca gömülününkinden büyükse kullanılır (mapupdate.go).
	Revision int `json:"revision"`
	// Verified keşifle doğrulandı mı (tasarım §3.1). Placeholder doğruysa
	// seçiciler yer tutucudur: yardımcı görev üstlenmez.
	Verified    bool   `json:"verified"`
	Placeholder bool   `json:"placeholder"`
	CheckedAt   string `json:"checked_at,omitempty"`
	// AllowedHosts yardımcının iş yapabildiği alan adları (§5.5). "*.ornek"
	// alt alan adlarını da kapsar.
	AllowedHosts []string `json:"allowed_hosts"`
	// StartURL Luca giriş / ana sayfası. Diğer adresler buna göre çözülür.
	StartURL string `json:"start_url"`

	Session    SessionMap  `json:"session"`
	Company    CompanyMap  `json:"company"`
	Accounts   AccountsMap `json:"accounts"`
	Import     ImportMap   `json:"import"`
	PlanImport ImportMap   `json:"plan_import"`
	PlanFile   PlanFileMap `json:"plan_file"`
	Logout     LogoutMap   `json:"logout"`
	// Exports Luca'dan rapor indirme ekranları (sözleşme 1.6: mizan,
	// bordro). Yalnızca listele ve Excel'e aktar; kayıt değiştiren düğme yok.
	Exports ExportsMap `json:"exports"`
	// EdefterCheck e-Defter uyumu kontrolünün listeleme ekranları (salt
	// okuma, edefter.go). Yoksa luca_edefter_check görevi MAP_UNSUPPORTED
	// ile biter.
	EdefterCheck *EdefterCheckMap `json:"edefter_check,omitempty"`
	TODO         []string         `json:"todo,omitempty"`
}

// ExportsMap Luca rapor ekranları. Bir ekran haritada yoksa o tür görev
// alınmaz (ekran değişmiş sayılır).
type ExportsMap struct {
	TrialBalance *ReportMap `json:"trial_balance,omitempty"`
	Payroll      *ReportMap `json:"payroll,omitempty"`
}

// ReportMap bir rapor ekranı: dönem alanları doldurulur, Listele'ye, sonra
// Excel'e aktar'a basılır ve inen dosya beklenir. Yardımcı bu ekranda başka
// hiçbir düğmeye basmaz.
type ReportMap struct {
	// URL rapor ekranının adresi (start_url'e göre).
	URL string `json:"url"`
	// Menu adrese gittikten sonra sırayla tıklanan menü öğeleri (isteğe
	// bağlı; ekran yalnızca menüden açılıyorsa).
	Menu []string `json:"menu,omitempty"`
	// Ready rapor süzgeç formunun işareti.
	Ready string `json:"ready"`
	// Fields dönem alanları (başlangıç / bitiş tarihi, ay, yıl).
	Fields []PeriodField `json:"fields"`
	// ListButton "Listele" düğmesi.
	ListButton string `json:"list_button"`
	// ListReady Listele'den sonra raporun göründüğü öğe (isteğe bağlı).
	ListReady string `json:"list_ready,omitempty"`
	// ExcelButton "Excel'e aktar" düğmesi.
	ExcelButton string `json:"excel_button"`
	// DownloadTimeoutSeconds dosyanın inmesi için üst süre (varsayılan 120).
	DownloadTimeoutSeconds int `json:"download_timeout_seconds,omitempty"`
}

// PeriodField rapor ekranındaki bir dönem alanı. Value: start (başlangıç
// ayının ilk günü) ya da end (bitiş ayının son günü). Layout Go tarih
// biçimi: "02.01.2006" tarih, "01" ay, "1" başında sıfırsız ay, "2006" yıl.
// Alan <select> ise değeri ya da metni tutan seçenek seçilir; değilse
// değer yazılır.
type PeriodField struct {
	Selector string `json:"selector"`
	Value    string `json:"value"`
	Layout   string `json:"layout"`
	Optional bool   `json:"optional,omitempty"`
}

// SessionMap oturum işaretleri. Yardımcı giriş formunu okumaz; kayıtlı
// giriş yoksa doldurmaz da, yalnızca "oturum açık" işaretine bakar.
type SessionMap struct {
	LoggedIn  string `json:"logged_in"`
	LoginForm string `json:"login_form"`
	// Throttled Luca'nın "çok istek / hata" sayfasının işareti (§5.7).
	Throttled string `json:"throttled,omitempty"`
	// Login kayıtlı giriş için form alanları (login.go). İsteğe bağlı.
	Login LoginMap `json:"login,omitempty"`
}

// LoginMap Luca giriş formu. user_input, password_input ve submit yoksa
// yardımcı giriş formuna dokunmaz; kullanıcı kendisi girer.
type LoginMap struct {
	CustomerInput string `json:"customer_input,omitempty"`
	UserInput     string `json:"user_input,omitempty"`
	PasswordInput string `json:"password_input,omitempty"`
	Submit        string `json:"submit,omitempty"`
	// Captcha giriş ekranındaki güvenlik kodu / CAPTCHA alanı. Görünürse
	// yardımcı formu doldurur, kodu kullanıcı yazıp girişe basar (otomatik
	// çözme yok).
	Captcha string `json:"captcha,omitempty"`
	// OTP iki aşamalı doğrulama (Google / Microsoft Authenticator) kod alanı.
	// Görünürse kodu kullanıcı yardımcı pencerede yazar; yardımcı alana
	// yalnızca odaklanır, değeri asla okumaz, yazmaz ve saklamaz.
	OTP string `json:"otp,omitempty"`
	// Error "kullanıcı adı / şifre hatalı" işareti.
	Error string `json:"error,omitempty"`
}

func (l LoginMap) auto() bool {
	return strings.TrimSpace(l.UserInput) != "" && strings.TrimSpace(l.PasswordInput) != "" && strings.TrimSpace(l.Submit) != ""
}

// CompanyMap firma seçimi ve doğrulaması (§2.3 adım 4).
type CompanyMap struct {
	// CurrentVKN seçili firmanın VKN'sini içeren öğe (metninde aranır).
	CurrentVKN   string `json:"current_vkn"`
	CurrentTitle string `json:"current_title,omitempty"`
	SwitchURL    string `json:"switch_url"`
	Row          string `json:"row"`
	RowVKN       string `json:"row_vkn"`
	RowOpen      string `json:"row_open"`
}

// AccountsMap hesap planı / cari listesi ekranı (Senaryo 1, adım 2).
type AccountsMap struct {
	URL   string `json:"url"`
	Ready string `json:"ready"`
	Row   string `json:"row"`
	Code  string `json:"code"`
	Name  string `json:"name"`
	VKN   string `json:"vkn"`
}

// SelectStep içe aktarma ekranındaki bir seçim (Fiş Tipi, Belge Türü …).
// Değer sabittir (Value) ya da görevin parametresinden gelir (Param).
type SelectStep struct {
	Selector string `json:"selector"`
	Value    string `json:"value,omitempty"`
	Param    string `json:"param,omitempty"`
	Optional bool   `json:"optional,omitempty"`
}

// ImportMap Luca'nın kendi içe aktarma ekranı (yöntem (a), §3).
type ImportMap struct {
	URL       string       `json:"url"`
	Ready     string       `json:"ready"`
	FileInput string       `json:"file_input"`
	Selects   []SelectStep `json:"selects,omitempty"`
	// CodeInput doğrulama kodu alanı: yardımcı yalnızca odaklar, kodu
	// kullanıcı yazar (§5.2). İsteğe bağlı: haritada yoksa ya da ekranda
	// görünmüyorsa aktarım kod istemiyor demektir (Rahat Aktarım gibi);
	// ofis izni varsa yardımcı "Yükle"ye kendisi basar.
	CodeInput    string `json:"code_input,omitempty"`
	UploadButton string `json:"upload_button"`
	// Result sonuç alanı; içinde başarı sayısı ve hata satırları okunur.
	Result         string `json:"result"`
	SuccessCount   string `json:"success_count,omitempty"`
	SuccessPattern string `json:"success_pattern,omitempty"`
	FailurePattern string `json:"failure_pattern,omitempty"`
	ErrorRow       string `json:"error_row,omitempty"`
	ErrorLine      string `json:"error_line,omitempty"`
	ErrorRef       string `json:"error_ref,omitempty"`
	ErrorMessage   string `json:"error_message,omitempty"`
	// AfterUpload Yükle'den SONRA açılan pencere (Luca Excel Veri Aktarımı:
	// "Fiş Kes"). İsteğe bağlı: haritada yoksa sonuç Yükle'den hemen sonra
	// okunur (eski akış).
	AfterUpload *AfterUploadMap `json:"after_upload,omitempty"`
}

// AfterUploadMap Yükle'den sonra açılan ikinci adım. Luca'da yüklenen
// kayıtlar "Fiş Kes" yapılmazsa 24 saat içinde silinir; bu yüzden Fiş Tipi /
// Belge Türü seçimleri bu pencerede yapılır ve Fiş Kes hemen ardından gelir.
type AfterUploadMap struct {
	// Ready pencerenin açıldığını gösteren öğe.
	Ready string `json:"ready"`
	// Selects penceredeki seçimler (Fiş Tipi, Belge Türü …).
	Selects []SelectStep `json:"selects,omitempty"`
	// Button penceredeki "Fiş Kes" düğmesi. En çok bir kez basılır.
	Button string `json:"button"`
	// Result Fiş Kes sonucunun okunduğu alan; boşsa import.result.
	Result string `json:"result,omitempty"`
}

// PlanColumn hesap planı aktarım dosyasının bir sütunu.
type PlanColumn struct {
	Title string `json:"title"`
	// Key: code | name | tax_no | tckn | tax_office | address
	Key string `json:"key"`
}

// PlanFileMap yeni carilerin yüklendiği hesap planı dosyasının biçimi.
type PlanFileMap struct {
	Extension string `json:"extension"`
	Separator string `json:"separator"`
	// Encoding windows-1254 (varsayılan; backend hesap_plani şablonu gibi) ya
	// da utf-8. LineEnding crlf (varsayılan) ya da lf.
	Encoding   string       `json:"encoding,omitempty"`
	LineEnding string       `json:"line_ending,omitempty"`
	Header     bool         `json:"header"`
	Columns    []PlanColumn `json:"columns"`
}

// LogoutMap "Luca oturumunu kapat" (§1.3).
type LogoutMap struct {
	Button string `json:"button,omitempty"`
	URL    string `json:"url,omitempty"`
}

// Dönem alanı değerleri.
const (
	PeriodStartValue = "start"
	PeriodEndValue   = "end"
)

// ErrScreenChanged beklenen öğe bulunamadı: yardımcı tahmin etmez.
var ErrScreenChanged = errors.New("ekran değişmiş olabilir: Luca'da beklenen öğe bulunamadı")

// DefaultLucaMap gömülü Luca haritası.
func DefaultLucaMap() (*Map, error) { return ParseMap(lucaMapJSON) }

// ParseMap haritayı çözer ve denetler.
func ParseMap(data []byte) (*Map, error) {
	var m Map
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("ekran haritası okunamadı: %w", err)
	}
	if err := m.Validate(); err != nil {
		return nil, err
	}
	return &m, nil
}

// Validate zorunlu alanları denetler.
func (m *Map) Validate() error {
	var missing []string
	need := func(name, v string) {
		if strings.TrimSpace(v) == "" {
			missing = append(missing, name)
		}
	}
	need("start_url", m.StartURL)
	need("session.logged_in", m.Session.LoggedIn)
	need("company.current_vkn", m.Company.CurrentVKN)
	need("accounts.url", m.Accounts.URL)
	need("accounts.row", m.Accounts.Row)
	need("accounts.code", m.Accounts.Code)
	for name, im := range map[string]ImportMap{"import": m.Import, "plan_import": m.PlanImport} {
		need(name+".url", im.URL)
		need(name+".file_input", im.FileInput)
		need(name+".upload_button", im.UploadButton)
		need(name+".result", im.Result)
		if im.AfterUpload != nil {
			need(name+".after_upload.ready", im.AfterUpload.Ready)
			need(name+".after_upload.button", im.AfterUpload.Button)
		}
	}
	for name, rm := range map[string]*ReportMap{"exports.trial_balance": m.Exports.TrialBalance, "exports.payroll": m.Exports.Payroll} {
		if rm == nil {
			continue
		}
		need(name+".url", rm.URL)
		need(name+".ready", rm.Ready)
		need(name+".list_button", rm.ListButton)
		need(name+".excel_button", rm.ExcelButton)
		if len(rm.Fields) == 0 {
			missing = append(missing, name+".fields")
		}
		for i, f := range rm.Fields {
			need(fmt.Sprintf("%s.fields[%d].selector", name, i), f.Selector)
			need(fmt.Sprintf("%s.fields[%d].layout", name, i), f.Layout)
			if f.Value != PeriodStartValue && f.Value != PeriodEndValue {
				missing = append(missing, fmt.Sprintf("%s.fields[%d].value (start | end)", name, i))
			}
		}
	}
	if m.EdefterCheck != nil {
		// validate eksikleri need ile ekler; geçersiz değerleri döner.
		bad := m.EdefterCheck.Uncompliant.validate("edefter_check.uncompliant", need)
		missing = append(missing, bad...)
		if m.EdefterCheck.Duplicate != nil {
			bad = m.EdefterCheck.Duplicate.validate("edefter_check.duplicate", need)
			missing = append(missing, bad...)
		}
	}
	if len(m.AllowedHosts) == 0 {
		missing = append(missing, "allowed_hosts")
	}
	if len(m.PlanFile.Columns) == 0 {
		missing = append(missing, "plan_file.columns")
	}
	if len(missing) > 0 {
		return fmt.Errorf("ekran haritası eksik: %s", strings.Join(missing, ", "))
	}
	u, err := url.Parse(m.StartURL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return errors.New("ekran haritası: start_url geçerli bir adres değil")
	}
	if !hostAllowed(m.AllowedHosts, u.Hostname()) {
		return errors.New("ekran haritası: start_url alan listesinde değil")
	}
	return nil
}

// Resolve haritadaki göreli adresi start_url'e göre mutlak yapar.
func (m *Map) Resolve(p string) (string, error) {
	base, err := url.Parse(m.StartURL)
	if err != nil {
		return "", err
	}
	ref, err := url.Parse(p)
	if err != nil {
		return "", err
	}
	out := base.ResolveReference(ref)
	if !hostAllowed(m.AllowedHosts, out.Hostname()) {
		return "", fmt.Errorf("adres alan listesinde değil: %s", out.Hostname())
	}
	return out.String(), nil
}

// hostAllowed alan listesi denetimi (§5.5).
func hostAllowed(allowed []string, host string) bool {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	if host == "" {
		return false
	}
	for _, a := range allowed {
		a = strings.ToLower(strings.TrimSpace(a))
		if suffix, ok := strings.CutPrefix(a, "*."); ok {
			if strings.HasSuffix(host, "."+suffix) {
				return true
			}
			continue
		}
		if host == a {
			return true
		}
	}
	return false
}

// urlAllowed bir gezinme adresi alan listesinde mi. http(s) dışı iç
// sayfalar (about:blank, tarayıcı hata sayfası) gezinme sayılmaz.
func urlAllowed(allowed []string, raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	switch u.Scheme {
	case "http", "https":
		return hostAllowed(allowed, u.Hostname())
	case "about", "chrome-error":
		return true
	}
	return false
}
