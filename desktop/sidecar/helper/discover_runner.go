package helper

// Keşif modunun çalıştırıcı tarafı: kontrol listesi, kaydedilen ekranlar,
// özet, sunucuya gönderme ve dosyaya kaydetme. Keşif açıkken yardımcı görev
// almaz; ekran haritası yer tutucu (placeholder) olsa da çalışır.

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sort"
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
	// MenuPath etkin menü yolu (yalnız etiket).
	MenuPath []string `json:"menu_path,omitempty"`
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
	// pending önizlemesi gösterilen, henüz kaydedilmemiş ekran.
	pending *pendingCapture
	// lastAct son işlem (açılış, önizleme, kaydet, gönder): discoveryIdle
	// boyunca işlem olmazsa tanıtma kendiliğinden kapanır.
	lastAct time.Time
}

// discoveryIdle işlemsiz ekran tanıtmanın kendiliğinden kapanma süresi;
// discoveryIdleCheck yoklama aralığı (testte kısalır).
var (
	discoveryIdle      = 10 * time.Minute
	discoveryIdleCheck = 30 * time.Second
)

// msgDiscoveryIdle tanıtma işlemsiz kaldığı için kapandı (%d: saklanan
// ekran sayısı; 0 ise ikinci cümle yok).
const (
	msgDiscoveryIdle       = "Ekran tanıtma 10 dakika işlem yapılmadığı için kapandı; Luca aktarımları sürüyor."
	msgDiscoveryIdleParked = " Kaydettiğiniz %d ekran bu bilgisayarda saklandı; \"Luca ekranlarını tanıt\"a basınca kaldığınız yerden sürer (HAKAN kapanırsa silinir)."
)

// pendingCapture "Bu ekranı kaydet" önizlemesinde okunan ekran; "Kaydet"
// aynı okumayı saklar (Luca'ya ikinci kez bakılmaz).
type pendingCapture struct {
	token string
	step  string
	sc    Screen
	at    time.Time
}

// DiscoveryPreview "Bu ekranı kaydet"e basılınca, kaydetmeden önce
// gösterilen özet. Salt okunur bir okumadır; alan değeri, sorgu dizesi ya
// da sayı içermez (başlık ve başlık yazısı maskelidir, adres yalnızca alan
// adı + yol).
type DiscoveryPreview struct {
	// Token "Kaydet"te geri gönderilir; önizlenen okuma saklanır.
	Token string `json:"token"`
	// Step / StepTitle kaydedileceği kontrol listesi maddesi.
	Step      string `json:"step"`
	StepTitle string `json:"step_title"`
	// ScreenTitle sayfa başlığı; Heading ilk başlık ya da menü yazısı.
	ScreenTitle string `json:"screen_title,omitempty"`
	Heading     string `json:"heading,omitempty"`
	// URLPath alan adı + yol (sorgu, #parça, jsessionid yok).
	URLPath string `json:"url_path"`
	// MenuPath etkin menü yolu (Luca sol menü / ağaç ya da sekme; etiket).
	MenuPath    []string `json:"menu_path,omitempty"`
	Window      bool     `json:"window,omitempty"`
	OutsideHost string   `json:"outside_host,omitempty"`
	// Recapture bu madde daha önce kaydedildi ("Yeniden kaydet").
	Recapture bool `json:"recapture,omitempty"`
	// DuplicateOf aynı ekran başka bir maddeye kaydedilmiş; Warning
	// kullanıcıya gösterilen uyarı.
	DuplicateOf    string `json:"duplicate_of,omitempty"`
	DuplicateTitle string `json:"duplicate_title,omitempty"`
	Warning        string `json:"warning,omitempty"`
}

// previewTTL önizlemeden sonra "Kaydet" için süre; geçerse yeniden
// önizlenir (ekran bu arada değişmiş olabilir).
const previewTTL = 5 * time.Minute

// Keşif hataları.
var (
	// ErrNoSGKHelper SGK yardımcısı kurulmadı.
	ErrNoSGKHelper    = errors.New("SGK yardımcısı hazır değil")
	ErrDiscoveryOff   = errors.New("ekran tanıtma açık değil")
	ErrDiscoveryEmpty = errors.New("henüz kaydedilmiş ekran yok")
	ErrNoAgent        = errors.New("önce oturum açıp ofis seçin")
	// ErrNotAdmin sunucu ofis yöneticisi yetkisi istedi (403).
	ErrNotAdmin = errors.New("ekran raporunu yalnızca ofis yöneticisi gönderebilir")
	// ErrPreviewStale "Kaydet"e basılan önizleme artık geçerli değil.
	ErrPreviewStale = errors.New("önizleme eskidi; ekranı yeniden kaydetmek için \"Bu ekranı kaydet\"e basın")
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
			row.Window, row.OutsideHost, row.MenuPath = sc.window, sc.outside, sc.MenuPath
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

// screenFingerprint ekranın parmak izi: başlık, adres yolu, çerçeve yolları,
// etkin menü yolu ve form alanlarının ad kümesi (grid satırlarındaki öğeler,
// düğmeler ve hücreler hariç). Alan değeri hiç okunmadığı için içinde değer
// yoktur; kayıt zamanı da girmez. Aynı grid'i gösteren iki kayıt (ör. hesap
// planı ve fiş aktarımı yerine aynı liste) aynı izi verir.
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
		w("f", f.Path, f.URLPath, strconv.FormatBool(f.Accessible))
	}
	w(append([]string{"m"}, sc.MenuPath...)...)
	w(append([]string{"a"}, formFieldNames(sc)...)...)
	return hex.EncodeToString(h.Sum(nil))[:32]
}

// formFieldNames form alanlarının (input, select, textarea; düğme türleri ve
// grid satırları hariç) sıralı ad kümesi: name, kararlı kimlik ya da etiket.
func formFieldNames(sc Screen) []string {
	seen := map[string]bool{}
	var out []string
	for _, e := range sc.Elements {
		if e.inGrid {
			continue
		}
		switch e.Tag {
		case "select", "textarea":
		case "input":
			switch e.Type {
			case "button", "submit", "reset", "image":
				continue
			}
		default:
			continue
		}
		key := e.Name
		if key == "" && e.StableID {
			key = "#" + e.ID
		}
		if key == "" {
			key = "~" + e.Label
		}
		key = e.Frame + "|" + e.Tag + "|" + key
		if !seen[key] {
			seen[key] = true
			out = append(out, key)
		}
	}
	sort.Strings(out)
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
	var prev *Helper
	fresh := false
	if r.disc == nil || !r.disc.active || r.disc.site != site {
		if r.disc != nil && r.disc.active && r.disc.site != site {
			prev = r.Helper
			if r.disc.site == SiteSGK {
				prev = r.sgk
			}
		}
		r.disc = &discovery{active: true, site: site, screens: map[string]Screen{}}
		// Süre dolunca kapanan tanıtmanın kaydedilen ekranları geri gelir.
		if p := r.parkedDisc; p != nil && p.site == site {
			r.disc.screens = p.screens
		}
		fresh = true
	}
	r.parkedDisc, r.discNotice = nil, ""
	r.disc.lastAct = time.Now()
	disc := r.disc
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
	if fresh {
		go r.watchDiscoveryIdle(disc)
	}
	go func() {
		err := sh.NeedWindow(context.Background())
		if err == nil {
			err = sh.Open()
		}
		if err != nil {
			slog.Warn("ekran tanıtma: yardımcı tarayıcı açılamadı", "err", ErrorDetail(err))
			r.setDiscoveryMessage(discoveryOpenMessage(err))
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
	r.disc, r.parkedDisc, r.discNotice = nil, nil, ""
	r.mu.Unlock()
	r.stopDiscoveryWatches()
}

// stopDiscoveryWatches keşfin sayfa izlemelerini durdurur, görev
// yoklamasını hemen sürdürür.
func (r *Runner) stopDiscoveryWatches() {
	r.mu.Lock()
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

// touchDiscovery keşifte işlem yapıldı (önizleme, kaydet, gönder).
func (r *Runner) touchDiscovery() {
	r.mu.Lock()
	if r.disc != nil {
		r.disc.lastAct = time.Now()
	}
	r.mu.Unlock()
}

// watchDiscoveryIdle keşif discoveryIdle boyunca işlemsiz kalırsa kapatır.
// Kaydedilip HAKAN'a gönderilmemiş ekranlar silinmez: bellekte saklanır
// (parkedDisc), aynı site için tanıtma yeniden açılınca geri gelir; kapanış
// yardımcı notunda kullanıcıya bildirilir. Rapor dosyaya yazılmaz (dosyayı
// yalnız kabuk yazar).
func (r *Runner) watchDiscoveryIdle(d *discovery) {
	t := time.NewTicker(discoveryIdleCheck)
	defer t.Stop()
	for range t.C {
		r.mu.Lock()
		if r.disc != d || !d.active {
			r.mu.Unlock()
			return
		}
		if time.Since(d.lastAct) < discoveryIdle {
			r.mu.Unlock()
			continue
		}
		r.disc = nil
		msg := msgDiscoveryIdle
		if n := len(d.screens); n > 0 && d.sent == "" {
			r.parkedDisc = d
			msg += fmt.Sprintf(msgDiscoveryIdleParked, n)
		}
		r.discNotice = msg
		r.mu.Unlock()
		slog.Info("ekran tanıtma işlemsiz kaldığı için kapandı", "site", d.site, "screens", len(d.screens))
		r.stopDiscoveryWatches()
		return
	}
}

// discoveryOpenMessage tarayıcı açılamayınca gösterilen sade metin (teknik
// neden yalnızca günlükte).
func discoveryOpenMessage(err error) string {
	if errors.Is(err, ErrNoBrowser) {
		return msgNoBrowser
	}
	if errors.Is(err, ErrProfileLocked) {
		return msgProfileLocked
	}
	return "Yardımcı tarayıcı açılamadı. \"Bitir\"e basıp ekranları tanıtmayı yeniden açın; sorun sürerse HAKAN'ı kapatıp yeniden açın."
}

// readDiscovery o anki ekranı salt okur (saklamaz).
func (r *Runner) readDiscovery(ctx context.Context, step string) (string, Screen, error) {
	r.mu.Lock()
	if r.disc == nil || !r.disc.active {
		r.mu.Unlock()
		return "", Screen{}, ErrDiscoveryOff
	}
	site := r.disc.site
	r.mu.Unlock()
	if _, ok := discoveryStep(site, step); !ok {
		return "", Screen{}, ErrUnknownStep
	}
	sh, err := r.siteHelper(site)
	if err != nil {
		return "", Screen{}, err
	}
	sc, err := sh.CaptureScreen(ctx, site, step)
	if err != nil {
		return "", Screen{}, err
	}
	sc.fp = screenFingerprint(sc)
	return site, sc, nil
}

// PreviewDiscovery "Bu ekranı kaydet"in önizlemesi: o anki ekran salt
// okunur (Luca'da tıklama, yazma yok) ve özeti döner; kayıt "Kaydet"e
// basılınca (CaptureDiscovery, token ile) yapılır. Aynı ekran başka bir
// maddeye kaydedildiyse uyarı içerir.
func (r *Runner) PreviewDiscovery(ctx context.Context, step string) (DiscoveryPreview, error) {
	r.touchDiscovery()
	site, sc, err := r.readDiscovery(ctx, step)
	if err != nil {
		return DiscoveryPreview{}, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.disc == nil || !r.disc.active || r.disc.site != site {
		return DiscoveryPreview{}, ErrDiscoveryOff
	}
	p := discoveryPreview(site, step, sc, r.disc.screens)
	p.Token = newPreviewToken()
	r.disc.pending = &pendingCapture{token: p.Token, step: step, sc: sc, at: time.Now()}
	return p, nil
}

// newPreviewToken önizlemenin rastgele kimliği.
func newPreviewToken() string {
	var b [12]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// discoveryPreview okunan ekranın önizleme özeti (değer içermez).
func discoveryPreview(site, step string, sc Screen, screens map[string]Screen) DiscoveryPreview {
	st, _ := discoveryStep(site, step)
	p := DiscoveryPreview{
		Step: step, StepTitle: st.Title, ScreenTitle: sc.Title, Heading: screenHeading(sc),
		URLPath: sc.URLPath, MenuPath: sc.MenuPath, Window: sc.window, OutsideHost: sc.outside,
	}
	if p.Heading == p.ScreenTitle {
		p.Heading = ""
	}
	_, p.Recapture = screens[step]
	if dup, ok := duplicateStep(site, step, sc.fp, screens); ok {
		p.DuplicateOf, p.DuplicateTitle = dup.Key, dup.Title
		p.Warning = duplicateWarning(site, dup.Title)
	}
	return p
}

// duplicateStep aynı parmak izli ekranın kaydedildiği BAŞKA madde (kontrol
// listesi sırasıyla ilki). Aynı maddeye yeniden kayıt eşleşme sayılmaz.
func duplicateStep(site, step, fp string, screens map[string]Screen) (DiscoveryStep, bool) {
	if fp == "" {
		return DiscoveryStep{}, false
	}
	for _, s := range siteSteps(site) {
		if s.Key == step {
			continue
		}
		if o, ok := screens[s.Key]; ok && o.fp == fp {
			return s, true
		}
	}
	return DiscoveryStep{}, false
}

// duplicateWarning aynı ekranı başka maddeye kaydetme uyarısı.
func duplicateWarning(site, title string) string {
	return "Bu ekran \"" + title + "\" olarak zaten kaydedildi; " + siteName(site) + "'da doğru ekrana geçtiğinizden emin olun."
}

// siteName arayüzdeki site adı.
func siteName(site string) string {
	if site == SiteSGK {
		return "SGK"
	}
	return "Luca"
}

// CaptureDiscovery ekranı adımın kaydı olarak saklar (aynı adım yeniden
// kaydedilirse eskisinin yerine geçer). token doluysa önizlemede okunan
// ekran saklanır (yeniden okunmaz); süresi geçmiş ya da başka maddenin
// önizlemesiyse ErrPreviewStale. token boşsa ekran o an okunur (eski
// arayüzler).
func (r *Runner) CaptureDiscovery(ctx context.Context, step, token string) (DiscoveryStepStatus, error) {
	r.touchDiscovery()
	var sc Screen
	site := ""
	if token == "" {
		var err error
		if site, sc, err = r.readDiscovery(ctx, step); err != nil {
			return DiscoveryStepStatus{}, err
		}
	}
	r.mu.Lock()
	if r.disc == nil || !r.disc.active || (site != "" && r.disc.site != site) {
		r.mu.Unlock()
		return DiscoveryStepStatus{}, ErrDiscoveryOff
	}
	if token != "" {
		p := r.disc.pending
		if p == nil || p.token != token || p.step != step || time.Since(p.at) > previewTTL {
			r.mu.Unlock()
			return DiscoveryStepStatus{}, ErrPreviewStale
		}
		sc = p.sc
	}
	row := r.storeCaptureLocked(step, sc)
	r.mu.Unlock()
	r.emit()
	return row, nil
}

// storeCaptureLocked ekranı saklar ve uyarıyı mesaja yazar (r.mu tutulur;
// durum olayını çağıran kilidi bırakınca yayımlar).
func (r *Runner) storeCaptureLocked(step string, sc Screen) DiscoveryStepStatus {
	site := r.disc.site
	r.disc.screens[step] = sc
	if r.disc.pending != nil && r.disc.pending.step == step {
		r.disc.pending = nil
	}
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
	return row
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
	r.touchDiscovery()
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
