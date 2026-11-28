package helper

// Keşif modunun çalıştırıcı tarafı: kontrol listesi, kaydedilen ekranlar,
// özet, sunucuya gönderme ve dosyaya kaydetme. Keşif açıkken yardımcı görev
// almaz; ekran haritası yer tutucu (placeholder) olsa da çalışır.

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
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
	for _, s := range steps {
		row := DiscoveryStepStatus{DiscoveryStep: s}
		if sc, ok := screens[s.Key]; ok {
			at := sc.CapturedAt
			row.Captured, row.CapturedAt, row.URLPath = true, &at, sc.URLPath
			row.Frames, row.Elements, row.Labels, row.Truncated = len(sc.Frames), len(sc.Elements), len(sc.Labels), sc.Truncated
		}
		out = append(out, row)
	}
	return out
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
	if r.disc == nil || !r.disc.active || r.disc.site != site {
		r.disc = &discovery{active: true, site: site, screens: map[string]Screen{}}
	}
	if site == SiteSGK {
		r.disc.message = "Yardımcı pencerede SGK İşveren Sistemi'ne kendiniz giriş yapın, listedeki ekranları sırayla açıp her birinde \"Bu ekranı kaydet\"e basın. Yardımcı SGK'da hiçbir şeye tıklamaz ve yazmaz; güvenlik kodu resminin kendisini almaz."
	} else {
		r.disc.message = "Yardımcı pencerede Luca'ya giriş yapın, listedeki ekranları sırayla açıp her birinde \"Bu ekranı kaydet\"e basın. Yardımcı Luca'da hiçbir şeye tıklamaz ve yazmaz."
	}
	consent := r.office.Consent != nil
	r.mu.Unlock()
	r.emit()
	go func() {
		if err := sh.Open(); err != nil {
			r.setDiscoveryMessage("Yardımcı tarayıcı açılamadı: " + err.Error())
			return
		}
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
	r.mu.Unlock()
	r.emit()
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
	r.disc.screens[step] = sc
	r.disc.message = ""
	var row DiscoveryStepStatus
	for _, s := range discoverySteps(site, r.disc.screens) {
		if s.Key == step {
			row = s
		}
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
	version := r.Helper.Map.Version
	if site == SiteSGK && r.sgk != nil {
		version = r.sgk.Map.Version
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
