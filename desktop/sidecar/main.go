// Command hakan-sidecar, masaüstü uygulamasının (Tauri kabuğu) yanında
// çalışan Go sürecidir (docs/01 §4.2, D5). Kabuk onu Tauri sidecar olarak
// başlatır ve stdin/stdout üzerinden satır tabanlı JSON ile konuşur
// (bkz. rpc paketi). İş mantığı burada; Rust kabuk ince kalır.
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/agent"
	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/gateway"
	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/guide"
	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/helper"
	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/live"
	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/methods"
	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/rpc"
)

// Derlemede -ldflags "-X main.version=… -X main.commit=…" ile doldurulur.
// defaultBaseURL, sürüm derlemesinde HAKAN_API_BASE_URL'den gelir
// (scripts/build-sidecar.mjs); kullanıcı adres girmediyse önerilir.
var (
	version        = "dev"
	commit         = "none"
	defaultBaseURL = ""
)

func main() {
	showVersion := flag.Bool("version", false, "sürümü yaz ve çık")
	dataDir := flag.String("data-dir", "", "ajan durum dizini (kabuk uygulama veri dizinini verir)")
	flag.Parse()
	info := methods.NewInfo(version, commit)
	if *showVersion {
		fmt.Printf("hakan-sidecar %s (%s) %s/%s\n", info.Version, info.Commit, info.OS, info.Arch)
		return
	}

	// stdout protokole ayrıldı; günlükler stderr'e.
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	srv := rpc.NewServer(os.Stdout)
	methods.Register(srv, info, nil)

	dir := *dataDir
	if dir == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			log.Error("veri dizini bulunamadı", "err", err)
			os.Exit(1)
		}
		dir = filepath.Join(base, "app.hakan.desktop")
	}
	rt, err := agent.NewRuntime(dir, version, func(name string, data any) {
		if err := srv.Emit(name, data); err != nil {
			log.Warn("olay yazılamadı", "event", name, "err", err)
		}
	})
	if err != nil {
		log.Error("ajan durumu yüklenemedi", "err", err)
		os.Exit(1)
	}
	defer rt.Stop()
	rt.DefaultBaseURL = defaultBaseURL
	// Anlık bağlantı (#1034): sunucudaki değişiklik beklenmeden öğrenilir.
	// Kurulamazsa her şey bugünkü gibi yoklamayla yürür.
	follower := &live.Follower{API: rt.Client, Log: log, AgentUUID: func() string {
		if !rt.Client.SignedIn() {
			return ""
		}
		return rt.State.Snapshot().AgentUUID
	}}
	rt.Live = follower.Connected
	methods.RegisterAgent(srv, rt)
	methods.RegisterSources(srv)

	// Luca yardımcısı (tasarım masaustu-luca-sgk, adım 2): kullanıcı
	// "Yardımcıyı aç" diyene ya da bu bilgisayarı aktarıcı yapana kadar
	// tarayıcı açılmaz, görev yoklanmaz.
	lucaMap, err := helper.DefaultLucaMap()
	if err != nil {
		log.Error("Luca ekran haritası okunamadı", "err", err)
		os.Exit(1)
	}
	helperState, err := helper.LoadLocalState(dir)
	if err != nil {
		log.Error("yardımcı durumu yüklenemedi", "err", err)
		os.Exit(1)
	}
	lucaHelper := helper.New(lucaMap, helper.Options{
		ProfileDir: filepath.Join(dir, "helper-profile"),
		ActionGap:  1500 * time.Millisecond,
	}, nil)
	// Web panel yer tutucu Luca haritasını heartbeat'ten görür ve Luca
	// görevinde elle yolu (dosyayı indir) gösterir.
	if mi := lucaHelper.MapInfo(); mi.Version != "" {
		rt.SetLucaMap(mi.Version, mi.Placeholder)
	} else {
		rt.SetLucaMap(lucaMap.Version, lucaMap.Placeholder)
	}
	runner := helper.NewRunner(lucaHelper, helper.TaskClient{T: rt.Client}, helperState, func() string {
		if !rt.Client.SignedIn() {
			return ""
		}
		return rt.State.Snapshot().AgentUUID
	}, dir, func(st helper.RunnerStatus) {
		if err := srv.Emit("helper", st); err != nil {
			log.Warn("olay yazılamadı", "event", "helper", "err", err)
		}
	})
	defer runner.Disable()
	// Heartbeat'te yardımcı durumu (panel: "Ekran tanıtma açık", "Sırada"
	// nedenleri). Durum değişince heartbeat beklemeden gider.
	helperStat := func() agent.HelperStat {
		hb := runner.HeartbeatState()
		return agent.HelperStat{
			Enabled: hb.Enabled, DiscoveryActive: hb.Discovery, LoginWait: hb.LoginWait,
			MapPlaceholder: hb.Placeholder, BrowserOpen: hb.BrowserOpen, LastError: hb.LastError,
			LoginRequired: hb.LoginRequired,
		}
	}
	rt.SetHelperState(helperStat)
	var beatMu sync.Mutex
	lastStat := helperStat()
	runner.Emit = func(st helper.RunnerStatus) {
		if err := srv.Emit("helper", st); err != nil {
			log.Warn("olay yazılamadı", "event", "helper", "err", err)
		}
		now := helperStat()
		beatMu.Lock()
		changed := now != lastStat
		lastStat = now
		beatMu.Unlock()
		if changed {
			go rt.Beat(ctx)
		}
	}
	methods.RegisterHelper(srv, runner)
	// Luca ara katmanı (gateway): imzalı zarf. Bugün kabuk bu yöntemleri ön yüze
	// açmaz; tarayıcı uzantısı aynı zarfı kullanacak.
	keys, err := gateway.LoadKeys(dir)
	if err != nil {
		log.Error("Luca ara katmanının anahtarı okunamadı", "err", err)
		os.Exit(1)
	}
	methods.RegisterGateway(srv, &gateway.Server{
		Client: &gateway.Client{Page: helper.LucaPage{H: lucaHelper, Enter: runner.EnterLuca}},
		Keys:   keys,
		Audit:  gateway.AuditFile(dir),
	})
	// "Neler yapabiliyorum?" (#1036): Gösterim örnek Luca'da ve ayrı geçici
	// profilde, Kontrol ve Gerçek günlük yardımcıda çalışır.
	tour := &guide.Guide{Luca: runner, Dir: dir}
	defer tour.Close()
	methods.RegisterGuide(srv, tour)
	// SGK e-Borcu Yoktur (sözleşme 1.7): ayrı tarayıcı profili; Luca
	// çalıştırıcısı açıkken SGK görevlerini yoklar. Harita placeholder iken
	// görev almaz.
	sgkMap, err := helper.DefaultSGKMap()
	if err != nil {
		log.Error("SGK ekran haritası okunamadı", "err", err)
		os.Exit(1)
	}
	// Web panel yer tutucu haritayı heartbeat'ten görür ("SGK ekranlarını tanıt").
	rt.SetSGKMap(sgkMap.Version, sgkMap.Placeholder)
	sgkHelper := helper.New(sgkMap.BrowserMap(), helper.Options{
		ProfileDir: filepath.Join(dir, "helper-profile-sgk"),
		ActionGap:  1500 * time.Millisecond,
	}, nil)
	defer sgkHelper.Close()
	// "SGK ekranlarını tanıt" aynı SGK profilinde ve sgk.json alanlarında okur.
	runner.SetSGKHelper(sgkHelper)
	sgkRunner := helper.NewSGKRunner(sgkHelper, sgkMap, helper.TaskClient{T: rt.Client}, func() string {
		if !rt.Client.SignedIn() {
			return ""
		}
		return rt.State.Snapshot().AgentUUID
	}, func() bool {
		// Ekran tanıtma (keşif) açıkken SGK görevi de alınmaz.
		st := runner.Status()
		return st.Enabled && st.Discovery == nil
	}, func(st helper.SGKStatus) {
		if err := srv.Emit("helper_sgk", st); err != nil {
			log.Warn("olay yazılamadı", "event", "helper_sgk", "err", err)
		}
	})
	// Şifre reddedildi: kabuk işareti şifre kasasındaki dizine yazar.
	sgkRunner.OnReject = func(engagementUUID, suffix string) {
		_ = srv.Emit("helper.sgk_rejected", map[string]string{"engagement_uuid": engagementUUID, "sicil_suffix": suffix})
	}
	// SGK sonuçları da Luca'nın yerel kuyruğuna yazılır (denetim O6).
	sgkRunner.State = helperState
	runner.Live, sgkRunner.Live = follower.Connected, follower.Connected
	go sgkRunner.Loop(ctx)
	// Ekran haritaları sunucudan sürümlü iner (helper/mapupdate.go); gömülü
	// harita yedektir, görev sürerken harita değişmez.
	maps := &helper.MapUpdater{
		API: helper.TaskClient{T: rt.Client}, Dir: dir,
		Ready: func() bool { return rt.Client.SignedIn() && rt.State.Snapshot().AgentUUID != "" },
		Luca:  lucaHelper, LucaEmbedded: lucaMap, SGK: sgkRunner, SGKEmbedded: sgkMap,
		OnChange: func(site string, mi helper.MapInfo) {
			if site == helper.MapSiteSGK {
				rt.SetSGKMap(mi.Version, mi.Placeholder)
				_ = srv.Emit("helper_sgk", sgkRunner.Status())
				return
			}
			rt.SetLucaMap(mi.Version, mi.Placeholder)
			_ = srv.Emit("helper", runner.Status())
		},
	}
	go maps.Loop(ctx)
	methods.RegisterSGK(srv, sgkRunner)
	// Görevin kendi adım bildirimi de olay doğurur; peş peşe olaylar birleşir.
	tasks := live.Nudge{Gap: 2 * time.Second, Fn: func() { runner.Nudge(); sgkRunner.Kick() }}
	beat := live.Nudge{Gap: 5 * time.Second, Fn: func() { rt.Beat(ctx) }}
	office := live.Nudge{Gap: 2 * time.Second, Fn: func() { runner.RefreshOffice(ctx); tasks.Call() }}
	follower.OnEvent = func(event string) {
		switch event {
		case live.TasksChanged:
			tasks.Call()
		case live.TransfersChanged:
			rt.RunTransfers()
		case live.SettingsChanged:
			office.Call()
		case live.AgentsChanged:
			// Bilgisayarın kaydı kaldırıldıysa oturum hemen kapanır.
			beat.Call()
		case live.Resync:
			office.Call()
			beat.Call()
			rt.RunTransfers()
		}
	}
	follower.OnState = func(connected bool) {
		_ = srv.Emit("live", map[string]bool{"connected": connected})
	}
	go follower.Loop(ctx)
	// Aktarıcı bilgisayar: ayar açıksa yoklama hemen (pencere gizliyken de)
	// başlar; tarayıcı ilk görevde açılır. Ofis izni yoksa görev alınmaz.
	// Kullanıcı "Yardımcıyı aç"a basmış ve kapatmamışsa (sidecar çöküp
	// kabuk yeniden başlattıysa da) yoklama sürer.
	if helperState.AlwaysOn() || helperState.HelperOn() {
		runner.EnableBackground()
	}
	if err := srv.Emit("ready", info); err != nil {
		log.Error("ready olayı yazılamadı", "err", err)
		os.Exit(1)
	}
	serveErr := srv.Serve(ctx, os.Stdin)
	// Uygulama kapanıyor: ofis paneli bilgisayarı hemen "bağlı değil" görsün
	// (#1034). Önce heartbeat durur, sonra haber gider.
	rt.Stop()
	rt.SignOff()
	if serveErr != nil {
		log.Error("protokol okunamadı", "err", serveErr)
		os.Exit(1)
	}
}
