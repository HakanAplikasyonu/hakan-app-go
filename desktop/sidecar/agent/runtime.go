package agent

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/rpc"
)

const (
	// DefaultHeartbeat sunucu başka bir süre bildirmezse (02 §6: 5 dk).
	DefaultHeartbeat = 5 * time.Minute
	// ScanInterval klasör tarama sıklığı.
	ScanInterval = 15 * time.Second
	// beatRetry heartbeat hata verdiyse sonraki deneme (bağlantı sorunu).
	beatRetry = 30 * time.Second
	// HelperBeat yardımcı açıkken heartbeat sıklığı: ofis paneli yardımcının
	// durumunu (Edge kapandı, giriş bekleniyor) en geç bu kadar gecikmeyle
	// görür.
	HelperBeat = 15 * time.Second
	// liveHelperBeat anlık bağlantı varken; durum değişikliği yine beklemeden
	// gider (ana programdaki runner.Emit).
	liveHelperBeat = 45 * time.Second
	// liveTransferInterval anlık bağlantı varken aktarım yoklaması.
	liveTransferInterval = 5 * time.Minute
	// signOffTimeout kapanırken "bağlı değil" haberi en çok bu kadar bekler;
	// ağ yoksa sunucu bilgisayarı yine de kendisi işaretler.
	signOffTimeout = 3 * time.Second
)

// Emitter kabuğa olay yollar (rpc.Server.Emit).
type Emitter func(name string, data any)

// Runtime ajanın çalışan hâlidir: oturum, kayıt, heartbeat ve klasör izleme.
type Runtime struct {
	// loops çalışan döngüler (Wait).
	loops   sync.WaitGroup
	Client  *Client
	State   *State
	Watcher *Watcher
	// Transfers Luca / Zirve aktarım klasörlerine teslim (#391).
	Transfers *Transferrer
	// Dropper pencereye bırakılan dosyaları yükler (tek program).
	Dropper *Dropper
	Version string
	emit    Emitter

	mu        sync.Mutex
	cancel    context.CancelFunc
	lastBeat  time.Time
	beatError string
	beatCode  string
	interval  time.Duration
	// kick heartbeat'i beklemeden gönderir; rescan taramayı hemen başlatır
	// (#284). İkisi de tek elemanlı: üst üste gelen istekler birleşir.
	kick   chan struct{}
	rescan chan struct{}
	// transferNow aktarım turunu beklemeden başlatır.
	transferNow chan struct{}
	// Live anlık bağlantı kurulu mu (#1034): kuruluysa aktarım yoklaması ve
	// yardımcı heartbeat'i seyrekleşir. Start'tan önce verilir.
	Live func() bool
	// DefaultBaseURL derleme zamanında gömülen sunucu adresi. Kayıtlı adres
	// yoksa Status'ta önerilir; kullanıcı değiştirebilir.
	DefaultBaseURL string
	// sgkMap heartbeat'e eklenen SGK ekran haritası sürümü (mu ile korunur).
	sgkMap *MapStat
	// lucaMap heartbeat'e eklenen Luca ekran haritası (mu ile korunur).
	lucaMap *MapStat
	// helperFn heartbeat'teki yardımcı durumu (mu ile korunur).
	helperFn func() HelperStat
}

// MapStat yardımcının ekran haritası: sürüm ve yer tutucu mu. Web panel
// "SGK ekranları henüz tanıtılmadı" uyarısını buradan gösterir.
type MapStat struct {
	Version     string `json:"version"`
	Placeholder bool   `json:"placeholder"`
}

// beatStats heartbeat gövdesindeki `stats`: klasör sayaçları, SGK ve Luca
// haritaları.
type beatStats struct {
	WatchStats
	SGKMap *MapStat `json:"sgk_map,omitempty"`
	// LucaMap yer tutucuysa web panel Luca görevinde elle yolu gösterir.
	LucaMap *MapStat `json:"luca_map,omitempty"`
	// Helper Luca yardımcısının durumu: panel "Sırada" görevin nedenini ve
	// "Ekran tanıtma açık" uyarısını buradan gösterir.
	Helper *HelperStat `json:"helper,omitempty"`
}

// HelperStat yardımcının heartbeat'teki durumu (yalnız açık / kapalı
// bilgileri; Luca'dan okunan değer yok).
type HelperStat struct {
	// Enabled "Yardımcıyı aç" açık (görev yoklanıyor).
	Enabled bool `json:"enabled"`
	// DiscoveryActive ekran tanıtma açık: aktarım duraklatıldı.
	DiscoveryActive bool `json:"discovery_active"`
	// LoginWait yardımcı penceresinde Luca girişi bekleniyor.
	LoginWait bool `json:"login_wait"`
	// MapPlaceholder Luca ekran haritası yer tutucu: görev alınmaz.
	MapPlaceholder bool `json:"map_placeholder"`
	// LoginRequired Luca girişi müşaviri bekliyor (kayıtlı girişle yeniden
	// giriş olmadı ya da kod isteniyor): panel "Luca girişi gerekiyor" der.
	LoginRequired bool `json:"login_required"`
	// BrowserOpen yardımcının Edge penceresi açık.
	BrowserOpen bool `json:"browser_open"`
	// LastError yardımcının kullanıcıya gösterdiği son sorun ("Edge
	// kapandı" gibi); panel bağlantı kopunca nedeni buradan gösterir.
	LastError string `json:"last_error,omitempty"`
}

// SetHelperState heartbeat'e yardımcı durumunu ekleyen işlevi kurar.
func (r *Runtime) SetHelperState(fn func() HelperStat) {
	r.mu.Lock()
	r.helperFn = fn
	r.mu.Unlock()
}

// SetSGKMap SGK ekran haritasının sürümünü heartbeat'e ekler.
func (r *Runtime) SetSGKMap(version string, placeholder bool) {
	r.mu.Lock()
	r.sgkMap = &MapStat{Version: version, Placeholder: placeholder}
	r.mu.Unlock()
}

// SetLucaMap Luca ekran haritasının sürümünü heartbeat'e ekler.
func (r *Runtime) SetLucaMap(version string, placeholder bool) {
	r.mu.Lock()
	r.lucaMap = &MapStat{Version: version, Placeholder: placeholder}
	r.mu.Unlock()
}

// NewRuntime durumu dataDir'den yükler.
func NewRuntime(dataDir, version string, emit Emitter) (*Runtime, error) {
	st, err := LoadState(dataDir)
	if err != nil {
		return nil, err
	}
	if emit == nil {
		emit = func(string, any) {}
	}
	c := NewClient(nil)
	r := &Runtime{
		Client: c, State: st, Version: version, emit: emit, interval: DefaultHeartbeat,
		kick: make(chan struct{}, 1), rescan: make(chan struct{}, 1), transferNow: make(chan struct{}, 1),
	}
	// Yenileme belirteci kabuğa gider; kabuk oturum dosyasına yazar. Ön
	// yüze iletilmez.
	c.OnRotate = func(rt string) { emit("auth.rotated", map[string]string{"refresh_token": rt}) }
	snap := st.Snapshot()
	if snap.BaseURL != "" {
		c.SetBase(snap.BaseURL)
	}
	if snap.Organization != nil {
		c.SetOrganization(snap.Organization.Slug)
	}
	r.Watcher = &Watcher{State: st, Uploader: c, Emit: func(ev UploadEvent) { emit("upload", ev) }}
	r.Transfers = &Transferrer{State: st, API: c, Emit: func(ev TransferEvent) { emit("transfer", ev) }}
	r.Dropper = &Dropper{API: c, Emit: func(ev UploadEvent) { emit("upload", ev) }}
	return r, nil
}

// DropAccepted sürükle-bırak isteğinin kabulü: yüklenecek dosya adları.
// Yükleme arka planda sürer; her dosyanın sonucu `upload` olayıyla gelir.
type DropAccepted struct {
	Files []string `json:"files"`
}

// DropTimeout bir bırakmanın tüm dosyaları için üst süre.
const DropTimeout = 30 * time.Minute

// Drop seçimi denetler, dosyaları çıkarır ve arka planda yükler.
func (r *Runtime) Drop(req DropRequest) (DropAccepted, error) {
	if err := req.Validate(); err != nil {
		return DropAccepted{}, err
	}
	r.mu.Lock()
	running := r.cancel != nil
	r.mu.Unlock()
	if !running || !r.Client.SignedIn() {
		return DropAccepted{}, rpc.Errorf("NO_OFFICE", "önce oturum açılmalı ve ofis seçilmeli")
	}
	files, err := ExpandDrop(req.Paths)
	if err != nil {
		return DropAccepted{}, err
	}
	agentUUID := r.State.Snapshot().AgentUUID
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), DropTimeout)
		defer cancel()
		r.Dropper.Upload(ctx, agentUUID, req, files)
	}()
	names := make([]string, len(files))
	for i, f := range files {
		names[i] = filepath.Base(f)
	}
	return DropAccepted{Files: names}, nil
}

// WatchView izlenen klasör ve son etkinliği (#206).
type WatchView struct {
	Watch
	Activity FolderActivity `json:"activity"`
}

// CheckFolders izlenen klasörlerin erişimini hemen yoklar.
func (r *Runtime) CheckFolders() { r.Watcher.CheckFolders(r.State.Snapshot().Watches) }

// Status kabuk ve arayüz için özet.
type Status struct {
	BaseURL      string     `json:"base_url"`
	SignedIn     bool       `json:"signed_in"`
	Organization *OrgRef    `json:"organization"`
	AgentUUID    string     `json:"agent_uuid,omitempty"`
	AgentName    string     `json:"agent_name,omitempty"`
	MachineID    string     `json:"machine_id"`
	Running      bool       `json:"running"`
	LastBeat     *time.Time `json:"last_heartbeat,omitempty"`
	BeatError    string     `json:"heartbeat_error,omitempty"`
	// BeatCode sorunun türü (beatCode); arayüz metnini buna göre seçer.
	BeatCode string      `json:"heartbeat_code,omitempty"`
	Watches  []WatchView `json:"watches"`
	Stats    WatchStats  `json:"stats"`
	Uploaded int         `json:"uploaded_total"`
	// Luca / Zirve aktarım klasörleri ve son aktarımlar (#391).
	Targets  []TransferTarget `json:"transfer_targets"`
	Transfer TransferActivity `json:"transfer"`
}

func (r *Runtime) Status() Status {
	snap := r.State.Snapshot()
	r.mu.Lock()
	defer r.mu.Unlock()
	base := snap.BaseURL
	if base == "" {
		base = r.DefaultBaseURL
	}
	st := Status{
		BaseURL: base, SignedIn: r.Client.SignedIn(), Organization: snap.Organization,
		AgentUUID: snap.AgentUUID, AgentName: snap.AgentName, MachineID: snap.MachineID,
		Running: r.cancel != nil, BeatError: r.beatError, BeatCode: r.beatCode, Watches: []WatchView{},
		Stats: r.Watcher.Stats(), Uploaded: r.State.UploadedCount(),
		Targets: append([]TransferTarget{}, snap.Targets...), Transfer: r.Transfers.Activity(),
	}
	for _, w := range snap.Watches {
		st.Watches = append(st.Watches, WatchView{Watch: w, Activity: r.Watcher.Activity(w.Path)})
	}
	if !r.lastBeat.IsZero() {
		t := r.lastBeat
		st.LastBeat = &t
	}
	return st
}

// SetBaseURL API adresini ayarlar ve kaydeder.
func (r *Runtime) SetBaseURL(raw string) (string, error) {
	base, err := NormalizeBase(raw)
	if err != nil {
		return "", err
	}
	r.Client.SetBase(base)
	return base, r.State.Update(func(d *stateData) {
		if d.BaseURL != base {
			// Başka sunucu: ofis ve ajan kaydı geçersiz.
			d.Organization, d.AgentUUID = nil, ""
		}
		d.BaseURL = base
	})
}

// Login oturum açar ve kullanıcının ofislerini döner.
func (r *Runtime) Login(ctx context.Context, baseURL, email, password, totp string) ([]Organization, error) {
	if _, err := r.SetBaseURL(baseURL); err != nil {
		return nil, err
	}
	if err := r.Client.Login(ctx, email, password, totp); err != nil {
		return nil, err
	}
	return r.Client.Organizations(ctx)
}

// Resume, kabuğun oturum dosyasından verdiği yenileme belirteciyle oturumu
// sürdürür ve ofis seçiliyse ajanı başlatır.
func (r *Runtime) Resume(ctx context.Context, refreshToken string) error {
	if strings.TrimSpace(refreshToken) == "" {
		return ErrSignedOut
	}
	if r.Client.Base() == "" {
		return errors.New("API adresi ayarlanmadı")
	}
	r.Client.SetRefreshToken(refreshToken)
	if _, err := r.Client.Organizations(ctx); err != nil {
		if !offlineStartable(err) || !r.registered() {
			return err
		}
		// Açılışta ağ yok ya da sunucu geçici hata veriyor (ör. bilgisayar
		// açılırken Wi-Fi henüz bağlanmadı): kayıtlı ofis ve ajanla döngüler
		// yine başlar. Heartbeat hatası "Bağlantı sorunu" olarak görünür, ağ
		// gelince kendiliğinden toparlanır (denetim K2). Kesin oturum reddi
		// (ErrSignedOut) ve diğer 4xx yanıtlar başlatmaz.
		r.mu.Lock()
		r.beatError, r.beatCode = err.Error(), beatCode(err)
		r.mu.Unlock()
		if serr := r.Start(ctx); serr != nil {
			return err
		}
		return nil
	}
	if r.State.Snapshot().Organization != nil {
		return r.Start(ctx)
	}
	return nil
}

// registered bu bilgisayarın kayıtlı bir ofisi ve ajanı var mı.
func (r *Runtime) registered() bool {
	snap := r.State.Snapshot()
	return snap.Organization != nil && snap.AgentUUID != ""
}

// offlineStartable hata ağ ya da sunucu kaynaklı geçici bir hata mı (ağa
// ulaşılamadı, zaman aşımı, 5xx, 429).
func offlineStartable(err error) bool {
	if errors.Is(err, ErrSignedOut) {
		return false
	}
	var ae *APIError
	if errors.As(err, &ae) {
		return ae.Status >= 500 || ae.Status == http.StatusTooManyRequests
	}
	return true
}

// UseOrganization ofisi seçer, makineyi ajan olarak kaydeder ve başlatır.
func (r *Runtime) UseOrganization(ctx context.Context, slug, agentName string) (Status, error) {
	orgs, err := r.Client.Organizations(ctx)
	if err != nil {
		return Status{}, err
	}
	var org *Organization
	for i := range orgs {
		if orgs[i].Slug == slug {
			org = &orgs[i]
		}
	}
	if org == nil {
		return Status{}, rpc.Errorf("TENANT_FORBIDDEN", "bu ofise üyeliğiniz yok")
	}
	r.Client.SetOrganization(org.Slug)
	if strings.TrimSpace(agentName) == "" {
		agentName, _ = os.Hostname()
	}
	snap := r.State.Snapshot()
	info, err := r.Client.RegisterAgent(ctx, snap.MachineID, agentName, Platform(), r.Version)
	if err != nil {
		return Status{}, err
	}
	if err := r.State.Update(func(d *stateData) {
		d.Organization = &OrgRef{UUID: org.UUID, Slug: org.Slug, Name: org.Name}
		d.AgentUUID, d.AgentName = info.UUID, info.Name
	}); err != nil {
		return Status{}, err
	}
	r.setInterval(info.HeartbeatSeconds)
	if err := r.Start(ctx); err != nil {
		return Status{}, err
	}
	return r.Status(), nil
}

// Platform sunucunun beklediği adla.
func Platform() string {
	switch runtime.GOOS {
	case "darwin":
		return "macos"
	case "windows":
		return "windows"
	}
	return "linux"
}

// beatCode bağlantı sorununun türü: session | timeout | server | offline.
func beatCode(err error) string {
	var ae *APIError
	var ne net.Error
	switch {
	case errors.Is(err, ErrSignedOut), errors.As(err, &ae) && ae.Status == http.StatusUnauthorized:
		return "session"
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &ne) && ne.Timeout():
		return "timeout"
	case ae != nil:
		return "server"
	}
	return "offline"
}

func (r *Runtime) setInterval(sec int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if sec >= 30 {
		r.interval = time.Duration(sec) * time.Second
	}
}

// Start heartbeat ve tarama döngülerini başlatır (zaten çalışıyorsa bir şey
// yapmaz).
func (r *Runtime) Start(_ context.Context) error {
	snap := r.State.Snapshot()
	if snap.AgentUUID == "" || snap.Organization == nil {
		return rpc.Errorf("NO_OFFICE", "önce ofis seçilmeli")
	}
	r.mu.Lock()
	if r.cancel != nil {
		r.mu.Unlock()
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	r.cancel = cancel
	r.mu.Unlock()

	r.loops.Add(3)
	go func() { defer r.loops.Done(); r.beatLoop(ctx) }()
	go func() { defer r.loops.Done(); r.scanLoop(ctx) }()
	go func() { defer r.loops.Done(); r.transferLoop(ctx) }()
	return nil
}

// Wait Stop'tan sonra döngülerin gerçekten bitmesini bekler. Uygulama
// kapanırken gerekmez; testler geçici klasörü silmeden önce çağırır.
func (r *Runtime) Wait() { r.loops.Wait() }

// Stop döngüleri durdurur.
func (r *Runtime) Stop() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.cancel != nil {
		r.cancel()
		r.cancel = nil
	}
}

// Logout oturumu kapatır, döngüleri durdurur. İzlenen klasörler ve yükleme
// geçmişi kalır.
func (r *Runtime) Logout() {
	r.Stop()
	r.SignOff()
	r.Client.SignOut()
	r.emit("auth.signed_out", nil)
}

// SignOff ofis paneline bu bilgisayarın artık bağlı olmadığını bildirir
// (uygulama kapanıyor ya da oturum kapanıyor; #1034). Heartbeat döngüsü önce
// durdurulmalıdır, yoksa sonraki heartbeat bilgisayarı yeniden bağlar.
// Haber gidemezse sorun değil: sunucu sessizliği kendisi fark eder.
func (r *Runtime) SignOff() {
	snap := r.State.Snapshot()
	if snap.AgentUUID == "" || !r.Client.SignedIn() {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), signOffTimeout)
	defer cancel()
	_ = r.Client.Disconnect(ctx, snap.AgentUUID)
}

func (r *Runtime) beatLoop(ctx context.Context) {
	for {
		r.Beat(ctx)
		r.mu.Lock()
		d := r.interval
		if r.beatError != "" && d > beatRetry {
			// Bağlantı sorunu: ağ gelince "Bağlı"ya 5 dk beklemeden dönülsün.
			d = beatRetry
		}
		fn := r.helperFn
		r.mu.Unlock()
		every := HelperBeat
		if r.live() {
			every = liveHelperBeat
		}
		if fn != nil && d > every && fn().Enabled {
			d = every
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(d):
		case <-r.kick:
		}
	}
}

// signal tek elemanlı kanala bekletmeden yazar; dolusa istek zaten sırada.
func signal(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}

// agentRevoked yalnız kendi API'mizin "bulunamadı" yanıtını kayıt geri alındı
// sayar. Sunucu yeniden başlarken aradaki vekil sunucunun döndürdüğü, zarf
// taşımayan 404 geçici bir sorundur; kaydı silmez (#1079).
func agentRevoked(err error) bool {
	var ae *APIError
	return errors.As(err, &ae) && ae.Status == http.StatusNotFound && ae.Code == "NOT_FOUND"
}

// Beat tek bir heartbeat gönderir.
func (r *Runtime) Beat(ctx context.Context) {
	snap := r.State.Snapshot()
	if snap.AgentUUID == "" {
		return
	}
	// Oturum henüz yüklenmediyse (açılışta kabuk belirteci vermeden önce
	// yardımcının durumu değişebilir) istek atılmaz. Yoksa "oturum kapandı"
	// olayı doğar ve kabuk sağlam oturum dosyasını siler (#1079).
	if !r.Client.SignedIn() {
		return
	}
	stats := beatStats{WatchStats: r.Watcher.Stats()}
	r.mu.Lock()
	stats.SGKMap = r.sgkMap
	stats.LucaMap = r.lucaMap
	fn := r.helperFn
	r.mu.Unlock()
	if fn != nil {
		hs := fn()
		stats.Helper = &hs
	}
	info, err := r.Client.Heartbeat(ctx, snap.AgentUUID, r.Version, stats)
	if agentRevoked(err) {
		// Ajan ofisten geri alındı: yeniden kayıt kullanıcı girişini bekler.
		_ = r.State.Update(func(d *stateData) { d.AgentUUID = "" })
		r.emit("agent.revoked", nil)
		go r.Stop()
	}
	if errors.Is(err, ErrSignedOut) {
		r.emit("auth.signed_out", nil)
		go r.Stop()
	}
	r.mu.Lock()
	if err != nil {
		r.beatError, r.beatCode = err.Error(), beatCode(err)
	} else {
		r.beatError, r.beatCode = "", ""
		r.lastBeat = time.Now().UTC()
	}
	r.mu.Unlock()
	if err == nil {
		r.setInterval(info.HeartbeatSeconds)
		r.emit("agent.heartbeat", map[string]string{"status": info.Status})
	}
}

func (r *Runtime) scanLoop(ctx context.Context) {
	t := time.NewTicker(ScanInterval)
	defer t.Stop()
	prev := r.Watcher.Stats()
	for {
		r.Watcher.Scan(ctx, time.Now())
		// Ofisteki görünüm sonraki heartbeat'i (5 dk) beklemesin: izlenen
		// klasör, yüklenen ya da hatalı sayısı değişince hemen bildir (#284).
		if cur := r.Watcher.Stats(); statsChanged(prev, cur) {
			signal(r.kick)
			prev = cur
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-r.rescan:
		}
	}
}

func (r *Runtime) live() bool { return r.Live != nil && r.Live() }

func (r *Runtime) transferLoop(ctx context.Context) {
	for {
		r.Transfers.Run(ctx)
		wait := TransferInterval
		if r.live() {
			wait = liveTransferInterval
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		case <-r.transferNow:
		}
	}
}

// RunTransfers aktarım turunu hemen başlatır.
func (r *Runtime) RunTransfers() { signal(r.transferNow) }

// AddTarget bir mükellef + program için aktarım klasörü tanımlar; aynı
// mükellef ve programın eski klasörünün yerine geçer.
func (r *Runtime) AddTarget(path, engagementUUID, driver, taxpayerTitle string) (TransferTarget, error) {
	path = filepath.Clean(strings.TrimSpace(path))
	if !filepath.IsAbs(path) {
		return TransferTarget{}, rpc.Errorf("FOLDER_NOT_FOUND", "klasör yolu mutlak olmalı")
	}
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		return TransferTarget{}, rpc.Errorf("FOLDER_NOT_FOUND", "klasör bulunamadı")
	}
	if strings.TrimSpace(engagementUUID) == "" {
		return TransferTarget{}, rpc.Errorf("CLIENT_NEEDED", "mükellef seçilmeli")
	}
	if _, ok := TransferDrivers[driver]; !ok {
		return TransferTarget{}, errors.New("program Luca ya da Zirve olmalı")
	}
	tg := TransferTarget{Path: path, EngagementUUID: engagementUUID, Driver: driver, TaxpayerTitle: strings.TrimSpace(taxpayerTitle)}
	err = r.State.Update(func(d *stateData) {
		for i := range d.Targets {
			if d.Targets[i].EngagementUUID == engagementUUID && d.Targets[i].Driver == driver {
				d.Targets[i] = tg
				return
			}
		}
		d.Targets = append(d.Targets, tg)
	})
	if err == nil {
		signal(r.transferNow)
	}
	return tg, err
}

// RemoveTarget mükellef + programın aktarım klasörünü kaldırır.
func (r *Runtime) RemoveTarget(engagementUUID, driver string) error {
	return r.State.Update(func(d *stateData) {
		out := d.Targets[:0]
		for _, t := range d.Targets {
			if t.EngagementUUID != engagementUUID || t.Driver != driver {
				out = append(out, t)
			}
		}
		d.Targets = out
	})
}

// AddWatch bir klasörü izlemeye alır.
func (r *Runtime) AddWatch(path, engagementUUID, label, taxpayerTitle string) (Watch, error) {
	path = filepath.Clean(strings.TrimSpace(path))
	if !filepath.IsAbs(path) {
		return Watch{}, rpc.Errorf("FOLDER_NOT_FOUND", "klasör yolu mutlak olmalı")
	}
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		return Watch{}, rpc.Errorf("FOLDER_NOT_FOUND", "klasör bulunamadı")
	}
	if strings.TrimSpace(engagementUUID) == "" {
		return Watch{}, rpc.Errorf("CLIENT_NEEDED", "mükellef seçilmeli")
	}
	w := Watch{Path: path, EngagementUUID: engagementUUID, Label: strings.TrimSpace(label), TaxpayerTitle: strings.TrimSpace(taxpayerTitle)}
	err = r.State.Update(func(d *stateData) {
		for i := range d.Watches {
			if d.Watches[i].Path == path {
				d.Watches[i] = w
				return
			}
		}
		d.Watches = append(d.Watches, w)
	})
	if err == nil {
		signal(r.rescan)
	}
	return w, err
}

// RemoveWatch klasörü izlemeden çıkarır.
func (r *Runtime) RemoveWatch(path string) error {
	path = filepath.Clean(strings.TrimSpace(path))
	err := r.State.Update(func(d *stateData) {
		out := d.Watches[:0]
		for _, w := range d.Watches {
			if w.Path != path {
				out = append(out, w)
			}
		}
		d.Watches = out
	})
	if err == nil {
		signal(r.rescan)
	}
	return err
}

func statsChanged(a, b WatchStats) bool {
	return a.Folders != b.Folders || a.Uploaded != b.Uploaded || a.Failed != b.Failed || a.LastError != b.LastError
}
