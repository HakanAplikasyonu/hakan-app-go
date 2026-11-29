package helper

// Keşif modunun çalıştırıcı tarafı: kontrol listesi, kaydedilen ekranlar,
// özet, sunucuya gönderme ve dosyaya kaydetme. Keşif açıkken yardımcı görev
// almaz; ekran haritası yer tutucu (placeholder) olsa da çalışır.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"
	"unicode/utf8"
)

// DiscoveryStepStatus kontrol listesindeki bir adımın durumu.
type DiscoveryStepStatus struct {
	DiscoveryStep
	Captured   bool       `json:"captured"`
	CapturedAt *time.Time `json:"captured_at,omitempty"`
	URLPath    string     `json:"url_path,omitempty"`
	Frames     int        `json:"frames,omitempty"`
	Elements   int        `json:"elements,omitempty"`
	Labels     int        `json:"labels,omitempty"`
	Truncated  bool       `json:"truncated,omitempty"`
	// Kullanıcının farkı görmesi için kısa özet (resim yok; metinler
	// maskeli): sayfa başlığı ve ilk başlık / menü yazısı.
	ScreenTitle string `json:"screen_title,omitempty"`
	Heading     string `json:"heading,omitempty"`
	// Window ekran ilk sekmeden başka bir pencereden okundu (ör. Luca
	// paketinin açıldığı pencere).
	Window bool `json:"window,omitempty"`
	// OutsideHost pencere izinli alan adı dışında; kayıt yine alınır.
	OutsideHost string `json:"outside_host,omitempty"`
	// Warning bu ekranın yapısı daha önce kaydedilen bir adımla aynı.
	Warning string `json:"warning,omitempty"`
}

// DiscoveryStatus arayüz için keşif özeti.
type DiscoveryStatus struct {
	Active bool `json:"active"`
	// Site "luca" ya da "sgk".
	Site    string                `json:"site"`
	Steps   []DiscoveryStepStatus `json:"steps"`
	Message string                `json:"message,omitempty"`
	// SentUUID son gönderilen raporun sunucudaki kimliği.
	SentUUID string     `json:"sent_uuid,omitempty"`
	SentAt   *time.Time `json:"sent_at,omitempty"`
}

// DiscoverySummary "Gönder"den önce kullanıcıya gösterilen özet.
type DiscoverySummary struct {
	Screens int    `json:"screens"`
	Bytes   int    `json:"bytes"`
	Preview string `json:"preview"`
	// PreviewCut önizleme uzun olduğu için kısaltıldı (gönderilen tamamıdır).
	PreviewCut bool                  `json:"preview_cut"`
	Steps      []DiscoveryStepStatus `json:"steps"`
}

type discovery struct {
	active  bool
	site    string
	screens map[string]Screen
	message string
	sent    string
	sentAt  *time.Time
}

// Keşif hataları.
var (
	// ErrNoSGKHelper SGK yardımcısı kurulmadı.
	ErrNoSGKHelper    = errors.New("SGK yardımcısı hazır değil")
	ErrDiscoveryOff   = errors.New("ekran tanıtma açık değil")
	ErrDiscoveryEmpty = errors.New("henüz kaydedilmiş ekran yok")
	ErrNoAgent        = errors.New("önce oturum açıp ofis seçin")
	// ErrNotAdmin sunucu ofis yöneticisi yetkisi istedi (403).
	ErrNotAdmin = errors.New("ekran raporunu yalnızca ofis yöneticisi gönderebilir")
)

const maxDiscoveryPreview = 20000

func (r *Runner) discoveryStatusLocked() *DiscoveryStatus {
	d := r.disc
	if d == nil || !d.active {
		return nil
	}
	st := &DiscoveryStatus{Active: true, Site: d.site, Message: d.message, SentUUID: d.sent}
	if d.sentAt != nil {
		t := *d.sentAt
		st.SentAt = &t
	}
	st.Steps = discoverySteps(d.site, d.screens)
	return st
}

func discoverySteps(site string, screens map[string]Screen) []DiscoveryStepStatus {
	steps := siteSteps(site)
	out := make([]DiscoveryStepStatus, 0, len(steps))
	for i, s := range steps {
		row := DiscoveryStepStatus{DiscoveryStep: s}
		if sc, ok := screens[s.Key]; ok {
			at := sc.CapturedAt
			row.Captured, row.CapturedAt, row.URLPath = true, &at, sc.URLPath
			row.Frames, row.Elements, row.Labels, row.Truncated = len(sc.Frames), len(sc.Elements), len(sc.Labels), sc.Truncated
			row.ScreenTitle, row.Heading = sc.Title, screenHeading(sc)
			row.Window, row.OutsideHost = sc.window, sc.outside
			row.Warning = sameScreenWarning(steps, i, screens)
		}
		out = append(out, row)
	}
	return out
}

// msgSameAsPrevious aynı yapı bir önceki adımda da kaydedilmiş.
const msgSameAsPrevious = "Ekran değişmedi: bu ekran bir önceki adımla aynı görünüyor. Menüden ilgili ekranı açtığınızdan emin olun; Luca paketi yeni pencerede açıldıysa o pencerede ekranı açıp yeniden kaydedin."

// sameScreenWarning adımın ekranı, ondan ÖNCE kaydedilmiş başka bir adımın
// ekranıyla aynı yapıdaysa uyarı metni. İlk kaydedilen temiz kalır.
func sameScreenWarning(steps []DiscoveryStep, i int, screens map[string]Screen) string {
	sc := screens[steps[i].Key]
	if sc.fp == "" {
		return ""
	}
	same := -1
	for j, o := range steps {
		if j == i {
			continue
		}
		other, ok := screens[o.Key]
		if !ok || other.fp != sc.fp || !other.CapturedAt.Before(sc.CapturedAt) {
			continue
		}
		if same < 0 || j == i-1 {
			same = j
		}
	}
	switch {
	case same < 0:
		return ""
	case same == i-1:
		return msgSameAsPrevious
	}
	return "Ekran değişmedi: bu ekran \"" + steps[same].Title + "\" adımında kaydedilenle aynı görünüyor. Menüden ilgili ekranı açtığınızdan emin olun."
}

// screenHeading ekranın ilk başlığı (h1–h4) ya da ilk menü / sekme yazısı.
func screenHeading(sc Screen) string {
	for _, l := range sc.Labels {
		switch l.Tag {
		case "h1", "h2", "h3", "h4":
			return l.Text
		}
	}
	for _, e := range sc.Elements {
		if e.Text != "" && (e.Role == "menuitem" || e.Role == "tab" || e.Role == "treeitem") {
			return e.Text
		}
	}
	return ""
}

// screenFingerprint ekranın yapısının özeti: adres, başlık, çerçeveler,
// öğeler ve etiketler (kayıt zamanı hariç). Aynı ekranın iki kaydı aynı
// özeti verir.
func screenFingerprint(sc Screen) string {
	h := sha256.New()
	w := func(parts ...string) {
		for _, p := range parts {
			_, _ = h.Write([]byte(p))
			_, _ = h.Write([]byte{0})
		}
		_, _ = h.Write([]byte{1})
	}
	w(sc.URLPath, sc.Title)
	for _, f := range sc.Frames {
		w("f", f.Path, f.Name, f.ID, f.URLPath, strconv.FormatBool(f.Accessible))
	}
	for _, e := range sc.Elements {
		w("e", e.Frame, e.Tag, e.Type, e.ID, e.Name, e.Selector, e.Text)
	}
	for _, l := range sc.Labels {
		w("l", l.Frame, l.Tag, l.Text)
	}
	return hex.EncodeToString(h.Sum(nil))[:32]
}

// SetSGKHelper "SGK ekranlarını tanıt" için SGK yardımcısını bağlar (SGK
// görevlerinin kullandığı aynı tarayıcı profili ve sgk.json haritası).
func (r *Runner) SetSGKHelper(h *Helper) {
	r.mu.Lock()
	r.sgk = h
	r.mu.Unlock()
}

// siteHelper sitenin yardımcısı: Luca'da çalıştırıcının yardımcısı, SGK'da
// SGK yardımcısı.
func (r *Runner) siteHelper(site string) (*Helper, error) {
	if site != SiteSGK {
		return r.Helper, nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.sgk == nil {
		return nil, ErrNoSGKHelper
	}
	return r.sgk, nil
}

func (r *Runner) discoveryActive() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.disc != nil && r.disc.active
}

func (r *Runner) setDiscoveryMessage(msg string) {
	r.mu.Lock()
	if r.disc != nil {
		r.disc.message = msg
	}
	r.mu.Unlock()
	r.emit()
}

// StartDiscovery keşif modunu açar. site "luca" (boş da luca) ya da "sgk".
// Luca'da yardımcı tarayıcı Luca giriş sayfasında açılır; kayıtlı giriş
// varsa ve ofis izin verdiyse mevcut kayıtlı giriş akışı formu bir kez
// doldurur. SGK'da SGK yardımcısının tarayıcısı (kendi profili) sgk.json'daki
// İşveren Sistemi giriş sayfasında açılır; girişi kullanıcı kendisi yapar
// (kayıtlı giriş kullanılmaz). Başka bir site için açık keşif varsa
// kaydedilen ekranları silinip yenisi açılır. Çalışan görev varsa açılmaz.
func (r *Runner) StartDiscovery(site string) error {
	site, err := NormalizeSite(site)
	if err != nil {
		return err
	}
	sh, err := r.siteHelper(site)
	if err != nil {
		return err
	}
	r.mu.Lock()
	if r.current != nil {
		r.mu.Unlock()
		return ErrBusy
	}
	var prev *Helper
	if r.disc == nil || !r.disc.active || r.disc.site != site {
		if r.disc != nil && r.disc.active && r.disc.site != site {
			prev = r.Helper
			if r.disc.site == SiteSGK {
				prev = r.sgk
			}
		}
		r.disc = &discovery{active: true, site: site, screens: map[string]Screen{}}
	}
	if site == SiteSGK {
		r.disc.message = "Yardımcı pencerede SGK İşveren Sistemi'ne kendiniz giriş yapın, listedeki ekranları sırayla açıp her birinde \"Bu ekranı kaydet\"e basın. Yardımcı SGK'da hiçbir şeye tıklamaz ve yazmaz; güvenlik kodu resminin kendisini almaz."
	} else {
		r.disc.message = "Yardımcı pencerede Luca'ya giriş yapın, listedeki ekranları sırayla açıp her birinde \"Bu ekranı kaydet\"e basın. Yardımcı Luca'da hiçbir şeye tıklamaz ve yazmaz."
	}
	consent := r.office.Consent != nil
	r.mu.Unlock()
	if prev != nil {
		prev.StopPageWatch()
	}
	r.emit()
	go func() {
		if err := sh.Open(); err != nil {
			r.setDiscoveryMessage("Yardımcı tarayıcı açılamadı: " + err.Error() + ". Ekranları tanıtmayı kapatıp yeniden açın.")
			return
		}
		// Kaydet o an görünen pencereyi okusun diye açık sayfalar izlenir.
		sh.StartPageWatch()
		if site == SiteSGK || !consent {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), r.Helper.Opts.LoginTimeout)
		defer cancel()
		if msg, err := r.Helper.DiscoveryLogin(ctx); err == nil && msg != "" {
			r.setDiscoveryMessage(msg)
		}
	}()
	return nil
}

// StopDiscovery keşfi kapatır ve kaydedilen ekranları bellekten siler.
// Luca oturumuna ve yardımcı pencereye dokunmaz.
func (r *Runner) StopDiscovery() {
	r.mu.Lock()
	r.disc = nil
	sgk := r.sgk
	r.mu.Unlock()
	r.Helper.StopDiscoveryLoginAndWatch()
	if sgk != nil {
		sgk.StopPageWatch()
	}
	r.emit()
	// Duraklayan görev yoklaması hemen sürsün.
	r.Kick()
}

// CaptureDiscovery o anki ekranı adımın kaydı olarak saklar (aynı adım
// yeniden kaydedilirse eskisinin yerine geçer).
func (r *Runner) CaptureDiscovery(ctx context.Context, step string) (DiscoveryStepStatus, error) {
	r.mu.Lock()
	if r.disc == nil || !r.disc.active {
		r.mu.Unlock()
		return DiscoveryStepStatus{}, ErrDiscoveryOff
	}
	site := r.disc.site
	r.mu.Unlock()
	sh, err := r.siteHelper(site)
	if err != nil {
		return DiscoveryStepStatus{}, err
	}
	sc, err := sh.CaptureScreen(ctx, site, step)
	if err != nil {
		return DiscoveryStepStatus{}, err
	}
	r.mu.Lock()
	if r.disc == nil || !r.disc.active || r.disc.site != site {
		r.mu.Unlock()
		return DiscoveryStepStatus{}, ErrDiscoveryOff
	}
	sc.fp = screenFingerprint(sc)
	r.disc.screens[step] = sc
	var row DiscoveryStepStatus
	for _, s := range discoverySteps(site, r.disc.screens) {
		if s.Key == step {
			row = s
		}
	}
	// Uyarı ekranın üstünde de görünsün.
	switch {
	case row.Warning != "":
		r.disc.message = row.Warning
	case row.OutsideHost != "":
		r.disc.message = "Bu ekran izinli adreslerin dışında bir pencerede (" + row.OutsideHost + "); yine de kaydedildi ve raporda adresi görünür."
	default:
		r.disc.message = ""
	}
	r.mu.Unlock()
	r.emit()
	return row, nil
}

// DiscoveryReport kaydedilen ekranların raporu (kontrol listesi sırasıyla).
func (r *Runner) DiscoveryReport() (ScreenReport, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.disc == nil || !r.disc.active {
		return ScreenReport{}, ErrDiscoveryOff
	}
	site := r.disc.site
	version := r.Helper.CurrentMap().Version
	if site == SiteSGK && r.sgk != nil {
		version = r.sgk.CurrentMap().Version
	}
	rep := ScreenReport{Format: ScreenReportFormat, Site: site, MapVersion: version, CreatedAt: time.Now().UTC(), Screens: []Screen{}}
	for _, s := range siteSteps(site) {
		if sc, ok := r.disc.screens[s.Key]; ok {
			rep.Screens = append(rep.Screens, sc)
		}
	}
	if len(rep.Screens) == 0 {
		return ScreenReport{}, ErrDiscoveryEmpty
	}
	return rep, nil
}

// ExportDiscovery raporun okunaklı JSON'u ("Dosyaya kaydet"; kabuk yazar).
func (r *Runner) ExportDiscovery() ([]byte, error) {
	rep, err := r.DiscoveryReport()
	if err != nil {
		return nil, err
	}
	return json.MarshalIndent(rep, "", "  ")
}

// SummarizeDiscovery gönderilecek JSON'un özeti ve önizlemesi.
func (r *Runner) SummarizeDiscovery() (DiscoverySummary, error) {
	raw, err := r.ExportDiscovery()
	if err != nil {
		return DiscoverySummary{}, err
	}
	rep, err := r.DiscoveryReport()
	if err != nil {
		return DiscoverySummary{}, err
	}
	sum := DiscoverySummary{Screens: len(rep.Screens), Bytes: len(raw), Preview: string(raw)}
	if len(raw) > maxDiscoveryPreview {
		cut := raw[:maxDiscoveryPreview]
		for len(cut) > 0 && !utf8.Valid(cut) {
			cut = cut[:len(cut)-1]
		}
		sum.Preview, sum.PreviewCut = string(cut), true
	}
	r.mu.Lock()
	if r.disc != nil {
		sum.Steps = discoverySteps(r.disc.site, r.disc.screens)
	}
	r.mu.Unlock()
	return sum, nil
}

// SendDiscovery raporu HAKAN sunucusuna gönderir (ofis yöneticisi; sunucu
// raporu sınırlı süre saklar). Döner: sunucudaki rapor kimliği.
func (r *Runner) SendDiscovery(ctx context.Context) (string, error) {
	agent := r.AgentUUID()
	if agent == "" {
		return "", ErrNoAgent
	}
	rep, err := r.DiscoveryReport()
	if err != nil {
		return "", err
	}
	var out struct {
		UUID string `json:"uuid"`
	}
	body := map[string]any{"agent_uuid": agent, "report": rep}
	if err := r.API.T.DoJSON(ctx, http.MethodPost, screenReportsPath, body, &out); err != nil {
		if status, _ := apiStatus(err); status == http.StatusForbidden {
			return "", ErrNotAdmin
		}
		return "", err
	}
	now := time.Now().UTC()
	r.mu.Lock()
	if r.disc != nil {
		r.disc.sent, r.disc.sentAt = out.UUID, &now
		r.disc.message = "Ekran raporu HAKAN'a gönderildi. Teşekkürler; geliştirici ekran haritasını bu rapordan dolduracak."
		if r.disc.site == SiteSGK {
			r.disc.message = "SGK ekran raporu HAKAN'a gönderildi. Teşekkürler; geliştirici SGK ekran haritasını bu rapordan dolduracak."
		}
	}
	r.mu.Unlock()
	r.emit()
	return out.UUID, nil
}
