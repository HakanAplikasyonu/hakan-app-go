package helper

// Görev çalıştırıcı: yardımcı açıkken sunucudaki Luca görevlerini 15 sn'de
// bir yoklar ve iş sırasına (run_uuid + sequence) göre tek tek çalıştırır.
// Aynı anda tek görev, tek sekme; dosyalar arasında en az 5 sn (§5.7).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/chromedp/cdproto/browser"
)

// Varsayılan aralıklar.
const (
	DefaultPollInterval = 15 * time.Second
	DefaultFileGap      = 5 * time.Second
	maxRecentTasks      = 20
	// DefaultHeartbeat çalışan görevin durumunu sunucuya bildirme aralığı;
	// ofis görevi iptal ettiyse bu bildirime verilen yanıttan anlaşılır.
	DefaultHeartbeat = 20 * time.Second
	// maxTaskRetries indirme ya da gönderme sorunu sürerse görev bu kadar
	// denemeden sonra kapatılır (bütün yardımcı kilitlenmesin).
	maxTaskRetries = 3
)

// Kullanıcıya gösterilen yardımcı notları.
const (
	msgProfileLocked = "Yardımcı Edge penceresi açık kalmış; kapatıp yeniden deneyin."
	msgNoBrowser     = "Bu bilgisayarda Microsoft Edge ya da Google Chrome bulunamadı. Birini kurup Yardımcıyı aç'a yeniden basın."
	// msgBrowserClosed yardımcı açıkken Edge penceresi kapandı: yoklama
	// sürer, sırada görev olunca pencere yeniden açılır.
	msgBrowserClosed = "Edge kapandı. Yardımcı açık; sırada görev olunca Luca penceresi yeniden açılır."
	msgTaskCancelled = "Görev ofis panelinden iptal edildi; yardımcı durdu, Luca'ya bir şey yüklenmedi."
	// msgTaskUserCancelled görev bu bilgisayarda "Görevi iptal et"le durdu.
	msgTaskUserCancelled = "Görev bu bilgisayarda iptal edildi; yardımcı durdu. Yarım kalan adım Luca'da tamamlanmadı."
	msgAgentBusy         = "Bu bilgisayarda başka bir görev sürüyor; o bitince sıradaki görev alınır."
	msgConsentRevoked    = "Ofis izni geri alınmış: yardımcı görev almaz. Bu bilgisayarda izin ekranını yeniden onaylayın."
	msgAgentUnknown      = "Bu bilgisayar ofisten çıkarılmış; yardımcı görev alamıyor. HAKAN'dan çıkış yapıp yeniden oturum açın."
	// OutcomeCancelled arayüz geçmişinde "Vazgeçildi" (sunucuya gönderilmez).
	OutcomeCancelled = "cancelled"
	// OutcomeNothing arayüz geçmişinde "Aktarılacak belge yoktu" (denetim O9;
	// sunucu görevi NOTHING_TO_EXPORT ile bitirdi, yeşil "Aktarıldı" değil).
	OutcomeNothing = "nothing"
	// msgDiscoveryPaused ekran tanıtma açıkken görev alınmaz.
	msgDiscoveryPaused = "Ekran tanıtma açık; görevler duraklatıldı. Tanıtmayı bitirince görevler kendiliğinden sürer."
	// MsgPlaceholderMap ekran haritası yer tutucu (denetim O10): yardımcı
	// görev almaz, Luca penceresini açmaz. Müşavire elle yol gösterilir;
	// "Luca ekranlarını tanıt" ayrı bir iş, bu metinde önerilmez.
	MsgPlaceholderMap = "Luca otomatik aktarımı henüz açılmadı. Fiş dosyasını HAKAN panelinden indirip Luca'ya elle yükleyebilirsiniz."
	// msgLoginHeld Luca girişi süresinde yapılmadı; sıradaki görevler
	// üstlenilmeden bekler (denetim D2-10).
	msgLoginHeld = "Luca'ya giriş bekleniyor: %d görev sırada, hiçbiri başlatılmadı. Yardımcı penceresinde Luca'ya giriş yapın; giriş görülünce görevler kendiliğinden sürer."
)

// findBrowser tarayıcı arama (testte değiştirilir).
var findBrowser = FindBrowser

// ErrNoTask iptal edilecek çalışan görev yok.
var ErrNoTask = errors.New("şu an çalışan bir görev yok")

// CurrentTask şu an çalışan görev (arayüz).
type CurrentTask struct {
	TaskUUID string `json:"task_uuid"`
	Kind     string `json:"kind"`
	// Title görevin anlaşılır Türkçe adı (ör. "Luca'dan mizan çekme").
	Title    string `json:"title,omitempty"`
	Taxpayer string `json:"taxpayer"`
	Position int    `json:"position"`
	Total    int    `json:"total"`
	Step     int    `json:"step,omitempty"`
	Steps    int    `json:"steps,omitempty"`
	Message  string `json:"message"`
	Waiting  string `json:"waiting,omitempty"`
}

// TaskEvent biten bir görev (arayüz geçmişi).
type TaskEvent struct {
	TaskUUID string `json:"task_uuid"`
	Kind     string `json:"kind"`
	Taxpayer string `json:"taxpayer"`
	Outcome  string `json:"outcome"`
	// Reason kullanıcıya gösterilen Türkçe neden; Code teknik kod (yalnızca
	// destek için, denetim O9).
	Reason string    `json:"reason,omitempty"`
	Code   string    `json:"code,omitempty"`
	At     time.Time `json:"at"`
}

// MapInfo ekran haritasının sürümü ve kaynağı (mapupdate.go).
type MapInfo struct {
	Version     string `json:"version"`
	Revision    int    `json:"revision"`
	Source      string `json:"source"`
	Note        string `json:"note,omitempty"`
	Verified    bool   `json:"verified"`
	Placeholder bool   `json:"placeholder"`
}

// OfficeInfo sunucudaki ofis ayarı ve izni (arayüz).
type OfficeInfo struct {
	// Known ayar sunucudan en az bir kez okundu.
	Known       bool         `json:"known"`
	LucaEnabled bool         `json:"luca_enabled"`
	Consent     *Consent     `json:"consent,omitempty"`
	Runner      *RunnerAgent `json:"runner,omitempty"`
	Error       string       `json:"error,omitempty"`
}

// RunnerStatus arayüz için özet (helper.status).
type RunnerStatus struct {
	Enabled bool `json:"enabled"`
	// AlwaysOn bu bilgisayar aktarıcı (uygulama açılınca yoklama başlar).
	AlwaysOn  bool         `json:"always_on"`
	Login     LoginInfo    `json:"login"`
	Office    OfficeInfo   `json:"office"`
	Browser   State        `json:"browser"`
	Map       MapInfo      `json:"map"`
	Current   *CurrentTask `json:"current,omitempty"`
	Recent    []TaskEvent  `json:"recent"`
	Note      string       `json:"note,omitempty"`
	LastError string       `json:"last_error,omitempty"`
	LastRun   *time.Time   `json:"last_run,omitempty"`
	// Discovery "Luca ekranlarını tanıt" modu açıkken dolu.
	Discovery *DiscoveryStatus `json:"discovery,omitempty"`
	// DiscoveryNotice ekran tanıtma işlemsiz kaldığı için kendiliğinden
	// kapandı (tanıtma yeniden açılınca ya da Bitir'le silinir).
	DiscoveryNotice string `json:"discovery_notice,omitempty"`
	// LoginRequired yardımcı açık ve Luca girişi müşaviri bekliyor (kayıtlı
	// girişle yeniden giriş olmadı ya da kod isteniyor): tepside ve
	// yardımcıda tek uyarı "Luca girişi gerekiyor".
	LoginRequired bool `json:"login_required"`
	// ShowLuca tercih: Luca hep pencerede çalışsın (yoksa gizli).
	ShowLuca bool `json:"show_luca"`
}

// Runner görev çalıştırıcı.
type Runner struct {
	Helper    *Helper
	API       TaskClient
	State     *LocalState
	AgentUUID func() string
	Emit      func(RunnerStatus)
	// WorkDir geçici yükleme dosyaları için (uygulama veri dizini).
	WorkDir  string
	Interval time.Duration
	FileGap  time.Duration
	// Heartbeat çalışan görevin durumunu sunucuya bildirme aralığı.
	Heartbeat time.Duration

	following sync.Mutex // followUser

	mu        sync.Mutex
	enabled   bool
	cancel    context.CancelFunc
	kick      chan struct{}
	current   *CurrentTask
	recent    []TaskEvent
	note      string
	lastError string
	lastRun   *time.Time
	office    OfficeInfo
	// disc keşif modu (discover_runner.go); açıkken görev alınmaz.
	disc *discovery
	// parkedDisc süre dolunca kapanan keşfin gönderilmemiş ekranları;
	// discNotice kullanıcıya kapanış bildirimi.
	parkedDisc *discovery
	discNotice string
	// sgk "SGK ekranlarını tanıt" için SGK yardımcısı (kendi profili ve
	// sgk.json haritası); nil ise SGK keşfi açılmaz.
	sgk *Helper
	// browserErr tarayıcı açılamadı: yoklama notları bu uyarıyı silmez.
	browserErr string
	// browserClosed yardımcı açıkken Edge penceresi kapandı; yoklama sürer,
	// sıradaki görevde pencere yeniden açılınca silinir.
	browserClosed bool
	// taskStop çalışan görevin bağlamını iptal eder; taskStopped ofis
	// görevi iptal etti (sunucu ilerleme bildirimini reddetti).
	taskStop    context.CancelFunc
	taskStopped bool
	// userStopped görev bu bilgisayarda "Görevi iptal et"le durduruldu;
	// sunucuya USER_CANCELLED ile bildirilir.
	userStopped bool
	// companiesSent HAKAN'a son gönderilen Luca firma adları (değişmediyse
	// yeniden gönderilmez).
	companiesSent string
	// firmLabel ünvanla seçilip VKN'si doğrulanan Luca adı (firmTask
	// görevinin sonucuyla gider).
	firmTask, firmLabel string
	// retries görev başına indirme / gönderme denemesi (bellekte).
	retries map[string]int
	// loginWait bir görevde Luca girişi süresinde yapılmadı (denetim
	// D2-10): Luca oturumu açık görülene ya da "Yardımcıyı aç"a basılana
	// kadar yeni görev üstlenilmez; sıradaki görevler tek tek 15 dakika
	// bekleyip düşmez.
	loginWait bool
	// review gerçek görevin canlı izlenmesi; guideHold Kontrol turu sürüyor
	// (guide.go).
	review    *Review
	guideHold bool
	// declined canlı izlemede onay verilmeyen görevler: izlenmeden alınmaz.
	declined map[string]bool
}

// NewRunner çalıştırıcıyı kurar ve yardımcının olaylarını bağlar.
func NewRunner(h *Helper, api TaskClient, st *LocalState, agentUUID func() string, workDir string, emit func(RunnerStatus)) *Runner {
	if emit == nil {
		emit = func(RunnerStatus) {}
	}
	r := &Runner{
		Helper: h, API: api, State: st, AgentUUID: agentUUID, Emit: emit, WorkDir: workDir,
		Interval: DefaultPollInterval, FileGap: DefaultFileGap, Heartbeat: DefaultHeartbeat, kick: make(chan struct{}, 1),
		retries: map[string]int{},
	}
	h.Notify = r.onHelperEvent
	if st != nil {
		h.Firms = st
	}
	return r
}

// Status özet.
func (r *Runner) Status() RunnerStatus {
	r.mu.Lock()
	defer r.mu.Unlock()
	st := RunnerStatus{
		Enabled: r.enabled, Browser: r.Helper.State(), Recent: append([]TaskEvent{}, r.recent...),
		Note: r.note, LastError: r.lastError, Login: r.Helper.LoginInfo(), Office: r.office,
		AlwaysOn: r.State != nil && r.State.AlwaysOn(),
		Map:      r.Helper.MapInfo(),
	}
	if r.current != nil {
		c := *r.current
		st.Current = &c
	}
	st.Discovery = r.discoveryStatusLocked()
	st.DiscoveryNotice = r.discNotice
	st.LoginRequired = r.loginRequiredLocked()
	st.ShowLuca = !r.Helper.Hidden()
	if r.browserClosed && r.enabled && !st.Browser.Open {
		st.Note = msgBrowserClosed
	}
	// Yardımcı kapalıyken de Luca kartı ve tepsi neden görev alınmadığını
	// söylesin (keşif açıkken onun notu kalır).
	if st.Map.Placeholder && st.Note == "" && st.Discovery == nil {
		st.Note = MsgPlaceholderMap
	}
	if r.browserErr != "" {
		st.LastError = r.browserErr
	}
	if r.lastRun != nil {
		t := *r.lastRun
		st.LastRun = &t
	}
	return st
}

func (r *Runner) emit() { r.Emit(r.Status()) }

// EnableBackground yoklamayı tarayıcı açmadan başlatır (aktarıcı bilgisayar,
// uygulama açılışı). Tarayıcı ilk görevde açılır.
func (r *Runner) EnableBackground() {
	r.mu.Lock()
	if r.enabled {
		r.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	r.enabled, r.cancel, r.browserClosed, r.loginWait = true, cancel, false, false
	r.mu.Unlock()
	go r.loop(ctx)
	r.emit()
}

// SetAlwaysOn "bu bilgisayar aktarıcı" ayarını kaydeder; açılınca yoklama
// hemen (tarayıcı açılmadan) başlar. Kapatmak çalışan yoklamayı durdurmaz;
// "Yardımcıyı kapat" durdurur.
func (r *Runner) SetAlwaysOn(on bool) error {
	if err := r.State.SetAlwaysOn(on); err != nil {
		return err
	}
	if on {
		r.EnableBackground()
	}
	r.emit()
	return nil
}

// setOffice sunucudan okunan ayarı saklar.
func (r *Runner) setOffice(s HelperSettings, err error) OfficeInfo {
	r.mu.Lock()
	if err != nil {
		r.office.Error = "Ofis ayarı okunamadı: sunucuya ulaşılamadı ya da oturum kapandı."
	} else {
		r.office = OfficeInfo{Known: true, LucaEnabled: s.LucaEnabled, Consent: s.LucaConsent, Runner: s.LucaRunner}
	}
	out := r.office
	r.mu.Unlock()
	r.emit()
	return out
}

// RefreshOffice ofis ayarını ve iznini sunucudan okur (arayüz).
func (r *Runner) RefreshOffice(ctx context.Context) OfficeInfo {
	if r.AgentUUID() == "" {
		return r.Status().Office
	}
	s, err := r.API.Settings(ctx)
	return r.setOffice(s, err)
}

// GiveConsent ofis iznini sunucuya kaydeder ve yoklamayı tetikler.
func (r *Runner) GiveConsent(ctx context.Context) (OfficeInfo, error) {
	agent := r.AgentUUID()
	if agent == "" {
		return OfficeInfo{}, errors.New("önce oturum açıp ofis seçin")
	}
	s, err := r.API.GiveConsent(ctx, agent)
	if err != nil {
		return OfficeInfo{}, err
	}
	info := r.setOffice(s, nil)
	r.Kick()
	return info, nil
}

// WithdrawConsent ofis iznini geri alır; yardımcı yeni görev almaz.
func (r *Runner) WithdrawConsent(ctx context.Context) (OfficeInfo, error) {
	s, err := r.API.WithdrawConsent(ctx)
	if err != nil {
		return OfficeInfo{}, err
	}
	return r.setOffice(s, nil), nil
}

// Enable yardımcıyı açar: tarayıcı (Luca giriş penceresi) arka planda açılır
// ve yoklama başlar. Bilgisayarda Edge ya da Chrome yoksa hemen
// ErrNoBrowser döner ve yoklama başlamaz.
func (r *Runner) Enable() error {
	if r.Helper.Opts.ExecPath == "" {
		if _, err := findBrowser(); err != nil {
			r.setBrowserErr(err)
			r.emit()
			return err
		}
	}
	// Ekran haritası yer tutucuyken Luca penceresi boşuna açılmaz; görev
	// de alınmaz (denetim O10). "Luca ekranlarını tanıt" kendi penceresini
	// açar.
	open := !r.Helper.Map.Placeholder
	r.mu.Lock()
	// "Yardımcıyı aç": kullanıcı başında, giriş beklemesi kalkar.
	r.browserClosed, r.loginWait = false, false
	if r.enabled {
		r.mu.Unlock()
		r.Kick()
		if open {
			go r.openBrowser()
		}
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	r.enabled, r.cancel = true, cancel
	r.mu.Unlock()
	if open {
		go r.openBrowser()
	}
	go r.loop(ctx)
	r.emit()
	return nil
}

// reopenClosed Edge penceresi kapandıysa sıradaki görev için yeniden açar.
// Açılamazsa (profil kilitli, tarayıcı yok) uyarı kalır, görev alınmaz;
// sonraki turda yeniden denenir.
func (r *Runner) reopenClosed() bool {
	r.mu.Lock()
	closed := r.browserClosed
	r.mu.Unlock()
	if !closed {
		return true
	}
	err := r.Helper.OpenBackground()
	r.setBrowserErr(err)
	if err != nil {
		r.emit()
		return false
	}
	r.mu.Lock()
	r.browserClosed = false
	r.mu.Unlock()
	r.emit()
	return true
}

func (r *Runner) openBrowser() {
	err := r.Helper.Open()
	r.setBrowserErr(err)
	r.emit()
	if err == nil {
		r.signIn()
	}
}

// ShowLuca Luca'yı gösterir ya da gizler; remember ise tercih olarak saklar.
func (r *Runner) ShowLuca(ctx context.Context, on, remember bool) error {
	r.mu.Lock()
	busy := r.current != nil
	r.mu.Unlock()
	if busy || r.Helper.State().SigningIn || (!on && (r.discoveryActive() || r.guideHeld())) {
		return ErrBusy
	}
	if remember {
		if err := r.State.SetShowLuca(on); err != nil {
			return err
		}
		r.Helper.SetHidden(!on)
	}
	err := r.Helper.ShowLuca(ctx, on)
	if !errors.Is(err, ErrBusy) {
		r.setBrowserErr(err)
	}
	r.emit()
	if err == nil && on && !r.Helper.State().SignedIn {
		go r.signIn()
	}
	return err
}

// EnterLuca ara katman için: Luca kapalıysa açar, kayıtlı hesapla girer. Kod ya
// da elle giriş gerekiyorsa beklemez; girişi kullanıcı tamamlayınca görülür.
func (r *Runner) EnterLuca(ctx context.Context) error {
	if r.Helper.CurrentMap().Placeholder || r.discoveryActive() || r.guideHeld() {
		return ErrBusy
	}
	if strings.HasPrefix(r.Helper.State().Waiting, "login") {
		return nil // kullanıcı zaten giriyor
	}
	if err := r.Helper.OpenBackground(); err != nil {
		r.setBrowserErr(err)
		r.emit()
		return err
	}
	r.setBrowserErr(nil)
	err := r.Helper.SignIn(ctx)
	r.emit()
	if strings.HasPrefix(r.Helper.State().Waiting, "login") {
		go r.followUser()
	}
	if errors.Is(err, ErrLoginTimeout) {
		return nil
	}
	return err
}

// signIn açılan pencerede kayıtlı hesapla girer (kayıtlı giriş yoksa hiçbir
// şey yapmaz). Sonuç yardımcının bekleme durumunda görünür.
func (r *Runner) signIn() {
	defer r.Helper.PinMap()()
	if err := r.Helper.SignIn(context.Background()); err != nil {
		slog.Info("Luca'ya kayıtlı hesapla girilemedi", "err", ErrorDetail(err))
	}
	r.emit()
	r.followUser()
}

// followUser kodu ya da parolayı kullanıcı yazıyorsa oturumun açıldığı görülene
// kadar yoklar: uyarı, girişten sonra ekranda kalmaz. Aynı anda bir kez çalışır.
func (r *Runner) followUser() {
	if !r.following.TryLock() {
		return
	}
	defer r.following.Unlock()
	e := &entry{}
	for until := time.Now().Add(r.Helper.Opts.LoginTimeout); time.Now().Before(until); {
		s := r.Helper.State()
		if !s.Open || (!s.SigningIn && !strings.HasPrefix(s.Waiting, "login")) {
			return
		}
		time.Sleep(2 * time.Second)
		if in, err := r.Helper.followLogin(context.Background(), e); err == nil && in {
			r.emit()
			return
		}
	}
}

// setBrowserErr tarayıcı açma sonucunu kalıcı uyarıya çevirir (nil: siler).
func (r *Runner) setBrowserErr(err error) {
	msg := ""
	switch {
	case err == nil:
	case errors.Is(err, ErrNoBrowser):
		msg = msgNoBrowser
	case errors.Is(err, ErrProfileLocked):
		msg = msgProfileLocked
	default:
		msg = "Yardımcı tarayıcı açılamadı: " + err.Error() + ". Yardımcıyı aç'a yeniden basın."
	}
	r.mu.Lock()
	r.browserErr = msg
	r.mu.Unlock()
}

// Disable yoklamayı durdurur ve tarayıcıyı kapatır. Çalışan görev
// bağlamı iptal olur; "Yükle"ye basıldıysa görev needs_check olur.
func (r *Runner) Disable() {
	r.mu.Lock()
	if r.cancel != nil {
		r.cancel()
	}
	r.enabled, r.cancel, r.browserClosed, r.declined = false, nil, false, nil
	r.mu.Unlock()
	r.Helper.Close()
	r.emit()
}

// Kick yoklamayı beklemeden başlatır.
func (r *Runner) Kick() {
	select {
	case r.kick <- struct{}{}:
	default:
	}
}

func (r *Runner) loop(ctx context.Context) {
	for {
		r.RunOnce(ctx)
		select {
		case <-ctx.Done():
			return
		case <-time.After(r.Interval):
		case <-r.kick:
		}
	}
}

func (r *Runner) setNote(note, lastErr string) {
	now := time.Now().UTC()
	r.mu.Lock()
	r.note, r.lastError, r.lastRun = note, lastErr, &now
	r.mu.Unlock()
	r.emit()
}

// RunOnce bir yoklama turu.
func (r *Runner) RunOnce(ctx context.Context) {
	defer r.Helper.PinMap()() // görev sürerken harita değişmez
	if r.discoveryActive() {
		r.setNote(msgDiscoveryPaused, "")
		return
	}
	if r.guideHeld() {
		r.setNote(msgGuide, "")
		return
	}
	agent := r.AgentUUID()
	if agent == "" {
		r.setNote("Önce oturum açıp ofis seçin.", "")
		return
	}
	if r.Helper.Map.Placeholder {
		// Görev üstlenilmez; yalnız yoklanır ki ofis paneli aktarıcı
		// bilgisayarı ve Luca haritasının yer tutucu olduğunu görsün
		// (heartbeat'teki luca_map) ve elle yolu göstersin.
		_, _ = r.API.Open(ctx, agent)
		r.setNote(MsgPlaceholderMap, "")
		return
	}
	if err := r.flush(ctx); err != nil {
		r.setNote("", "Sonuçlar sunucuya gönderilemedi; yeniden denenecek.")
		return
	}
	// Ofis izni: yoksa görev alınmaz (Luca ile ortaklık yok; ofis adına
	// giriş ve aktarım için ofisin açık onayı gerekir).
	office := r.setOffice(r.API.Settings(ctx))
	if !office.Known || office.Error != "" {
		r.setNote("", "Ofis ayarı okunamadı; yardımcı görev almadı, yeniden denenecek.")
		return
	}
	if office.Consent == nil {
		r.setNote("Ofis izni verilmedi: yardımcı görev almaz. Bu bilgisayarda izin ekranını onaylayın.", "")
		return
	}
	if !office.LucaEnabled {
		r.setNote("Ofis ayarlarında Luca yardımcısı kapalı. Ofis panelinden açılınca görevler alınır.", "")
		return
	}
	tasks, err := r.API.Open(ctx, agent)
	if err != nil {
		r.setNote("", "Görevler alınamadı: sunucuya ulaşılamadı ya da oturum kapandı.")
		return
	}
	todo, declined := r.approved(r.eligible(tasks, agent))
	if len(todo) == 0 && declined > 0 {
		r.setNote(fmt.Sprintf(msgDeclined, declined), "")
		return
	}
	if len(todo) == 0 {
		r.setNote("Bekleyen Luca görevi yok.", "")
		return
	}
	if r.loginHeld(ctx) {
		r.setNote(fmt.Sprintf(msgLoginHeld, len(todo)), "")
		return
	}
	if !r.reopenClosed() {
		return
	}
	r.setNote("", "")
	for i, t := range todo {
		if ctx.Err() != nil {
			return
		}
		// Ekran tanıtma bu turda açıldıysa sıradaki görev alınmaz.
		if r.discoveryActive() {
			r.setNote(msgDiscoveryPaused, "")
			return
		}
		if r.guideHeld() {
			r.setNote(msgGuide, "")
			return
		}
		if stop := r.process(ctx, agent, t, i+1, len(todo)); stop {
			return
		}
		if i < len(todo)-1 {
			if sleep(ctx, r.FileGap) != nil {
				return
			}
		}
	}
}

// HeartbeatInfo heartbeat'e giden yardımcı durumu (Luca'dan okunan değer
// yok; yalnız açık / kapalı bilgileri ve kullanıcıya gösterilen son sorun).
type HeartbeatInfo struct {
	Enabled, Discovery, LoginWait, Placeholder, BrowserOpen bool
	// LoginRequired: "Luca girişi gerekiyor" (RunnerStatus.LoginRequired).
	LoginRequired bool
	LastError     string
}

// HeartbeatState heartbeat'e giden yardımcı durumu: yoklama açık mı, ekran
// tanıtma açık mı, Luca girişi bekleniyor mu, harita yer tutucu mu, Edge
// penceresi açık mı ve son sorun.
func (r *Runner) HeartbeatState() HeartbeatInfo {
	r.mu.Lock()
	hb := HeartbeatInfo{Enabled: r.enabled, Discovery: r.disc != nil && r.disc.active, LoginWait: r.loginWait}
	if c := r.current; c != nil && strings.HasPrefix(c.Waiting, "login") {
		hb.LoginWait = true
	}
	hb.LoginRequired = r.loginRequiredLocked()
	closed := r.browserClosed && r.enabled
	hb.LastError = r.browserErr
	if hb.LastError == "" {
		hb.LastError = r.lastError
	}
	r.mu.Unlock()
	hb.Placeholder = r.Helper.CurrentMap().Placeholder
	hb.BrowserOpen = r.Helper.State().Open
	if closed && !hb.BrowserOpen && hb.LastError == "" {
		hb.LastError = msgBrowserClosed
	}
	return hb
}

// loginRequiredLocked (r.mu tutulurken): yardımcı açık ve Luca girişi
// müşaviri bekliyor: görevde giriş ekranı, kod ekranı ya da süresinde
// yapılmamış giriş (loginWait).
func (r *Runner) loginRequiredLocked() bool {
	if !r.enabled {
		return false
	}
	if r.loginWait {
		return true
	}
	c := r.current
	return c != nil && strings.HasPrefix(c.Waiting, "login")
}

// setLoginWait giriş beklemesini açar ya da kapatır (denetim D2-10).
func (r *Runner) setLoginWait(on bool) {
	r.mu.Lock()
	r.loginWait = on
	r.mu.Unlock()
}

// loginHeld önceki görevde Luca girişi süresinde yapılmadıysa ve Luca
// oturumu hâlâ açık değilse doğru döner: görev üstlenilmez. Oturum açık
// görülürse (kullanıcı yardımcı penceresinde girdi) bekleme kalkar.
func (r *Runner) loginHeld(ctx context.Context) bool {
	r.mu.Lock()
	held := r.loginWait
	r.mu.Unlock()
	if !held {
		return false
	}
	if ok, err := r.Helper.SessionOpen(ctx); err == nil && ok {
		r.setLoginWait(false)
		return false
	}
	return true
}

// eligible ajanın alabileceği görevler: kendi açık görevleri önce, sonra
// onaylı ve sırada olanlar; iş sırası run_uuid (sunucunun sırası) + sequence.
func (r *Runner) eligible(tasks []Task, agent string) []Task {
	runOrder := map[string]int{}
	var out []Task
	for _, t := range tasks {
		if t.Kind != KindCariSync && t.Kind != KindBulkExport && !isReport(t.Kind) && t.Kind != KindEdefterCheck {
			continue
		}
		mine := t.Agent != nil && t.Agent.UUID == agent &&
			(t.Status == StatusClaimed || t.Status == StatusWaitingUser || t.Status == StatusRunning)
		if !mine && (t.Status != StatusQueued || !t.Approved) {
			continue
		}
		if r.State.HasOutbox(t.UUID) {
			continue
		}
		if _, ok := runOrder[t.run()]; !ok {
			runOrder[t.run()] = len(runOrder)
		}
		out = append(out, t)
	}
	isMine := func(t Task) bool { return t.Status != StatusQueued }
	sort.SliceStable(out, func(i, j int) bool {
		if isMine(out[i]) != isMine(out[j]) {
			return isMine(out[i])
		}
		if ri, rj := runOrder[out[i].run()], runOrder[out[j].run()]; ri != rj {
			return ri < rj
		}
		return out[i].Sequence < out[j].Sequence
	})
	return out
}

func (r *Runner) setCurrent(c *CurrentTask) {
	r.mu.Lock()
	r.current = c
	r.mu.Unlock()
	r.emit()
}

func (r *Runner) updateCurrent(fn func(c *CurrentTask)) *CurrentTask {
	r.mu.Lock()
	var out *CurrentTask
	if r.current != nil {
		fn(r.current)
		c := *r.current
		out = &c
	}
	r.mu.Unlock()
	r.emit()
	return out
}

// onHelperEvent yardımcının bekleme durumunu sunucuya ve arayüze taşır.
// Edge penceresi kapanırsa yardımcı kapanmaz: "Edge kapandı" gösterilir,
// yoklama sürer ve sırada görev olunca pencere yeniden açılır (çalışan
// görev tarayıcı gidince BROWSER_CLOSED ile biter).
func (r *Runner) onHelperEvent(ev Event) {
	if ev.Kind == "closed" {
		r.mu.Lock()
		if r.enabled {
			r.browserClosed = true
			// Çalışan görev eskisi gibi hemen durur (eskiden yoklamanın
			// bağlamı iptal ediliyordu); yoklama ise sürer.
			if r.taskStop != nil {
				r.taskStop()
			}
		}
		r.mu.Unlock()
		r.emit()
		return
	}
	c := r.updateCurrent(func(c *CurrentTask) {
		c.Waiting = ""
		if ev.Kind == "waiting_user" {
			c.Waiting = ev.Reason
			c.Message = ev.Message
		}
	})
	if c == nil {
		return
	}
	status := StatusRunning
	if ev.Kind == "waiting_user" {
		status = StatusWaitingUser
	}
	agent := r.AgentUUID()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		r.checkGone(c.TaskUUID, r.API.Progress(ctx, c.TaskUUID, ProgressReport{AgentUUID: agent, Status: status, Step: c.Step, Steps: c.Steps, Message: clip(c.Message, 200)}))
	}()
}

func (r *Runner) progress(ctx context.Context, agent string, step, steps int, msg string) {
	c := r.updateCurrent(func(c *CurrentTask) { c.Step, c.Steps, c.Message, c.Waiting = step, steps, msg, "" })
	if c == nil {
		return
	}
	pctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	r.checkGone(c.TaskUUID, r.API.Progress(pctx, c.TaskUUID, ProgressReport{AgentUUID: agent, Status: StatusRunning, Step: step, Steps: steps, Message: clip(msg, 200)}))
}

// taskGone sunucu görevin artık bu yardımcıda olmadığını söyledi: görev
// iptal edildi, kapandı ya da bilgisayar ofisten çıkarıldı.
func taskGone(err error) bool {
	status, code := apiStatus(err)
	return status == 404 || (status == 409 && code == "TASK_STATE")
}

// checkGone ilerleme bildirimi reddedildiyse çalışan görevi durdurur.
func (r *Runner) checkGone(taskUUID string, err error) {
	if !taskGone(err) {
		return
	}
	r.mu.Lock()
	if r.taskStop != nil && r.current != nil && r.current.TaskUUID == taskUUID {
		r.taskStopped = true
		r.taskStop()
	}
	r.mu.Unlock()
}

// beginTask görev bağlamını kurar ve durumunu düzenli aralıkla sunucuya
// bildirir. Ofis görevi iptal ederse (bildirime 404 ya da 409 TASK_STATE)
// bağlam iptal olur; Luca'da bekleyen giriş ya da Yükle adımı yarıda kalır.
func (r *Runner) beginTask(ctx context.Context, agent, taskUUID string) (context.Context, func()) {
	tctx, cancel := context.WithCancel(ctx)
	r.mu.Lock()
	r.taskStop, r.taskStopped, r.userStopped = cancel, false, false
	r.mu.Unlock()
	every := r.Heartbeat
	if every <= 0 {
		every = DefaultHeartbeat
	}
	done := make(chan struct{})
	go func() {
		tick := time.NewTicker(every)
		defer tick.Stop()
		for {
			select {
			case <-done:
				return
			case <-tctx.Done():
				return
			case <-tick.C:
			}
			r.mu.Lock()
			var c CurrentTask
			ok := r.current != nil && r.current.TaskUUID == taskUUID
			if ok {
				c = *r.current
			}
			r.mu.Unlock()
			if !ok {
				continue
			}
			status := StatusRunning
			if c.Waiting != "" {
				status = StatusWaitingUser
			}
			pctx, pcancel := context.WithTimeout(tctx, 15*time.Second)
			err := r.API.Progress(pctx, taskUUID, ProgressReport{AgentUUID: agent, Status: status, Step: c.Step, Steps: c.Steps, Message: clip(c.Message, 200)})
			pcancel()
			r.checkGone(taskUUID, err)
		}
	}()
	return tctx, func() {
		close(done)
		cancel()
		r.mu.Lock()
		r.taskStop = nil
		r.mu.Unlock()
	}
}

// CancelCurrent çalışan görevi bu bilgisayardan iptal eder ("Görevi iptal
// et"). Ofis iptaliyle aynı yolu kullanır: görev bağlamı kapanır, Luca'da
// bekleyen giriş ya da Yükle adımı yarıda kalır; tarayıcı ve Luca oturumu
// açık kalır. Görev sunucuya başarısız (USER_CANCELLED) bildirilir. Yükle'ye
// basılmış ve sonucu okunamamışsa görev yine "kontrol gerekli" kalır.
func (r *Runner) CancelCurrent() error {
	r.mu.Lock()
	if r.current == nil || r.taskStop == nil {
		r.mu.Unlock()
		return ErrNoTask
	}
	r.userStopped = true
	r.current.Message = "Görev iptal ediliyor…"
	r.current.Waiting = ""
	stop := r.taskStop
	r.mu.Unlock()
	stop()
	r.emit()
	return nil
}

// ReopenLuca "Luca penceresini yeniden aç": canlı pencerede Luca'ya gider
// ve öne getirir, tarayıcı ölüyse yeniden başlatır. Görev kullanıcıyı
// bekliyorsa (giriş, kod, uyarı kutusu) pencere yalnız öne gelir; sayfa
// değişmez. Görev kendi ilerliyorsa ErrBusy: pencereye dokunulmaz.
func (r *Runner) ReopenLuca(ctx context.Context) error {
	r.mu.Lock()
	busy := r.current != nil
	waiting := busy && r.current.Waiting != ""
	r.mu.Unlock()
	if waiting {
		return setWindowState(r.Helper, browser.WindowStateNormal)
	}
	if busy {
		return ErrBusy
	}
	// Kullanıcı istedi: sonucu okunamamış eski deneme yeni girişi engellemez.
	r.Helper.releaseCredentials()
	err := r.Helper.Reopen(ctx)
	if !errors.Is(err, ErrBusy) {
		r.setBrowserErr(err)
	}
	if err == nil {
		go r.signIn()
	}
	r.emit()
	return err
}

// userCancelled çalışan görev bu bilgisayarda iptal edildi.
func (r *Runner) userCancelled() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.userStopped
}

// userStopResult kullanıcı görevi iptal ettiyse sonucu USER_CANCELLED yapar.
// Biten ya da "kontrol gerekli" (Yükle'ye basıldı, sonuç okunamadı) sonuç
// korunur.
func (r *Runner) userStopResult(res TaskResult) TaskResult {
	if !r.userCancelled() {
		return res
	}
	switch res.Outcome {
	case OutcomeDone, OutcomeNeedsCheck:
		return res
	}
	res.Outcome, res.ErrorCode, res.ErrorMessage = OutcomeFailed, CodeCancelled, msgTaskUserCancelled
	return res
}

// TaskTitle görev türünün anlaşılır Türkçe adı.
func TaskTitle(kind string) string {
	switch kind {
	case KindCariSync:
		return "Cari aktarımı"
	case KindBulkExport:
		return "Luca'ya aktarım"
	case KindTrialBalanceExport:
		return "Luca'dan mizan çekme"
	case KindPayrollExport:
		return "Luca'dan bordro çekme"
	case KindEdefterCheck:
		return "e-Defter uyumu kontrolü"
	case KindSGKDebt:
		return "SGK borcu yoktur yazısı"
	}
	return "Luca görevi"
}

// taskWasStopped ofis çalışan görevi iptal etti.
func (r *Runner) taskWasStopped() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.taskStopped
}

// cancelled ofis görevi iptal ettiyse geçmişe yazar; sonuç gönderilmez.
func (r *Runner) cancelled(t Task) bool {
	if !r.taskWasStopped() {
		return false
	}
	r.clearRetries(t.UUID)
	r.record(t, OutcomeCancelled, msgTaskCancelled)
	return true
}

// noteRetry görevin deneme sayısını artırır ve yeni sayıyı döner.
func (r *Runner) noteRetry(taskUUID string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.retries[taskUUID]++
	return r.retries[taskUUID]
}

func (r *Runner) clearRetries(taskUUID string) {
	r.mu.Lock()
	delete(r.retries, taskUUID)
	r.mu.Unlock()
}

// claimProblem üstlenme reddinin kullanıcıya notu; ok=false ise özel not yok.
func claimProblem(status int, code string) (note, lastErr string, ok bool) {
	switch {
	case status == 409 && code == "AGENT_BUSY":
		return msgAgentBusy, "", true
	case status == 409 && code == "CONSENT_REQUIRED":
		return msgConsentRevoked, "", true
	case status == 404 && code == "AGENT_UNKNOWN":
		return "", msgAgentUnknown, true
	}
	return "", "", false
}

func (r *Runner) record(t Task, outcome, reason string) {
	ev := taskEvent(t, outcome, reason)
	r.mu.Lock()
	r.recent = append([]TaskEvent{ev}, r.recent...)
	if len(r.recent) > maxRecentTasks {
		r.recent = r.recent[:maxRecentTasks]
	}
	r.mu.Unlock()
}

// codeLike teknik hata kodu (ör. IMPORT_FAILED); arayüzde gösterilmez.
var codeLike = regexp.MustCompile(`^[A-Z][A-Z0-9_]{1,63}$`)

// codeReasons hata kodlarının kullanıcıya gösterilen karşılığı (denetim O9).
var codeReasons = map[string]string{
	"NOTHING_TO_EXPORT":     "Aktarılacak belge yoktu.",
	"IMPORT_FAILED":         "HAKAN Luca'dan gelen dosyayı içe aktaramadı.",
	"TASK_STATE":            "Görev bu arada ofis panelinden kapatıldı.",
	"TASK_CANCELLED":        "Görev ofis panelinden iptal edildi.",
	"TASK_FAILED":           "Görev tamamlanamadı.",
	"AGENT_TIMEOUT":         "Masaüstü uygulaması uzun süre haber vermediği için görev kapatıldı.",
	"REPORT_REJECTED":       "HAKAN Luca raporunu kabul etmedi.",
	"REPORT_SEND_FAILED":    "Luca raporu HAKAN'a gönderilemedi.",
	"DOWNLOAD_FAILED":       "Görev dosyası sunucudan indirilemedi.",
	CodeMapUnsupported:      "Ekran haritası bu görevi henüz desteklemiyor; Luca'ya gidilmedi.",
	CodeLoginTimeout:        "Luca'ya süre içinde giriş yapılmadı.",
	CodeFirmMismatch:        "Luca'da seçili firma mükellefle tutmuyor; hiçbir şey yüklenmedi.",
	CodeFirmNotFound:        "Luca firma listesinde mükellef bulunamadı.",
	CodeScreen:              "Ekran değişmiş olabilir; yardımcı tahmin etmeden durdu.",
	CodeDomain:              "Tarayıcı izinli site dışına gitti; yardımcı durdu.",
	CodeRate:                "Siteyi yormamak için durduruldu; biraz sonra yeniden denenecek.",
	CodeBrowser:             "Yardımcı tarayıcı kapandı.",
	CodeUnread:              "Yükle'ye basıldı ama sonuç okunamadı; Luca'ya bakın.",
	CodeCancelled:           "Yükle'ye basılmadı; dosya yüklenmedi.",
	CodeDownload:            "Dosya süre içinde inmedi.",
	CodeSGKWrongPassword:    "SGK şifreyi kabul etmedi; Ayarlar'dan yeniden kaydedin.",
	CodeSGKNotActivated:     "SGK İşveren Sistemi bu işyeri için açılmamış.",
	CodeSGKDebtFound:        "SGK'da borç görünüyor; belge alınamadı.",
	CodeSGKRefused:          "SGK belgeyi vermedi.",
	CodeSGKNoLogin:          "Bu işyerinin SGK girişi bu bilgisayarda kayıtlı değil.",
	CodeSGKCaptchaExpired:   "SGK güvenlik kodu 5 dakika içinde yazılmadı.",
	CodeSGKCaptchaFailed:    "SGK güvenlik kodu kabul edilmedi.",
	"CONSENT_REQUIRED":      "Ofis izni geri alınmış.",
	"SGK_LOGIN_REMOVED":     "SGK girişi ofis panelinden kaldırılmış.",
	"HELPER_DISABLED":       "Ofis ayarlarında yardımcı kapalı.",
	"AGENT_UNKNOWN":         "Bu bilgisayar ofisten çıkarılmış.",
	"TASK_NOT_READY":        "Görevin sırası henüz gelmedi.",
	"TASK_NOT_APPROVED":     "Görev henüz onaylanmadı.",
	"SGK_DOCUMENT_REJECTED": "HAKAN SGK belgesini kabul etmedi.",
}

// taskEvent geçmiş satırı: teknik kod Türkçe nedene çevrilir, kod ayrıca
// saklanır (denetim O9). Sunucu "aktarılacak belge yok" diye bitirdiyse
// satır "Aktarıldı" görünmez.
func taskEvent(t Task, outcome, reason string) TaskEvent {
	ev := TaskEvent{TaskUUID: t.UUID, Kind: t.Kind, Taxpayer: t.Taxpayer.Title, Outcome: outcome, Reason: reason, At: time.Now().UTC()}
	if codeLike.MatchString(reason) {
		ev.Code = reason
		ev.Reason = codeReasons[reason]
		if ev.Reason == "" {
			ev.Reason = "Görev tamamlanamadı."
		}
	}
	if ev.Code == "NOTHING_TO_EXPORT" {
		ev.Outcome = OutcomeNothing
	}
	return ev
}

// process bir görevi çalıştırır. stop=true ise bu turda başka görev
// denenmez (kullanıcı yok, ayar kapalı, ağ sorunu).
func (r *Runner) process(ctx context.Context, agent string, t Task, pos, total int) (stop bool) {
	// Uygulama "Yükle" izlenirken kapandıysa: sonuç belirsiz, asla yeniden
	// yüklenmez.
	if a, ok := r.State.Armed(t.UUID); ok {
		if a.File != "" {
			r.send(ctx, t.UUID, FileResultPath(t.UUID, a.File), FileResult{AgentUUID: agent, Status: FileUnknown,
				LucaMessage: "Yükle'ye basılmış olabilir; uygulama kapandığı için sonuç okunamadı.", Entries: []EntryResult{}})
		}
		r.finish(ctx, agent, t, TaskResult{Outcome: OutcomeNeedsCheck, ErrorCode: CodeUnread,
			ErrorMessage: "Yükleme sırasında uygulama kapandı; Luca'ya bakıp görevi kapatın."})
		_ = r.State.Disarm(t.UUID)
		return false
	}
	// Canlı izleme: görev üstlenilmeden önce ne yazılacağı gösterilir.
	if v := r.currentReview(); v != nil {
		if !v.Ask(ctx, reviewOf(t)) {
			r.decline(t.UUID, true)
			return true
		}
		r.decline(t.UUID, false)
		r.Helper.SetShow(v.Show)
		defer func() {
			r.Helper.SetShow(nil)
			r.mu.Lock()
			var last TaskEvent
			if len(r.recent) > 0 && r.recent[0].TaskUUID == t.UUID {
				last = r.recent[0]
			}
			r.mu.Unlock()
			if v.Done(last) {
				stop = true
			}
		}()
	}
	// Görev sürerken ara katman Luca'da şirket değiştiremez (luca_page.go).
	release, err := r.Helper.Hold(ctx, 0)
	if err != nil {
		return true
	}
	defer release()
	// Luca'ya dosya yükleyen görevde onay ve kod Luca'nın kendi ekranındadır.
	if t.Kind == KindCariSync || t.Kind == KindBulkExport {
		if err := r.Helper.NeedWindow(ctx); err != nil {
			r.setBrowserErr(err)
			r.emit()
			return true
		}
	}
	// Tarayıcı görev üstlenilmeden açılır: açılamıyorsa görev alınmaz.
	// Pencere öne getirilmez (arka planda aktarım); müşaviri gerektiren
	// adımda kendisi öne gelir.
	if err := r.Helper.OpenBackground(); err != nil {
		r.setBrowserErr(err)
		r.emit()
		return true
	}
	r.setBrowserErr(nil)
	claimed, err := r.API.Claim(ctx, t.UUID, agent)
	if err != nil {
		status, code := apiStatus(err)
		if note, lastErr, ok := claimProblem(status, code); ok {
			r.setNote(note, lastErr)
			return true
		}
		switch {
		case status == 409 && code == "HELPER_DISABLED":
			r.setNote("Ofis ayarlarında Luca yardımcısı kapalı. Ofis panelinden açılınca görevler alınır.", "")
			return true
		case status == 409 && (code == "TASK_NOT_READY" || code == "TASK_STATE" || code == "TASK_NOT_APPROVED"):
			return false
		case status == 409:
			return true
		case status == 404:
			return false // görev kapandı ya da silindi
		}
		r.setNote("", "Görev üstlenilemedi; yeniden denenecek.")
		return true
	}
	switch claimed.Status {
	case StatusClaimed, StatusWaitingUser, StatusRunning:
	default:
		// ör. NOTHING_TO_EXPORT: sunucu görevi bitirdi.
		r.record(claimed, claimed.Status, claimed.ErrorCode)
		return false
	}
	t = claimed
	if t.Kind == KindEdefterCheck && !r.Helper.CurrentMap().SupportsEdefter() {
		// Haritada ekran yok: Luca'ya gidilmez, görev hemen biter (takılmaz).
		r.clearRetries(t.UUID)
		r.finish(ctx, agent, t, mapUnsupportedResult())
		return false
	}
	r.Helper.resetSteps()
	r.setCurrent(&CurrentTask{TaskUUID: t.UUID, Kind: t.Kind, Title: TaskTitle(t.Kind), Taxpayer: t.Taxpayer.Title, Position: pos, Total: total,
		Message: fmt.Sprintf("Mükellef %d/%d · hazırlanıyor", pos, total)})
	defer r.setCurrent(nil)
	ctx, endTask := r.beginTask(ctx, agent, t.UUID)
	defer endTask()
	r.progress(ctx, agent, 0, 0, fmt.Sprintf("Mükellef %d/%d · hazırlanıyor", pos, total))

	r.Helper.ResetGuard()
	if err := r.Helper.EnsureSession(ctx); err != nil {
		if r.cancelled(t) {
			return false
		}
		res := r.userStopResult(failure(err, r.Helper))
		r.finish(ctx, agent, t, res)
		if res.ErrorCode == CodeLoginTimeout {
			r.setLoginWait(true)
		}
		return r.userCancelled() || res.ErrorCode == CodeLoginTimeout || res.ErrorCode == CodeBrowser
	}
	// Luca oturumu açık: pencere küçültülür, görev arka planda sürer.
	r.Helper.Minimize()
	firm, verr := r.Helper.VerifyFirm(ctx, FirmTarget{TaxID: t.Taxpayer.TaxID, Label: t.Taxpayer.LucaLabel, Title: t.Taxpayer.Title})
	r.mu.Lock()
	r.firmTask, r.firmLabel = "", ""
	if verr == nil && firm.LucaLabel != "" {
		r.firmTask, r.firmLabel = t.UUID, firm.LucaLabel
	}
	r.mu.Unlock()
	r.syncCompanyNames(ctx, agent)
	if verr != nil {
		if r.cancelled(t) {
			return false
		}
		r.finish(ctx, agent, t, r.userStopResult(failure(verr, r.Helper)))
		return r.userCancelled()
	}
	if t.Period != nil && len(*t.Period) >= 4 {
		if err := r.Helper.VerifyPeriod(ctx, (*t.Period)[:4]); err != nil {
			if r.cancelled(t) {
				return false
			}
			r.finish(ctx, agent, t, r.userStopResult(failure(err, r.Helper)))
			return r.userCancelled()
		}
	}
	// Şema 3: Luca'ya yazmadan önce başlıktan firma ve dönem (beta.12).
	if err := r.checkFirmHeader(ctx, t); err != nil {
		if r.cancelled(t) {
			return false
		}
		r.finish(ctx, agent, t, r.userStopResult(failure(err, r.Helper)))
		return r.userCancelled()
	}
	if r.cancelled(t) {
		return false
	}
	var res TaskResult
	var retry bool
	switch t.Kind {
	case KindCariSync:
		res = r.cariSync(ctx, agent, t, pos, total)
	case KindBulkExport:
		res, retry = r.uploadFiles(ctx, agent, t, pos, total)
	case KindEdefterCheck:
		res = r.edefter(ctx, agent, t, pos, total)
	case KindTrialBalanceExport, KindPayrollExport:
		var sent bool
		res, sent, retry = r.report(ctx, agent, t, pos, total)
		if sent {
			// Sunucu dosyayı içe aktarıp görevi kendisi bitirdi.
			r.clearRetries(t.UUID)
			return false
		}
		if retry && !r.taskWasStopped() && !r.userCancelled() {
			if n := r.noteRetry(t.UUID); n < maxTaskRetries {
				r.setNote("", fmt.Sprintf("Luca raporu sunucuya gönderilemedi; yeniden denenecek (%d/%d).", n, maxTaskRetries))
				return true
			}
			retry = false
			res = TaskResult{Outcome: OutcomeFailed, ErrorCode: "REPORT_SEND_FAILED",
				ErrorMessage: fmt.Sprintf("Luca raporu HAKAN'a %d denemede gönderilemedi; görev kapatıldı. Ofis panelinden yeniden başlatın.", maxTaskRetries)}
		}
	}
	if r.cancelled(t) {
		return false
	}
	if r.userCancelled() {
		// "Görevi iptal et": yeniden denenmez; sunucuya bildirilir, bu tur
		// biter (sıradaki görev bir sonraki yoklamada).
		r.clearRetries(t.UUID)
		r.finish(ctx, agent, t, r.userStopResult(res))
		return true
	}
	if retry {
		// İndirme / ağ sorunu: görev üstlenilmiş kalır, sonraki turda sürer;
		// sorun sürerse görev kapatılır, yardımcı kilitlenmez.
		if n := r.noteRetry(t.UUID); n < maxTaskRetries {
			r.setNote("", fmt.Sprintf("Dosya sunucudan indirilemedi; yeniden denenecek (%d/%d).", n, maxTaskRetries))
			return true
		}
		res = TaskResult{Outcome: OutcomeFailed, ErrorCode: "DOWNLOAD_FAILED",
			ErrorMessage: fmt.Sprintf("Görev dosyası sunucudan %d denemede indirilemedi; görev kapatıldı. Ofis panelinden yeniden başlatın.", maxTaskRetries)}
	}
	r.clearRetries(t.UUID)
	r.finish(ctx, agent, t, res)
	return res.ErrorCode == CodeBrowser || res.ErrorCode == CodeRate
}

// failure hatayı sözleşmedeki koda çevirir.
func failure(err error, h *Helper) TaskResult {
	code, msg := errCode(err, h)
	return TaskResult{Outcome: OutcomeFailed, ErrorCode: code, ErrorMessage: msg}
}

func errCode(err error, h *Helper) (string, string) {
	switch {
	case errors.Is(err, ErrLoginTimeout):
		return CodeLoginTimeout, "Luca'ya süre içinde giriş yapılmadı."
	case errors.Is(err, ErrFirmNotInLuca):
		return CodeFirmNotInLuca, "Bu mükellef Luca kayıtlarında görünmüyor. Luca'da firmayı açın ya da \"Luca'daki hangi firma?\" ile elle seçin; Luca'ya hiçbir şey yazılmadı."
	case errors.Is(err, ErrCompanyChoice):
		var ce *CompanyChoiceError
		if errors.As(err, &ce) && ce.Label != "" {
			return CodeFirmChoice, fmt.Sprintf("Kayıtlı Luca firması \"%s\" Luca'nın firma listesinde bulunamadı; Luca'ya hiçbir şey yazılmadı. Panelde \"Luca'daki hangi firma?\" sorusunu yanıtlayıp yeniden deneyin.", clip(ce.Label, 200))
		}
		return CodeFirmChoice, "Bu mükellefin Luca'daki firması henüz seçilmedi; Luca'ya hiçbir şey yazılmadı. Panelde \"Luca'daki hangi firma?\" sorusunu yanıtlayıp yeniden deneyin."
	case errors.Is(err, ErrCompanyMismatch):
		var fe *FirmMismatchError
		if errors.As(err, &fe) {
			return CodeFirmMismatch, fmt.Sprintf("Firma doğrulanamadı (Luca'da %s, HAKAN'da %s); Luca'ya hiçbir şey yazılmadı.", fe.Luca, fe.Hakan)
		}
		return CodeFirmMismatch, "Luca'da seçili firma mükellefin VKN'siyle tutmuyor; hiçbir şey yüklenmedi."
	case errors.Is(err, ErrCompanyNotFound):
		return CodeFirmNotFound, "Luca firma listesinde mükellefin VKN'si bulunamadı."
	case errors.Is(err, ErrHeaderUnread):
		return CodeFirmUnverified, "Luca ana sayfasındaki firma ve dönem başlığı okunamadı; firma doğrulanamadığı için Luca'ya hiçbir şey yazılmadı."
	case errors.Is(err, ErrPeriodMismatch):
		var pe *PeriodMismatchError
		if errors.As(err, &pe) && pe.Date != "" {
			doc := ""
			if pe.DocNo != "" {
				doc = " (" + clip(pe.DocNo, 40) + ")"
			}
			return CodePeriodMismatch, fmt.Sprintf("Dönem uyuşmuyor: %s tarihli fiş%s Luca'da açık olan %s döneminin dışında; Luca'ya hiçbir şey yazılmadı.", pe.Date, doc, pe.Luca)
		}
		if errors.As(err, &pe) {
			return CodePeriodMismatch, fmt.Sprintf("Dönem uyuşmuyor: Luca'da %s dönemi açık, görevin dönemi %s; Luca'ya hiçbir şey yazılmadı.", pe.Luca, periodLabel(pe.Task))
		}
		return CodePeriodMismatch, "Dönem uyuşmuyor; Luca'ya hiçbir şey yazılmadı."
	case errors.Is(err, ErrPeriodNotFound):
		return CodeScreen, "Luca'da görevin dönemi (yılı) seçilemedi; hiçbir şey yüklenmedi."
	case errors.Is(err, ErrScreenChanged):
		return CodeScreen, "Luca ekranı değişmiş olabilir; yardımcı tahmin etmeden durdu."
	case errors.Is(err, ErrOutsideHost):
		return CodeDomain, "Tarayıcı Luca dışındaki bir adrese gitti; yardımcı durdu."
	case errors.Is(err, ErrRateLimit), errors.Is(err, ErrThrottled):
		return CodeRate, "Luca'yı yormamak için yükleme durduruldu; biraz sonra yeniden deneyin."
	case errors.Is(err, ErrDownloadTimeout):
		return CodeDownload, "Luca'dan Excel dosyası süre içinde inmedi."
	case errors.Is(err, ErrReportTooLarge):
		return CodeDownload, "Luca'dan inen dosya 20 MB'tan büyük; HAKAN'a gönderilmedi."
	case errors.Is(err, ErrNoReportScreen):
		return CodeScreen, "Luca'nın bu rapor ekranı henüz tanıtılmadı; yardımcı tahmin etmeden durdu."
	case errors.Is(err, ErrNotUploaded) && !h.State().Open:
		// Yükle beklenirken pencere kapatıldı: kullanıcı vazgeçmedi.
		return CodeBrowser, "Yardımcı tarayıcı Yükle beklenirken kapandı; dosya yüklenmedi."
	case errors.Is(err, ErrNotUploaded):
		return CodeCancelled, "Doğrulama kodu girilip Yükle'ye basılmadı; dosya yüklenmedi."
	}
	if !h.State().Open || errors.Is(err, ErrNotOpen) || errors.Is(err, context.Canceled) {
		return CodeBrowser, "Yardımcı tarayıcı kapandı."
	}
	return CodeScreen, "Luca ekranında beklenmeyen bir durum oluştu; yardımcı durdu."
}

// writesLuca görev Luca'da kayıt değiştirir mi (fiş yükleme, cari açma).
func writesLuca(kind string) bool { return kind == KindBulkExport || kind == KindCariSync }

// checkFirmHeader Luca ana sayfa başlığını görevle karşılaştırır (şema 3).
// Yazan görevde (aktarım, cari) başlık okunmalı, VKN/TCKN tutmalı; aktarımda
// görevin dönemi ve gönderilecek fişlerin tarihleri başlıktaki dönemin
// içinde kalmalı. Salt okuyan görevde (mizan, bordro) başlık okunabiliyorsa
// VKN/TCKN denetlenir; okunamıyorsa firma doğrulaması (VerifyFirm) yeter.
func (r *Runner) checkFirmHeader(ctx context.Context, t Task) error {
	write := writesLuca(t.Kind)
	hdr, err := r.Helper.ReadHeader(ctx, write)
	if err != nil {
		if !write && errors.Is(err, ErrHeaderUnread) {
			return nil
		}
		return err
	}
	period := ""
	var docs []TaskDocument
	if t.Kind == KindBulkExport {
		if t.Period != nil {
			period = *t.Period
		}
		for _, f := range t.Files {
			if f.Status == "" || f.Status == "pending" {
				docs = append(docs, f.Documents...)
			}
		}
	}
	return CheckHeader(hdr, t.Taxpayer.TaxID, period, docs)
}

// periodLabel "2026-10" → "10.2026".
func periodLabel(p string) string {
	if len(p) == 7 && p[4] == '-' {
		return p[5:] + "." + p[:4]
	}
	return p
}

// syncCompanyNames Luca firma listesinde okunan adları (değiştiyse) HAKAN'a
// gönderir: panel "Luca'daki hangi firma?" sorusunda ve toplu eşleştirmede
// bu adlardan önerir. Yalnız adlar gider (VKN çıkarılmış); gönderilemezse
// sonraki görevde yeniden denenir.
func (r *Runner) syncCompanyNames(ctx context.Context, agent string) {
	names := r.Helper.CompanyNames()
	if len(names) == 0 {
		return
	}
	key := strings.Join(names, "\n")
	r.mu.Lock()
	same := r.companiesSent == key
	r.mu.Unlock()
	if same {
		return
	}
	sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
	defer cancel()
	if err := r.API.Post(sctx, LucaCompaniesPath, LucaCompanies{AgentUUID: agent, Names: names}); err != nil {
		return
	}
	r.mu.Lock()
	r.companiesSent = key
	r.mu.Unlock()
}

// finish görevin sonucunu gönderir.
func (r *Runner) finish(ctx context.Context, agent string, t Task, res TaskResult) {
	res.AgentUUID = agent
	r.mu.Lock()
	if r.firmTask == t.UUID && r.firmLabel != "" {
		res.LucaLabel = r.firmLabel
	}
	r.mu.Unlock()
	res.ErrorMessage = clip(res.ErrorMessage, 500)
	r.send(ctx, t.UUID, ResultPath(t.UUID), res)
	outcome := res.Outcome
	reason := res.ErrorMessage
	if res.ErrorCode == CodeCancelled && r.userCancelled() {
		// Geçmişte "Vazgeçildi"; sunucuya başarısız gitti.
		outcome = OutcomeCancelled
	}
	r.record(t, outcome, reason)
}

// send sonucu gönderir; gönderilemezse sırayla yeniden denenmek üzere yerel
// kuyruğa yazar. Aynı görevin önceki sonucu kuyruktaysa sıra bozulmasın diye
// doğrudan kuyruğa eklenir.
func (r *Runner) send(ctx context.Context, taskUUID, path string, body any) {
	raw, err := json.Marshal(body)
	if err != nil {
		return
	}
	if !r.State.HasOutbox(taskUUID) {
		sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
		err := r.API.Post(sctx, path, json.RawMessage(raw))
		cancel()
		if err == nil || isFinal(err) {
			return
		}
	}
	_ = r.State.Enqueue(OutboxCall{TaskUUID: taskUUID, Path: path, Body: raw})
}

// isFinal sunucu isteği kesin olarak reddetti (yeniden gönderilmez).
// 403 (yetki yok) ve 413 (gövde çok büyük) de kesindir (denetim O8).
func isFinal(err error) bool {
	status, _ := apiStatus(err)
	switch status {
	case 400, 403, 404, 409, 413, 422:
		return true
	}
	return false
}

// flush kuyruktaki sonuçları sırayla gönderir.
func (r *Runner) flush(ctx context.Context) error {
	return flushOutbox(ctx, r.State, r.API)
}

// flushOutbox yerel kuyruğu gönderir (Luca ve SGK çalıştırıcıları).
func flushOutbox(ctx context.Context, st *LocalState, api TaskClient) error {
	if st == nil {
		return nil
	}
	return st.Flush(ctx, func(ctx context.Context, c OutboxCall) error {
		sctx, cancel := context.WithTimeout(ctx, 60*time.Second)
		defer cancel()
		return api.Post(sctx, c.Path, c.Body)
	})
}

// tempFile yükleme için geçici dosya (0600); Luca'da görünen ad korunur.
func (r *Runner) tempFile(name string, data []byte) (string, error) {
	dir := filepath.Join(r.WorkDir, "yardimci-gecici")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	if name == "." || name == "/" || name == "" {
		name = "hakan.xlsx"
	}
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, data, 0o600); err != nil {
		return "", err
	}
	return p, nil
}

// uploadFiles luca_bulk_export: dosyaları sırayla Excel Veri Aktarımı
// ekranına yükler; her dosyanın sonucunu hemen bildirir.
func (r *Runner) uploadFiles(ctx context.Context, agent string, t Task, pos, total int) (TaskResult, bool) {
	files := append([]TaskFile{}, t.Files...)
	sort.SliceStable(files, func(i, j int) bool { return files[i].Sequence < files[j].Sequence })
	steps := len(files)
	vkn := t.Taxpayer.TaxID
	for i, f := range files {
		if f.Status != "" && f.Status != "pending" {
			continue // önceki turda bildirildi
		}
		label := fmt.Sprintf("Mükellef %d/%d · Dosya %d/%d", pos, total, i+1, steps)
		r.progress(ctx, agent, i+1, steps, label)
		if r.State.WasUploaded(vkn, f.SHA256) {
			r.send(ctx, t.UUID, FileResultPath(t.UUID, f.UUID), FileResult{AgentUUID: agent, Status: FileOK,
				LucaMessage: "Bu dosya bu firmaya daha önce yüklendi; ikinci kez yüklenmedi.", Entries: []EntryResult{}})
			continue
		}
		data, err := r.API.DownloadFile(ctx, t.UUID, f)
		if errors.Is(err, ErrChecksum) {
			r.send(ctx, t.UUID, FileResultPath(t.UUID, f.UUID), FileResult{AgentUUID: agent, Status: FileFailed,
				LucaMessage: "İndirilen dosya görevdeki dosyayla aynı değil; Luca'ya yüklenmedi.", Entries: []EntryResult{}})
			continue
		}
		if err != nil {
			return TaskResult{}, true
		}
		path, err := r.tempFile(f.Name, data)
		if err != nil {
			return TaskResult{Outcome: OutcomeFailed, ErrorCode: CodeBrowser, ErrorMessage: "Geçici dosya yazılamadı."}, false
		}
		fileUUID, sha := f.UUID, f.SHA256
		res, err := r.Helper.Import(ctx, ImportRequest{
			Screen: ScreenFis, Path: path, Params: f.Luca, AutoClick: r.consented(),
			Message:        label + ": Luca'da doğrulama kodunu yazıp Yükle'ye basın.",
			ConfirmMessage: label + ": Luca'da Yükle'ye basın.",
			FisKesMessage:  label + ": Luca'da Fiş Kes'e basın.",
			ManualMessage:  label + ": Dosya yüklendi. Luca'da gelen satırları kontrol edip Fiş Kes'i siz tamamlayın.",
			Entries:        f.Entries,
			OnArmed: func() error {
				return r.State.Arm(ArmedFile{TaskUUID: t.UUID, File: fileUUID, SHA256: sha, At: time.Now().UTC()})
			},
		})
		_ = os.Remove(path)
		if err != nil {
			_ = r.State.Disarm(t.UUID)
			return failure(err, r.Helper), false
		}
		status := res.Status
		if status == FilePartial {
			status = FileFailed // sözleşme: ok | failed | unknown; satırlar entries'te
		}
		fr := FileResult{AgentUUID: agent, Status: status, LucaMessage: res.Message, Entries: entryResults(res.Errors)}
		if res.Status == FilePartial {
			// Kısmi: Luca en az bir satırı aldı; sayıyı okuyamadıysa 1.
			n := max(res.SuccessCount, 1)
			fr.ImportedCount = &n
		}
		r.send(ctx, t.UUID, FileResultPath(t.UUID, f.UUID), fr)
		if res.Status == FileOK || res.Status == FilePartial {
			_ = r.State.MarkUploaded(vkn, f.SHA256, time.Now().UTC())
		}
		_ = r.State.Disarm(t.UUID)
		if res.Status == FileUnknown {
			msg := "Yükle'ye basıldı ama Luca'nın sonucu okunamadı; Luca'ya bakıp görevi kapatın."
			if res.Message != "" && r.Helper.CurrentMap().Import.AfterUpload != nil {
				msg = res.Message // hangi adımda durduğu (fiskes.go)
			}
			return TaskResult{Outcome: OutcomeNeedsCheck, ErrorCode: CodeUnread, ErrorMessage: clip(msg, 900)}, false
		}
		if i < len(files)-1 && sleep(ctx, r.FileGap) != nil {
			return failure(ctx.Err(), r.Helper), false
		}
	}
	return TaskResult{Outcome: OutcomeDone}, false
}

func entryResults(rows []RowError) []EntryResult {
	out := []EntryResult{}
	for _, e := range rows {
		er := EntryResult{DocumentNo: e.Ref, Status: "failed", Reason: clip(e.Message, 300)}
		if n, err := strconv.Atoi(strings.TrimSpace(e.Line)); err == nil {
			er.Row = n
		} else {
			er.EntryNo = e.Line
		}
		out = append(out, er)
	}
	return out
}

// cariSync luca_cari_sync: carileri Luca hesap planında arar; yoksa
// sıradaki kodla tek hesap planı dosyasıyla açar ve yeniden okuyarak
// doğrular (tasarım §0.1 Senaryo 1, adım 2–5).
func (r *Runner) cariSync(ctx context.Context, agent string, t Task, pos, total int) TaskResult {
	var items []CariItem
	for _, c := range t.Counterparties {
		if c.Status == "" || c.Status == "pending" {
			items = append(items, CariItem{VKN: c.TaxID, Name: c.Title, Parent: c.MainCode})
		}
	}
	if len(items) == 0 {
		return TaskResult{Outcome: OutcomeDone}
	}
	label := fmt.Sprintf("Mükellef %d/%d · Cariler", pos, total)
	r.progress(ctx, agent, 1, 3, label+": Luca hesap planı okunuyor")
	accounts, err := r.Helper.ReadAccounts(ctx)
	if err != nil {
		return failure(err, r.Helper)
	}
	found, create, failed := PlanCari(items, accounts, nil)
	out := cariResults(found, failed)
	if len(create) == 0 {
		return TaskResult{Outcome: OutcomeDone, Counterparties: out}
	}
	// Çakışma koruması: yüklemeden hemen önce yeniden okunur.
	accounts, err = r.Helper.ReadAccounts(ctx)
	if err != nil {
		return withCari(failure(err, r.Helper), out)
	}
	found2, create, failed2 := PlanCari(plannedItems(create), accounts, nil)
	out = append(out, cariResults(found2, failed2)...)
	if len(create) == 0 {
		return TaskResult{Outcome: OutcomeDone, Counterparties: out}
	}
	data, err := BuildPlanFile(r.Helper.Map.PlanFile, create)
	if err != nil {
		return withCari(TaskResult{Outcome: OutcomeFailed, ErrorCode: CodeScreen, ErrorMessage: "Hesap planı dosyası hazırlanamadı."}, out)
	}
	ext := r.Helper.Map.PlanFile.Extension
	if ext == "" {
		ext = ".csv"
	}
	path, err := r.tempFile("hakan-yeni-cariler"+ext, data)
	if err != nil {
		return withCari(TaskResult{Outcome: OutcomeFailed, ErrorCode: CodeBrowser, ErrorMessage: "Geçici dosya yazılamadı."}, out)
	}
	r.progress(ctx, agent, 2, 3, fmt.Sprintf("%s: %d yeni cari Luca'da açılacak", label, len(create)))
	res, err := r.Helper.Import(ctx, ImportRequest{
		Screen: ScreenPlan, Path: path, AutoClick: r.consented(),
		Message:        fmt.Sprintf("%s: %d yeni cari için Luca'da doğrulama kodunu yazıp Yükle'ye basın.", label, len(create)),
		ConfirmMessage: fmt.Sprintf("%s: %d yeni cari için Luca'da Yükle'ye basın.", label, len(create)),
		OnArmed: func() error {
			return r.State.Arm(ArmedFile{TaskUUID: t.UUID, At: time.Now().UTC()})
		},
	})
	_ = os.Remove(path)
	if err != nil {
		_ = r.State.Disarm(t.UUID)
		return withCari(failure(err, r.Helper), out)
	}
	// Yüklemeden sonra yeniden okunur ve "açıldı" doğrulanır.
	r.progress(ctx, agent, 3, 3, label+": açılan cariler doğrulanıyor")
	after, rerr := r.Helper.ReadAccounts(ctx)
	_ = r.State.Disarm(t.UUID)
	if rerr != nil {
		return withCari(TaskResult{Outcome: OutcomeNeedsCheck, ErrorCode: CodeUnread,
			ErrorMessage: "Cariler yüklendi ama Luca hesap planı yeniden okunamadı; Luca'ya bakıp görevi kapatın."}, out)
	}
	reasons := map[string]string{}
	for _, e := range res.Errors {
		reasons[e.Ref] = e.Message
	}
	for _, c := range create {
		if a, ok := findAccount(after, c.Item.Parent, c.Item.VKN); ok {
			out = append(out, CounterpartyResult{TaxID: c.Item.VKN, MainCode: c.Item.Parent, Status: CariCreated, AccountCode: a.Code, Title: clip(a.Name, 250)})
			continue
		}
		msg := reasons[c.Code]
		if msg == "" {
			msg = "Luca'da açılmadı (" + c.Code + ")."
		}
		out = append(out, CounterpartyResult{TaxID: c.Item.VKN, MainCode: c.Item.Parent, Status: CariFailed, Message: clip(msg, 300)})
	}
	return TaskResult{Outcome: OutcomeDone, Counterparties: out}
}

func plannedItems(p []PlannedCari) []CariItem {
	out := make([]CariItem, 0, len(p))
	for _, c := range p {
		out = append(out, c.Item)
	}
	return out
}

func cariResults(found, failed []CariResult) []CounterpartyResult {
	var out []CounterpartyResult
	for _, list := range [][]CariResult{found, failed} {
		for _, c := range list {
			out = append(out, CounterpartyResult{TaxID: c.VKN, MainCode: c.Parent, Status: c.Status, AccountCode: c.Code, Title: clip(c.Name, 250), Message: c.Reason})
		}
	}
	return out
}

func withCari(res TaskResult, c []CounterpartyResult) TaskResult {
	res.Counterparties = c
	return res
}

// consented ofis izni var mı (son okunan ayar).
func (r *Runner) consented() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.office.Known && r.office.Consent != nil
}
