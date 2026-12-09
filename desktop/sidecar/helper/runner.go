package helper

// Görev çalıştırıcı: yardımcı açıkken sunucudaki Luca görevlerini 15 sn'de
// bir yoklar ve iş sırasına (run_uuid + sequence) göre tek tek çalıştırır.
// Aynı anda tek görev, tek sekme; dosyalar arasında en az 5 sn (§5.7).

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/notes"
	"github.com/chromedp/cdproto/browser"
)

// Varsayılan aralıklar.
const (
	DefaultPollInterval = 15 * time.Second
	// LivePollInterval anlık bağlantı kuruluyken (#1034). Ofis paneli 60
	// saniye sormayan yardımcıyı çalışmıyor sayar, aralık ondan kısadır.
	LivePollInterval = 45 * time.Second
	DefaultFileGap   = 5 * time.Second
	maxRecentTasks   = 20
	// DefaultHeartbeat çalışan görevin durumunu sunucuya bildirme aralığı;
	// ofis görevi iptal ettiyse bu bildirime verilen yanıttan anlaşılır.
	DefaultHeartbeat = 20 * time.Second
	// maxTaskRetries indirme ya da gönderme sorunu sürerse görev bu kadar
	// denemeden sonra kapatılır (bütün yardımcı kilitlenmesin).
	maxTaskRetries = 3
)

const (
	// OutcomeCancelled arayüz geçmişinde "Vazgeçildi" (sunucuya gönderilmez).
	OutcomeCancelled = "cancelled"
	// OutcomeNothing arayüz geçmişinde "Aktarılacak belge yoktu" (denetim O9;
	// sunucu görevi NOTHING_TO_EXPORT ile bitirdi, yeşil "Aktarıldı" değil).
	OutcomeNothing = "nothing"
)

// Kullanıcıya gösterilen yardımcı notları.
var (
	msgProfileLocked = notes.Say("profile_locked")
	msgNoBrowser     = notes.Say("no_browser")
	// msgBrowserClosed yardımcı açıkken Edge penceresi kapandı: yoklama
	// sürer, sırada görev olunca pencere yeniden açılır.
	msgBrowserClosed = notes.Say("browser_closed")
	msgTaskCancelled = notes.Say("task_cancelled")
	// msgTaskUserCancelled görev bu bilgisayarda "Görevi iptal et"le durdu.
	msgTaskUserCancelled = notes.Say("task_stopped_here")
	msgAgentBusy         = notes.Say("agent_busy")
	msgConsentRevoked    = notes.Say("consent_revoked")
	msgAgentUnknown      = notes.Say("agent_unknown")
	// msgDiscoveryPaused ekran tanıtma açıkken görev alınmaz.
	msgDiscoveryPaused = notes.Say("teaching_paused")
	// MsgPlaceholderMap ekran haritası yer tutucu (denetim O10): yardımcı
	// görev almaz, Luca penceresini açmaz. Müşavire elle yol gösterilir;
	// "Luca ekranlarını tanıt" ayrı bir iş, bu metinde önerilmez.
	MsgPlaceholderMap = notes.Say("placeholder_map")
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
	// MessageNote iletinin kodu (notes): arayüz kendi dilinde yazar.
	MessageNote *notes.Note `json:"message_note,omitempty"`
	Waiting     string      `json:"waiting,omitempty"`
}

// TaskEvent biten bir görev (arayüz geçmişi).
type TaskEvent struct {
	TaskUUID string `json:"task_uuid"`
	Kind     string `json:"kind"`
	Taxpayer string `json:"taxpayer"`
	Outcome  string `json:"outcome"`
	// Reason kullanıcıya gösterilen Türkçe neden; Code teknik kod (yalnızca
	// destek için, denetim O9).
	Reason     string      `json:"reason,omitempty"`
	ReasonNote *notes.Note `json:"reason_note,omitempty"`
	Code       string      `json:"code,omitempty"`
	At         time.Time   `json:"at"`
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
	AlwaysOn      bool         `json:"always_on"`
	Login         LoginInfo    `json:"login"`
	Office        OfficeInfo   `json:"office"`
	Browser       State        `json:"browser"`
	Map           MapInfo      `json:"map"`
	Current       *CurrentTask `json:"current,omitempty"`
	Recent        []TaskEvent  `json:"recent"`
	Note          string       `json:"note,omitempty"`
	LastError     string       `json:"last_error,omitempty"`
	LastErrorNote *notes.Note  `json:"last_error_note,omitempty"`
	LastRun       *time.Time   `json:"last_run,omitempty"`
	// Discovery "Luca ekranlarını tanıt" modu açıkken dolu.
	Discovery *DiscoveryStatus `json:"discovery,omitempty"`
	// DiscoveryNotice ekran tanıtma işlemsiz kaldığı için kendiliğinden
	// kapandı (tanıtma yeniden açılınca ya da Bitir'le silinir).
	DiscoveryNotice     string      `json:"discovery_notice,omitempty"`
	DiscoveryNoticeNote *notes.Note `json:"discovery_notice_note,omitempty"`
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
	// Live anlık bağlantı kurulu mu (#1034); kuruluysa yoklama seyrekleşir.
	Live    func() bool
	FileGap time.Duration
	// Heartbeat çalışan görevin durumunu sunucuya bildirme aralığı.
	Heartbeat time.Duration

	following sync.Mutex // followUser

	mu      sync.Mutex
	enabled bool
	cancel  context.CancelFunc
	kick    chan struct{}
	// recheck çalışan görevin durumunu beklemeden bildirir (Nudge).
	recheck   chan struct{}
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
		Interval: DefaultPollInterval, FileGap: DefaultFileGap, Heartbeat: DefaultHeartbeat,
		kick: make(chan struct{}, 1), recheck: make(chan struct{}, 1),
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
		c.MessageNote = notes.Find(c.Message)
		st.Current = &c
	}
	noteReasons(st.Recent)
	st.Discovery = r.discoveryStatusLocked()
	st.DiscoveryNotice, st.DiscoveryNoticeNote = r.discNotice, notes.Find(r.discNotice)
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
	st.LastErrorNote = notes.Find(st.LastError)
	if r.lastRun != nil {
		t := *r.lastRun
		st.LastRun = &t
	}
	return st
}

// noteReasons geçmiş satırlarının nedenine kodunu ekler.
func noteReasons(list []TaskEvent) {
	for i := range list {
		list[i].ReasonNote = notes.Find(list[i].Reason)
	}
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
		r.office.Error = notes.Say("office_unread")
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
// Çalışan işi ve süren girişi etkilemez.
func (r *Runner) ShowLuca(on, remember bool) error {
	if !on && (r.discoveryActive() || r.guideHeld()) {
		return ErrBusy
	}
	if remember {
		if err := r.State.SetShowLuca(on); err != nil {
			return err
		}
		r.Helper.SetHidden(!on)
	}
	err := r.Helper.ShowLuca(on)
	r.setBrowserErr(err)
	r.emit()
	if s := r.Helper.State(); err == nil && on && !s.SignedIn && !s.SigningIn && s.Waiting == "" {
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
		msg = notes.Say("browser_failed", "detail", err)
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

// pollWait sonraki yoklamaya kadar bekleme.
func pollWait(interval time.Duration, live func() bool) time.Duration {
	if live != nil && live() {
		return max(interval, LivePollInterval)
	}
	return interval
}

// Nudge sunucuda görevler değişti (#1034): yoklama turu hemen başlar; çalışan
// görev varsa durumu hemen bildirilir, iptal edildiyse beklemeden durur.
func (r *Runner) Nudge() {
	r.Kick()
	select {
	case r.recheck <- struct{}{}:
	default:
	}
}

func (r *Runner) loop(ctx context.Context) {
	for {
		r.RunOnce(ctx)
		select {
		case <-ctx.Done():
			return
		case <-time.After(pollWait(r.Interval, r.Live)):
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
		r.setNote(notes.Say("sign_in_first"), "")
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
		r.setNote("", notes.Say("results_unsent"))
		return
	}
	// Ofis izni: yoksa görev alınmaz (Luca ile ortaklık yok; ofis adına
	// giriş ve aktarım için ofisin açık onayı gerekir).
	office := r.setOffice(r.API.Settings(ctx))
	if !office.Known || office.Error != "" {
		r.setNote("", notes.Say("office_unread_retry"))
		return
	}
	if office.Consent == nil {
		r.setNote(notes.Say("consent_missing"), "")
		return
	}
	if !office.LucaEnabled {
		r.setNote(notes.Say("office_off"), "")
		return
	}
	tasks, err := r.API.Open(ctx, agent)
	if err != nil {
		r.setNote("", notes.Say("tasks_unread"))
		return
	}
	todo, declined := r.approved(r.eligible(tasks, agent))
	if len(todo) == 0 && declined > 0 {
		r.setNote(notes.Say("declined", "count", declined), "")
		return
	}
	if len(todo) == 0 {
		r.setNote(notes.Say("no_tasks"), "")
		return
	}
	if r.loginHeld(ctx) {
		// Luca girişi süresinde yapılmadı; sıradaki görevler üstlenilmeden
		// bekler (denetim D2-10).
		r.setNote(notes.Say("login_held", "count", len(todo)), "")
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
		if t.Kind != KindPartySync && t.Kind != KindBulkExport && !isReport(t.Kind) && t.Kind != KindLedgerCheck && t.Kind != KindChartRead {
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
			case <-r.recheck:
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
			if err != nil && !taskGone(err) && tctx.Err() == nil {
				// Bildirim gitmezse sunucu görevi 15 dakikada AGENT_TIMEOUT
				// sayar (#1080): neden gitmediği günlükte kalsın.
				slog.Warn("görev durumu sunucuya bildirilemedi", "err", mask(ErrorDetail(err), 300))
			}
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
	r.current.Message = notes.Say("task_cancelling")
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
	case KindPartySync:
		return "Cari aktarımı"
	case KindBulkExport:
		return "Luca'ya aktarım"
	case KindTrialBalanceExport:
		return "Luca'dan mizan çekme"
	case KindPayrollExport:
		return "Luca'dan bordro çekme"
	case KindLedgerCheck:
		return "e-Defter uyumu kontrolü"
	case KindChartRead:
		return "Luca'dan hesap planı okuma"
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
	"NOTHING_TO_EXPORT":     notes.Say("nothing_to_export"),
	"IMPORT_FAILED":         notes.Say("import_failed"),
	"TASK_STATE":            notes.Say("task_state"),
	"TASK_CANCELLED":        notes.Say("task_cancelled_web"),
	"TASK_FAILED":           notes.Say("task_failed"),
	"AGENT_TIMEOUT":         notes.Say("agent_timeout"),
	"REPORT_REJECTED":       notes.Say("report_rejected"),
	"REPORT_SEND_FAILED":    notes.Say("report_send_failed"),
	"DOWNLOAD_FAILED":       notes.Say("download_failed"),
	CodeMapUnsupported:      notes.Say("map_unsupported"),
	CodeLoginTimeout:        notes.Say("login_timeout"),
	CodeFirmMismatch:        notes.Say("firm_mismatch"),
	CodeFirmNotFound:        notes.Say("firm_not_found"),
	CodeScreen:              notes.Say("screen_changed"),
	CodeDomain:              notes.Say("outside_site"),
	CodeRate:                notes.Say("rate_limited"),
	CodeBrowser:             notes.Say("window_closed"),
	CodeUnread:              notes.Say("result_unread"),
	CodeCancelled:           notes.Say("not_uploaded"),
	CodeDownload:            notes.Say("download_timeout"),
	CodeSGKWrongPassword:    notes.Say("sgk_wrong_password"),
	CodeSGKNotActivated:     notes.Say("sgk_not_activated"),
	CodeSGKDebtFound:        notes.Say("sgk_debt_found"),
	CodeSGKRefused:          notes.Say("sgk_refused"),
	CodeSGKNoLogin:          notes.Say("sgk_no_login"),
	CodeSGKCaptchaExpired:   notes.Say("sgk_code_expired"),
	CodeSGKCaptchaFailed:    notes.Say("sgk_code_rejected"),
	"CONSENT_REQUIRED":      notes.Say("office_consent_gone"),
	"SGK_LOGIN_REMOVED":     notes.Say("sgk_login_removed"),
	"HELPER_DISABLED":       notes.Say("helper_disabled"),
	"AGENT_UNKNOWN":         notes.Say("agent_removed"),
	"TASK_NOT_READY":        notes.Say("task_not_ready"),
	"TASK_NOT_APPROVED":     notes.Say("task_not_approved"),
	"SGK_DOCUMENT_REJECTED": notes.Say("sgk_document_rejected"),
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
			ev.Reason = notes.Say("task_failed")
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
				LucaMessage: notes.Say("maybe_pressed"), Entries: []EntryResult{}})
		}
		r.finish(ctx, agent, t, TaskResult{Outcome: OutcomeNeedsCheck, ErrorCode: CodeUnread,
			ErrorMessage: notes.Say("closed_while_uploading")})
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
	// Tarayıcı görev üstlenilmeden açılır: açılamıyorsa görev alınmaz.
	// Pencere öne getirilmez (arka planda aktarım); müşaviri gerektiren
	// adımda kendisi öne gelir.
	if err := r.Helper.OpenBackground(); err != nil {
		r.setBrowserErr(err)
		r.emit()
		return true
	}
	r.setBrowserErr(nil)
	claimed, err := r.API.ClaimWith(ctx, t.UUID, agent, t.Kind == KindBulkExport && r.Helper.CurrentMap().Plan != nil)
	if err != nil {
		status, code := apiStatus(err)
		if note, lastErr, ok := claimProblem(status, code); ok {
			r.setNote(note, lastErr)
			return true
		}
		switch {
		case status == 409 && code == "HELPER_DISABLED":
			r.setNote(notes.Say("office_off"), "")
			return true
		case status == 409 && (code == "TASK_NOT_READY" || code == "TASK_STATE" || code == "TASK_NOT_APPROVED"):
			return false
		case status == 409:
			return true
		case status == 404:
			return false // görev kapandı ya da silindi
		}
		r.setNote("", notes.Say("claim_failed"))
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
	if t.Kind == KindLedgerCheck && !r.Helper.CurrentMap().SupportsLedger() {
		// Haritada ekran yok: Luca'ya gidilmez, görev hemen biter (takılmaz).
		r.clearRetries(t.UUID)
		r.finish(ctx, agent, t, mapUnsupportedResult())
		return false
	}
	if t.Kind == KindChartRead && r.Helper.CurrentMap().Plan == nil {
		// Haritada hesap planı listesi yok: Luca'ya gidilmez, görev biter.
		r.clearRetries(t.UUID)
		r.finish(ctx, agent, t, chartUnsupportedResult())
		return false
	}
	r.Helper.resetSteps()
	r.setCurrent(&CurrentTask{TaskUUID: t.UUID, Kind: t.Kind, Title: TaskTitle(t.Kind), Taxpayer: t.Taxpayer.Title, Position: pos, Total: total,
		Message: notes.Say("preparing", "n", pos, "total", total)})
	defer r.setCurrent(nil)
	ctx, endTask := r.beginTask(ctx, agent, t.UUID)
	defer endTask()
	r.progress(ctx, agent, 0, 0, notes.Say("preparing", "n", pos, "total", total))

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
	case KindPartySync:
		res = r.partySync(ctx, agent, t, pos, total)
	case KindBulkExport:
		var parties []CounterpartyResult
		var stop bool
		t, parties, res, stop, retry = r.bulkPartyStep(ctx, agent, t, pos, total)
		if retry {
			// Dosyalar sunucuda adımın sonucunu bekliyor, sonuç ulaşmadı:
			// görev üstlenilmiş kalır, adım sonraki turda yeniden bildirilir.
			break
		}
		if stop && res.Outcome == "" {
			// Sunucu görevi kendisi bitirdi: gönderilecek sonuç yok.
			r.clearRetries(t.UUID)
			return false
		}
		if stop {
			break
		}
		res, retry = r.uploadFiles(ctx, agent, t, pos, total)
		if len(parties) > 0 && !retry {
			// Adımın sonucu sunucuya ulaşmadıysa görev sonucuyla gider.
			res = withParties(res, parties)
		}
	case KindLedgerCheck:
		res = r.ledger(ctx, agent, t, pos, total)
	case KindChartRead:
		res = r.chartRead(ctx, agent, t, pos, total)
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
				r.setNote("", notes.Say("report_retry", "n", n, "max", maxTaskRetries))
				return true
			}
			retry = false
			res = TaskResult{Outcome: OutcomeFailed, ErrorCode: "REPORT_SEND_FAILED",
				ErrorMessage: notes.Say("report_gave_up", "n", maxTaskRetries)}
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
			r.setNote("", notes.Say("download_retry", "n", n, "max", maxTaskRetries))
			return true
		}
		res = TaskResult{Outcome: OutcomeFailed, ErrorCode: "DOWNLOAD_FAILED",
			ErrorMessage: notes.Say("download_gave_up", "n", maxTaskRetries)}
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
		return CodeLoginTimeout, notes.Say("login_timeout")
	case errors.Is(err, ErrFirmNotInLuca):
		return CodeFirmNotInLuca, notes.Say("firm_not_in_luca")
	case errors.Is(err, ErrCompanyChoice):
		var ce *CompanyChoiceError
		if errors.As(err, &ce) && ce.Label != "" {
			return CodeFirmChoice, notes.Say("saved_firm_missing", "name", clip(ce.Label, 200))
		}
		return CodeFirmChoice, notes.Say("firm_not_chosen")
	case errors.Is(err, ErrCompanyMismatch):
		var fe *FirmMismatchError
		if errors.As(err, &fe) {
			return CodeFirmMismatch, notes.Say("firm_differs", "luca", fe.Luca, "hakan", fe.Hakan)
		}
		return CodeFirmMismatch, notes.Say("firm_tax_differs")
	case errors.Is(err, ErrCompanyNotFound):
		return CodeFirmNotFound, notes.Say("firm_tax_missing")
	case errors.Is(err, ErrHeaderUnread):
		return CodeFirmUnverified, notes.Say("firm_unverified")
	case errors.Is(err, ErrPeriodMismatch):
		var pe *PeriodMismatchError
		if errors.As(err, &pe) && pe.Date != "" {
			doc := ""
			if pe.DocNo != "" {
				doc = " (" + clip(pe.DocNo, 40) + ")"
			}
			return CodePeriodMismatch, notes.Say("voucher_outside_period", "date", pe.Date, "doc", doc, "period", pe.Luca)
		}
		if errors.As(err, &pe) {
			return CodePeriodMismatch, notes.Say("period_differs", "luca", pe.Luca, "task", periodLabel(pe.Task))
		}
		return CodePeriodMismatch, notes.Say("period_mismatch")
	case errors.Is(err, ErrPeriodNotFound):
		return CodeScreen, notes.Say("period_missing")
	case errors.Is(err, ErrScreenChanged):
		return CodeScreen, notes.Say("luca_screen_changed")
	case errors.Is(err, ErrOutsideHost):
		return CodeDomain, notes.Say("outside_luca")
	case errors.Is(err, ErrRateLimit), errors.Is(err, ErrThrottled):
		return CodeRate, notes.Say("luca_rate_limited")
	case errors.Is(err, ErrDownloadTimeout):
		return CodeDownload, notes.Say("luca_download_timeout")
	case errors.Is(err, ErrReportTooLarge):
		return CodeDownload, notes.Say("luca_file_too_large")
	case errors.Is(err, ErrNoReportScreen):
		return CodeScreen, notes.Say("report_screen_unknown")
	case errors.Is(err, ErrNotUploaded) && !h.State().Open:
		// Yükle beklenirken pencere kapatıldı: kullanıcı vazgeçmedi.
		return CodeBrowser, notes.Say("closed_before_upload")
	case errors.Is(err, ErrNotUploaded):
		return CodeCancelled, notes.Say("upload_not_confirmed")
	}
	if !h.State().Open || errors.Is(err, ErrNotOpen) || errors.Is(err, context.Canceled) {
		return CodeBrowser, notes.Say("window_closed")
	}
	// Tanınmayan hata kullanıcıya genel metinle gider; asıl nedeni günlükte
	// kalır (maskeli), yoksa sonradan bulunamıyor.
	slog.Warn("Luca'da beklenmeyen hata", "err", mask(ErrorDetail(err), 300))
	return CodeScreen, notes.Say("luca_unexpected")
}

// writesLuca görev Luca'da kayıt değiştirir mi (fiş yükleme, cari açma).
func writesLuca(kind string) bool { return kind == KindBulkExport || kind == KindPartySync }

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
	ids := r.Helper.CompanyIDs()
	key := strings.Join(names, "\n")
	for _, c := range ids {
		key += "\n" + c.Name + "=" + c.TaxID
	}
	r.mu.Lock()
	same := r.companiesSent == key
	r.mu.Unlock()
	if same {
		return
	}
	sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
	defer cancel()
	if err := r.API.Post(sctx, LucaCompaniesPath, LucaCompanies{AgentUUID: agent, Names: names, Companies: ids}); err != nil {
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
	reply, answered := r.sendTask(ctx, t.UUID, ResultPath(t.UUID), res)
	outcome := res.Outcome
	reason := res.ErrorMessage
	if answered && outcome == OutcomeDone && reply.Status == OutcomeNeedsCheck {
		// Sunucu görevi "kontrol edin" diye kapattı (ör. firmaya ilk
		// aktarım): geçmiş satırı panelle aynı şeyi söyler.
		outcome = OutcomeNeedsCheck
		reason = nonEmptyStr(reply.DisplayReason, notes.Say("server_needs_check"))
	}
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
	r.sendTask(ctx, taskUUID, path, body)
}

// sendTask send gibi gönderir; sunucu hemen yanıtladıysa döndüğü görevi de
// verir (answered). Kuyruğa düşen ya da reddedilen çağrıda answered=false.
func (r *Runner) sendTask(ctx context.Context, taskUUID, path string, body any) (reply Task, answered bool) {
	raw, err := json.Marshal(body)
	if err != nil {
		return Task{}, false
	}
	if !r.State.HasOutbox(taskUUID) {
		sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
		reply, err := r.API.PostTask(sctx, path, json.RawMessage(raw))
		cancel()
		if err == nil {
			return reply, true
		}
		if isFinal(err) {
			return Task{}, false
		}
	}
	_ = r.State.Enqueue(OutboxCall{TaskUUID: taskUUID, Path: path, Body: raw})
	return Task{}, false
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
		label := notes.Say("file_step", "n", pos, "total", total, "file", i+1, "files", steps)
		r.progress(ctx, agent, i+1, steps, label)
		if r.State.WasUploaded(vkn, f.SHA256) {
			r.send(ctx, t.UUID, FileResultPath(t.UUID, f.UUID), FileResult{AgentUUID: agent, Status: FileOK,
				LucaMessage: notes.Say("already_uploaded"), Entries: []EntryResult{}})
			continue
		}
		data, err := r.API.DownloadFile(ctx, t.UUID, f)
		if errors.Is(err, ErrChecksum) {
			r.send(ctx, t.UUID, FileResultPath(t.UUID, f.UUID), FileResult{AgentUUID: agent, Status: FileFailed,
				LucaMessage: notes.Say("file_differs"), Entries: []EntryResult{}})
			continue
		}
		if err != nil {
			return TaskResult{}, true
		}
		path, err := r.tempFile(f.Name, data)
		if err != nil {
			return TaskResult{Outcome: OutcomeFailed, ErrorCode: CodeBrowser, ErrorMessage: notes.Say("temp_file_failed")}, false
		}
		fileUUID, sha := f.UUID, f.SHA256
		res, err := r.Helper.Import(ctx, ImportRequest{
			Screen: ScreenVoucher, Path: path, Params: f.Luca, AutoClick: r.consented(),
			Message:        notes.Say("file_code", "label", label),
			ConfirmMessage: notes.Say("file_upload", "label", label),
			PostMessage:    notes.Say("file_post", "label", label),
			ManualMessage:  notes.Say("file_manual", "label", label),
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
			msg := notes.Say("upload_unread")
			if res.Message != "" && r.Helper.CurrentMap().Import.AfterUpload != nil {
				msg = res.Message // hangi adımda durduğu (post.go)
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

// partySync luca_cari_sync: carileri Luca hesap planında arar; yoksa
// sıradaki kodla tek hesap planı dosyasıyla açar ve yeniden okuyarak
// doğrular (tasarım §0.1 Senaryo 1, adım 2–5).
func (r *Runner) partySync(ctx context.Context, agent string, t Task, pos, total int) TaskResult {
	res, _, _ := r.openInLuca(ctx, agent, t, pos, total, nil, PlanRead{})
	return res
}

// openInLuca cari adımının Luca'ya yazan kısmı: görevin yeni carileri ve
// sunucunun istediği hesaplar (open; plan o an okunan hesap planı) tek
// hesap planı dosyasıyla açılır, sonra listeler yeniden okunarak
// doğrulanır. Dönen hesap sonuçları yalnız open içindir; yeniden okunan
// hesap planı (varsa) sunucuya kanıt olarak gider.
func (r *Runner) openInLuca(ctx context.Context, agent string, t Task, pos, total int, open []OpenAccount, plan PlanRead) (TaskResult, []AccountResult, *PlanRead) {
	var items []PartyItem
	for _, c := range t.Counterparties {
		if c.Status == "" || c.Status == "pending" {
			items = append(items, PartyItem{VKN: c.TaxID, Name: c.Title, Parent: c.MainCode})
		}
	}
	if len(items) == 0 && len(open) == 0 {
		return TaskResult{Outcome: OutcomeDone}, nil, nil
	}
	// untried: hesaplar denenmeden adım durdu.
	untried := func(why string) []AccountResult {
		out := make([]AccountResult, 0, len(open))
		for _, o := range open {
			out = append(out, AccountResult{Code: o.Code, Status: AccountFailed, Message: clip(why, 300)})
		}
		return out
	}
	label := notes.Say("parties_step", "n", pos, "total", total)
	var accounts []Account
	var out []CounterpartyResult
	var create []PlannedParty
	if len(items) > 0 {
		r.progress(ctx, agent, 1, 3, notes.Say("accounts_reading", "label", label))
		var err error
		accounts, err = r.Helper.ReadAccounts(ctx)
		if err != nil {
			res := failure(err, r.Helper)
			return res, untried(res.ErrorMessage), nil
		}
		found, planned, failed := PlanParties(items, withPlanCodes(accounts, plan), nil)
		out = partyResults(found, failed)
		if len(planned) > 0 {
			// Çakışma koruması: yüklemeden hemen önce yeniden okunur.
			accounts, err = r.Helper.ReadAccounts(ctx)
			if err != nil {
				res := failure(err, r.Helper)
				return withParties(res, out), untried(res.ErrorMessage), nil
			}
			found2, planned2, failed2 := PlanParties(plannedItems(planned), withPlanCodes(accounts, plan), nil)
			out = append(out, partyResults(found2, failed2)...)
			create = planned2
		}
	}
	rows := PlanRows(create, accounts, open, plan)
	if len(rows) == 0 {
		return TaskResult{Outcome: OutcomeDone, Counterparties: out}, verifyAccounts(open, plan, nil), nil
	}
	data, err := BuildPlanFile(r.Helper.Map.PlanFile, rows)
	if err != nil {
		msg := notes.Say("accounts_file_failed")
		return withParties(TaskResult{Outcome: OutcomeFailed, ErrorCode: CodeScreen, ErrorMessage: msg}, out), untried(msg), nil
	}
	ext := r.Helper.Map.PlanFile.Extension
	if ext == "" {
		ext = ".csv"
	}
	path, err := r.tempFile("hakan-yeni-cariler"+ext, data)
	if err != nil {
		msg := notes.Say("temp_file_failed")
		return withParties(TaskResult{Outcome: OutcomeFailed, ErrorCode: CodeBrowser, ErrorMessage: msg}, out), untried(msg), nil
	}
	// Dosyada cari dışında hesap da varsa metinler "hesap" der.
	n := len(rows)
	opening, code := notes.Say("parties_opening", "label", label, "count", n), notes.Say("parties_code", "label", label, "count", n)
	upload, verifying := notes.Say("parties_upload", "label", label, "count", n), notes.Say("parties_verifying", "label", label)
	if len(open) > 0 {
		opening, code = notes.Say("plan_opening", "label", label, "count", n), notes.Say("plan_code", "label", label, "count", n)
		upload, verifying = notes.Say("plan_upload", "label", label, "count", n), notes.Say("plan_verifying", "label", label)
	}
	r.progress(ctx, agent, 2, 3, opening)
	res, err := r.Helper.Import(ctx, ImportRequest{
		Screen: ScreenPlan, Path: path, AutoClick: r.consented(),
		Message:        code,
		ConfirmMessage: upload,
		OnArmed: func() error {
			return r.State.Arm(ArmedFile{TaskUUID: t.UUID, At: time.Now().UTC()})
		},
	})
	_ = os.Remove(path)
	if err != nil {
		_ = r.State.Disarm(t.UUID)
		fail := failure(err, r.Helper)
		return withParties(fail, out), untried(fail.ErrorMessage), nil
	}
	// Yüklemeden sonra yeniden okunur ve "açıldı" doğrulanır.
	r.progress(ctx, agent, 3, 3, verifying)
	var after []Account
	var rerr error
	if len(create) > 0 {
		after, rerr = r.Helper.ReadAccounts(ctx)
	}
	var reread *PlanRead
	if rerr == nil && len(open) > 0 {
		var p PlanRead
		if p, rerr = r.Helper.ReadPlan(ctx); rerr == nil {
			reread = &p
		}
	}
	_ = r.State.Disarm(t.UUID)
	if rerr != nil {
		return withParties(TaskResult{Outcome: OutcomeNeedsCheck, ErrorCode: CodeUnread,
			ErrorMessage: notes.Say("parties_unread")}, out), nil, nil
	}
	reasons := map[string]string{}
	for _, e := range res.Errors {
		reasons[e.Ref] = e.Message
	}
	for _, c := range create {
		if a, ok := findAccount(after, c.Item.Parent, c.Item.VKN); ok {
			out = append(out, CounterpartyResult{TaxID: c.Item.VKN, MainCode: c.Item.Parent, Status: PartyCreated, AccountCode: a.Code, Title: clip(a.Name, 250)})
			continue
		}
		msg := reasons[c.Code]
		if msg == "" {
			msg = "Luca'da açılmadı (" + c.Code + ")."
		}
		out = append(out, CounterpartyResult{TaxID: c.Item.VKN, MainCode: c.Item.Parent, Status: PartyFailed, Message: clip(msg, 300)})
	}
	var opened []AccountResult
	if reread != nil {
		opened = verifyAccounts(open, *reread, reasons)
	}
	return TaskResult{Outcome: OutcomeDone, Counterparties: out}, opened, reread
}

// verifyAccounts açılması istenen hesapları okunan hesap planında arar:
// listede olan açılmıştır; olmayan Luca'nın yazdığı nedenle (varsa)
// "açılmadı" döner.
func verifyAccounts(open []OpenAccount, plan PlanRead, reasons map[string]string) []AccountResult {
	out := make([]AccountResult, 0, len(open))
	for _, o := range open {
		if plan.has(o.Code) {
			out = append(out, AccountResult{Code: o.Code, Status: AccountOpened})
			continue
		}
		msg := reasons[o.Code]
		if msg == "" {
			msg = notes.Say("account_not_opened", "code", o.Code)
		}
		out = append(out, AccountResult{Code: o.Code, Status: AccountFailed, Message: clip(msg, 300)})
	}
	return out
}

// pendingParties görevin Luca'da henüz aranmamış / açılmamış carisi var mı.
func pendingParties(t Task) bool {
	for _, c := range t.Counterparties {
		if c.Status == "" || c.Status == "pending" {
			return true
		}
	}
	return false
}

// bulkPartyStep toplu aktarımın ilk adımı: görevin yeni carilerini Luca
// hesap planında arar, olmayanları açar (openInLuca) ve sonucu sunucuya
// bildirir; sunucu bekleyen dosyaları o an kurar, dönen görev dosyalarıyla
// yüklemeye geçer.
//
// Hesap adımı (görev AccountStepPending ise, plan.go): önce Luca'nın hesap
// planı okunup sunucuya gönderilir; sunucunun istediği hesaplar carilerle
// aynı dosyada açılır, plan yeniden okunup sonuçlarla birlikte bildirilir.
// Plan okunamazsa adım eskisi gibi yalnız carilerle sürer.
//
//   - stop: görev burada biter (res son sonuç; boş Outcome sunucunun görevi
//     kendisi bitirdiğini söyler). Hesap planına yazılıp doğrulanamadıysa
//     (needs_check) ya da kullanıcı durdurduysa yükleme yapılmaz.
//   - Adım başarısızsa (ör. ekran okunamadı) aktarım durmaz: faturalar
//     bekler, diğer dosyalar gider.
//   - parties: sunucuya bildirilemeyen sonuç; görev sonucuna eklenir.
//   - retry: dosyalar sunucuda adımı bekliyor ama bildirim ulaşmadı; görev
//     sonraki turda yeniden denenir.
func (r *Runner) bulkPartyStep(ctx context.Context, agent string, t Task, pos, total int) (Task, []CounterpartyResult, TaskResult, bool, bool) {
	accountStep := t.AccountStepPending
	if !pendingParties(t) && !accountStep {
		return t, nil, TaskResult{}, false, false
	}
	post := func(rep PartyStepReport) (Task, error) {
		sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 60*time.Second)
		defer cancel()
		return r.API.PartyStep(sctx, t.UUID, rep)
	}
	var plan PlanRead
	var open []OpenAccount
	if accountStep {
		r.progress(ctx, agent, 1, 3, notes.Say("plan_reading", "label", notes.Say("parties_step", "n", pos, "total", total)))
		if p, err := r.Helper.ReadPlan(ctx); err != nil {
			r.setNote("", notes.Say("plan_read_failed"))
		} else {
			if classes := p.Incomplete(); classes != "" {
				// Sayfalar sonuna kadar gezilemedi: tahmin edilmez.
				r.setNote("", notes.Say("plan_incomplete", "classes", classes))
				r.progress(ctx, agent, 1, 3, notes.Say("plan_incomplete", "classes", classes))
			}
			if asked, err := post(PartyStepReport{AgentUUID: agent, Plan: &p, PlanOnly: true}); err == nil {
				plan = p
				for _, a := range asked.Accounts {
					if a.Status == AccountPending {
						open = append(open, OpenAccount{Code: a.Code, Name: a.Name})
					}
				}
			}
		}
		if r.cancelled(t) || r.userCancelled() {
			return t, nil, TaskResult{}, true, false
		}
	}
	step, accounts, reread := r.openInLuca(ctx, agent, t, pos, total, open, plan)
	if step.Outcome == OutcomeNeedsCheck || r.cancelled(t) || r.userCancelled() {
		return t, nil, step, true, false
	}
	next, err := post(PartyStepReport{AgentUUID: agent, Counterparties: step.Counterparties, Accounts: accounts, Plan: reread})
	if err != nil {
		if accountStep {
			return t, nil, TaskResult{}, false, true
		}
		// Eski sunucu (uç yok) ya da ağ: eldeki dosyalarla sürer.
		return t, step.Counterparties, TaskResult{}, false, false
	}
	switch next.Status {
	case StatusClaimed, StatusWaitingUser, StatusRunning:
	default:
		// Sunucu görevi bitirdi (gidecek belge kalmadı).
		r.record(next, next.Status, next.ErrorCode)
		return next, nil, TaskResult{}, true, false
	}
	return next, nil, TaskResult{}, false, false
}

func plannedItems(p []PlannedParty) []PartyItem {
	out := make([]PartyItem, 0, len(p))
	for _, c := range p {
		out = append(out, c.Item)
	}
	return out
}

func partyResults(found, failed []PartyResult) []CounterpartyResult {
	var out []CounterpartyResult
	for _, list := range [][]PartyResult{found, failed} {
		for _, c := range list {
			out = append(out, CounterpartyResult{TaxID: c.VKN, MainCode: c.Parent, Status: c.Status, AccountCode: c.Code, Title: clip(c.Name, 250), Message: c.Reason})
		}
	}
	return out
}

func withParties(res TaskResult, c []CounterpartyResult) TaskResult {
	res.Counterparties = c
	return res
}

// consented ofis izni var mı (son okunan ayar).
func (r *Runner) consented() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.office.Known && r.office.Consent != nil
}
