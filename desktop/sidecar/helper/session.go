package helper

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/notes"
	"github.com/chromedp/cdproto/browser"
	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/cdproto/storage"
	"github.com/chromedp/cdproto/target"
	"github.com/chromedp/chromedp"
)

// Options yardımcı tarayıcının ayarları.
type Options struct {
	// ProfileDir HAKAN profil klasörü (<uygulama veri dizini>/helper-profile).
	ProfileDir string
	// ExecPath boşsa FindBrowser.
	ExecPath string
	// Headless (tercihten bağımsız hep gizli) ve NoSandbox yalnızca testlerde.
	Headless  bool
	NoSandbox bool
	// Window pencerenin yeri (gösteride uygulamanın yanında); nil: varsayılan.
	Window *Rect
	// ActionGap iki eylem arası en az bekleme (§5.7: 1–2 sn).
	ActionGap time.Duration
	// ReadyTimeout bir ekranın yüklenmesi için üst süre.
	ReadyTimeout time.Duration
	// LoginTimeout kullanıcının Luca'ya girişi için üst süre.
	LoginTimeout time.Duration
	// UserTimeout kullanıcının kodu girip "Yükle"ye basması için üst süre.
	UserTimeout time.Duration
	// MaxUploadsPerHour saatte en çok yükleme (§5.7, varsayılan 60).
	MaxUploadsPerHour int
	// PollEvery ekran yoklama aralığı.
	PollEvery time.Duration
}

// Rect ekrandaki bir yer (mantıksal nokta).
type Rect struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

func (o Options) withDefaults() Options {
	if o.ActionGap < 0 {
		o.ActionGap = 0
	}
	if o.ReadyTimeout == 0 {
		o.ReadyTimeout = 30 * time.Second
	}
	if o.LoginTimeout == 0 {
		o.LoginTimeout = 15 * time.Minute
	}
	if o.UserTimeout == 0 {
		o.UserTimeout = 15 * time.Minute
	}
	if o.MaxUploadsPerHour == 0 {
		o.MaxUploadsPerHour = 60
	}
	if o.PollEvery == 0 {
		o.PollEvery = 500 * time.Millisecond
	}
	return o
}

// Event yardımcının arayüze bildirdiği durum değişikliği.
type Event struct {
	// Kind: waiting_user | running | closed
	Kind string `json:"kind"`
	// Reason: login | login_code | upload_code | upload_confirm (waiting_user için)
	Reason  string `json:"reason,omitempty"`
	Message string `json:"message"`
}

var (
	// ErrNotOpen yardımcı tarayıcı açık değil.
	ErrNotOpen = errors.New("yardımcı tarayıcı açık değil")
	// ErrOutsideHost tarayıcı alan listesi dışındaki bir adrese gitti (§5.5).
	ErrOutsideHost = errors.New("tarayıcı izin verilen alan adlarının dışına çıktı; yardımcı durdu")
	// ErrLoginTimeout kullanıcı süre içinde giriş yapmadı.
	ErrLoginTimeout = errors.New("luca girişi süre içinde yapılmadı")
	// ErrCompanyMismatch ekrandaki firma görevdeki mükellef değil (§2.3 adım 4).
	ErrCompanyMismatch = errors.New("luca'da seçili firma mükellefin VKN'siyle tutmuyor; hiçbir şey yüklenmedi")
	// ErrCompanyNotFound firma listesinde mükellefin VKN'si yok.
	ErrCompanyNotFound = errors.New("luca firma listesinde mükellefin VKN'si bulunamadı")
	// ErrPeriodNotFound Luca dönem listesinde görevin yılı yok.
	ErrPeriodNotFound = errors.New("luca dönem listesinde görevin yılı bulunamadı; hiçbir şey yüklenmedi")
	// ErrThrottled Luca üst üste "çok istek / hata" sayfası gösterdi.
	ErrThrottled = errors.New("luca üst üste hata sayfası gösterdi; görev durduruldu")
	// ErrRateLimit saatlik yükleme sınırı doldu.
	ErrRateLimit = errors.New("saatlik yükleme sınırı doldu")
	// ErrNotUploaded kullanıcı "Yükle"ye basmadan pencere kapandı ya da süre
	// doldu: dosya Luca'ya gitmedi.
	ErrNotUploaded = errors.New("dosya yüklenmedi: doğrulama kodu girilip Yükle'ye basılmadı")
	// ErrProfileLocked eski yardımcı penceresi açık kaldı; yeni pencere açılamadı.
	ErrProfileLocked = errors.New("yardımcı Edge penceresi açık kalmış; kapatıp yeniden deneyin")
	// ErrBusy yardımcı başka bir iş yapıyor.
	ErrBusy = errors.New("yardımcı şu an başka bir iş yapıyor")
)

// exposeName sayfada "Yükle"ye basıldığını Go'ya bildiren işlevin adı.
// Argüman exposePost ise basılan düğme "Fiş Kes"tir.
const exposeName = "hakanUpload"

// exposePost "Fiş Kes" düğmesinin bildirimi (exposeName'e argüman).
const exposePost = "post"

// Helper yardımcı tarayıcıyı yönetir. Aynı anda tek iş, tek sekme (§5.7).
// Map sunucudan yeni harita gelince değişir (mapupdate.go): görev
// dışındaki okumalar CurrentMap ile yapılır.
type Helper struct {
	Map    *Map
	Opts   Options
	Notify func(Event)

	// pin görev süresince haritayı sabitler; mapMu Map alanını korur.
	pin     sync.RWMutex
	mapMu   sync.RWMutex
	mapInfo *MapInfo

	life sync.Mutex // Open / Close sırası
	ops  sync.Mutex // sayfa işleri sırası
	work sync.Mutex // bir görev ya da ara katman işlemi boyunca (Hold)

	mu          sync.Mutex // aşağıdaki alanlar; komut çalışırken tutulmaz
	tab         context.Context
	tabCancel   context.CancelFunc
	allocCancel context.CancelFunc
	browserPath string
	waiting     string
	signedIn    bool // Luca oturumu en son açık görüldü
	serverOut   bool // Luca'nın sunucusu oturumu tanımadı (keepalive.go)
	signedAt    time.Time
	signingIn   bool // kayıtlı hesapla giriliyor
	// enteringUntil kod kabul edildi, Luca açılıyor (entering.go).
	enteringUntil time.Time
	// Gizli çalışma (hidden.go): hidden tercih, window bu kez görünsün, uncover
	// pencere gizliyken onu gösteren işlev, pageBorn son yeni sayfa.
	hidden, window bool
	uncover        func(show bool)
	viewMu         sync.Mutex // gizle/göster sırayla; mu'dan önce alınır
	pageBorn       time.Time
	lastAction     time.Time
	uploads        []time.Time
	// companyNames Luca firma listesinde son okunan adlar (VKN'siz; header.go).
	companyNames []string
	// companyIDs seçeneğin yazısında VKN/TCKN görünen firmalar (Luca'dan
	// kurulum; header.go companyEntries).
	companyIDs []LucaCompany
	// Kayıtlı Luca girişi (login.go): yalnızca bellekte.
	creds         *Credentials
	credsRejected bool
	// credsHold kayıtlı bilgiyle girişin sonucu okunamadı (Luca yanıt
	// vermedi; denetim O7): hesap kilitlenmesin diye Luca oturumu açık
	// görülene kadar otomatik giriş yeniden denenmez.
	credsHold bool
	// OnCredsRejected Luca kayıtlı bilgiyi reddetti: kabuk işareti şifre
	// kasasında saklar; uygulama yeniden açılınca da denenmez (denetim O7).
	OnCredsRejected func()

	// Sayfa hedefleri (pages.go): Luca paketi yeni pencerede açılır.
	// mainID ilk sekme; page / pageID görevlerin çalıştığı başka bir pencere
	// (nil ise ilk sekme). pmu pages / pageSeq içindir (olay döngüsünden).
	mainID     target.ID
	page       context.Context
	pageID     target.ID
	pageCancel context.CancelFunc
	pmu        sync.Mutex
	pages      map[target.ID]*pageInfo
	pageSeq    uint64

	// Ekran tanıtma (pagewatch.go): açık sayfaların görünürlüğü, odağı ve
	// içerik değişimi izlenir; "Bu ekranı kaydet" o an görünen sayfayı okur.
	probeMu   sync.Mutex
	wmu       sync.Mutex
	probes    map[target.ID]*pageProbe
	watchStop context.CancelFunc
	// discLoginCancel keşifteki kayıtlı giriş denemesini durdurur: ekran
	// kaydı bu denemeyi beklemez (ops kilidini bırakır).
	discLoginCancel context.CancelFunc

	gmu       sync.Mutex // koruyucu (olay döngüsünden çağrılır)
	violation string
	opCancel  context.CancelFunc
	armed     bool
	clicked   bool
	// Fiş Kes (Yükle'den sonraki pencere) için ayrı işaret.
	postArmed   bool
	postClicked bool

	// Haritadaki seçici → alan adı (show.go).
	fieldMu  sync.Mutex
	fieldMap *Map
	fields   map[string]string
	// sameSel aynı seçiciyi kullanan bütün alanlar (adım adı için).
	sameSel map[string][]string

	// Firms öğrenilen Luca firma numaraları (firmnumber.go); nil olabilir.
	Firms FirmNumbers

	// Adım motoru (steps.go). OnStep her adım olayında çağrılır; hızlı döner.
	OnStep      func(StepEvent)
	smu         sync.Mutex
	stepSeq     int
	stepLog     []StepEvent
	stepsPaused bool
	stepOnce    bool
	show        *Show
	dialogOpen  bool
	dialogText  string
	dialogKind  page.DialogType
	// dialogSeen bu aktarımdaki uyarı kutularının ham yazısı (dialogsSeen).
	dialogSeen []string
}

// New yardımcıyı kurar (tarayıcıyı açmaz).
func New(m *Map, opts Options, notify func(Event)) *Helper {
	if notify == nil {
		notify = func(Event) {}
	}
	return &Helper{Map: m, Opts: opts.withDefaults(), Notify: notify}
}

// State arayüz için özet.
type State struct {
	Open    bool   `json:"open"`
	Browser string `json:"browser,omitempty"`
	Waiting string `json:"waiting,omitempty"`
	// SignedIn bu pencerede Luca oturumu en son açık görüldü.
	SignedIn bool `json:"signed_in,omitempty"`
	// SigningIn kayıtlı hesapla giriş sürüyor.
	SigningIn bool `json:"signing_in,omitempty"`
	// Hidden Luca pencere açmadan çalışıyor.
	Hidden bool `json:"hidden,omitempty"`
}

// State açık mı, hangi tarayıcı, ne bekleniyor.
func (h *Helper) State() State {
	h.mu.Lock()
	defer h.mu.Unlock()
	s := State{Open: h.tab != nil, Waiting: h.waiting, SignedIn: h.tab != nil && h.signedIn, SigningIn: h.signingIn || h.enteringLocked(), Hidden: h.tab != nil && h.uncover != nil}
	if h.browserPath != "" {
		s.Browser = BrowserName(h.browserPath)
	}
	return s
}

// Open tarayıcıyı HAKAN profiliyle görünür pencerede açar ve Luca giriş
// sayfasına gider. Pencere açıksa ama tarayıcı ölmüş / yanıt vermiyorsa eski
// durum temizlenip yeni pencere açılır. Pencere canlıysa ve iş yoksa: izinli
// bir sayfa kalmamışsa ya da oturum düşmüşse başlangıç adresine gidilir;
// pencere öne getirilir (keşif ve görev başlarken). Görev ops kilidini
// tutuyorsa sayfaya dokunulmaz.
func (h *Helper) Open() error {
	return h.open(true)
}

// OpenBackground görev başında Open gibi pencereyi açar ya da canlılığını
// yoklar ama öne getirmez (arka planda aktarım, window.go). Yeni açılan
// pencere işletim sisteminde zaten görünür; Luca oturumu açılınca küçültülür.
func (h *Helper) OpenBackground() error {
	return h.open(false)
}

func (h *Helper) open(front bool) error {
	front = front && !h.wantHidden()
	if _, err := h.ensureOpen(); err != nil {
		return err
	}
	if !h.ops.TryLock() {
		return nil
	}
	defer h.ops.Unlock()
	if err := h.refreshWindow(context.Background(), false, front); err != nil {
		slog.Debug("yardımcı pencere öne getirilemedi", "err", err)
	}
	if front {
		h.showWindow()
	}
	return nil
}

// Reopen "Luca penceresini yeniden aç": canlı pencerede Luca başlangıç
// adresine gider ve öne getirir; tarayıcı ölüyse yeniden başlatır. Bir iş
// sayfayı kullanıyorsa ErrBusy (görev bozulmaz).
func (h *Helper) Reopen(ctx context.Context) error {
	if !h.ops.TryLock() {
		return ErrBusy
	}
	defer h.ops.Unlock()
	fresh, err := h.ensureOpen()
	if err != nil {
		return err
	}
	front := !h.wantHidden()
	if err := h.refreshWindow(ctx, !fresh, front); err != nil {
		return err
	}
	if front {
		h.showWindow()
	}
	return nil
}

// aliveTimeout canlılık yoklamasının üst süresi.
var aliveTimeout = 3 * time.Second

// tabAlive tarayıcı hâlâ yanıt veriyor mu: sekme bağlamı bitmemiş ve
// tarayıcıya yapılan CDP çağrısı süresi içinde dönüyor (testte değişir).
var tabAlive = func(tab context.Context) bool {
	if tab == nil || tab.Err() != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(tab, aliveTimeout)
	defer cancel()
	_, err := chromedp.CallBrowser(ctx, browser.GetVersion, cdp.Empty{})
	return err == nil
}

// ensureOpen pencere yoksa ya da tarayıcı ölüyse açar; yeni açtıysa true.
func (h *Helper) ensureOpen() (bool, error) {
	h.life.Lock()
	defer h.life.Unlock()
	h.mu.Lock()
	tab := h.tab
	h.mu.Unlock()
	if tab != nil {
		if tabAlive(tab) {
			return false, nil
		}
		// Tarayıcı kapanmış ya da yanıt vermiyor: eski sekme, sayfa ve
		// iptal işlevleri bırakılır, yeni pencere açılır.
		slog.Warn("yardımcı tarayıcı yanıt vermiyor; yeniden açılıyor")
		h.closeTab(tab)
	}
	return true, h.launch()
}

// refreshWindow ops kilidi tutulurken: izinli sayfa yoksa, oturum düşmüşse
// ya da force ise başlangıç adresine gider; front ise pencereyi öne getirir.
func (h *Helper) refreshWindow(parent context.Context, force, front bool) error {
	// Pencere Luca dışına gezinmişse (koruyucu kaydı): iş yokken Luca'ya
	// geri dönülür; kayıt silinir (görev başında da silinir).
	if h.guardErr() != nil {
		h.ResetGuard()
		force = true
	}
	parent, cancel := context.WithTimeout(parent, 2*h.Opts.ReadyTimeout)
	defer cancel()
	return h.runOp(parent, func(ctx context.Context) error {
		m := h.CurrentMap()
		// Açık oturum ya da ortak giriş sayfası bırakılıp girişe dönülmez.
		if force {
			for _, sel := range []string{m.Session.LoggedIn, m.Session.portal()} {
				if ok, err := exists(ctx, sel); err == nil && ok && !h.expired(ctx) {
					force = false
				}
			}
		}
		start, err := m.Resolve(m.StartURL)
		if err != nil {
			return err
		}
		loc, _ := chromedp.Run(ctx, chromedp.Location())
		if force || h.needsStart(ctx, loc, start) {
			nctx, cancel := context.WithTimeout(ctx, h.Opts.ReadyTimeout)
			err := chromedp.Do(nctx, chromedp.Navigate(start))
			cancel()
			h.mu.Lock()
			h.serverOut = false
			h.mu.Unlock()
			if err != nil && !errors.Is(err, context.DeadlineExceeded) {
				return fmt.Errorf("luca giriş sayfası açılamadı: %w", err)
			}
		}
		if !front {
			return nil
		}
		_, err = chromedp.Call(ctx, page.BringToFront, cdp.Empty{})
		return err
	})
}

// needsStart canlı pencerede başlangıç adresine gitmek gerekir mi: izinli
// (Luca) bir sayfa yok ya da oturum düşmüş (oturum işareti yok, giriş formu
// var, Luca paketinde oturum zaman aşımı). Zaten başlangıç adresindeyse
// gidilmez (kullanıcının yazdığı silinmez).
func (h *Helper) needsStart(ctx context.Context, loc, start string) bool {
	if loc == start {
		return false
	}
	m := h.CurrentMap()
	// Çalışılan sayfa (workPage: izinli en yeni sayfa, yoksa ilk sekme)
	// izinli bir adreste değilse açık Luca sekmesi yoktur.
	if !webPage(loc) || !urlAllowed(m.AllowedHosts, loc) {
		return true
	}
	// Giriş sitesindeyse (başlangıç adresinin alan adı) kullanıcı zaten
	// giriş sayfasında: yazdığı silinmesin diye gidilmez.
	if m.Session.LoggedIn == "" || m.Session.LoginForm == "" || hostOf(loc) == hostOf(start) {
		return false
	}
	if in, err := h.loggedIn(ctx); err != nil || in {
		return false
	}
	if h.expired(ctx) {
		return true
	}
	form, err := exists(ctx, m.Session.LoginForm)
	return err == nil && form
}

// launch tarayıcıyı başlatır (life kilidi tutulurken).
func (h *Helper) launch() error {
	path := h.Opts.ExecPath
	if path == "" {
		p, err := FindBrowser()
		if err != nil {
			return err
		}
		path = p
	}
	if h.Opts.ProfileDir == "" {
		return errors.New("yardımcı profil klasörü verilmedi")
	}
	if err := PrepareProfile(h.Opts.ProfileDir); err != nil {
		return fmt.Errorf("yardımcı profili hazırlanamadı: %w", err)
	}
	// Kendi seçenek listemiz: chromedp'nin varsayılanlarındaki
	// password-store=basic / use-mock-keychain çerezlerin OS anahtarlığıyla
	// şifrelenmesini kapatır; burada yok. Bağlantı pipe ile kurulur
	// (--remote-debugging-pipe, §5.6), ağ portu açılmaz.
	opts := []chromedp.ExecAllocatorOption{
		chromedp.ExecPath(path),
		chromedp.UserDataDir(h.Opts.ProfileDir),
		chromedp.NoFirstRun,
		chromedp.NoDefaultBrowserCheck,
		chromedp.Flag("disable-sync", true),
		chromedp.Flag("disable-default-apps", true),
		chromedp.Flag("disable-extensions", true),
		chromedp.Flag("disable-features", "Translate,PasswordLeakDetection,AutofillServerCommunication"),
	}
	if h.Opts.Headless {
		opts = append(opts, chromedp.Headless, chromedp.WindowSize(1440, 900))
	} else {
		if w := h.Opts.Window; w != nil && w.Width > 0 && w.Height > 0 {
			opts = append(opts, chromedp.WindowSize(w.Width, w.Height), chromedp.Flag("window-position", fmt.Sprintf("%d,%d", w.X, w.Y)))
		} else {
			opts = append(opts, chromedp.WindowSize(1280, 900))
		}
		opts = append(opts, backgroundFlags...)
	}
	if h.Opts.NoSandbox {
		opts = append(opts, chromedp.NoSandbox)
	}
	allocCtx, allocCancel := chromedp.NewExecAllocator(context.Background(), opts...)
	tab, tabCancel := chromedp.NewContext(allocCtx)
	fail := func(err error) error {
		tabCancel()
		allocCancel()
		if profileLocked(h.Opts.ProfileDir) {
			// Eski yardımcı penceresi profili tutuyor: ikinci örnek hemen çıkar.
			slog.Warn("yardımcı profil kilitli", "err", err)
			return ErrProfileLocked
		}
		return fmt.Errorf("yardımcı tarayıcı açılamadı: %w", err)
	}
	if err := chromedp.Do(tab); err != nil {
		return fail(err)
	}
	if err := chromedp.Listen(tab, h.onEvent); err != nil {
		return fail(err)
	}
	if err := chromedp.Do(tab, chromedp.ExposeFunc(exposeName, h.exposed)); err != nil {
		return fail(err)
	}
	// Yeni pencereler (Luca paketi SSO portalından yeni pencerede açılır).
	h.resetPages()
	if err := chromedp.ListenBrowser(tab, h.onBrowserEvent); err != nil {
		return fail(err)
	}
	var mainID target.ID
	if c := chromedp.FromContext(tab); c != nil && c.Target != nil {
		mainID = c.Target.TargetID
	}
	detached, err := chromedp.Detached(tab)
	if err != nil {
		return fail(err)
	}
	h.mu.Lock()
	h.tab, h.tabCancel, h.allocCancel, h.browserPath = tab, tabCancel, allocCancel, path
	h.mainID, h.page, h.pageID, h.pageCancel = mainID, nil, "", nil
	h.pageBorn = time.Now()
	h.mu.Unlock()
	if h.wantHidden() {
		h.conceal()
	}
	go h.keepAlive(tab)
	go func() {
		// Kullanıcı pencereyi kapattı ya da tarayıcı çöktü.
		select {
		case <-detached:
			// Denetim O4: yalnızca ilk sekme (ör. SSO portalı) kapandı, Luca
			// paketinin penceresi açık: tarayıcı kapatılmaz, görevler o
			// pencerede sürer. İzinli sayfa kalmayınca kapanır.
			if h.mainClosedKeepOthers(tab) {
				h.waitWorkPagesGone(tab)
			}
		case <-tab.Done():
		}
		if h.closeTab(tab) {
			h.Notify(Event{Kind: "closed", Message: notes.Say("window_closed")})
		}
	}()
	m := h.CurrentMap()
	start, err := m.Resolve(m.StartURL)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(tab, h.Opts.ReadyTimeout)
	defer cancel()
	if err := chromedp.Do(ctx, chromedp.Navigate(start)); err != nil && !errors.Is(err, context.DeadlineExceeded) {
		return fmt.Errorf("luca giriş sayfası açılamadı: %w", err)
	}
	return nil
}

// profileLocked yardımcı profilini başka bir tarayıcı örneği tutuyor mu
// (Chrome / Edge: SingletonLock, Windows'ta lockfile).
func profileLocked(dir string) bool {
	if dir == "" {
		return false
	}
	for _, name := range []string{"SingletonLock", "lockfile"} {
		if _, err := os.Lstat(filepath.Join(dir, name)); err == nil {
			return true
		}
	}
	return false
}

// Close tarayıcıyı kapatır. Profil (Luca oturum çerezi dahil) kalır.
func (h *Helper) Close() {
	h.life.Lock()
	defer h.life.Unlock()
	h.mu.Lock()
	tab := h.tab
	h.mu.Unlock()
	if tab != nil {
		h.closeTab(tab)
	}
}

// closeTab yalnızca hâlâ açık olan aynı sekmeyi kapatır; kapattıysa true.
func (h *Helper) closeTab(tab context.Context) bool {
	h.mu.Lock()
	if h.tab != tab {
		h.mu.Unlock()
		return false
	}
	tabCancel, allocCancel, pageCancel := h.tabCancel, h.allocCancel, h.pageCancel
	h.tab, h.tabCancel, h.allocCancel, h.waiting, h.signedIn = nil, nil, nil, "", false
	uncover := h.uncover
	h.window, h.uncover, h.enteringUntil = false, nil, time.Time{}
	h.page, h.pageID, h.pageCancel, h.mainID = nil, "", nil, ""
	h.mu.Unlock()
	h.resetPages()
	if pageCancel != nil {
		pageCancel()
	}
	h.gmu.Lock()
	if h.opCancel != nil {
		h.opCancel()
	}
	h.gmu.Unlock()
	if uncover != nil {
		uncover(false)
	}
	tabCancel()
	allocCancel()
	return true
}

// exposed sayfadaki "Yükle" / "Fiş Kes" basışının bildirimi (exposeName).
func (h *Helper) exposed(_ context.Context, args []any) (chromedp.Void, error) {
	if len(args) > 0 && args[0] == exposePost {
		h.markPost()
		return chromedp.Void{}, nil
	}
	h.markClicked()
	return chromedp.Void{}, nil
}

// onEvent sekmenin olay döngüsünde çalışır: hızlı döner, komut çalıştırmaz.
func (h *Helper) onEvent(ev any) {
	if h.onDialog(ev) {
		return
	}
	e, ok := ev.(*page.EventFrameNavigated)
	if !ok || e.Frame == nil || e.Frame.ParentID != "" {
		return
	}
	if urlAllowed(h.CurrentMap().AllowedHosts, e.Frame.URL) {
		return
	}
	host := e.Frame.URL
	if u, err := url.Parse(e.Frame.URL); err == nil && u.Host != "" {
		host = u.Hostname()
	}
	h.gmu.Lock()
	h.violation = host
	cancel := h.opCancel
	h.gmu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// ResetGuard yeni görevin başında önceki alan dışı gezinme kaydını siler.
func (h *Helper) ResetGuard() {
	h.gmu.Lock()
	h.violation = ""
	h.gmu.Unlock()
}

func (h *Helper) guardErr() error {
	h.gmu.Lock()
	defer h.gmu.Unlock()
	if h.violation != "" {
		return fmt.Errorf("%w (%s)", ErrOutsideHost, h.violation)
	}
	return nil
}

func (h *Helper) markClicked() {
	h.gmu.Lock()
	if h.armed {
		h.clicked = true
	}
	h.gmu.Unlock()
}

func (h *Helper) arm(on bool) {
	h.gmu.Lock()
	h.armed, h.clicked = on, false
	h.gmu.Unlock()
}

func (h *Helper) wasClicked() bool {
	h.gmu.Lock()
	defer h.gmu.Unlock()
	return h.clicked
}

func (h *Helper) markPost() {
	h.gmu.Lock()
	if h.postArmed {
		h.postClicked = true
	}
	h.gmu.Unlock()
}

func (h *Helper) armPost(on bool) {
	h.gmu.Lock()
	h.postArmed, h.postClicked = on, false
	h.gmu.Unlock()
}

func (h *Helper) wasPostClicked() bool {
	h.gmu.Lock()
	defer h.gmu.Unlock()
	return h.postClicked
}

// op bir sayfa işi için bağlam: sekmeye bağlı, çağıranın bağlamı bitince ya
// da alan dışı gezinmede iptal olur.
func (h *Helper) op(parent context.Context) (context.Context, func(), error) {
	// Luca paketi yeni pencerede açıldıysa iş o pencerede yapılır.
	tab := h.workPage()
	if tab == nil {
		return nil, nil, ErrNotOpen
	}
	if err := h.guardErr(); err != nil {
		return nil, nil, err
	}
	ctx, cancel := context.WithCancel(tab)
	stop := context.AfterFunc(parent, cancel)
	h.gmu.Lock()
	h.opCancel = cancel
	h.gmu.Unlock()
	return ctx, func() {
		stop()
		cancel()
		h.gmu.Lock()
		h.opCancel = nil
		h.gmu.Unlock()
	}, nil
}

// withOp sayfa işlerini sıraya koyar.
func (h *Helper) withOp(parent context.Context, fn func(ctx context.Context) error) error {
	h.ops.Lock()
	defer h.ops.Unlock()
	return h.runOp(parent, fn)
}

// runOp ops kilidi tutulurken çalışır.
func (h *Helper) runOp(parent context.Context, fn func(ctx context.Context) error) error {
	ctx, done, err := h.op(parent)
	if err != nil {
		return err
	}
	defer done()
	err = fn(ctx)
	if gerr := h.guardErr(); gerr != nil {
		return gerr
	}
	return err
}

// captureWait "Bu ekranı kaydet"in, keşifteki kayıtlı giriş denemesi
// durdurulduktan sonra ops kilidini bekleme üst süresi.
var captureWait = 3 * time.Second

// yieldOp ekran kaydı için: keşifteki kayıtlı giriş denemesi (DiscoveryLogin)
// kilidi tutuyorsa durdurulur ve kilit kısa süre beklenir. Gerçek bir görev
// kilidi tutuyorsa ErrBusy (görev iptal edilmez).
func (h *Helper) yieldOp(parent context.Context, fn func(ctx context.Context) error) error {
	h.stopDiscoveryLogin()
	deadline := time.Now().Add(captureWait)
	for !h.ops.TryLock() {
		if time.Now().After(deadline) {
			return ErrBusy
		}
		if err := sleep(parent, 50*time.Millisecond); err != nil {
			return err
		}
	}
	defer h.ops.Unlock()
	return h.runOp(parent, fn)
}

// stopDiscoveryLogin keşifteki kayıtlı giriş denemesini (varsa) durdurur.
func (h *Helper) stopDiscoveryLogin() {
	h.mu.Lock()
	cancel := h.discLoginCancel
	h.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// tryOp meşgulse beklemez (arayüzden gelen denetimler için).
func (h *Helper) tryOp(parent context.Context, fn func(ctx context.Context) error) error {
	if !h.ops.TryLock() {
		return ErrBusy
	}
	defer h.ops.Unlock()
	return h.runOp(parent, fn)
}

func (h *Helper) setWaiting(reason, msg string) {
	h.mu.Lock()
	changed := h.waiting != reason
	h.waiting = reason
	if strings.HasPrefix(reason, "login") {
		h.signedIn = false
	}
	h.mu.Unlock()
	if changed && reason != "" {
		h.Notify(Event{Kind: "waiting_user", Reason: reason, Message: msg})
		// Müşaviri gerektiren adım: pencere öne gelir. Giriş kodu HAKAN'da yazılır,
		// gizli pencere gizli kalır.
		if (reason != "login_code" && reason != "login_otp") || !h.concealed() {
			go h.showFor(reason)
		}
	}
	if changed && reason == "" {
		h.Notify(Event{Kind: "running", Message: msg})
		go h.settleWindow()
	}
}

// pace iki eylem arasında en az ActionGap bekler (§5.7).
func (h *Helper) pace(ctx context.Context) error {
	h.mu.Lock()
	wait := time.Until(h.lastAction.Add(h.Opts.ActionGap))
	h.mu.Unlock()
	if wait > 0 {
		if err := sleep(ctx, wait); err != nil {
			return err
		}
	}
	h.mu.Lock()
	h.lastAction = time.Now()
	h.mu.Unlock()
	return nil
}

func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// --- Sayfa yardımcıları (seçiciler JSON ile kaçışlanır) ---------------------

func js(v string) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func exists(ctx context.Context, sel string) (bool, error) {
	if sel == "" {
		return false, nil
	}
	return chromedp.Run(ctx, chromedp.Evaluate[bool](`!!`+jsEl(sel)))
}

func textOf(ctx context.Context, sel string) (*string, error) {
	return chromedp.Run(ctx, chromedp.Evaluate[*string](`(function(){var e=`+jsEl(sel)+
		`;if(!e)return null;if(e.tagName==="SELECT"){var o=e.options[e.selectedIndex];return o?(o.text||"").trim():""}return (e.innerText||e.textContent||"").trim()})()`))
}

// waitFor seçici görünene kadar yoklar; süre dolarsa ErrScreenChanged.
func (h *Helper) waitFor(ctx context.Context, sel string) error {
	deadline := time.Now().Add(h.Opts.ReadyTimeout)
	for {
		ok, err := exists(ctx, sel)
		if err == nil && ok {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("%w (%s)", ErrScreenChanged, sel)
		}
		if err := sleep(ctx, h.Opts.PollEvery); err != nil {
			return err
		}
	}
}

// visit adrese gider, Luca'nın hata sayfasında üstel bekler (en çok üç kez)
// ve hazır işaretini bekler.
func (h *Helper) visit(ctx context.Context, path, ready string) error {
	target, err := h.CurrentMap().Resolve(path)
	if err != nil {
		return err
	}
	for attempt := 0; ; attempt++ {
		if err := h.pace(ctx); err != nil {
			return err
		}
		nctx, cancel := context.WithTimeout(ctx, h.Opts.ReadyTimeout)
		err := chromedp.Do(nctx, chromedp.Navigate(target))
		cancel()
		if gerr := h.guardErr(); gerr != nil {
			return gerr
		}
		if err != nil && ctx.Err() != nil {
			return ctx.Err()
		}
		if throttled, _ := exists(ctx, h.CurrentMap().Session.Throttled); throttled {
			if attempt >= 2 {
				return ErrThrottled
			}
			if err := sleep(ctx, time.Duration(10<<attempt)*time.Second); err != nil {
				return err
			}
			continue
		}
		if ready == "" {
			return err
		}
		if err := h.waitFor(ctx, ready); err != nil {
			return err
		}
		return h.see(ctx, ready)
	}
}

// --- Oturum ----------------------------------------------------------------

// SessionOpen Luca'da oturum açık mı ("oturum açık" işaretine bakar).
func (h *Helper) SessionOpen(ctx context.Context) (bool, error) {
	var ok bool
	err := h.tryOp(ctx, func(ctx context.Context) error {
		var err error
		ok, err = h.loggedIn(ctx)
		return err
	})
	return ok, err
}

// EnsureSession oturum yoksa girişi bekler. Kayıtlı giriş varsa ve ekran
// haritasında giriş formu tanımlıysa yardımcı formu kendisi doldurup girer
// (oturum düşünce de); CAPTCHA / güvenlik kodu çıkarsa kodu kullanıcı yazar.
// Kayıtlı giriş yoksa ("her seferinde kendim gireyim") forma dokunmaz,
// yalnızca "oturum açık" işaretinin gelmesini yoklar.
func (h *Helper) EnsureSession(ctx context.Context) error {
	return h.enterSession(ctx, &entry{wait: true})
}

// entry bir giriş denemesinin hâli: Luca yeni pencerede açılınca deneme o
// pencerede sürer, parola ikinci kez yazılmaz.
type entry struct {
	// wait kullanıcının işi (parola, kod) beklenir; değilse pencere ona bırakılır.
	wait      bool
	tried     bool
	otpAsked  bool
	portals   int
	portalAt  time.Time
	reason    string
	msg       string
	startedAt time.Time
}

// errPageMoved Luca başka pencerede açıldı: iş o pencerede sürer.
var errPageMoved = fmt.Errorf("%w: Luca yeni pencerede açıldı", ErrScreenChanged)

// portalLimit ortak giriş sayfasındaki Luca düğmesine en çok basış.
const portalLimit = 3

func (h *Helper) enterSession(ctx context.Context, e *entry) error {
	for range 8 {
		err := h.withOp(ctx, func(ctx context.Context) error { return h.session(ctx, e) })
		if !errors.Is(err, errPageMoved) {
			return err
		}
	}
	return errPageMoved
}

// ensureSession EnsureSession'ın gövdesi; ops kilidi tutulurken çağrılır
// (ekran açarken oturum düşerse openScreen de bunu kullanır).
func (h *Helper) ensureSession(ctx context.Context) error {
	return h.session(ctx, &entry{wait: true})
}

// session oturum açılana kadar: kayıtlı girişi bir kez dener, ortak giriş
// sayfasından Luca'ya geçer, kod ya da elle giriş gerekirse kullanıcıyı bekler.
func (h *Helper) session(ctx context.Context, e *entry) error {
	loc, _ := chromedp.Run(ctx, chromedp.Location())
	if u, err := url.Parse(loc); err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		if err := h.goStart(ctx); err != nil {
			return err
		}
	}
	if e.startedAt.IsZero() {
		e.startedAt, e.reason, e.msg = time.Now(), "login", msgLoginManual
	}
	for {
		if err := h.guardErr(); err != nil {
			return err
		}
		ok, err := h.loggedIn(ctx)
		if err == nil && ok {
			h.sessionSeen()
			h.dismissPopups(ctx)
			return h.see(ctx, h.CurrentMap().Session.LoggedIn)
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if h.pageMoved() {
			return errPageMoved
		}
		if err == nil && h.expired(ctx) {
			if err := h.goStart(ctx); err != nil {
				return err
			}
			continue
		}
		if h.enterPortal(ctx, e) {
			continue
		}
		// Form geç gelebilir (yönlendirme): görünene kadar denenmiş sayılmaz.
		if !e.tried {
			var in bool
			var why, text string
			if e.tried, in, why, text = h.trySaved(ctx); in {
				continue
			}
			if why != "" {
				e.reason, e.msg = why, text
			}
			if e.tried {
				if !e.wait && e.reason != "" && why != "" {
					h.setWaiting(e.reason, e.msg)
					return nil
				}
				continue
			}
		}
		switch {
		case time.Since(e.portalAt) < h.Opts.ReadyTimeout, h.entering():
			// Luca açılıyor: kullanıcıdan bir şey istenmez.
		case !e.wait && !e.tried && time.Since(e.startedAt) < h.Opts.ReadyTimeout:
			// Giriş sayfası daha gelmedi.
		case h.otpShown(ctx, !e.otpAsked):
			// Kayıtlı giriş olsun olmasın: Authenticator kodunu kullanıcı
			// yazar; HAKAN kodu okumaz. Alana yalnızca ilk görüldüğünde
			// odaklanılır.
			e.otpAsked = true
			h.setWaiting("login_otp", msgLoginOTP)
		default:
			h.setWaiting(e.reason, e.msg)
			if !e.wait {
				return ErrLoginTimeout
			}
		}
		if time.Since(e.startedAt) > h.Opts.LoginTimeout {
			h.setWaiting("", "")
			return ErrLoginTimeout
		}
		if err := sleep(ctx, h.Opts.PollEvery*2); err != nil {
			return err
		}
	}
}

// pageMoved daha yeni bir Luca penceresi var mı (op sonraki işte ona geçer).
func (h *Helper) pageMoved() bool {
	want := pickWorkPage(h.pageList(), h.CurrentMap().AllowedHosts)
	h.mu.Lock()
	defer h.mu.Unlock()
	cur := h.pageID
	if cur == "" {
		cur = h.mainID
	}
	return want != "" && cur != "" && want != cur
}

// enterPortal ortak giriş sayfasındaysa Luca'nın düğmesine basar; Luca aynı
// ya da yeni pencerede açılır. Basıldıysa true.
func (h *Helper) enterPortal(ctx context.Context, e *entry) bool {
	sel := h.CurrentMap().Session.portal()
	if sel == "" || e.portals >= portalLimit || time.Since(e.portalAt) < h.Opts.ReadyTimeout {
		return false
	}
	if ok, err := exists(ctx, sel); err != nil || !ok {
		return false
	}
	e.portals++
	e.portalAt = time.Now()
	h.releaseCredentials()
	h.markEntering()
	if h.pace(ctx) != nil {
		return false
	}
	// Gerçek fare basışı: sayfa yeni pencere açar, tarayıcı bunu yalnız
	// kullanıcı basışında engellemez.
	err := h.act(ctx, ActPress, sel, func() error { return mouseClick(ctx, sel) })
	if err != nil {
		slog.Info("ortak giriş sayfasından Luca'ya geçilemedi", "err", ErrorDetail(err))
	}
	return err == nil
}

// mouseClick öğeyi görünür yapar ve ortasına fareyle basar.
func mouseClick(ctx context.Context, sel string) error {
	p, err := chromedp.Run(ctx, chromedp.Evaluate[[]float64](`(function(){var e=`+jsEl(sel)+
		`;if(!e)return [];e.scrollIntoView({block:"center"});var r=e.getBoundingClientRect();`+
		`return r.width&&r.height?[r.left+r.width/2,r.top+r.height/2]:[]})()`))
	if err != nil {
		return err
	}
	if len(p) != 2 {
		return fmt.Errorf("%w (%s)", ErrScreenChanged, sel)
	}
	return chromedp.Do(ctx, chromedp.MouseClickXY(p[0], p[1]))
}

// --- Ekran açma (şema 2) -----------------------------------------------------

// msgSessionLost oturum ekran açarken düştü.
var msgSessionLost = notes.Say("session_lost")

// openScreen ekranı açar: open yolları varsa sırayla dener (birincil,
// sonra yedekler), yoksa adrese gider. Ekran gelmezse ve Luca oturumu
// düşmüşse kullanıcının (ya da kayıtlı girişin) yeniden girmesini bekler ve
// ekranı bir kez daha açar. Yalnızca ekran açmayı yineler; yükleme ve
// Fiş Kes adımları asla yinelenmez.
func (h *Helper) openScreen(ctx context.Context, path string, steps []OpenStep, ready string) error {
	err := h.openOnce(ctx, path, steps, ready)
	// Oturum düşmesi yalnız şema 2 haritalarda ele alınır (eski haritalarda
	// davranış aynı: ekran gelmezse görev durur).
	if err == nil || !errors.Is(err, ErrScreenChanged) || h.CurrentMap().Schema < 2 || !h.sessionLost(ctx) {
		return err
	}
	h.setWaiting("login", msgSessionLost)
	// Giriş sayfası üst belgede değilse (ör. çerçevenin içinde) temiz bir
	// giriş için başlangıç adresine gidilir. Parolayı yardımcı yalnızca
	// kayıtlı giriş varsa yazar (ensureSession); yoksa kullanıcı girer.
	m := h.CurrentMap()
	if su, err := url.Parse(m.StartURL); err == nil {
		loc, _ := chromedp.Run(ctx, chromedp.Location())
		if lu, err := url.Parse(loc); err != nil || !strings.EqualFold(lu.Hostname(), su.Hostname()) {
			if err := h.visit(ctx, m.StartURL, ""); err != nil && ctx.Err() != nil {
				return ctx.Err()
			}
		}
	}
	if err := h.ensureSession(ctx); err != nil {
		return err
	}
	return h.openOnce(ctx, path, steps, ready)
}

func (h *Helper) openOnce(ctx context.Context, path string, steps []OpenStep, ready string) error {
	if len(steps) == 0 {
		if err := h.visit(ctx, path, ready); err != nil {
			return err
		}
		h.dismissPopups(ctx)
		return nil
	}
	var last error
	for _, st := range steps {
		err := h.openStep(ctx, st, ready)
		if err == nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if gerr := h.guardErr(); gerr != nil {
			return gerr
		}
		last = err
	}
	return last
}

// openStep bir açma yolunu dener.
func (h *Helper) openStep(ctx context.Context, st OpenStep, ready string) error {
	m := h.CurrentMap()
	switch {
	case st.Frame != "":
		if ok, _ := exists(ctx, st.Frame); !ok {
			if err := h.visit(ctx, m.AppURL, st.Frame); err != nil {
				return err
			}
		}
		h.dismissPopups(ctx)
		if st.URL != "" {
			if err := h.loadFrame(ctx, st.Frame, st.URL); err != nil {
				return err
			}
		}
	case st.URL != "":
		if err := h.visit(ctx, st.URL, ""); err != nil && ctx.Err() != nil {
			return ctx.Err()
		}
	}
	for _, sel := range st.Menu {
		if err := h.waitFor(ctx, sel); err != nil {
			return err
		}
		if err := h.click(ctx, sel); err != nil {
			return err
		}
	}
	if ready != "" {
		if err := h.waitFor(ctx, ready); err != nil {
			return err
		}
		if err := h.see(ctx, ready); err != nil {
			return err
		}
	}
	h.dismissPopups(ctx)
	return nil
}

// loadFrame çerçeveye adres yükler ve çerçevenin o adreste yüklenmesini
// bekler (eski ekranın hazır işareti yanıltmasın).
func (h *Helper) loadFrame(ctx context.Context, frame, path string) error {
	target, err := h.CurrentMap().Resolve(path)
	if err != nil {
		return err
	}
	u, err := url.Parse(target)
	if err != nil {
		return err
	}
	if err := h.pace(ctx); err != nil {
		return err
	}
	ok, err := chromedp.Run(ctx, chromedp.Evaluate[bool](`(function(){var f=`+jsEl(frame)+
		`;if(!f||!f.contentWindow)return false;f.contentWindow.location.href=`+js(target)+`;return true})()`))
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("%w (%s)", ErrScreenChanged, frame)
	}
	deadline := time.Now().Add(h.Opts.ReadyTimeout)
	for {
		if err := sleep(ctx, h.Opts.PollEvery); err != nil {
			return err
		}
		if gerr := h.guardErr(); gerr != nil {
			return gerr
		}
		loaded, err := chromedp.Run(ctx, chromedp.Evaluate[bool](`(function(){var f=`+jsEl(frame)+
			`;try{return !!f&&f.contentWindow.location.pathname===`+js(u.Path)+`&&f.contentDocument.readyState==="complete"}catch(x){return false}})()`))
		if err == nil && loaded {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("%w (%s)", ErrScreenChanged, path)
		}
	}
}

// dismissPopups haritadaki açılır pencere kapatma düğmelerinin görünen
// hepsine basar ("Bir daha gösterme" gibi). Hata görevi durdurmaz.
func (h *Helper) dismissPopups(ctx context.Context) {
	// Kontrol biçimi: "bir daha gösterme" de bir ayar değiştirir.
	if s := h.showing(); s != nil && s.Mode == ShowCheck {
		return
	}
	for _, sel := range h.CurrentMap().Popups {
		if strings.TrimSpace(sel) == "" {
			continue
		}
		_, _ = clickAllShown(ctx, sel, 20)
	}
}

// sessionLost Luca oturumu düşmüş mü: giriş formu görünüyor ya da "oturum
// açık" işareti yok.
func (h *Helper) sessionLost(ctx context.Context) bool {
	s := h.CurrentMap().Session
	if ok, err := exists(ctx, s.LoginForm); err == nil && ok {
		return true
	}
	if h.expired(ctx) {
		return true
	}
	ok, err := exists(ctx, s.LoggedIn)
	return err == nil && !ok
}

// --- Firma doğrulama --------------------------------------------------------

// CompanyInfo ekranda doğrulanan firma.
type CompanyInfo struct {
	VKN      string `json:"vkn"`
	Title    string `json:"title,omitempty"`
	Switched bool   `json:"switched"`
	// LucaLabel firma ünvan eşleşmesiyle seçildi ve VKN/TCKN doğrulandı:
	// Luca'daki adı (sunucu luca_label olarak saklar).
	LucaLabel string `json:"luca_label,omitempty"`
	// seen Luca başlığındaki kimlikler (hata iletisi için; gönderilmez).
	seen string
}

// FirmTarget görevdeki mükellef: VKN/TCKN (birincil anahtar) ve ofisin
// onayladığı Luca firma adı (varsa; yalnız listede adayı bulmak için).
type FirmTarget struct {
	TaxID string
	Label string
	// Title mükellefin ünvanı: onaylı ad yokken Luca listesinde tek aday
	// aramak için (seçimden sonra VKN/TCKN yine doğrulanır).
	Title string
}

// VerifyCompany seçili firmayı mükellefin VKN'siyle karşılaştırır (bkz.
// VerifyFirm).
func (h *Helper) VerifyCompany(ctx context.Context, vkn string) (CompanyInfo, error) {
	return h.VerifyFirm(ctx, FirmTarget{TaxID: vkn})
}

// VerifyFirm seçili firmayı mükellefin VKN/TCKN'siyle karşılaştırır: önce
// Luca ana sayfa başlığındaki Vergi No / TC Kimlik No'ya (header.go), başlık
// yoksa haritadaki company.current_vkn öğesine bakar. Farklıysa firma
// listesinden seçer: seçim kutusunda (company.select) yazısında VKN geçen,
// yoksa ofisin onayladığı adla aynı olan seçenek; bulunamazsa tahmin etmez,
// CompanyChoiceError ile durur (okunan adlar hatada). Onaylı ad yoksa
// mükellefin ünvanına uyan TEK aday seçilir (birden çoksa
// CompanyChoiceError, hiç yoksa FirmNotInLucaError); VKN doğrulanınca
// Luca'daki adı CompanyInfo.LucaLabel'da döner. Satırlı listede
// (switch_url) VKN sütunu tutan satır açılır. Seçimden sonra VKN yeniden
// doğrulanır; tutmazsa durur (hiçbir şey yüklenmez).
func (h *Helper) VerifyFirm(ctx context.Context, target FirmTarget) (CompanyInfo, error) {
	vkn := digits(target.TaxID)
	if len(vkn) != 10 && len(vkn) != 11 {
		return CompanyInfo{}, errors.New("mükellefin VKN/TCKN'si geçersiz")
	}
	var info CompanyInfo
	err := h.withOp(ctx, func(ctx context.Context) error {
		number := h.knownFirm(vkn)
		ok, cur, err := h.companyIs(ctx, vkn)
		if err == nil && ok && h.boxAgrees(ctx, number) {
			h.learnFirm(ctx, vkn, cur)
			info = cur
			return h.see(ctx, h.firmMark())
		}
		mismatch := func() error {
			err := ErrCompanyMismatch
			if cur.VKN != "" || cur.seen != "" {
				err = &FirmMismatchError{Luca: nonEmptyStr(cur.seen, "Vergi No "+cur.VKN), Hakan: vkn}
			}
			return h.act(ctx, ActSee, h.firmMark(), func() error { return err })
		}
		c := h.CurrentMap().Company
		var res, learned string
		if c.Select != "" {
			opts, found, err := readOptions(ctx, c.Select)
			if err != nil {
				return err
			}
			if !found {
				return fmt.Errorf("%w (%s)", ErrScreenChanged, c.Select)
			}
			names := cleanCompanyNames(opts)
			h.setCompanyNames(names)
			h.setCompanyIDs(companyEntries(opts))
			// Önce Luca'nın firma numarası (ad değişse de aynı kalır), sonra
			// yazıdaki VKN, sonra ofisin onayladığı ad. Hangisiyle seçilirse
			// seçilsin VKN/TCKN başlıktan yeniden doğrulanır.
			idx, err := optionIndex(ctx, c.Select, number)
			if err != nil {
				return err
			}
			if idx < 0 {
				number = ""
				idx = pickCompanyOption(opts, vkn, target.Label)
			}
			if idx < 0 && target.Label == "" && strings.TrimSpace(target.Title) != "" {
				// Onaylı ad yok: ünvana uyan TEK aday seçilir; seçimden
				// sonra başlıktaki VKN/TCKN tutmazsa yine durulur.
				switch c := titleCandidates(opts, target.Title); len(c) {
				case 0:
					return &FirmNotInLucaError{Title: target.Title, Names: names}
				case 1:
					idx, learned = c[0], cleanCompanyName(opts[c[0]])
				}
			}
			if idx < 0 {
				return &CompanyChoiceError{Label: target.Label, Names: names}
			}
			if err := h.pace(ctx); err != nil {
				return err
			}
			if err = h.act(ctx, ActChoose, c.Select, func() (err error) {
				res, err = selectOptionAt(ctx, c.Select, idx)
				return err
			}); err != nil {
				return err
			}
			if res == "missing" {
				return fmt.Errorf("%w (%s)", ErrScreenChanged, c.Select)
			}
			if err := h.confirmFirm(ctx); err != nil {
				return err
			}
		} else {
			if c.SwitchURL == "" || c.Row == "" || c.RowVKN == "" || c.RowOpen == "" {
				return mismatch()
			}
			if err := h.visit(ctx, c.SwitchURL, c.Row); err != nil {
				return err
			}
			if err := h.pace(ctx); err != nil {
				return err
			}
			if err = h.act(ctx, ActChoose, c.Row, func() (err error) {
				res, err = chromedp.Run(ctx, chromedp.Evaluate[string](`(function(){var rows=`+jsAll(c.Row)+
					`;for(var i=0;i<rows.length;i++){var v=rows[i].querySelector(`+js(c.RowVKN)+
					`);var t=v?(v.innerText||v.textContent||""):"";if(t.replace(/\D/g,"")===`+js(vkn)+
					`){var o=rows[i].querySelector(`+js(c.RowOpen)+`);if(!o)return "noopen";o.click();return "ok"}}return "none"})()`))
				return err
			}); err != nil {
				return err
			}
		}
		switch res {
		case "none":
			return ErrCompanyNotFound
		case "noopen":
			return fmt.Errorf("%w (%s)", ErrScreenChanged, c.RowOpen)
		}
		deadline := time.Now().Add(h.Opts.ReadyTimeout)
		for {
			if err := h.guardErr(); err != nil {
				return err
			}
			// Sayfa başlığında eski firma bir süre görünebilir, ekranın yarısı
			// yeni yarısı eski olabilir: firma kutusu ile başlık aynı firmayı
			// gösterip kısa süre değişmeden kalınca kabul edilir.
			ok, now, err := h.companyIs(ctx, vkn)
			if err == nil && ok && h.firmSettled(ctx, vkn) {
				h.learnFirm(ctx, vkn, now)
				now.Switched = true
				now.LucaLabel = learned
				info = now
				return h.see(ctx, h.firmMark())
			}
			if err == nil {
				cur = now
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if time.Now().After(deadline) {
				if number != "" {
					// Öğrenilen numara artık bu mükellefin firmasını açmıyor.
					h.forgetFirm(vkn)
				}
				return mismatch()
			}
			if err := sleep(ctx, h.Opts.PollEvery); err != nil {
				return err
			}
		}
	})
	return info, err
}

// firmMark seçili firmanın yazdığı öğe (gösteride çerçevelenir).
func (h *Helper) firmMark() string {
	return nonEmptyStr(h.headerSelector(), h.CurrentMap().Company.CurrentVKN)
}

// companyIs seçili firma mükellef mi: Luca başlığı okunabiliyorsa onun
// Vergi No / TC Kimlik No'su, okunamıyorsa company.current_vkn öğesi.
func (h *Helper) companyIs(ctx context.Context, vkn string) (bool, CompanyInfo, error) {
	if hdr, ok, err := h.readHeader(ctx); err == nil && ok {
		info := CompanyInfo{VKN: nonEmptyStr(hdr.VKN, hdr.TCKN), Title: mask(hdr.Company, 200), seen: hdr.IDs()}
		if hdr.Has(vkn) {
			info.VKN = vkn
			return true, info, nil
		}
		return false, info, nil
	}
	cur, err := h.currentCompany(ctx)
	if err != nil {
		return false, cur, err
	}
	return cur.VKN == vkn, cur, nil
}

// setCompanyNames Luca firma listesinde okunan adları saklar.
func (h *Helper) setCompanyNames(names []string) {
	h.mu.Lock()
	h.companyNames = append([]string(nil), names...)
	h.mu.Unlock()
}

// CompanyNames Luca firma listesinde son okunan adlar (VKN'siz).
func (h *Helper) CompanyNames() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]string(nil), h.companyNames...)
}

// setCompanyIDs seçenek yazısında VKN/TCKN görünen firmaları saklar.
func (h *Helper) setCompanyIDs(c []LucaCompany) {
	h.mu.Lock()
	h.companyIDs = append([]LucaCompany(nil), c...)
	h.mu.Unlock()
}

// CompanyIDs firma listesinde seçeneğin yazısında VKN/TCKN görünen
// firmalar (ad temizlenmiş).
func (h *Helper) CompanyIDs() []LucaCompany {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]LucaCompany(nil), h.companyIDs...)
}

func nonEmptyStr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// VerifyPeriod dönem seçim kutusunda (company.period_select) görevin yılını
// içeren dönemi seçer. Kutu haritada yoksa ya da seçili dönem zaten o yılsa
// bir şey yapmaz. Dönem bulunamazsa durur (hiçbir şey yüklenmez).
func (h *Helper) VerifyPeriod(ctx context.Context, year string) error {
	sel := h.CurrentMap().Company.PeriodSelect
	if sel == "" || len(year) != 4 || digits(year) != year {
		return nil
	}
	return h.withOp(ctx, func(ctx context.Context) error {
		match := `(function(t){return t.indexOf(` + js(year) + `)>=0})`
		cur, err := textOf(ctx, sel)
		if err != nil {
			return err
		}
		if cur == nil {
			return fmt.Errorf("%w (%s)", ErrScreenChanged, sel)
		}
		if strings.Contains(*cur, year) {
			return nil
		}
		if err := h.pace(ctx); err != nil {
			return err
		}
		var res string
		if err := h.act(ctx, ActChoose, sel, func() (err error) {
			res, err = chooseOption(ctx, sel, match)
			return err
		}); err != nil {
			return err
		}
		switch res {
		case "missing":
			return fmt.Errorf("%w (%s)", ErrScreenChanged, sel)
		case "none":
			return ErrPeriodNotFound
		}
		if err := h.confirmFirm(ctx); err != nil {
			return err
		}
		deadline := time.Now().Add(h.Opts.ReadyTimeout)
		for {
			if err := h.guardErr(); err != nil {
				return err
			}
			// Kutudaki yazıyı biz seçtik; ekranın değiştiğini başlıktaki
			// dönem gösterir. Başlık okunabiliyorsa o da beklenir.
			boxOK := false
			if t, err := textOf(ctx, sel); err == nil && t != nil && strings.Contains(*t, year) {
				boxOK = true
				hdr, found, err := h.readHeader(ctx)
				if err == nil && (!found || hdr.coversYear(year)) {
					h.dismissPopups(ctx)
					return nil
				}
			}
			if time.Now().After(deadline) {
				if boxOK {
					return nil // eski başlık: görev CheckHeader ile durur
				}
				return ErrPeriodNotFound
			}
			if err := sleep(ctx, h.Opts.PollEvery); err != nil {
				return err
			}
		}
	})
}

func (h *Helper) currentCompany(ctx context.Context) (CompanyInfo, error) {
	t, err := textOf(ctx, h.CurrentMap().Company.CurrentVKN)
	if err != nil {
		return CompanyInfo{}, err
	}
	if t == nil {
		return CompanyInfo{}, fmt.Errorf("%w (%s)", ErrScreenChanged, h.CurrentMap().Company.CurrentVKN)
	}
	info := CompanyInfo{VKN: firstTaxID(*t)}
	if h.CurrentMap().Company.CurrentTitle != "" {
		if tt, err := textOf(ctx, h.CurrentMap().Company.CurrentTitle); err == nil && tt != nil {
			info.Title = mask(*tt, 200)
		}
	}
	return info, nil
}

// --- Hesap planı -------------------------------------------------------------

// Account Luca hesap planındaki bir hesap.
type Account struct {
	Code string `json:"code"`
	Name string `json:"name"`
	VKN  string `json:"vkn"`
}

// accountRow ekrandan okunan ham satır.
type accountRow struct {
	Code string `json:"code"`
	Name string `json:"name"`
	VKN  string `json:"vkn"`
	TCKN string `json:"tckn"`
}

// waitClass sınıf seçilince listenin yeniden yüklenmesini bekler: seçim
// kutusu istenen değerde, ekran hazır ve ilk satırın hesap kodu o sınıfın
// rakamıyla başlıyor olmalı. Son koşul, eski sınıfın satırlarının yeni
// sınıfınmış gibi okunmasını önler; liste gelmezse okuma durur, tahmin
// edilmez.
func (h *Helper) waitClass(ctx context.Context, a AccountsMap, class, ready string) error {
	deadline := time.Now().Add(classWait)
	_ = sleep(ctx, classSettle)
	probe := `(function(){var e=` + jsEl(a.ClassSelect) + `;if(!e||String(e.value)!==` + js(class) + `)return "";` +
		`var r=` + jsAll(a.Row) + `[0];if(!r)return "";var c=r.querySelector(` + js(a.Code) + `);` +
		`return c?(c.innerText||c.textContent||"").trim():""})()`
	for {
		first, err := chromedp.Run(ctx, chromedp.Evaluate[string](probe))
		if err == nil && strings.HasPrefix(first, class) {
			if ok, _ := exists(ctx, ready); ok {
				return nil
			}
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("%w (%s: %s)", ErrScreenChanged, a.ClassSelect, class)
		}
		if err := sleep(ctx, 200*time.Millisecond); err != nil {
			return err
		}
	}
}

// Sınıf seçiminden sonra listenin yenilenmesi için beklenen süreler.
var (
	classSettle = 400 * time.Millisecond
	classWait   = 20 * time.Second
)

// ReadAccounts hesap planı / cari listesi ekranını okur.
//
// Haritada sınıf seçimi (class_select + classes) varsa liste sınıf sınıf
// okunur: Luca'nın cari listesi bir seferde tek hesap sınıfını gösterir.
func (h *Helper) ReadAccounts(ctx context.Context) ([]Account, error) {
	var out []Account
	err := h.withOp(ctx, func(ctx context.Context) error {
		a := h.CurrentMap().Accounts
		ready := a.Ready
		if ready == "" {
			ready = a.Row
		}
		if err := h.openScreen(ctx, a.URL, a.Open, ready); err != nil {
			return err
		}
		read := func() error {
			rows, err := chromedp.Run(ctx, chromedp.Evaluate[[]accountRow](`(function(){function t(r,s){if(!s)return "";var e=r.querySelector(s);return e?(e.innerText||e.textContent||"").trim():""}`+
				`return Array.from(`+jsAll(a.Row)+`).map(function(r){return {code:t(r,`+js(a.Code)+`),name:t(r,`+js(a.Name)+`),vkn:t(r,`+js(a.VKN)+`),tckn:t(r,`+js(a.TCKN)+`)}})})()`))
			if err != nil {
				return err
			}
			for _, r := range rows {
				acc := Account{Code: strings.TrimSpace(r.Code), Name: r.Name, VKN: firstTaxID(r.VKN)}
				if acc.VKN == "" {
					acc.VKN = firstTaxID(r.TCKN)
				}
				if acc.Code != "" {
					out = append(out, acc)
				}
			}
			return nil
		}
		if a.ClassSelect == "" || len(a.Classes) == 0 {
			return read()
		}
		// Liste sınıf sınıf gelir: her sınıf seçilir (yalnız süzgeç), liste
		// yenilenince okunur. Seçenek yoksa tahmin edilmez.
		for _, class := range a.Classes {
			if err := h.pace(ctx); err != nil {
				return err
			}
			var res string
			if err := h.act(ctx, ActChoose, a.ClassSelect, func() (err error) {
				res, err = chooseValue(ctx, a.ClassSelect, class)
				return err
			}); err != nil {
				return err
			}
			if res != "ok" {
				return fmt.Errorf("%w (%s: %s)", ErrScreenChanged, a.ClassSelect, class)
			}
			if err := h.waitClass(ctx, a, class, ready); err != nil {
				return err
			}
			if err := read(); err != nil {
				return err
			}
		}
		return nil
	})
	return out, err
}

// --- Luca oturumunu kapat -----------------------------------------------------

// LogoutLuca Luca'dan çıkar ve Luca alan adlarının çerezlerini siler (§1.3).
func (h *Helper) LogoutLuca(ctx context.Context) error {
	if err := h.Open(); err != nil {
		return err
	}
	return h.withOp(ctx, func(ctx context.Context) error {
		h.mu.Lock()
		h.signedIn = false
		h.mu.Unlock()
		if sel := h.CurrentMap().Logout.Button; sel != "" {
			if ok, _ := exists(ctx, sel); ok {
				if err := h.act(ctx, ActPress, sel, func() error {
					_, _ = chromedp.Run(ctx, chromedp.Evaluate[chromedp.Void](jsEl(sel)+`.click()`))
					return nil
				}); err != nil {
					return err
				}
				_ = sleep(ctx, 2*time.Second)
			}
		}
		res, err := chromedp.CallBrowser(ctx, storage.GetCookies, storage.GetCookiesParams{})
		if err != nil {
			return err
		}
		for _, c := range res.Cookies {
			if c == nil || !hostAllowed(h.CurrentMap().AllowedHosts, strings.TrimPrefix(c.Domain, ".")) {
				continue
			}
			if _, err := chromedp.Call(ctx, network.DeleteCookies, network.DeleteCookiesParams{Name: c.Name, Domain: c.Domain, Path: c.Path}); err != nil {
				return err
			}
		}
		return nil
	})
}
