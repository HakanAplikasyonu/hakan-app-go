// Package workerapp builds and runs the background worker: every queue
// handler and every scheduled sweep. cmd/worker runs it as its own process
// (production); cmd/server runs the same one inside the API when
// QUEUE_WORKER_INPROCESS is on (local, e2e), so the two cannot drift (#461).
package workerapp

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/cache"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/config"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	accountrulesmodule "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/accountrules"
	accountrulesrepository "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/accountrules/repository"
	accountrulesusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/accountrules/usecase"
	agentslive "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/agents/live"
	agentsusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/agents/usecase"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/agenttasks"
	aimodule "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/ai"
	airepository "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/ai/repository"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/automation"
	bankcoverage "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking/coverage"
	bulkusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/bulk/usecase"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/communication"
	doctasksmodule "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/doctasks"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/entegrator"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/exchangerates"
	exportusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/exports/usecase"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/foreigninvoices"
	importusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/imports/usecase"
	invoiceupload "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/upload"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/ledgers"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/legislation"
	logsusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/logs/usecase"
	notifmodule "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/notifications"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/notifications/providers"
	notifusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/notifications/usecase"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/officedash"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/officialnotices"
	periodsrepository "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/periods/repository"
	receiptsextract "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/extract"
	receiptsusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/usecase"
	reconciliationmodule "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/reconciliation"
	reportsmodule "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/reports"
	reviewrepository "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/review/repository"
	reviewusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/review/usecase"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/sgknotices"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/sources/easytrade"
	vatnotice "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/vatforecast/notice"
	vatreportrules "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/vatforecast/reportrules"
	vatforecastrepository "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/vatforecast/repository"
	vatforecastusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/vatforecast/usecase"
	vatwatch "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/vatforecast/watch"
	warningsconnections "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/connections"
	warningscontrols "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/controls"
	warningsengine "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/engine"
	warningsrepository "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/repository"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/activity"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/bulkengine"
	bulkadapters "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/bulkengine/adapters"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/crypto"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/egress"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/events"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/ioengine"
	ioadapters "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/ioengine/adapters"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/mail"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/outbox"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rls"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/searchengine"
	searchadapters "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/searchengine/adapters"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/secrets"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/storage"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/queue"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/realtime"
)

// Run serves the queues of cfg.Queue.WorkerPool until ctx ends. pool and the
// logger belong to the caller.
func Run(ctx context.Context, cfg config.Config, log *slog.Logger, pool *pgxpool.Pool) error {
	store, err := storage.NewFromConfig(ctx, cfg.Storage)
	if err != nil {
		return fmt.Errorf("storage_init_failed: %w", err)
	}

	var publisher realtime.Publisher
	if cfg.Centrifugo.Enabled {
		publisher = realtime.NewCentrifugoClient(cfg.Centrifugo)
	} else {
		publisher = realtime.NoopPublisher{}
	}

	// Masaüstü ile anlık haberleşme (#1034): değişiklikler Centrifugo'ya
	// yayınlanır. Sabit IP'li çalışan yalnız kendi işini yapar.
	if cfg.Centrifugo.Enabled && cfg.Queue.WorkerPool != queue.PoolFixedEgress {
		b := agentslive.New(pool, publisher, log)
		// Kopan bilgisayar panelde saniyeler içinde "bağlı değil" görünür.
		if c, ok := publisher.(*realtime.CentrifugoClient); ok && c != nil {
			b = b.WithPresence(c)
		}
		go b.Run(ctx)
	}

	queries := database.NewQueries(pool)
	mailer := mail.NewSMTPSender(cfg.SMTP)
	// İletişim merkezi (#780): SMS bildirimleri ve NetGSM iletim raporu
	// taraması aynı servisten (dakikada 40 istek sınırı ortak).
	commSvc := communication.NewFromConfig(pool, cfg.Encryption.SecretsKeyring, cfg.Encryption.SecretsActiveKeyID, cfg.Encryption.Key, mailer, log).
		WithTracking(communication.TrackingFromConfig(cfg))
	provs := []providers.Provider{
		providers.InappProvider{},
		providers.NewEmailProvider(mailer, cfg.Auth.FrontendURL, cfg.Encryption.Key),
		providers.RealtimeProvider{Pub: publisher},
		communication.SMSProvider{Svc: commSvc},
		providers.NoopProvider{Name: "push", Log: log},
	}
	secretBox, err := crypto.NewSecretBox(cfg.Encryption.Key)
	if err != nil {
		return fmt.Errorf("encryption_init_failed: %w", err)
	}
	notifSvc := notifusecase.New(queries, nil, provs, log).WithSecretBox(secretBox)
	notifSvc.WithVAPID(notifusecase.VAPIDConfig{
		PublicKey:  cfg.VAPID.PublicKey,
		PrivateKey: cfg.VAPID.PrivateKey,
		Subject:    cfg.VAPID.Subject,
	})
	notifSvc.WithExpo(notifusecase.ExpoConfig{AccessToken: cfg.Expo.AccessToken})

	eventBus := events.NewBus(log)
	notifmodule.RegisterEventHandlers(eventBus, notifSvc, log)
	// Otomasyon kuralları (#780 C): KDV olayları (vat.*) kural çalışmasına
	// dönüşür; takvim / olay taraması ve gönderim dakikalık işte.
	automationSvc := automation.New(pool, commSvc, notifSvc, cfg.Auth.FrontendURL, log).
		WithGate(automation.TemplateForeignInvoices, foreigninvoices.New(database.QueriesFor(pool)).Enabled)
	automationSvc.RegisterEventHandlers(eventBus, pool)
	outboxStore := outbox.NewStore(pool, queries)
	outboxPub := outbox.NewPublisher(outboxStore, eventBus, log)
	outboxStop := outboxPub.StartRun(ctx)
	defer outboxStop()

	activityRec := activity.NewRecorder(queries, log)
	ioReg := ioengine.NewRegistry(
		ioadapters.NewUsers(queries),
		ioadapters.NewRoles(queries),
		ioadapters.NewNotifications(queries),
		ioadapters.NewActivity(queries),
	)
	exportSvc := exportusecase.New(queries, store, ioReg, nil, notifSvc, activityRec, log)
	importSvc := importusecase.New(queries, store, ioReg, nil, notifSvc, activityRec, log)
	bulkReg := bulkengine.NewRegistry(
		bulkadapters.NewUsers(queries),
		bulkadapters.NewRoles(queries),
	)
	bulkSvc := bulkusecase.New(queries, bulkReg, nil, notifSvc, activityRec, cfg.Bulk, log)
	logsSvc := logsusecase.New(queries)
	searchReg := searchengine.NewRegistry(
		searchadapters.NewUsers(queries),
		searchadapters.NewRoles(queries),
	)
	searchClient := searchengine.NewClient(cfg.Search, log)
	searchIndexer := searchengine.NewIndexer(searchClient, searchReg, nil, log)
	// Deliveries run inline here; mobile pushes go through the queue (retries).
	queueClient := queue.NewClient(cfg.Redis)
	defer func() { _ = queueClient.Close() }()
	notifSvc.WithPushQueue(queueClient)
	// Entegratör senkronu (#40): bağlantı kimlik bilgileri sır kasasında.
	// Anahtar halkası geçersizse diğer işler sürer; senkron ErrNoCredentials verir.
	var vault secrets.Vault
	if keyring, err := secrets.ParseKeyring(cfg.Encryption.SecretsKeyring, cfg.Encryption.SecretsActiveKeyID, cfg.Encryption.Key); err != nil {
		log.Warn("secrets_keyring_invalid", "error", err)
	} else {
		vault = secrets.New(keyring, secrets.NewPGStore(db.New(pool)))
	}
	// Sabit çıkış IP'si (#45): entegratör çağrıları fixed-egress havuzunda,
	// EGRESS_PROXY_URL varsa o vekil üzerinden çıkar. IP denetimi de aynı
	// istemciyi kullanır, böylece denetlenen yol entegratörün gördüğü yoldur.
	egressCfg := egress.Config{
		ProxyURL: cfg.Egress.ProxyURL, ExpectedIPs: cfg.Egress.ExpectedIPs,
		CheckURL: cfg.Egress.CheckURL, CheckInterval: cfg.Egress.CheckInterval,
		ProxyHosts: cfg.Egress.ProxyHosts,
	}
	egressHTTP, err := egressCfg.HTTPClient(0)
	if err != nil {
		return fmt.Errorf("egress_config_invalid: %w", err)
	}
	egressRedis, err := cache.NewRedisClient(ctx, cfg.Redis)
	if err != nil {
		log.Warn("egress_status_store_unavailable", "error", err)
	}
	egressChecker := egress.NewChecker(egressCfg, egressHTTP, egress.NewStore(egressRedis, cfg.App.Env))
	if cfg.Queue.WorkerPool != queue.PoolGeneral && len(egressCfg.Normalize().ExpectedIPs) == 0 {
		log.Warn("egress_expected_ips_empty", "detail", "EGRESS_EXPECTED_IPS is empty: the IP check records the IP but cannot alarm")
	}
	entegratorSvc := entegrator.New(pool, vault, store, entegrator.Config{HTTP: egressHTTP}, log).
		// Kilitli döneme çekilen belge yazılmaz, değişiklik talebine düşer (#1053).
		WithPeriodGuard(periodsrepository.NewRecurringGuard())
	// Mevzuat akışı (#1167): Resmî Gazete fihristi egress istemcisiyle
	// (EGRESS_PROXY_HOSTS'ta www.resmigazete.gov.tr) çekilir; AI notu
	// burada yazılmaz (ofis istediğinde, ofisin hesabına).
	var legislationFetch func(ctx context.Context) (int, error)
	if cfg.Legislation.Fetch {
		legislationFetch = legislation.New(pool, legislation.Client{HTTP: egressHTTP, BaseURL: cfg.Legislation.BaseURL},
			nil, legislation.Config{BaseURL: cfg.Legislation.BaseURL}, log).Fetch
	}
	ratesSvc := exchangerates.New(database.QueriesFor(pool), exchangerates.Client{HTTP: egressHTTP})
	// Zamanlanmış Easytrade senkronu (#385): kasa yoksa tarama boş döner.
	easytradeSvc := easytrade.NewService(pool, vault, cfg.Easytrade.BaseURL, nil).
		// Fişten KDV oranı okuma (#780): okuyucu fotoğraf yüklemesiyle aynı
		// (AI çağrısı görseldeki kişisel veriyi maskeler, KVKK).
		WithReceiptReader(receiptsextract.New(aimodule.NewService(cfg.AI,
			airepository.NewPostgres(queries).WithLedgerPool(pool), log))).
		WithReceiptQueue(func(_ context.Context, taxpayerID int64, id uuid.UUID) error {
			return queue.EnqueueEasytradeReceipts(queueClient, queue.EasytradeSyncPayload{TaxpayerID: taxpayerID, ConnectionUUID: id})
		})

	// Yükleme sonrası hesap kodu önerileri (#319): UBL işi bitince ayrı bir
	// kuyruk işi; kurala uyan kalemler inceleme kuyruğuna düşmeden uygulanır.
	reviewSvc := reviewusecase.New(reviewrepository.New(pool, queries)).
		Register(accountrulesusecase.Kind, accountrulesrepository.Applier{})
	autoSuggest := accountrulesmodule.RunAutoSuggest(pool,
		accountrulesusecase.New(accountrulesrepository.New(pool, queries), reviewSvc), log)
	ublUpload := invoiceupload.New(pool, store, nil, log)
	// Her yoldan gelen fatura (UBL, e-Fatura çekme, Excel, kaynaklar) işlem
	// bitince öneri işine düşer (#1167).
	suggestTrigger := accountrulesmodule.NewTrigger(queueClient, autoSuggest, log)

	worker := queue.NewWorker(cfg, log, notifSvc.Deliver).
		WithExport(exportSvc.ProcessExport).
		WithImport(importSvc.ProcessImport).
		WithBulk(bulkSvc.ProcessBulk).
		WithUBLUpload(ublUpload.Process).
		WithAccountSuggest(autoSuggest).
		WithTaskWrap(func(ctx context.Context, next func(context.Context) error) error {
			ctx, flush := suggestTrigger.Collect(ctx)
			defer flush()
			return next(ctx)
		}).
		// The two sweeps scan every office: deliberate row level security
		// bypass (issue #166).
		WithDocTaskReminders(systemCount(pool, "doctasks: reminders across offices", doctasksmodule.New(pool, store, notifSvc,
			doctasksmodule.Config{FrontendURL: cfg.Auth.FrontendURL}, log).
			WithChannels(doctasksmodule.CommunicationChannels{Svc: commSvc}).SendRemindersCount)).
		// e-Tebligat hatırlatmaları (#955): son günden 7, 3 ve 1 gün önce.
		WithOfficialNoticeReminders(systemCount(pool, "officialnotices: reminders across offices",
			officialnotices.New(pool, store, notifSvc, cfg.Auth.FrontendURL, log).SendReminders)).
		// Ay başı otomatik ekstre talebi (#780): ayarı açık ofislerde
		// geçen ayın eksik ekstreleri 1–5'inde kendiliğinden istenir.
		WithStatementAutoRequests(systemCount(pool, "bank coverage: monthly statement requests across offices", func(ctx context.Context) (int, error) {
			q := database.NewQueries(pool)
			docs := doctasksmodule.New(pool, store, notifSvc, doctasksmodule.Config{FrontendURL: cfg.Auth.FrontendURL}, log).
				WithChannels(doctasksmodule.CommunicationChannels{Svc: commSvc})
			return bankcoverage.New(q, docs).AutoRequest(ctx, q)
		})).
		// Ay başı otomatik belge talebi (#780): Z raporu, masraf fişi ve
		// kâğıt alış faturası, her biri kendi ofis ayarıyla.
		WithMonthlyDocAutoRequests(systemCount(pool, "doctasks: monthly document requests across offices", doctasksmodule.New(pool, store, notifSvc,
			doctasksmodule.Config{FrontendURL: cfg.Auth.FrontendURL}, log).
			WithChannels(doctasksmodule.CommunicationChannels{Svc: commSvc}).AutoRequestMonthly)).
		WithBlockerAlerts(systemCount(pool, "officedash: blocker alerts across offices", (&officedash.Alerts{
			Q: database.NewQueries(pool), Notifier: notifSvc, FrontendURL: cfg.Auth.FrontendURL, Log: log,
		}).SendBlockerAlerts)).
		WithAgentsOfflineSweep(systemCount(pool, "agents: offline sweep across offices",
			agentsusecase.New(database.NewQueries(pool), notifSvc, cfg.Auth.FrontendURL, log).SweepOfflineCount)).
		// SGK güvenlik kodu (luca-ajan-sozlesme 1.7): 5 dakikası dolan kod
		// resimleri bütün ofislerde silinir, görevin süresi dolar.
		WithSGKCaptchaSweep(systemCount(pool, "agenttasks: SGK security codes across offices",
			agenttasks.New(pool, nil).WithSGK(notifSvc, nil, cfg.Auth.FrontendURL, log).SweepSGKCaptchas)).
		// Ajanı sessiz kalan yardımcı görevleri (denetim K5) bütün ofislerde
		// biter; takılı görev bilgisayarın diğer görevlerini kilitlemez.
		// Yardımcının 10 dakikada almadığı görev "Yardımcı almadı" olur.
		WithStaleAgentTasksSweep(systemCount(pool, "agenttasks: silent helper tasks across offices",
			func(ctx context.Context) (int, error) {
				svc, now := agenttasks.New(pool, nil), time.Now()
				n, err := svc.SweepStaleTasks(ctx, now)
				if err != nil {
					return n, err
				}
				m, err := svc.SweepUntakenTasks(ctx, now)
				return n + m, err
			})).
		// Arka planda otomatik Luca aktarımı (tasarım 7): ayarı açık
		// mükelleflerde, yardımcı çevrimiçiyken ön kontrolden geçen onaylı
		// aktarım açılır; durma kuralları askıya alır.
		WithLucaAutoExportSweep(systemCount(pool, "agenttasks: Luca auto export across offices",
			func(ctx context.Context) (int, error) {
				return agenttasks.New(pool, nil).SweepAutoExports(ctx, time.Now())
			})).
		// Okuması takılan fişler (#780): bütün ofisler; servis kendi gerekçeli
		// satır güvenliği atlamasını açar (başarısızlıklar bir işlemde,
		// bildirimler ayrı işlemlerde).
		WithStaleReceiptReads(func(ctx context.Context) (int, error) {
			return receiptsusecase.New(pool, nil, nil, nil, nil, log).
				WithNotifier(notifSvc, cfg.Auth.FrontendURL).SweepStaleReads(ctx, time.Now())
		}).
		// Bağlantı sağlığı uyarıları (#669 K): bütün ofisler (gerekçeli satır
		// güvenliği atlaması).
		WithConnectionWarnings(systemCount(pool, "warnings: connection health across offices",
			connectionWarnings(database.NewQueries(pool)).Sweep)).
		// SGK işe giriş / işten çıkış bildirgesi süreleri (denetim-sgk A2):
		// bütün ofisler (gerekçeli satır güvenliği atlaması).
		WithSgkNoticeWarnings(systemCount(pool, "warnings: SGK notice deadlines across offices",
			sgkNoticeWarnings(database.NewQueries(pool)).Sweep)).
		// e-Defter berat son günü (#1167): bütün ofisler (gerekçeli satır
		// güvenliği atlaması).
		WithEDefterWarnings(systemCount(pool, "warnings: e-defter berat deadlines across offices",
			edefterWarnings(database.NewQueries(pool)).Sweep)).
		// Fatura risk uyarıları (olağandışı tutar, yeni cariye yüksek tutar,
		// dönem dışı): son gelen faturaların dönemlerinde müşavir kontrolleri,
		// bütün ofisler (gerekçeli satır güvenliği atlaması).
		WithInvoiceControls(systemCount(pool, "warnings: invoice controls across offices",
			func(ctx context.Context) (int, error) {
				return invoiceControls(database.NewQueries(pool)).Sweep(ctx, time.Now().Add(-warningscontrols.SweepLookback))
			})).
		WithEntegratorSync(func(ctx context.Context, p queue.EntegratorSyncPayload) error {
			if p.Scheduled {
				return entegratorSvc.RunScheduledTask(ctx, p.TaxpayerID, p.ConnectionUUID, p.Kind)
			}
			return entegratorSvc.RunTask(ctx, p.TaxpayerID, p.ConnectionUUID, p.Kind)
		}).
		// Düzenli entegratör senkronu (çapraz denetim A1): saatlik artımlı
		// çekim ve gece taraması İşNet/EDM bağlantılarını bütün ofislerde
		// tarar (gerekçeli satır güvenliği atlaması); çalışmalar sabit IP'li
		// havuzda.
		WithEntegratorSchedule(
			systemCount(pool, "entegrator: due connections across offices", func(ctx context.Context) (int, error) {
				return entegratorSvc.EnqueueDue(ctx, enqueueScheduledEntegrator(queueClient))
			}),
			systemCount(pool, "entegrator: nightly scan across offices", func(ctx context.Context) (int, error) {
				return entegratorSvc.EnqueueNightly(ctx, enqueueScheduledEntegrator(queueClient))
			})).
		WithEasytrade(
			// The sweep scans every office: deliberate row level security bypass.
			systemCount(pool, "easytrade: due connections across offices", func(ctx context.Context) (int, error) {
				return easytradeSvc.EnqueueDue(ctx, func(_ context.Context, taxpayerID int64, id uuid.UUID) error {
					return queue.EnqueueEasytradeSync(queueClient, queue.EasytradeSyncPayload{TaxpayerID: taxpayerID, ConnectionUUID: id})
				})
			}),
			func(ctx context.Context, p queue.EasytradeSyncPayload) error {
				return easytradeSvc.RunTask(ctx, p.TaxpayerID, p.ConnectionUUID)
			}).
		WithEasytradeReceipts(func(ctx context.Context, p queue.EasytradeSyncPayload) error {
			return easytradeSvc.RunReceiptsTask(ctx, p.TaxpayerID, p.ConnectionUUID)
		}).
		// Mükellef raporu e-postaları (#386): kuyruğa alınan gönderimler,
		// bütün ofisler (gerekçeli satır güvenliği atlaması).
		// Önce günü gelen zamanlanmış raporlar kuyruğa yazılır, sonra
		// kuyruk gönderilir.
		// Mutabakat mektupları (#389) aynı dakikalık taramada gönderilir.
		WithVATWatch(vatSweeps(vatWatch(pool, notifSvc, outboxStore, cfg.Auth.FrontendURL, log),
			vatReportRules(pool, notifSvc, outboxStore, cfg.Auth.FrontendURL, log))).
		WithReportDeliveries(systemCount(pool, "reports and reconciliation letters: deliveries across offices",
			mailSweeps(reportSweep(database.NewQueries(pool), mailer, cfg.Auth.FrontendURL, log),
				(&reconciliationmodule.LetterSender{Q: database.NewQueries(pool), Mail: mailer, Log: log,
					Config: reconciliationmodule.LetterConfig{Secret: cfg.Encryption.Key, FrontendURL: cfg.Auth.FrontendURL}}).SendDue))).
		// Otomasyon kuralları (#780 C): bütün ofisler, her çalışma kendi
		// sistem işleminde (gerekçeli satır güvenliği atlaması).
		WithAutomationTick(func(ctx context.Context) (int, error) { return automationSvc.Tick(ctx, pool) }).
		// NetGSM iletim raporu (#780 D): gerçek gönderim kapalıysa ya da ofis
		// deneme modundaysa NetGSM'e istek gitmez.
		WithSmsDeliveryReports(func(ctx context.Context) (int, error) { return commSvc.SweepDeliveryReports(ctx, log) }).
		WithEgressCheck(egressChecker.Run).
		// TCMB günlük döviz kurları (#780): www.tcmb.gov.tr egress
		// istemcisiyle (EGRESS_PROXY_URL / EGRESS_PROXY_HOSTS) çekilir, sonra
		// bütün ofislerin kuru eksik ve otomatik kurlu faturaları doldurulur
		// (gerekçeli satır güvenliği atlaması). Ağ yoksa uyarı günlüğü kalır.
		WithExchangeRates(ratesSvc.Fetch,
			systemCount(pool, "exchange rates: fill invoice rates across offices", ratesSvc.FillAll)).
		WithLegislation(legislationFetch).
		WithLogPurge(logsSvc.ApplyDueRules).
		WithMobilePush(notifSvc.SendMobilePush, notifSvc.ProcessPushReceipts).
		WithSearch(
			searchIndexer.ProcessUpsert,
			searchIndexer.ProcessDelete,
			searchIndexer.ProcessReindex,
		)

	if searchIndexer.Enabled() {
		go searchIndexer.Bootstrap(ctx)
	}

	// The fixed-egress pool runs no schedulers: periodic tasks are scheduled
	// once, by the general (or all) pool, and routed by queue.
	if cfg.Queue.WorkerPool != queue.PoolFixedEgress {
		scheduler, err := queue.StartLogPurgeScheduler(cfg, log)
		if err != nil {
			return fmt.Errorf("log_purge_scheduler_failed: %w", err)
		}
		if err := queue.RegisterPushReceiptsSchedule(scheduler); err != nil {
			return fmt.Errorf("push_receipts_scheduler_failed: %w", err)
		}
		if err := queue.RegisterDocTaskRemindersSchedule(scheduler); err != nil {
			return fmt.Errorf("doc_task_reminders_scheduler_failed: %w", err)
		}
		if err := queue.RegisterStatementAutoRequestsSchedule(scheduler); err != nil {
			return fmt.Errorf("statement_auto_requests_scheduler_failed: %w", err)
		}
		if err := queue.RegisterMonthlyDocAutoRequestsSchedule(scheduler); err != nil {
			return fmt.Errorf("monthly_doc_auto_requests_scheduler_failed: %w", err)
		}
		if err := queue.RegisterBlockerAlertsSchedule(scheduler); err != nil {
			return fmt.Errorf("blocker_alerts_scheduler_failed: %w", err)
		}
		if err := queue.RegisterAgentsOfflineSweepSchedule(scheduler); err != nil {
			return fmt.Errorf("agents_offline_sweep_scheduler_failed: %w", err)
		}
		if err := queue.RegisterSGKCaptchaSweepSchedule(scheduler); err != nil {
			return fmt.Errorf("sgk_captcha_sweep_scheduler_failed: %w", err)
		}
		if err := queue.RegisterStaleAgentTasksSweepSchedule(scheduler); err != nil {
			return fmt.Errorf("stale_agent_tasks_sweep_scheduler_failed: %w", err)
		}
		if err := queue.RegisterLucaAutoExportSweepSchedule(scheduler); err != nil {
			return fmt.Errorf("luca_auto_export_sweep_scheduler_failed: %w", err)
		}
		if err := queue.RegisterStaleReceiptReadsSchedule(scheduler); err != nil {
			return fmt.Errorf("stale_receipt_reads_scheduler_failed: %w", err)
		}
		if err := queue.RegisterConnectionWarningsSchedule(scheduler); err != nil {
			return fmt.Errorf("connection_warnings_scheduler_failed: %w", err)
		}
		if err := queue.RegisterOfficialNoticeRemindersSchedule(scheduler); err != nil {
			return fmt.Errorf("official_notice_reminders_scheduler_failed: %w", err)
		}
		if err := queue.RegisterSgkNoticeWarningsSchedule(scheduler); err != nil {
			return fmt.Errorf("sgk_notice_warnings_scheduler_failed: %w", err)
		}
		if err := queue.RegisterEDefterWarningsSchedule(scheduler); err != nil {
			return fmt.Errorf("edefter_warnings_scheduler_failed: %w", err)
		}
		if err := queue.RegisterInvoiceControlsSchedule(scheduler); err != nil {
			return fmt.Errorf("invoice_controls_scheduler_failed: %w", err)
		}
		if err := queue.RegisterEntegratorSchedule(scheduler); err != nil {
			return fmt.Errorf("entegrator_schedule_failed: %w", err)
		}
		if err := queue.RegisterEasytradeSweepSchedule(scheduler); err != nil {
			return fmt.Errorf("easytrade_sweep_scheduler_failed: %w", err)
		}
		if err := queue.RegisterVATWatchSchedule(scheduler); err != nil {
			return fmt.Errorf("vat_watch_scheduler_failed: %w", err)
		}
		if err := queue.RegisterReportDeliveriesSchedule(scheduler); err != nil {
			return fmt.Errorf("report_deliveries_scheduler_failed: %w", err)
		}
		if err := queue.RegisterAutomationSchedule(scheduler); err != nil {
			return fmt.Errorf("automation_scheduler_failed: %w", err)
		}
		if err := queue.RegisterSmsDeliveryReportsSchedule(scheduler); err != nil {
			return fmt.Errorf("sms_delivery_reports_scheduler_failed: %w", err)
		}
		if err := queue.RegisterExchangeRatesSchedule(scheduler); err != nil {
			return fmt.Errorf("exchange_rates_scheduler_failed: %w", err)
		}
		if err := queue.RegisterLegislationSchedule(scheduler); err != nil {
			return fmt.Errorf("legislation_scheduler_failed: %w", err)
		}
		if err := queue.RegisterEgressCheckSchedule(scheduler, egressCfg.Normalize().CheckInterval); err != nil {
			return fmt.Errorf("egress_check_scheduler_failed: %w", err)
		}
		go func() {
			if err := scheduler.Run(); err != nil {
				log.Error("log_purge_scheduler_stopped", "error", err)
			}
		}()
	}

	log.Info("worker_started",
		"app", cfg.App.Name,
		"env", cfg.App.Env,
		"concurrency", cfg.Queue.Concurrency,
		"pool", cfg.Queue.WorkerPool,
	)

	if n, err := notifSvc.ReclaimStuck(ctx, notifusecase.DefaultStuckProcessingMinutes); err != nil {
		log.Error("notification_reclaim_failed", "error", err)
	} else if n > 0 {
		log.Info("notification_reclaim_completed", "count", n)
	}
	// Queued rows no task ever claimed, incl. those lost before #309.
	if n, err := notifSvc.ReclaimQueued(ctx, queueClient, notifusecase.DefaultOrphanedQueuedMinutes); err != nil {
		log.Error("notification_requeue_failed", "error", err)
	} else if n > 0 {
		log.Info("notification_requeue_completed", "count", n)
	}

	errCh := make(chan error, 1)
	go func() {
		errCh <- worker.Start()
	}()

	select {
	case <-ctx.Done():
		log.Info("worker_shutdown_signal")
		worker.Shutdown()
	case err := <-errCh:
		if err != nil {
			return fmt.Errorf("worker_failed: %w", err)
		}
	}
	log.Info("worker_stopped")
	return nil
}

// reportSweep queues the due scheduled reports, then sends the queue (#386).
func reportSweep(q *db.Queries, m mail.Sender, frontendURL string, log *slog.Logger) func(context.Context) (int, error) {
	sched := &reportsmodule.Scheduler{Q: q, Log: log}
	send := &reportsmodule.Sender{Q: q, Mail: m, Log: log, FrontendURL: frontendURL}
	return func(ctx context.Context) (int, error) {
		if n, err := sched.RunDue(ctx); err != nil {
			return 0, err
		} else if n > 0 {
			log.Info("report_schedules_queued", "queued", n)
		}
		return send.SendDue(ctx)
	}
}

// mailSweeps runs the email sweeps one after the other and adds up what
// they sent.
func mailSweeps(fns ...func(context.Context) (int, error)) func(context.Context) (int, error) {
	return func(ctx context.Context) (int, error) {
		total := 0
		for _, fn := range fns {
			n, err := fn(ctx)
			total += n
			if err != nil {
				return total, err
			}
		}
		return total, nil
	}
}

// vatWatch builds the daily VAT watch (#780 B). Each engagement runs in its
// own rls.System transaction; the queries join it through ctx.
func vatWatch(pool *pgxpool.Pool, n vatwatch.Notifier, ob vatwatch.Outbox, frontendURL string, log *slog.Logger) *vatwatch.Watcher {
	q := database.NewQueries(pool)
	return &vatwatch.Watcher{
		Q: q, VAT: vatService(q), Config: warningsrepository.NewConfig(q), Outbox: ob, Notifier: n,
		FrontendURL: frontendURL, Log: log, Tx: systemTx(pool, "vatforecast: daily VAT watch across offices"),
	}
}

// vatService builds the VAT forecast usecase over q.
func vatService(q *db.Queries) *vatforecastusecase.Service {
	cfg := warningsrepository.NewConfig(q)
	return vatforecastusecase.New(vatforecastrepository.New(q), cfg, warningsengine.New(warningsrepository.NewWarnings(q), cfg))
}

// systemTx runs fn in one rls.System transaction.
func systemTx(pool *pgxpool.Pool, reason string) vatwatch.TxFunc {
	return func(ctx context.Context, fn func(ctx context.Context) error) error {
		return rls.System(ctx, pool, reason, func(ctx context.Context, _ pgx.Tx) error {
			return fn(ctx)
		})
	}
}

// vatReportRules builds the daily VAT report rules run (#780 B).
func vatReportRules(pool *pgxpool.Pool, n vatwatch.Notifier, ob vatwatch.Outbox, frontendURL string, log *slog.Logger) *vatreportrules.Service {
	q := database.NewQueries(pool)
	vat := vatService(q)
	return &vatreportrules.Service{
		Q: q, VAT: vat, Notices: vatnotice.New(q, vat, n, frontendURL), Outbox: ob, Notifier: n,
		Tx: systemTx(pool, "vatforecast: daily VAT report rules across offices"), FrontendURL: frontendURL, Log: log,
	}
}

// vatSweeps runs the VAT watch, then today's VAT report rules, and adds up
// the events they raised.
func vatSweeps(w *vatwatch.Watcher, rs *vatreportrules.Service) func(context.Context) (int, error) {
	return func(ctx context.Context) (int, error) {
		n, err := w.Run(ctx)
		if err != nil {
			return n, err
		}
		m, err := rs.Run(ctx)
		return n + m, err
	}
}

// enqueueScheduledEntegrator queues a scheduled integrator run on the
// fixed-egress pool.
func enqueueScheduledEntegrator(c *queue.Client) entegrator.Enqueuer {
	return func(_ context.Context, taxpayerID int64, id uuid.UUID, kind string) error {
		return queue.EnqueueScheduledEntegratorSync(c, queue.EntegratorSyncPayload{TaxpayerID: taxpayerID, ConnectionUUID: id, Kind: kind})
	}
}

// invoiceControls builds the accountant control runner over q.
func invoiceControls(q *db.Queries) *warningscontrols.Runner {
	return warningscontrols.New(q, warningsengine.New(warningsrepository.NewWarnings(q), warningsrepository.NewConfig(q)))
}

// connectionWarnings builds the connection health checker over q.
func connectionWarnings(q *db.Queries) *warningsconnections.Checker {
	return warningsconnections.New(q, warningsengine.New(warningsrepository.NewWarnings(q), warningsrepository.NewConfig(q)))
}

// sgkNoticeWarnings builds the SGK notice deadline checker over q.
func sgkNoticeWarnings(q *db.Queries) *sgknotices.Checker {
	return sgknotices.NewChecker(q, warningsengine.New(warningsrepository.NewWarnings(q), warningsrepository.NewConfig(q)))
}

// edefterWarnings builds the e-defter berat deadline checker over q (the
// sweep reads rows, it does not touch the object store).
func edefterWarnings(q *db.Queries) *ledgers.Checker {
	return ledgers.NewChecker(ledgers.New(q, nil, nil), q,
		warningsengine.New(warningsrepository.NewWarnings(q), warningsrepository.NewConfig(q)))
}

// systemCount runs a cross-office sweep in one rls.System transaction; the
// sweep's queries (database.NewQueries) join it.
func systemCount(pool *pgxpool.Pool, reason string, fn func(context.Context) (int, error)) func(context.Context) (int, error) {
	return func(ctx context.Context) (int, error) {
		var n int
		err := rls.System(ctx, pool, reason, func(ctx context.Context, _ pgx.Tx) error {
			var err error
			n, err = fn(ctx)
			return err
		})
		return n, err
	}
}
