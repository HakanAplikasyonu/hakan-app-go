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
	Active  bool                  `json:"active"`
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
	screens map[string]Screen
	message string
	sent    string
	sentAt  *time.Time
}

// Keşif hataları.
var (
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
	st := &DiscoveryStatus{Active: true, Message: d.message, SentUUID: d.sent}
	if d.sentAt != nil {
		t := *d.sentAt
		st.SentAt = &t
	}
	st.Steps = discoverySteps(d.screens)
	return st
}

func discoverySteps(screens map[string]Screen) []DiscoveryStepStatus {
	out := make([]DiscoveryStepStatus, 0, len(DiscoverySteps))
	for _, s := range DiscoverySteps {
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

// StartDiscovery keşif modunu açar: yardımcı tarayıcı Luca giriş sayfasında
// açılır, kullanıcı kendisi girer. Kayıtlı giriş varsa ve ofis izin verdiyse
// mevcut kayıtlı giriş akışı formu bir kez doldurur. Çalışan görev varsa
// açılmaz.
func (r *Runner) StartDiscovery() error {
	r.mu.Lock()
	if r.current != nil {
		r.mu.Unlock()
		return ErrBusy
	}
	if r.disc == nil || !r.disc.active {
		r.disc = &discovery{active: true, screens: map[string]Screen{}}
	}
	r.disc.message = "Yardımcı pencerede Luca'ya giriş yapın, listedeki ekranları sırayla açıp her birinde \"Bu ekranı kaydet\"e basın. Yardımcı Luca'da hiçbir şeye tıklamaz ve yazmaz."
	consent := r.office.Consent != nil
	r.mu.Unlock()
	r.emit()
	go func() {
		if err := r.Helper.Open(); err != nil {
			r.setDiscoveryMessage("Yardımcı tarayıcı açılamadı: " + err.Error())
			return
		}
		if !consent {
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
	if !r.discoveryActive() {
		return DiscoveryStepStatus{}, ErrDiscoveryOff
	}
	sc, err := r.Helper.CaptureScreen(ctx, step)
	if err != nil {
		return DiscoveryStepStatus{}, err
	}
	r.mu.Lock()
	if r.disc == nil || !r.disc.active {
		r.mu.Unlock()
		return DiscoveryStepStatus{}, ErrDiscoveryOff
	}
	r.disc.screens[step] = sc
	r.disc.message = ""
	var row DiscoveryStepStatus
	for _, s := range discoverySteps(r.disc.screens) {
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
	rep := ScreenReport{Format: ScreenReportFormat, MapVersion: r.Helper.Map.Version, CreatedAt: time.Now().UTC(), Screens: []Screen{}}
	for _, s := range DiscoverySteps {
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
		sum.Steps = discoverySteps(r.disc.screens)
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
	}
	r.mu.Unlock()
	r.emit()
	return out.UUID, nil
}
