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
	"regexp"
	"sort"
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
	// Schema harita şeması (boş = 1). 2: genişletilmiş seçiciler (sel.go),
	// ekran açma yolları (open), açılır pencere kapatma (popups), firma ve
	// dönem seçim kutuları, rapor seçimleri. Yardımcının bilmediği şema
	// reddedilir.
	Schema int `json:"schema,omitempty"`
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
	// AppURL giriş sonrası uygulama sayfası (ör. çerçeveli Luca ana sayfası).
	// Çerçeveye yüklenen ekranlarda çerçeve yoksa önce buraya gidilir.
	AppURL string `json:"app_url,omitempty"`
	// Popups açılır pencere kapatma düğmeleri ("Bir daha gösterme" gibi).
	// Oturum açılınca ve her ekran açılışında görünen hepsine basılır.
	Popups []string `json:"popups,omitempty"`

	Session    SessionMap  `json:"session"`
	Company    CompanyMap  `json:"company"`
	Accounts   AccountsMap `json:"accounts"`
	Import     ImportMap   `json:"import"`
	PlanImport ImportMap   `json:"plan_import"`
	PlanFile   PlanFileMap `json:"plan_file"`
	// Plan "Hesap Planı Listesi" ekranı (plan.go): Luca'nın kendi hesap
	// planı, hesabın türüyle (Ana / Alt). Yoksa yardımcı planı okumaz,
	// eksik hesap açmaz; aktarım eskisi gibi sürer.
	Plan *PlanMap `json:"plan,omitempty"`
	// VoucherExport Fiş Listesi ekranı: kesilen fişin doğrulandığı yer.
	VoucherExport *ListScreenMap `json:"fis_export,omitempty"`
	Logout        LogoutMap      `json:"logout"`
	// Exports Luca'dan rapor indirme ekranları (sözleşme 1.6: mizan,
	// bordro). Yalnızca listele ve Excel'e aktar; kayıt değiştiren düğme yok.
	Exports ExportsMap `json:"exports"`
	// DiscoverySteps "Luca ekranlarını tanıt" kontrol listesi (beta.11).
	// Varsa yardımcının gömülü listesinin yerine geçer; böylece liste ve
	// ipuçları masaüstü sürümü olmadan değişebilir.
	DiscoverySteps []DiscoveryStep `json:"discovery_steps,omitempty"`
	// LedgerCheck e-Defter uyumu kontrolünün listeleme ekranları (salt
	// okuma, ledger.go). Yoksa luca_edefter_check görevi MAP_UNSUPPORTED
	// ile biter.
	LedgerCheck *LedgerCheckMap `json:"edefter_check,omitempty"`
	TODO        []string        `json:"todo,omitempty"`
}

// OpenStep bir ekranı açma yolu. Frame doluysa URL o çerçeveye yüklenir
// (çerçeve yoksa önce app_url açılır); boşsa sekme URL'e gider. Ardından
// Menu öğelerine sırayla basılır. Ekranda birden çok yol varsa sırayla
// denenir: ilki birincil, sonrakiler yedektir.
type OpenStep struct {
	Frame string   `json:"frame,omitempty"`
	URL   string   `json:"url,omitempty"`
	Menu  []string `json:"menu,omitempty"`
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
	// Open ekranı açma yolları (şema 2; varsa URL ve Menu yerine).
	Open []OpenStep `json:"open,omitempty"`
	// Ready rapor süzgeç formunun işareti.
	Ready string `json:"ready"`
	// Fields dönem alanları (başlangıç / bitiş tarihi, ay, yıl).
	Fields []PeriodField `json:"fields"`
	// Selects sabit seçimler (ör. Rapor Türü = Excel). Değer seçeneğin
	// value'su ya da görünen yazısıdır.
	Selects []SelectStep `json:"selects,omitempty"`
	// ListButton "Listele" düğmesi. Şema 2'de isteğe bağlı (ekranda Listele
	// yoksa rapor doğrudan Excel düğmesiyle alınır).
	ListButton string `json:"list_button,omitempty"`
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
	// Portal ortak giriş sayfasında Luca'yı açan düğme (giriş ile Luca
	// arasındaki sayfa). Boşsa Luca'nın bilinen düğmesi.
	Portal string `json:"portal,omitempty"`
	// Login kayıtlı giriş için form alanları (login.go). İsteğe bağlı.
	Login LoginMap `json:"login,omitempty"`
}

// lucaPortal agiris.luca.com.tr ortak giriş sayfasındaki düğme.
const lucaPortal = ":text('LUCA MALİ MÜŞAVİR PAKETİ')"

// lucaCaptcha Giriş'ten sonra aynı adreste açılan güvenlik kodu sayfasının alanı
// (iki aşamalı doğrulaması kapalı hesaplarda zorunlu).
const lucaCaptcha = "#captcha-input"

func (l LoginMap) captcha() string { return nonEmptyStr(l.Captcha, lucaCaptcha) }

func (s SessionMap) portal() string { return nonEmptyStr(s.Portal, lucaPortal) }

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
	// CaptchaImage kodun resmi, CaptchaSubmit onay düğmesi, CaptchaNew yeni
	// resim düğmesi: kod HAKAN'da sorulur (code.go). Boşsa Luca'nın bilinenleri.
	CaptchaImage  string `json:"captcha_image,omitempty"`
	CaptchaSubmit string `json:"captcha_submit,omitempty"`
	CaptchaNew    string `json:"captcha_new,omitempty"`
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
	// Select firma seçim kutusu (şema 2): seçeneğin yazısında VKN'si geçen
	// firma, yoksa ofisin onayladığı adla (görevde taxpayer.luca_label) aynı
	// olan seçilir (şema 3). Doluysa switch_url / row yolu kullanılmaz.
	Select string `json:"select,omitempty"`
	// Header Luca ana sayfa başlığı ("Şu an … şirketinin … döneminde
	// çalışıyorsunuz! TC Kimlik No: … Vergi No: …"; şema 3). Yalnız
	// doğrulanmış haritada kullanılır; yoksa başlık sayfa metninde desenle
	// aranır (header.go).
	Header string `json:"header,omitempty"`
	// PeriodSelect dönem seçim kutusu (şema 2): görevin dönem yılını içeren
	// seçenek seçilir; seçili dönem zaten o yılsa dokunulmaz.
	PeriodSelect string `json:"period_select,omitempty"`
	// Confirm seçimden sonra çıkan "Tamam". Boşsa Luca'nın bilinen düğmesi.
	Confirm string `json:"confirm,omitempty"`
}

// AccountsMap hesap planı / cari listesi ekranı (Senaryo 1, adım 2).
type AccountsMap struct {
	URL string `json:"url"`
	// Open ekranı açma yolları (şema 2; varsa URL yerine).
	Open  []OpenStep `json:"open,omitempty"`
	Ready string     `json:"ready"`
	Row   string     `json:"row"`
	Code  string     `json:"code"`
	Name  string     `json:"name"`
	VKN   string     `json:"vkn"`
	// TCKN şahıs carilerinin kimlik numarası hücresi (VKN hücresi boşsa).
	TCKN string `json:"tckn,omitempty"`
	// ClassSelect / Classes: liste hesap sınıfına göre süzülüyorsa (Luca
	// "Cari Hesap Planı Listesi": tek seferde bir sınıf) okunacak sınıflar.
	// Seçim yalnız listeyi süzer; kayıt değiştirmez.
	ClassSelect string   `json:"class_select,omitempty"`
	Classes     []string `json:"classes,omitempty"`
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
	URL string `json:"url"`
	// Open ekranı açma yolları (şema 2; varsa URL yerine).
	Open  []OpenStep `json:"open,omitempty"`
	Ready string     `json:"ready"`
	// OpenButton dosya alanını gösteren pencereyi açan düğme (şema 2, ör.
	// "Fiş Aktarım"). Doluysa ekran açılınca basılır, dosya alanı beklenir.
	OpenButton string       `json:"open_button,omitempty"`
	FileInput  string       `json:"file_input"`
	Selects    []SelectStep `json:"selects,omitempty"`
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
	// AfterUpload Yükle'den SONRAKİ adım (Luca Excel Veri Aktarımı: "Fiş
	// Kes"). İsteğe bağlı: haritada yoksa sonuç Yükle'den hemen sonra
	// okunur (eski akış).
	AfterUpload *AfterUploadMap `json:"after_upload,omitempty"`
}

// AfterUploadMap Yükle'den sonraki Fiş Kes adımı (post.go). Luca'da yüklenen
// fişler aynı ekranda listelenir; ayrı bir pencere yoktur. Kesilmeyen
// kayıtlar 24 saat içinde silinir.
type AfterUploadMap struct {
	// List yüklenen fişlerin listelendiği alan; yazısı okunur.
	List string `json:"list,omitempty"`
	// Voucher listedeki bir fişin bloğu (isteğe bağlı). Boşsa fişler List'in
	// yazısında VoucherMark sayılarak bulunur.
	Voucher string `json:"voucher,omitempty"`
	// VoucherMark her fişin başlığında bir kez geçen yazı ("Fiş No:").
	VoucherMark string `json:"voucher_mark,omitempty"`
	// SelectAllButton "Tümünü Seç": listedeki bütün fişleri işaretler.
	SelectAllButton string `json:"select_all_button,omitempty"`
	// Checkbox fişlerin işaret kutuları (isteğe bağlı). Doluysa Tümünü Seç'ten
	// sonra işaretli kutu sayısı doğrulanır.
	Checkbox string `json:"checkbox,omitempty"`
	// NextPage "Sonraki Sayfa" (isteğe bağlı). Etkinse liste tek sayfa
	// değildir; Fiş Kes müşavire bırakılır.
	NextPage string `json:"next_page,omitempty"`
	// CutButton işaretli fişleri kesen "Fiş Kes". En çok bir kez basılır.
	CutButton string `json:"cut_button,omitempty"`
	// Outcome sonucun yazıldığı alan ("İşlem Takip"; isteğe bağlı). Boşsa
	// sonuç sayfanın ve çerçevelerinin yazısında aranır.
	Outcome string `json:"outcome,omitempty"`
	// DonePattern kesilen, ErrorPattern kesilemeyen fiş sayısı (ilk grup).
	DonePattern  string `json:"done_pattern,omitempty"`
	ErrorPattern string `json:"error_pattern,omitempty"`
	// LinePattern sonucun fiş satırı: sıra, toplam, ileti. LineOK başarılı
	// satırda geçen yazı. NoneText işaretli fiş yokken çıkan uyarı. Boşsa
	// post.go'daki varsayılanlar.
	LinePattern string `json:"line_pattern,omitempty"`
	LineOK      string `json:"line_ok,omitempty"`
	NoneText    string `json:"none_text,omitempty"`

	// Eski pencere akışının alanları (harita 11 ve öncesi). Yardımcı bunları
	// kullanmaz; eski haritalar okunabilsin ve eski yardımcılar (ready ve
	// button zorunlu) yeni haritayı reddetmesin diye durur.
	Row        string       `json:"row,omitempty"`
	RowOK      string       `json:"row_ok,omitempty"`
	RowDetail  string       `json:"row_detail,omitempty"`
	OpenButton string       `json:"open_button,omitempty"`
	Ready      string       `json:"ready,omitempty"`
	Selects    []SelectStep `json:"selects,omitempty"`
	Button     string       `json:"button,omitempty"`
	Verify     string       `json:"verify,omitempty"`
}

// ListScreenMap yalnız okunan bir liste ekranı.
type ListScreenMap struct {
	URL   string     `json:"url"`
	Open  []OpenStep `json:"open,omitempty"`
	Ready string     `json:"ready"`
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

// ErrNoPlanScreen ekran haritasında "Hesap Planı Listesi" ekranı yok.
var ErrNoPlanScreen = errors.New("ekran haritasında hesap planı listesi yok")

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
	if m.Schema > MapSchema {
		return fmt.Errorf("ekran haritası şema %d; bu yardımcı en çok şema %d'yi tanıyor", m.Schema, MapSchema)
	}
	need("start_url", m.StartURL)
	need("session.logged_in", m.Session.LoggedIn)
	need("company.current_vkn", m.Company.CurrentVKN)
	if len(m.Accounts.Open) == 0 {
		need("accounts.url", m.Accounts.URL)
	}
	need("accounts.row", m.Accounts.Row)
	need("accounts.code", m.Accounts.Code)
	for name, im := range map[string]ImportMap{"import": m.Import, "plan_import": m.PlanImport} {
		if len(im.Open) == 0 {
			need(name+".url", im.URL)
		}
		need(name+".file_input", im.FileInput)
		need(name+".upload_button", im.UploadButton)
		need(name+".result", im.Result)
		if err := distinctEvidence(name, map[string]string{"ready": im.Ready, "upload_button": im.UploadButton, "result": im.Result}); err != nil {
			return err
		}
		if au := im.AfterUpload; au != nil {
			if err := distinctEvidence(name+".after_upload", map[string]string{"list": au.List, "select_all_button": au.SelectAllButton, "cut_button": au.CutButton}); err != nil {
				return err
			}
			for field, re := range map[string]string{"done_pattern": au.DonePattern, "error_pattern": au.ErrorPattern, "line_pattern": au.LinePattern} {
				if _, err := regexp.Compile(re); err != nil {
					return fmt.Errorf("ekran haritası: %s.after_upload.%s geçersiz: %w", name, field, err)
				}
			}
		}
	}
	if pm := m.Plan; pm != nil {
		if len(pm.Open) == 0 {
			need("plan.url", pm.URL)
		}
		need("plan.row", pm.Row)
		need("plan.code", pm.Code)
		need("plan.type", pm.Type)
		need("plan.leaf_text", pm.LeafText)
		need("plan.class_select", pm.ClassSelect)
		if len(pm.Classes) == 0 {
			missing = append(missing, "plan.classes")
		}
	}
	for name, rm := range map[string]*ReportMap{"exports.trial_balance": m.Exports.TrialBalance, "exports.payroll": m.Exports.Payroll} {
		if rm == nil {
			continue
		}
		if len(rm.Open) == 0 {
			need(name+".url", rm.URL)
		}
		need(name+".ready", rm.Ready)
		if m.Schema < 2 {
			need(name+".list_button", rm.ListButton)
		}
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
	if m.LedgerCheck != nil {
		// validate eksikleri need ile ekler; geçersiz değerleri döner.
		bad := m.LedgerCheck.Uncompliant.validate("edefter_check.uncompliant", need)
		missing = append(missing, bad...)
		if m.LedgerCheck.Duplicate != nil {
			bad = m.LedgerCheck.Duplicate.validate("edefter_check.duplicate", need)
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
	if err := validateDiscoverySteps(m.DiscoverySteps); err != nil {
		return err
	}
	return m.validateOpen()
}

// validateOpen şema 2 ekran açma yollarını ve app_url'i denetler.
// distinctEvidence: "ekran hazır", "basılacak düğme" ve "sonuç" aynı öğe
// olamaz (#1031 madde 2). Aynı öğe baştan ekranda olduğu için bekleme hemen
// geçer ve basmanın sonucu hiç görülmez; böyle bir harita kullanılmaz.
func distinctEvidence(scope string, fields map[string]string) error {
	seen := map[string]string{}
	names := make([]string, 0, len(fields))
	for n := range fields {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		v := strings.TrimSpace(fields[n])
		if v == "" {
			continue
		}
		if prev, ok := seen[v]; ok {
			return fmt.Errorf("ekran haritası: %s.%s ile %s.%s aynı öğe; kanıt ile düğme ayrı olmalı", scope, prev, scope, n)
		}
		seen[v] = n
	}
	return nil
}

func (m *Map) validateOpen() error {
	steps := map[string][]OpenStep{
		"accounts": m.Accounts.Open, "import": m.Import.Open, "plan_import": m.PlanImport.Open,
	}
	if m.Plan != nil {
		steps["plan"] = m.Plan.Open
	}
	if m.Exports.TrialBalance != nil {
		steps["exports.trial_balance"] = m.Exports.TrialBalance.Open
	}
	if m.Exports.Payroll != nil {
		steps["exports.payroll"] = m.Exports.Payroll.Open
	}
	if m.LedgerCheck != nil {
		steps["edefter_check.uncompliant"] = m.LedgerCheck.Uncompliant.Open
		if m.LedgerCheck.Duplicate != nil {
			steps["edefter_check.duplicate"] = m.LedgerCheck.Duplicate.Open
		}
	}
	needApp := false
	for name, list := range steps {
		for i, st := range list {
			if strings.TrimSpace(st.URL) == "" && len(st.Menu) == 0 {
				return fmt.Errorf("ekran haritası: %s.open[%d] boş", name, i)
			}
			if st.URL != "" {
				if _, err := m.Resolve(st.URL); err != nil {
					return fmt.Errorf("ekran haritası: %s.open[%d]: %w", name, i, err)
				}
			}
			if st.Frame != "" {
				needApp = true
			}
		}
	}
	if m.AppURL != "" || needApp {
		if strings.TrimSpace(m.AppURL) == "" {
			return errors.New("ekran haritası: çerçeveli ekran yolu için app_url gerekli")
		}
		if _, err := m.Resolve(m.AppURL); err != nil {
			return fmt.Errorf("ekran haritası: app_url: %w", err)
		}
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
