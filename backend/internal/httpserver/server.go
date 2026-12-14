package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/accountingexport"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/cache"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/config"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/metrics"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/middleware"
	accesshandler "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/access/handler"
	accountplanhandler "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/accountplan/handler"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/accountplan/planexport"
	accountplanrepository "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/accountplan/repository"
	accountplanusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/accountplan/usecase"
	accountrulesmodule "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/accountrules"
	accountruleshandler "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/accountrules/handler"
	accountrulesrepository "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/accountrules/repository"
	accountrulesusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/accountrules/usecase"
	activityhandler "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/activity/handler"
	activityusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/activity/usecase"
	agentdocs "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/agents/documents"
	agentshandler "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/agents/handler"
	agentslive "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/agents/live"
	agentsusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/agents/usecase"
	agenttasksmodule "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/agenttasks"
	aimodule "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/ai"
	aihandler "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/ai/handler"
	airepository "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/ai/repository"
	archivemodule "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/archive"
	asistanmodule "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/asistan"
	authmodule "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/auth"
	authhandler "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/auth/handler"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/auth/identity"
	authrepo "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/auth/repository"
	authusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/auth/usecase"
	authsettingsmodule "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/authsettings"
	authsettingshandler "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/authsettings/handler"
	authsettingsusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/authsettings/usecase"
	automationmodule "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/automation"
	bankingmodule "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking"
	bankcoverage "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking/coverage"
	bankfollowup "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking/followup"
	bankmatching "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking/matching"
	bankperiodlock "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking/periodlock"
	bankposting "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking/posting"
	bankstatement "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking/statement"
	bankws "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking/webservice"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking/webservice/denizbank"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking/webservice/garanti"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking/webservice/kuveytturk"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking/webservice/vakifbank"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/billing"
	bookkeepingmodule "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/bookkeeping"
	brandkitmodule "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/brandkit"
	bulkmodule "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/bulk"
	bulkhandler "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/bulk/handler"
	bulkusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/bulk/usecase"
	communicationmodule "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/communication"
	copilotmodule "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/copilot"
	doctasksmodule "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/doctasks"
	docuploadsmodule "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/docuploads"
	effortmodule "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/effort"
	engagementsmodule "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/engagements"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/entegrator"
	excelcustomers "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/excelimport/customers"
	excelimporthandler "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/excelimport/handler"
	excelmapping "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/excelimport/mapping"
	excelimportusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/excelimport/usecase"
	exchangeratesmodule "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/exchangerates"
	exportmodule "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/exports"
	exporthandler "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/exports/handler"
	exportusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/exports/usecase"
	foreigninvoicesmodule "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/foreigninvoices"
	importmodule "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/imports"
	importhandler "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/imports/handler"
	importusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/imports/usecase"
	inboxmodule "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/inbox"
	githubmodule "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/integrations/github"
	githubhandler "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/integrations/github/handler"
	githubusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/integrations/github/usecase"
	oauthprovidermodule "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/integrations/oauthprovider"
	oauthproviderhandler "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/integrations/oauthprovider/handler"
	oauthproviderusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/integrations/oauthprovider/usecase"
	invoiceoffice "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/office"
	invoiceposting "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/posting"
	invoicerepository "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/repository"
	invoiceupload "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/upload"
	journalsmodule "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/journals"
	latedocsmodule "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/latedocs"
	ledgersmodule "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/ledgers"
	legalhandler "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/legal/handler"
	legalusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/legal/usecase"
	legislationmodule "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/legislation"
	logshandler "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/logs/handler"
	logsusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/logs/usecase"
	lucalistsmodule "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/lucalists"
	notifmodule "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/notifications"
	notifhandler "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/notifications/handler"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/notifications/providers"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/notifications/unsubscribe"
	notifusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/notifications/usecase"
	officedashmodule "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/officedash"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/officesetup"
	officesitemodule "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/officesite"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/officialnotices"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/officialportals"
	organizationsmodule "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/organizations"
	orghandler "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/organizations/handler"
	orgrepository "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/organizations/repository"
	orgusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/organizations/usecase"
	payrollmodule "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/payroll"
	periodshandler "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/periods/handler"
	periodsrepository "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/periods/repository"
	periodsusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/periods/usecase"
	petitionsmodule "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/petitions"
	privacymodule "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/privacy"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/qrlogin"
	receiptsextract "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/extract"
	receiptshandler "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/handler"
	receiptsreviewlink "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/reviewlink"
	receiptsusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/usecase"
	reconciliationmodule "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/reconciliation"
	relatedmodule "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/related"
	reportsmodule "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/reports"
	reviewhandler "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/review/handler"
	reviewrepository "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/review/repository"
	reviewusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/review/usecase"
	searchhandler "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/search/handler"
	searchusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/search/usecase"
	settingsmodule "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/settings"
	settingshandler "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/settings/handler"
	settingsusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/settings/usecase"
	sgknoticesmodule "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/sgknotices"
	sourcesmodule "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/sources"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/sources/easytrade"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/sources/kolaybi"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/sources/parasut"
	storagemodule "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/storage"
	storagehandler "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/storage/handler"
	storageusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/storage/usecase"
	summarieshandler "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/summaries/handler"
	summariesusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/summaries/usecase"
	supportmodule "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/support"
	taxpayerportal "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/taxpayerportal"
	taxpayersmodule "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/taxpayers"
	taxreturnsmodule "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/taxreturns"
	tenantmodule "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/tenant"
	vatforecasthandler "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/vatforecast/handler"
	vatnotice "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/vatforecast/notice"
	vatreportrules "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/vatforecast/reportrules"
	vatforecastrepository "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/vatforecast/repository"
	vatforecastusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/vatforecast/usecase"
	vatwatch "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/vatforecast/watch"
	warningsconnections "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/connections"
	warningscontrols "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/controls"
	warningsengine "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/engine"
	warningshandler "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/handler"
	warningsrepository "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/repository"
	warningsusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/usecase"
	whatsappmodule "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/whatsapp"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/activity"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/appleauth"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/bulkengine"
	bulkadapters "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/bulkengine/adapters"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/clientip"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/crypto"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/egress"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/events"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/ioengine"
	ioadapters "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/ioengine/adapters"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/jwt"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/mail"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/module"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/oidc"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/orgctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/orgctx/orgcache"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/outbox"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/periodq"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/ratelimit"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rbac"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rls"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/searchengine"
	searchadapters "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/searchengine/adapters"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/secrets"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/stepup"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/storage"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/taxpayerctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/queue"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/realtime"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/tracing"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/shopspring/decimal"
)

// Deps holds infrastructure clients wired into the HTTP server.
type Deps struct {
	DB       *pgxpool.Pool
	Queries  *db.Queries
	Redis    *redis.Client
	Queue    *queue.Client
	Storage  storage.Driver
	Realtime realtime.Publisher
	Events   events.Bus
	// BankEndpoints overrides a bank web service's endpoint by bank id
	// (tests: internal/testfakes, #318). Empty in production: the adapter's
	// own test / production endpoint is used.
	BankEndpoints map[string]string
	// EntegratorEndpoints overrides an e-invoice integrator's endpoint for
	// the connection test, by integrator id (tests: internal/testfakes).
	EntegratorEndpoints map[string]string
}

// Server is the HTTP composition root for infrastructure routes.
type Server struct {
	cfg           config.Config
	log           *slog.Logger
	db            *pgxpool.Pool
	queries       *db.Queries
	redis         *redis.Client
	queueClient   *queue.Client
	storage       storage.Driver
	realtime      realtime.Publisher
	events        events.Bus
	outboxPub     *outbox.Publisher
	outboxStop    func()
	searchClient  *searchengine.Client
	searchIndexer *searchengine.Indexer
	githubSvc     *githubusecase.Service
	oauthProvSvc  *oauthproviderusecase.Service
	authSettings  *authsettingsusecase.Service
	// receipts runs the background reads of mobile receipts (#780).
	receipts *receiptsusecase.Service
	http     *http.Server
}

// New wires router and middleware for the API skeleton.
func New(cfg config.Config, log *slog.Logger, deps Deps) (*Server, error) {
	ipResolver, err := clientip.NewResolver(cfg.HTTP.TrustedProxies)
	if err != nil {
		return nil, fmt.Errorf("httpserver: TRUSTED_PROXIES: %w", err)
	}
	mux := http.NewServeMux()
	eventBus := deps.Events
	if eventBus == nil {
		eventBus = events.NewBus(log)
	}

	s := &Server{
		cfg:         cfg,
		log:         log,
		db:          deps.DB,
		queries:     deps.Queries,
		redis:       deps.Redis,
		queueClient: deps.Queue,
		storage:     deps.Storage,
		realtime:    deps.Realtime,
		events:      eventBus,
	}

	mux.HandleFunc("GET /healthz", s.handleHealthz)
	mux.HandleFunc("GET /readyz", s.handleReadyz)
	mux.HandleFunc("GET /v1/app/config", s.handleAppConfig)
	s.mountDocs(mux)

	tokens, err := jwt.NewManager(cfg.JWT.AccessSecret, cfg.JWT.AccessTTL, cfg.JWT.RefreshTTL)
	if err != nil {
		return nil, fmt.Errorf("httpserver: jwt: %w", err)
	}
	tokens.SetRefreshRememberTTL(cfg.JWT.RefreshRememberTTL)

	mailer := mail.NewSMTPSender(cfg.SMTP)
	// İletişim merkezi (#780 A): ofisin NetGSM hesabı, SMS / e-posta kaydı.
	commSvc := communicationmodule.NewFromConfig(deps.DB, cfg.Encryption.SecretsKeyring, cfg.Encryption.SecretsActiveKeyID, cfg.Encryption.Key, mailer, log).
		WithLinkBase(cfg.Auth.FrontendURL).WithLogger(log).
		// E-posta açılma pikseli ve ek bağlantısı (#780 D).
		WithTracking(communicationmodule.TrackingFromConfig(cfg))
	provs := []providers.Provider{
		providers.InappProvider{},
		providers.NewEmailProvider(mailer, cfg.Auth.FrontendURL, cfg.Encryption.Key),
		providers.RealtimeProvider{Pub: deps.Realtime},
		communicationmodule.SMSProvider{Svc: commSvc},
		providers.NoopProvider{Name: "push", Log: log},
	}
	secretBox, err := crypto.NewSecretBox(cfg.Encryption.Key)
	if err != nil {
		return nil, fmt.Errorf("httpserver: encryption: %w", err)
	}
	notifSvc := notifusecase.New(deps.Queries, deps.Queue, provs, log)
	notifSvc.WithActionSigner(cfg.JWT.AccessSecret, 0)
	notifSvc.WithUnsubscribe(unsubscribe.New(cfg.Encryption.Key, cfg.Auth.FrontendURL))
	notifSvc.WithSecretBox(secretBox)
	notifSvc.WithVAPID(notifusecase.VAPIDConfig{
		PublicKey:  cfg.VAPID.PublicKey,
		PrivateKey: cfg.VAPID.PrivateKey,
		Subject:    cfg.VAPID.Subject,
	})
	notifSvc.WithExpo(notifusecase.ExpoConfig{AccessToken: cfg.Expo.AccessToken})

	repo := authrepo.NewPostgres(deps.DB, deps.Queries)
	uc := authusecase.New(repo, tokens)
	uc.SetNotifier(notifSvc)
	uc.SetLogger(log)

	searchReg := searchengine.NewRegistry(
		searchadapters.NewUsers(deps.Queries),
		searchadapters.NewRoles(deps.Queries),
	)
	searchClient := searchengine.NewClient(cfg.Search, log)
	searchIndexer := searchengine.NewIndexer(searchClient, searchReg, deps.Queue, log)
	s.searchClient = searchClient
	s.searchIndexer = searchIndexer
	uc.SetSearchIndexer(searchIndexer)

	rtIssuer, err := realtime.NewTokenIssuer(cfg.Centrifugo)
	if err != nil {
		return nil, fmt.Errorf("httpserver: realtime tokens: %w", err)
	}
	uc.SetRealtimeHints(authusecase.RealtimeHints{
		Enabled: rtIssuer.Enabled(),
		WSURL:   cfg.Centrifugo.WSURL,
	})

	activityRec := activity.NewRecorder(deps.Queries, log)

	stepUpStore := stepup.NewStore(deps.Redis, cfg.App.Env)
	var stepUpWebAuthn *stepup.WebAuthn
	stepUpOrigins := cfg.CORS.AllowedOrigins
	if len(stepUpOrigins) == 0 {
		stepUpOrigins = []string{strings.TrimRight(cfg.Auth.FrontendURL, "/")}
	}
	if webauthn, err := stepup.NewWebAuthn(stepup.WebAuthnConfig{
		RPID:          cfg.Auth.WebAuthnRPID,
		RPDisplayName: cfg.App.Name,
		RPOrigins:     stepUpOrigins,
	}); err == nil {
		stepUpWebAuthn = webauthn
	} else {
		log.Warn("stepup_webauthn_disabled", "error", err)
	}
	stepUpSvc := stepup.NewService(deps.Queries, stepUpStore, stepUpWebAuthn, repo)
	stepUpSvc.SetSecretBox(secretBox)

	githubSvc := githubusecase.New(deps.Queries, secretBox)
	oauthProvSvc := oauthproviderusecase.New(deps.Queries, secretBox)
	authSettingsSvc := authsettingsusecase.New(deps.Queries)
	uc.SetAuthSettings(authSettingsSvc)
	uc.SetAccessPolicy(stepUpSvc)
	uc.SetSecretBox(secretBox, cfg.App.Name)
	oauthUC := authusecase.NewOAuth(repo, secretBox)
	uc.SetReviewAccounts(cfg.Auth.ReviewAccounts)
	// Apple signing key: admin-uploaded .p8 (DB) first, AUTH_APPLE_* env fallback.
	appleClient, err := appleauth.NewResolver(oauthProvSvc, appleauth.Config{
		TeamID: cfg.Auth.AppleTeamID, KeyID: cfg.Auth.AppleKeyID, PrivateKey: cfg.Auth.ApplePrivateKey,
	}, nil)
	if err != nil {
		return nil, fmt.Errorf("httpserver: apple sign-in key: %w", err)
	}
	oauthProvSvc.SetAppleKeys(appleClient)
	uc.SetNativeOAuth(authusecase.NativeOAuthConfig{
		Verifier:        oidc.New(oidc.DefaultProviders(), nil),
		Apple:           appleClient,
		Clients:         oauthProvSvc,
		AppleClientIDs:  cfg.Auth.AppleNativeClientIDs,
		GoogleClientIDs: cfg.Auth.GoogleNativeClientIDs,
	})
	s.githubSvc = githubSvc
	s.oauthProvSvc = oauthProvSvc
	s.authSettings = authSettingsSvc

	// One limiter for the whole API (#180): the in-process store must be
	// shared, and abuse events go to the activity log.
	limiter := newRateLimiter(cfg, deps, activityRec)
	h := authhandler.New(uc, oauthUC, githubSvc, oauthProvSvc, authSettingsSvc, cfg.Auth.AdapterSecret, stepUpSvc, activityRec)
	h.SetRateLimiter(limiter)
	loader := identity.Loader{UC: uc}
	authmodule.RegisterRoutes(mux, h, tokens, loader, stepUpSvc)

	// Organizations (tenant core). Platform management is always mounted;
	// the /v1/tenant/* shell only with TENANCY_ENABLED.
	// KVKK metinleri ve onay kayıtları (issue #57).
	legalSvc := legalusecase.NewPostgres(deps.DB)
	orgRepo := orgrepository.NewPostgres(deps.DB, deps.Queries)
	orgSvc := orgusecase.New(orgRepo, nil)
	// A removed member's live org:{uuid} subscription is dropped at once.
	if rv, ok := deps.Realtime.(orgusecase.RealtimeRevoker); ok {
		orgSvc.SetRealtimeRevoker(rv)
	}
	organizationsmodule.RegisterRoutes(mux, orghandler.New(orgSvc, activityRec), tokens, loader)
	var (
		tenantResolver     orgctx.Resolver
		tenantHandler      *tenantmodule.Handler
		engagementResolver engagementctx.Resolver
		engagementHandler  *engagementsmodule.Handler
		taxpayerResolver   taxpayerctx.Resolver
		memberHandler      *taxpayersmodule.MemberHandler
		onboardingHandler  *taxpayersmodule.OnboardingHandler
		importHandler      *taxpayersmodule.ImportHandler
		historyHandler     *taxpayersmodule.HistoryHandler
	)
	if cfg.Tenancy.Enabled {
		// Invitation emails go through the notifications queue (never SMTP
		// inline); links point at the frontend's /invite/{token} page.
		orgSvc.SetInvitations(orgRepo, notifSvc, orgusecase.InvitationConfig{
			TTL: cfg.Tenancy.InviteTTL, FrontendURL: cfg.Auth.FrontendURL,
		}, log)
		tenantHandler = tenantmodule.NewHandler(orgSvc, activityRec, limiter)
		// /me lists memberships only when the /t shell exists: the frontend
		// routes members into it, which would dead-end with tenancy off.
		uc.SetOrganizationsLister(orgSvc)
		// agent:{uuid} channels of the desktop app (#1034).
		uc.SetAgentDirectory(agentslive.Directory{Pool: deps.DB})
		// Mükellef users (issue #4): office invitations from an engagement,
		// /me taxpayers[] and the X-Taxpayer shell. An invitation sign-up
		// accepts both office and mükellef invitation tokens.
		members := taxpayersmodule.NewMembers(taxpayersmodule.NewMemberPostgres(deps.DB), notifSvc,
			taxpayersmodule.InvitationConfig{
				TTL: cfg.Tenancy.InviteTTL, FrontendURL: cfg.Auth.FrontendURL,
				// Production without SMTP_HOST: the response says the email
				// will not arrive, so the office shares the link itself.
				MailUnavailable: taxpayersmodule.MailUnavailableReason(cfg.App.Env, cfg.SMTP.Host),
			}, log)
		uc.SetTaxpayersLister(members)
		taxpayerResolver = members
		memberHandler = taxpayersmodule.NewMemberHandler(members, limiter)
		orgCache := orgcache.New(orgSvc, deps.Redis, cfg.Tenancy.CacheTTL, cfg.App.Env)
		orgSvc.SetInvalidator(orgCache)
		// Add-mükellef flow (issue #7): consent tokens also open sign-up.
		onboarding := taxpayersmodule.NewOnboarding(deps.DB, notifSvc, orgCache,
			taxpayersmodule.OnboardingConfig{TTL: cfg.Tenancy.InviteTTL, FrontendURL: cfg.Auth.FrontendURL}, log)
		uc.SetInvitationGate(taxpayersmodule.ChainGates(orgSvc, members, onboarding))
		onboardingHandler = taxpayersmodule.NewOnboardingHandler(onboarding, limiter).WithNotice(legalSvc)
		// Kurulum sihirbazı (issue #273): Excel'den toplu mükellef aktarımı.
		importHandler = taxpayersmodule.NewImportHandler(taxpayersmodule.NewImporter(deps.DB, onboarding)).WithLimiter(limiter)
		// Office change (issue #8): history shares and archive reads.
		historyHandler = taxpayersmodule.NewHistoryHandler(taxpayersmodule.NewHistory(deps.DB).WithConsents(legalSvc))
		tenantResolver = orgCache
		// Engagements (issue #2): assignment changes bump the organization's
		// cache version, so engagement and membership answers expire together.
		engSvc := engagementsmodule.New(engagementsmodule.NewPostgres(deps.Queries), orgCache)
		engagementResolver = orgcache.NewEngagementCache(engSvc, orgCache)
		engagementHandler = engagementsmodule.NewHandler(engSvc)
	}
	tenantmodule.RegisterRoutes(mux, tokens, loader, tenantResolver, tenantHandler)
	// Faturalama (issue #52): plan, aktif mükellef sayımı, taslak, salt okunur kip.
	billingSvc := billing.NewService(deps.DB)
	middleware.SetOrganizationPolicy(billingSvc)
	billing.RegisterRoutes(mux, tokens, loader, tenantResolver, billing.NewHandler(billingSvc))
	engagementsmodule.RegisterRoutes(mux, tokens, loader, tenantResolver, engagementResolver, engagementHandler)
	// Taxpayers (issue #3): platform catalog always; the office-side profile
	// of an engagement only with tenancy.
	taxpayerSvc := taxpayersmodule.New(taxpayersmodule.NewPostgres(deps.Queries))
	// Office-side taxpayer reads run under Postgres RLS (issue #6).
	taxpayerSvc.SetRLS(deps.DB)
	taxpayerHandler := taxpayersmodule.NewHandler(taxpayerSvc)
	taxpayersmodule.RegisterPlatformRoutes(mux, tokens, loader, taxpayerHandler)
	taxpayersmodule.RegisterTenantRoutes(mux, tokens, loader, tenantResolver, engagementResolver, taxpayerHandler)
	// UBL / ZIP fatura yükleme (issue #11), aktif engagement zinciri arkasında.
	var ublEnq invoiceupload.Enqueuer
	if deps.Queue != nil {
		ublEnq = deps.Queue
	}
	// Kilitli döneme gelen fatura değiştirilmez, değişiklik talebi olur (#32).
	ublSvc := invoiceupload.New(deps.DB, deps.Storage, ublEnq, log)
	invoiceupload.RegisterRoutes(mux, tokens, loader, tenantResolver, engagementResolver, invoiceupload.NewHandler(ublSvc))
	// Ofis paneli fatura listesi ve detayı (#142).
	var ublDownload invoiceoffice.Downloader
	if deps.Storage != nil {
		ublDownload = func(r *http.Request, path string) (io.ReadCloser, int64, error) {
			return deps.Storage.Download(r.Context(), path)
		}
	}
	invoiceoffice.RegisterRoutes(mux, tokens, loader, tenantResolver, engagementResolver, invoiceoffice.NewHandler(deps.Queries, ublDownload).WithActivity(activityRec).WithNotifier(notifSvc, cfg.Auth.FrontendURL).WithExclusions(periodsrepository.New(deps.DB)))
	// Satır güvenliği zorlanmış tabloların uçları istek başına tek kapsamlı
	// işlemde çalışır (issue #166, rls.Middleware).
	var rlsScope func(http.Handler) http.Handler
	if deps.DB != nil {
		rlsScope = rls.Middleware(deps.DB, database.VisibleTaxpayers(deps.DB), log)
		if cfg.DB.RLSRequestScope {
			// Every tenant route: RequireOrganization opens the scope,
			// RequireEngagement narrows it (issue #166).
			middleware.SetTenantScope(rlsScope)
			middleware.SetTaxpayerScope(rlsScope)
		}
	}
	// Yevmiye taslağı ve Luca / Zirve / Excel çıktısı (#143, #26). Hedef hesap
	// planı (#30) yüklüyse çıktıda ACCOUNT_NOT_IN_TARGET_PLAN denetlenir.
	if deps.Storage != nil {
		// #319: the gate normalizes codes, rejects group accounts and records
		// the result as a warning.
		journalSvc := journalsmodule.New(deps.DB, deps.Storage).WithPlanGate(exportPlanGate(deps))
		journalsmodule.RegisterRoutes(mux, tokens, loader, tenantResolver, engagementResolver, journalsmodule.NewHandler(journalSvc, deps.Storage).WithAudit(activityRec), rlsScope)
		// Faturadan muhasebe fişi (#669): alış / satış faturası taslak fişe.
		invoiceposting.RegisterRoutes(mux, tokens, loader, tenantResolver, engagementResolver,
			invoiceposting.NewHandler(invoiceposting.NewService(deps.Queries, journalSvc)).WithAudit(activityRec))
	}
	// KVKK veri sahibi talepleri (#193): dışa aktarma ve anonimleştirme, yönetici onaylı.
	privacymodule.RegisterRoutes(mux, tokens, loader, tenantResolver, engagementResolver,
		privacymodule.NewHandler(privacymodule.New(deps.DB, privacymodule.Config{
			AccountingRetentionYears: cfg.Privacy.AccountingRetentionYears, ExportTTL: cfg.Privacy.ExportTTL,
		}), activityRec))
	// Banka ekstresi yükleme (issue #19): MT940 / Excel / CSV / metin PDF.
	// Bank movements of a locked period wait in change requests on every
	// channel (statement file, Excel import, bank API, #1130).
	bankSvc := bankingmodule.NewService(deps.DB, nil).WithLockGuard(bankperiodlock.New())
	bankImporter := bankstatement.NewImporter(deps.DB, bankSvc)
	bankArrivals := bankcoverage.New(deps.Queries, nil)
	bankStatementHandler := bankstatement.NewHandler(bankImporter, bankSvc, deps.Queries).
		// Ekstre gelince o ayın açık ekstre isteği kapanır.
		WithArrivals(bankArrivals)
	bankstatement.RegisterRoutes(mux, tokens, loader, tenantResolver, engagementResolver, bankStatementHandler)
	// Paraşüt adaptörü (issue #47): OAuth ile mükellef yetkisi, salt okuma.
	var sourceVault secrets.Vault
	if kr, err := secrets.ParseKeyring(cfg.Encryption.SecretsKeyring, cfg.Encryption.SecretsActiveKeyID, cfg.Encryption.Key); err != nil {
		log.Warn("source connections: credential vault disabled", "error", err)
	} else {
		// Secrets are platform records (no tenant scope policy): the vault
		// never joins a request's row level security transaction.
		sourceVault = secrets.New(kr, secrets.NewPGStore(db.New(deps.DB)))
	}
	parasut.RegisterRoutes(mux, tokens, loader, tenantResolver, engagementResolver,
		parasut.NewHandler(parasut.NewService(deps.DB, sourceVault, parasut.App{
			BaseURL: cfg.Parasut.BaseURL, ClientID: cfg.Parasut.ClientID,
			ClientSecret: cfg.Parasut.ClientSecret, RedirectURL: cfg.Parasut.RedirectURL,
		}, nil)))
	// Easytrade adaptörü (issue #46).
	easytradeSvc := easytrade.NewService(deps.DB, sourceVault, cfg.Easytrade.BaseURL, nil)
	easytrade.RegisterRoutes(mux, tokens, loader, tenantResolver, engagementResolver, easytrade.NewHandler(easytradeSvc).WithLimiter(limiter))
	// İmzalı Easytrade webhook'u (#385): EASYTRADE_WEBHOOK_SECRET boşsa kapalı (404).
	var easytradeEnqueue func(context.Context, int64, uuid.UUID) error
	if deps.Queue != nil {
		easytradeEnqueue = func(_ context.Context, taxpayerID int64, id uuid.UUID) error {
			return queue.EnqueueEasytradeSync(deps.Queue, queue.EasytradeSyncPayload{TaxpayerID: taxpayerID, ConnectionUUID: id})
		}
	}
	if deps.Queue != nil {
		// Fişten KDV oranı okuma (#780): elle senkrondan sonra işçide.
		easytradeSvc.WithReceiptQueue(func(_ context.Context, taxpayerID int64, id uuid.UUID) error {
			return queue.EnqueueEasytradeReceipts(deps.Queue, queue.EasytradeSyncPayload{TaxpayerID: taxpayerID, ConnectionUUID: id})
		})
	}
	easytrade.RegisterWebhook(mux, easytrade.NewWebhook(easytradeSvc, cfg.Easytrade.WebhookSecret, easytradeEnqueue))
	// e-Fatura entegratör bağlantısı (#518): kimlik kasada, ilk çekim
	// sabit IP'li işçide.
	var entegratorEnqueue entegrator.Enqueuer
	if deps.Queue != nil {
		entegratorEnqueue = func(_ context.Context, taxpayerID int64, id uuid.UUID, kind string) error {
			return queue.EnqueueEntegratorSync(deps.Queue, queue.EntegratorSyncPayload{TaxpayerID: taxpayerID, ConnectionUUID: id, Kind: kind})
		}
	}
	// Sabit IP'li çıkış (EGRESS_PROXY_URL, EGRESS_PROXY_HOSTS): banka
	// çağrıları ve entegratör "bağlantıyı test et" (#780) bu istemciyle.
	bankHTTP, err := egress.Config{
		ProxyURL: cfg.Egress.ProxyURL, CheckURL: cfg.Egress.CheckURL, ProxyHosts: cfg.Egress.ProxyHosts,
	}.HTTPClient(2 * time.Minute)
	if err != nil {
		return nil, err
	}
	entegrator.RegisterRoutes(mux, tokens, loader, tenantResolver, engagementResolver,
		entegrator.NewHandler(entegrator.NewConnections(deps.DB, sourceVault, entegratorEnqueue).
			WithTest(bankHTTP, deps.EntegratorEndpoints)).WithLimiter(limiter))
	// KolayBi adaptörü (issue #48).
	kolaybi.RegisterRoutes(mux, tokens, loader, tenantResolver, engagementResolver,
		kolaybi.NewHandler(kolaybi.NewService(deps.DB, sourceVault, kolaybi.App{BaseURL: cfg.KolayBi.BaseURL, Channel: cfg.KolayBi.Channel}, nil)).WithLimiter(limiter))
	// Banka web servisi (issue #49): şube talimatı + sabit IP ile ilk banka.
	// Kimlik bilgileri sır kasasında (purpose bank_connection). Banka
	// çağrıları egress vekilinden (EGRESS_PROXY_URL, EGRESS_PROXY_HOSTS)
	// sabit IP ile çıkar (issue #256); diğer hostlar doğrudan.
	// WhatsApp ve banka web servisinden gelen hareketler (#780): panel
	// yüklemesindeki gibi eşleştirilir ve hesap kodu önerilir. Adımlar
	// aşağıda, eşleştirme ve öneri servisleri kurulunca bağlanır.
	bankFollowUp := &bankfollowup.Runner{}
	bankws.RegisterRoutes(mux, tokens, loader, tenantResolver, engagementResolver,
		bankws.NewHandler(bankws.NewService(deps.DB, sourceVault, bankSvc, bankws.Registry{
			"vakifbank": func(env string) bankws.Adapter {
				if ep := deps.BankEndpoints["vakifbank"]; ep != "" {
					return vakifbank.New(ep, bankHTTP)
				}
				if env == bankws.EnvTest {
					return vakifbank.New(vakifbank.TestEndpoint, bankHTTP)
				}
				return vakifbank.New(vakifbank.ProductionEndpoint, bankHTTP)
			},
			// Doğrulanmamış uyarlayıcılar (banka test ortamında henüz
			// denenmedi; katalogda "Web servisi (doğrulanmadı)"). Adresler
			// yapılandırmadan; canlı adres boşsa uyarlayıcı "servis adresi
			// tanımlı değil" der, tahmini bir adresi çağırmaz.
			"denizbank": func(env string) bankws.Adapter {
				if ep := deps.BankEndpoints["denizbank"]; ep != "" {
					return denizbank.New(ep, bankHTTP)
				}
				if env == bankws.EnvTest {
					return denizbank.New(cfg.Bank.Denizbank.TestURL, bankHTTP)
				}
				return denizbank.New(cfg.Bank.Denizbank.ProductionURL, bankHTTP)
			},
			"garanti": func(env string) bankws.Adapter {
				e := bankEnv(cfg.Bank.Garanti, env)
				return garanti.New(e[0], e[1], bankHTTP)
			},
			"kuveyt_turk": func(env string) bankws.Adapter {
				e := bankEnv(cfg.Bank.KuveytTurk, env)
				return kuveytturk.New(e[0], e[1], bankHTTP)
			},
		}, bankws.Options{EgressIPs: cfg.Bank.EgressIPs, TechContact: cfg.Bank.TechContact})).WithFollowUp(bankFollowUp).WithLimiter(limiter))
	taxpayersmodule.RegisterMemberRoutes(mux, tokens, loader, tenantResolver, engagementResolver, taxpayerResolver, memberHandler)
	taxpayersmodule.RegisterOnboardingRoutes(mux, tokens, loader, tenantResolver, taxpayerResolver, onboardingHandler)
	taxpayersmodule.RegisterImportRoutes(mux, tokens, loader, tenantResolver, importHandler)
	taxpayersmodule.RegisterHistoryRoutes(mux, tokens, loader, tenantResolver, engagementResolver, taxpayerResolver, historyHandler)
	// Mükellef web paneli (issue #39): faturalar, fişler, belge yükleme.
	portalH := taxpayerportal.NewHandler(deps.Queries, ublSvc).WithStore(deps.Storage)
	taxpayerportal.RegisterRoutes(mux, tokens, loader, taxpayerResolver, portalH)
	// Eksik belge görevleri (issue #36): tespit, ofis görevi, mükellef yüklemesi.
	docTasksSvc := doctasksmodule.New(deps.DB, deps.Storage, notifSvc,
		doctasksmodule.Config{FrontendURL: cfg.Auth.FrontendURL}, log).
		// Eksik belge isteği SMS'i (#780): ofisin NetGSM hesabı.
		WithSMS(docTaskSMS{svc: commSvc}).
		// Belge talebi kanalları: push, SMS, e-posta; her gönderim iletişim
		// geçmişine yazılır.
		WithChannels(doctasksmodule.CommunicationChannels{Svc: commSvc})
	// Mobilden "Ekstre gönder" (#780): panelin ekstre aktarımı; okunamayan
	// dosya ofisin görev listesine düşer.
	portalH.WithStatements(bankImporter, bankArrivals, bankFollowUp, docTasksSvc)
	realtime.RegisterRoutes(mux, realtime.NewHandler(rtIssuer, uc), tokens, loader)
	// Dilekçe üretimi (issue #56): şablon + engagement alanları, önizleme ve PDF.
	petitionsmodule.RegisterRoutes(mux, tokens, loader, tenantResolver, engagementResolver,
		petitionsmodule.NewHandler(petitionsmodule.New(deps.DB)))
	// Fixed-egress status (issue #45): the last public IP check of the
	// egress worker pool.
	mux.Handle("GET /v1/platform/egress", middleware.Chain(
		egress.StatusHandler(egress.Config{
			ProxyURL: cfg.Egress.ProxyURL, ExpectedIPs: cfg.Egress.ExpectedIPs,
			CheckURL: cfg.Egress.CheckURL, CheckInterval: cfg.Egress.CheckInterval,
		}, egress.NewStore(deps.Redis, cfg.App.Env)),
		middleware.Authenticate(tokens, loader),
		middleware.RequirePermission(rbac.PermPlatformSettingsRead),
	))

	qrGeo, err := qrlogin.NewLocator(cfg.Auth.QRGeoIPDB, cfg.Auth.QRTrustGeoHeaders)
	if err != nil {
		// Location is a hint only: keep QR sign-in up and show the IP.
		log.Warn("qrlogin_geoip_unavailable", "error", err)
	}
	var qrIssuer qrlogin.TokenIssuer
	if rtIssuer != nil {
		qrIssuer = rtIssuer
	}
	qrSvc := qrlogin.NewService(qrlogin.NewStore(deps.Redis, cfg.App.Env), uc, qrIssuer, deps.Realtime, cfg.Auth.FrontendURL, log)
	qrlogin.RegisterRoutes(mux, qrlogin.NewHandler(qrSvc, qrGeo, limiter), tokens, loader)

	nh := notifhandler.New(notifSvc)
	nh.SetRateLimiter(limiter)
	notifmodule.RegisterRoutes(mux, nh, tokens, loader)
	// Ofis ve mükellef paneli bildirim kutusu (#333).
	notifmodule.RegisterScopedRoutes(mux, nh, tokens, loader, tenantResolver, taxpayerResolver)
	notifmodule.RegisterEventHandlers(eventBus, notifSvc, log)

	ioReg := ioengine.NewRegistry(
		ioadapters.NewUsers(deps.Queries),
		ioadapters.NewRoles(deps.Queries),
		ioadapters.NewNotifications(deps.Queries),
		ioadapters.NewActivity(deps.Queries),
	)
	exportSvc := exportusecase.New(deps.Queries, deps.Storage, ioReg, deps.Queue, notifSvc, activityRec, log)
	importSvc := importusecase.New(deps.Queries, deps.Storage, ioReg, deps.Queue, notifSvc, activityRec, log)
	bulkReg := bulkengine.NewRegistry(
		bulkadapters.NewUsers(deps.Queries),
		bulkadapters.NewRoles(deps.Queries),
	)
	bulkSvc := bulkusecase.New(deps.Queries, bulkReg, deps.Queue, notifSvc, activityRec, cfg.Bulk, log)
	logsSvc := logsusecase.New(deps.Queries)
	exportmodule.RegisterRoutes(mux, exporthandler.New(exportSvc), tokens, loader, stepUpSvc)
	importmodule.RegisterRoutes(mux, importhandler.New(importSvc), tokens, loader)
	bulkmodule.RegisterRoutes(mux, bulkhandler.New(bulkSvc), tokens, loader)
	settingsmodule.RegisterRoutes(mux, settingshandler.New(
		settingsusecase.New(deps.Queries),
		deps.Storage,
		settingsusecase.NewSystemService(cfg, deps.DB, deps.Redis, deps.Storage, searchClient),
	), tokens, loader)
	authsettingsmodule.RegisterRoutes(mux, authsettingshandler.New(authSettingsSvc, activityRec), tokens, loader)
	githubmodule.RegisterRoutes(mux, githubhandler.New(githubSvc, activityRec), tokens, loader)
	oauthprovidermodule.RegisterRoutes(mux, oauthproviderhandler.New(oauthProvSvc, activityRec), tokens, loader)
	// Self-registering modules (docs/design/module-registry.md). Modules move
	// here one at a time from the explicit RegisterRoutes calls above.
	modRouter := module.NewRouter(module.Deps{Mux: mux, Tokens: tokens, Loader: loader, Resolver: tenantResolver})
	searchSvc := searchusecase.New(searchClient, searchReg, log)
	// Appliers are registered by the modules that own suggestion targets.
	aiSvc := aimodule.NewService(cfg.AI, airepository.NewPostgres(deps.Queries).WithLedgerPool(deps.DB), log)
	// Banka ekstresi şablon analizi (#383): bilinmeyen biçimde AI kolon eşleme.
	bankImporter.WithColumnSuggester(bankstatement.NewAIColumnMapper(aiSvc)).
		// Kâğıt ekstrenin fotoğrafı (#780 madde 5): görsel karartılarak okunur.
		WithPhotoReader(bankstatement.NewAIPhotoReader(aiSvc))
	// Appliers are registered by the modules that own suggestion targets.
	reviewSvc := reviewusecase.New(reviewrepository.New(deps.DB, deps.Queries)).
		Register(receiptsreviewlink.Kind, receiptsreviewlink.Applier{}).
		Register(bankmatching.SuggestionKind, bankmatching.Applier{}).
		Register(bankposting.SuggestionKind, bankposting.Applier{}).
		Register(accountrulesusecase.Kind, accountrulesrepository.Applier{}).
		Register(reconciliationmodule.SuggestionKind, reconciliationmodule.Applier{})
	warningEngine := warningsengine.New(warningsrepository.NewWarnings(deps.Queries), warningsrepository.NewConfig(deps.Queries))
	vatSvc := vatforecastusecase.New(
		vatforecastrepository.New(deps.Queries), warningsrepository.NewConfig(deps.Queries), warningEngine,
	).WithThresholds(warningsrepository.NewConfig(deps.Queries))
	// Hesap kodu önerileri (#25); yükleme sonrası kendiliğinden (#319).
	accountRulesSvc := accountrulesusecase.New(accountrulesrepository.New(deps.DB, deps.Queries), reviewSvc)
	// Her yoldan gelen faturaya (UBL, e-Fatura çekme, Excel, kaynaklar)
	// kendiliğinden öneri; plan yüklenince ya da kural eklenince önerisi hiç
	// olmamış faturalar da (#1167).
	autoSuggest := accountrulesmodule.RunAutoSuggest(deps.DB, accountRulesSvc, log)
	var suggestEnq accountrulesmodule.Enqueuer
	if deps.Queue != nil {
		suggestEnq = deps.Queue
	}
	suggestTrigger := accountrulesmodule.NewTrigger(suggestEnq, autoSuggest, log)
	suggestBackfill := func(ctx context.Context, s engagementctx.Scope) {
		suggestTrigger.Backfill(ctx, accountrulesusecase.Subject{OrganizationID: s.OrganizationID, EngagementID: s.ID, TaxpayerID: s.TaxpayerID})
	}
	// Banka hareketi → mizan hesabı (#383): takma ad hafızası, hesap önerisi,
	// inceleme ve onaylananlardan yevmiye taslağı (Luca / Zirve çıktısına girer).
	bankFlow := bankposting.NewWorkflow(deps.DB, reviewSvc, journalsmodule.New(deps.DB, deps.Storage))
	bankposting.RegisterRoutes(mux, tokens, loader, tenantResolver, engagementResolver,
		bankposting.NewHandler(bankposting.NewService(deps.DB), bankFlow))
	// Banka–fatura eşleme ve BNK kontrolleri (#21); tek hareket ekranı
	// hareketi hesaba da işler (#565).
	bankMatchSvc := bankmatching.NewService(deps.DB, reviewSvc, warningEngine,
		bankmatching.Options{FeeTolerance: decimal.RequireFromString("25")}).WithAccounts(bankFlow).
		WithPOSCheck(warningscontrols.NewPOSCheck(deps.Queries, warningEngine))
	bankmatching.RegisterRoutes(mux, tokens, loader, tenantResolver, engagementResolver,
		bankmatching.NewHandler(bankMatchSvc).WithActivity(activityRec))
	// Ekstre içe aktarılınca eklenen ayların hareketleri faturayla eşleştirilir
	// (öneriler inceleme kuyruğuna; ardından gelen hesap önerisi eşleşen
	// faturanın carisini görür).
	bankStatementHandler.WithMatcher(bankMatchSvc)
	bankFollowUp.Match, bankFollowUp.Post = bankMatchSvc, bankFlow
	// Mükellef eklerken vergi levhası okuma (Oğuz'un geri bildirimi): fişlerin
	// AI hattı (maskeleme, görsel karartma, kullanım kaydı) kullanılır.
	taxpayersmodule.RegisterCertificateRoutes(mux, tokens, loader, tenantResolver,
		taxpayersmodule.NewCertificateHandler(receiptsextract.New(aiSvc), deps.Queries, limiter))
	receiptsSvc := receiptsusecase.New(deps.DB, deps.Storage, receiptsextract.New(aiSvc),
		receiptsreviewlink.NewReviewer(reviewSvc), warningEngine, log)
	if deps.Storage != nil {
		// #384: onaylanan masraf / Z raporu yevmiye taslağına dönüşür.
		receiptsSvc.WithJournals(journalsmodule.New(deps.DB, deps.Storage))
	}
	// #780 Senaryo B: mükellefin gönderdiği fiş ofise, ofisin kararı mükellefe bildirilir.
	receiptsSvc.WithNotifier(notifSvc, cfg.Auth.FrontendURL)
	// Masrafların Luca dosyası yevmiye çıktısıyla aynı hesap planı denetiminden geçer (#780).
	receiptsSvc.WithLucaPlanGate(exportPlanGate(deps)).WithLucaPlanKnown(exportPlanKnown(deps))
	// Mükellef paneli ve mobil fiş yüklemesi aynı servisi kullanır (#199).
	portalH.WithReceipts(receiptsSvc)
	// Belge talebine gelen fotoğraf WhatsApp fotoğrafı gibi okunur (aday 6).
	docTasksSvc.WithReceipts(receiptsSvc)
	s.receipts = receiptsSvc
	// Personel, bordro ve SGK (#382): ofis uçları ve mükellef panelinde bordro PDF'leri.
	var payrollStore payrollmodule.ObjectStore
	if deps.Storage != nil {
		payrollStore = deps.Storage
	}
	payrollSvc := payrollmodule.New(database.Ambient{Pool: deps.DB}, payrollStore, cfg.Encryption.Key).
		WithJournals(journalsmodule.New(deps.DB, deps.Storage)).
		WithAI(excelmapping.NewAIMapper(aiSvc))
	payrollH := payrollmodule.NewHandler(payrollSvc)
	payrollmodule.RegisterRoutes(mux, tokens, loader, tenantResolver, engagementResolver, payrollH)
	payrollmodule.RegisterTaxpayerRoutes(mux, tokens, loader, taxpayerResolver, payrollH)
	// SGK işe giriş / işten çıkış bildirgeleri (denetim-sgk A2): kayıt, son
	// gün ve süre uyarıları (uyarı motoru, control:sgk_notice).
	sgknoticesmodule.RegisterRoutes(mux, tokens, loader, tenantResolver, engagementResolver,
		sgknoticesmodule.NewHandler(sgknoticesmodule.New(database.Ambient{Pool: deps.DB}).
			WithWarnings(sgknoticesmodule.NewChecker(deps.Queries, warningEngine))))
	// Beyanname formatına uygunluk (#390): KDV1, MUHSGK ve Ba/Bs önizlemesi, beyan kayıtları.
	// Tahakkuk PDF'i (#575) aynı nesne deposunda durur.
	taxreturnsSvc := taxreturnsmodule.New(deps.DB).WithAccounts(taxPaymentBooker{bankFlow})
	if deps.Storage != nil {
		taxreturnsSvc.WithStore(deps.Storage)
	}
	taxreturnsmodule.RegisterRoutes(mux, tokens, loader, tenantResolver, engagementResolver,
		taxreturnsmodule.NewHandler(taxreturnsSvc))
	// Defter türü ve işletme hesabı (#780).
	bookkeepingmodule.RegisterRoutes(mux, tokens, loader, tenantResolver, engagementResolver,
		bookkeepingmodule.NewHandler(bookkeepingmodule.New(deps.DB)))
	// Belge arşivi ve İSG evrakları (#393).
	var archiveStore archivemodule.ObjectStore
	if deps.Storage != nil {
		archiveStore = deps.Storage
	}
	archiveH := archivemodule.NewHandler(archivemodule.New(database.Ambient{Pool: deps.DB}, archiveStore))
	// Yabancı hizmet faturaları (#780 A1) ve mükelleften dosya ile gelenler
	// (A2): panel yüklemesi, WhatsApp hedefi, AI ön doldurma.
	foreignSvc := foreigninvoicesmodule.New(deps.Queries)
	var foreignStore foreigninvoicesmodule.ObjectStore
	if deps.Storage != nil {
		foreignStore = deps.Storage
	}
	// Mükellef defterleri (#780): işletme defteri ve e-defter dosyaları.
	var ledgerStore ledgersmodule.ObjectStore
	if deps.Storage != nil {
		ledgerStore = deps.Storage
	}
	foreignIntake := foreigninvoicesmodule.NewIntake(foreignSvc, deps.Queries, foreignStore, receiptsextract.New(aiSvc), log)
	archivemodule.RegisterRoutes(mux, tokens, loader, tenantResolver, engagementResolver, archiveH)
	// Mükellef paneli: "Mükellef de görsün" işaretli belgeler (#682).
	archivemodule.RegisterTaxpayerRoutes(mux, tokens, loader, taxpayerResolver, archiveH)
	// Mutabakat (#389): mizan – kaynak çifte mutabakatı ve cari mutabakat.
	reconciliationH := reconciliationmodule.NewHandler(reconciliationmodule.New(database.Ambient{Pool: deps.DB}, reviewSvc).
		WithLetters(reconciliationmodule.LetterConfig{Secret: cfg.Encryption.Key, FrontendURL: cfg.Auth.FrontendURL}))
	reconciliationmodule.RegisterRoutes(mux, tokens, loader, tenantResolver, engagementResolver, reconciliationH)
	reconciliationmodule.RegisterPublicRoutes(mux, reconciliationH)
	// Ajanın izlediği klasörden Luca bordro dökümü, mizan ve yabancı fatura
	// PDF'i (#780 e) ve Luca yardımcısının çektiği mizan / bordro (sözleşme
	// 1.6): elle yüklemeyle aynı içe aktarmalar.
	agentDocsSvc := agentdocs.New(agentDocsPool(deps.DB), database.QueriesFor(deps.DB), agentDocsStore(deps.Storage),
		engagementResolver, payrollSvc, accountplanusecase.New(accountplanrepository.New(deps.DB, deps.Queries)), foreignIntake, log).
		// Fiş / fatura fotoğrafı: mobil ve WhatsApp ile aynı fiş okuma.
		WithReceipts(receiptsSvc).
		// HAKAN Asistan: ekstre ve e-fatura da sohbetten aynı içe aktarmalara.
		WithBank(bankImporter, bankFollowUp).WithInvoices(ublSvc)
	asistanSvc := asistanmodule.New(database.QueriesFor(deps.DB), asistanmodule.Deps{
		Docs: agentDocsSvc, Workflow: copilotmodule.NewService(deps.Queries), Receipts: receiptsSvc,
		Missing: docTasksSvc, VAT: vatSvc, AI: aiSvc, Engagements: engagementResolver, Log: log,
	})
	if err := modRouter.Mount(selfRegisteredModules(moduleHandlers{
		access:   accesshandler.New(stepUpSvc, activityRec),
		search:   searchhandler.New(searchSvc),
		activity: activityhandler.New(activityusecase.New(deps.Queries)),
		logs:     logshandler.New(logsSvc),
		ai:       aihandler.New(aiSvc),
		// Bordro, masraf, Z raporu ve banka hareketi de ortak Excel akışından
		// içe aktarılır; satırları sahibi olan modül yazar (#395).
		excel: excelimporthandler.New(excelimportusecase.New(deps.DB, deps.Storage, aiSvc, log).
			WithTarget(excelmapping.Payroll, payrollSvc.ExcelTarget()).
			WithTarget(excelmapping.Expenses, receiptsSvc.ExpenseTarget()).
			WithTarget(excelmapping.RetailSales, receiptsSvc.RetailSaleTarget()).
			WithTarget(excelmapping.BankTransactions, bankImporter.ExcelTarget()).
			WithTarget(excelmapping.Customers, excelcustomers.New(deps.DB))),
		warnings: warningshandler.New(warningsusecase.NewRules(warningsrepository.NewConfig(deps.Queries))).
			WithWarnings(warningsusecase.NewWarnings(warningsrepository.NewWarnings(deps.Queries))).
			// Bağlantı sağlığı uyarıları (#669 K) kontrollerle birlikte tazelenir.
			WithControls(warningscontrols.New(deps.Queries, warningEngine).
				WithConnections(warningsconnections.New(deps.Queries, warningEngine))).
			WithFlags(warningsusecase.NewFlags(deps.Queries, warningEngine)).
			WithActivity(activityRec),
		review:       reviewhandler.New(reviewSvc, activityRec),
		receipts:     receiptshandler.New(receiptsSvc).WithAudit(activityRec),
		accountrules: accountruleshandler.New(accountRulesSvc).WithMemoryAdded(suggestBackfill),
		accountplan: accountplanhandler.New(accountplanusecase.New(accountplanrepository.New(deps.DB, deps.Queries))).
			WithImported(suggestBackfill),
		planexport: planexport.NewHandler(planexport.New(deps.DB)),
		// Held expenses, Z reports, financial transactions and bank movements
		// are written by their own modules when the office applies the
		// request (#1130).
		periods: periodshandler.New(periodsusecase.New(periodsrepository.New(deps.DB).
			WithAppliers(receiptsusecase.HeldAppliers()).WithAppliers(sourcesmodule.HeldAppliers()).
			WithAppliers(bankperiodlock.HeldAppliers()))),
		summaries: summarieshandler.New(summariesusecase.New(deps.Queries, aiSvc, log)),
		// Mükellef raporu (#386).
		reports: reportsmodule.NewHandler(deps.Queries, engagementResolver),
		// Co-pilot (#392): planlayıcı AI varsa onu, yoksa kural tabanlı çözümleyiciyi kullanır.
		// Account change tools (#1154) record proposals through the journals
		// service; they never apply one.
		copilot: newCopilotHandler(deps.Queries, aiSvc, journalsmodule.New(deps.DB, deps.Storage), log),
		// Bildirimi zamanlanmış tarama (worker) gönderir; HTTP tarafına gerekmez.
		agents: agentshandler.New(agentsusecase.New(deps.Queries, nil, "", log)),
		// Ajanın izlediği klasörden Luca bordro dökümü, mizan ve yabancı
		// fatura PDF'i (#780 e): elle yüklemeyle aynı içe aktarmalar.
		agentDocs:     agentdocs.NewHandler(agentDocsSvc),
		asistan:       asistanmodule.NewHandler(asistanSvc),
		legal:         legalhandler.New(legalSvc),
		doctasks:      doctasksmodule.NewHandler(docTasksSvc),
		officedash:    &officedashmodule.Handler{Q: deps.Queries},
		officeClients: &officedashmodule.ClientsHandler{Q: deps.Queries, Store: deps.Storage, Audit: activityRec, Phones: deps.Queries, SourceReceipts: easytradeReceipts{easytradeSvc}, Uploads: deps.Storage},
		officeReview:  &officedashmodule.ReviewHandler{Q: deps.Queries},
		setup:         officesetup.NewHandler(officesetup.New(deps.DB)),
		support:       supportmodule.NewHandler(deps.Queries, supportmodule.IdentitySecretFromEnv()),
		// Resmi portallar kartı (#957): yalnız adres, şifre yok.
		officialPortals: officialportals.NewHandler(deps.Queries),
		// e-Tebligat kaydı, süre hesabı ve hatırlatma (#955): GİB'e istek yok.
		officialNotices: officialnotices.NewHandler(officialnotices.New(deps.DB, deps.Storage, notifSvc, cfg.Auth.FrontendURL, log)),
		communication:   communicationHandler(commSvc, limiter).WithPortal(deps.Queries),
		// Otomasyon kuralları (#780 C): taslak onayı istekte gönderir.
		automation: automationmodule.NewHandler(automationmodule.New(deps.DB, commSvc, notifSvc, cfg.Auth.FrontendURL, log).
			WithGate(automationmodule.TemplateForeignInvoices, foreignIntake.Enabled)),
		// WhatsApp Web uzantısı (#388): eşleştirme QR girişiyle aynı oturum modeli.
		whatsapp: whatsappmodule.NewHandler(
			whatsappmodule.New(deps.DB, receiptsSvc, docTasksSvc, deps.Storage, log).WithForeignInvoices(foreignIntake).
				// Banka ekstresi (#780): panelin ekstre içe aktarımı, aynı şablonlar.
				WithStatements(bankImporter, bankArrivals).
				WithBankFollowUp(bankFollowUp),
			whatsappmodule.NewPairings(deps.Redis, cfg.App.Env, uc), limiter).
			// Başka mükellefe taşı ve yeniden dene (#780 denetim 57-58).
			WithEngagements(engagementResolver).WithAudit(activityRec),
		vat: vatforecasthandler.New(vatSvc, activityRec).
			WithNotices(vatnotice.New(deps.Queries, vatSvc, notifSvc, cfg.Auth.FrontendURL)).
			WithRules(&vatreportrules.Service{
				Q: deps.Queries, VAT: vatSvc, Notices: vatnotice.New(deps.Queries, vatSvc, notifSvc, cfg.Auth.FrontendURL),
				Outbox: outbox.NewStore(deps.DB, deps.Queries), Notifier: notifSvc, FrontendURL: cfg.Auth.FrontendURL, Log: log,
			}).
			WithWatch(&vatwatch.Watcher{
				Q: deps.Queries, VAT: vatSvc, Config: warningsrepository.NewConfig(deps.Queries),
				Outbox: outbox.NewStore(deps.DB, deps.Queries), Notifier: notifSvc, FrontendURL: cfg.Auth.FrontendURL, Log: log,
			}).
			WithPortal(deps.Queries),
		engagements:     engagementResolver,
		related:         relatedmodule.NewHandler(relatedmodule.New(deps.Queries)),
		latedocs:        latedocsmodule.NewHandler(latedocsmodule.New(deps.Queries)),
		effort:          effortmodule.NewHandler(effortmodule.New(deps.Queries)),
		foreigninvoices: foreigninvoicesmodule.NewHandler(foreignSvc.WithJournals(journalsmodule.New(deps.DB, deps.Storage))).WithIntake(foreignIntake, deps.Queries),
		inbox:           inboxmodule.NewHandler(inboxmodule.New(deps.Queries)),
		exchangerates:   exchangeratesmodule.NewHandler(exchangeratesmodule.New(deps.Queries, nil)),
		// Tür ve dönem seçerek evrak yükleme (Oğuz'un demo geri bildirimi).
		docuploads: docuploadsmodule.NewHandler(docuploadsmodule.New(deps.DB, receiptsSvc, ublSvc,
			archivemodule.New(database.Ambient{Pool: deps.DB}, archiveStore))),
		ledgers: ledgersmodule.NewHandler(newLedgers(deps.Queries, ledgerStore, log, warningEngine)),
		// Listelerde "Luca'ya aktar (Excel)" (Oğuz'un geri bildirimi).
		lucaLists: lucaListsHandler(deps),
		// Eksik ekstre takibi (Oğuz'un geri bildirimi): eksik ay belge isteği olur.
		bankCoverage: bankcoverage.NewHandler(bankcoverage.New(deps.Queries, docTasksSvc)),
		// Masaüstü yardımcısı (Luca'ya aktar, yeni cari açma): görev kuyruğu.
		// Luca'dan mizan / bordro çekme: dosya ajan belgeleri içe aktarmasıyla okunur.
		agentTasks: agentTasksHandler(deps.DB, deps.Storage, receiptsSvc, agentTaskReports{docs: agentDocsSvc, notifier: notifSvc, frontendURL: cfg.Auth.FrontendURL, log: log}).
			WithAudit(activityRec).WithSGK(notifSvc, archivemodule.New(database.Ambient{Pool: deps.DB}, archiveStore), cfg.Auth.FrontendURL, log),
		officesite: officeSiteHandler(deps, cfg, limiter),
		// Mevzuat akışı (#1167): çekme worker'da; burada liste, AI notu, onay.
		legislation: legislationHandler(deps, cfg, aiSvc, log),
		// Kurumsal kimlik seti (#1167).
		brandKit:  brandKitHandler(deps),
		rlsScope:  rlsScope,
		taxpayers: taxpayerResolver,
	})...); err != nil {
		return nil, fmt.Errorf("httpserver: %w", err)
	}
	storagemodule.RegisterRoutes(
		mux,
		storagehandler.New(storageusecase.New(deps.Storage, deps.Queries, log), cfg.Storage.MaxBytes).WithAudit(activityRec),
		tokens,
		loader,
	)

	outboxStore := outbox.NewStore(deps.DB, deps.Queries)
	outboxPub := outbox.NewPublisher(outboxStore, eventBus, log)
	s.outboxPub = outboxPub

	s.http = &http.Server{
		Addr:         cfg.HTTP.Addr,
		Handler:      tracing.HTTP(middleware.RequestID(clientip.Middleware(ipResolver)(middleware.ServerErrors(log)(metrics.Default.HTTP(limiter.UploadGuard(periodq.Middleware(invoicerepository.WrittenMiddleware(suggestTrigger.InvoiceWritten)(mux)))))))),
		ReadTimeout:  cfg.HTTP.ReadTimeout,
		WriteTimeout: cfg.HTTP.WriteTimeout,
		IdleTimeout:  cfg.HTTP.IdleTimeout,
	}
	return s, nil
}

// Start listens until the server stops.
func (s *Server) Start() error {
	if s.outboxPub != nil {
		s.outboxStop = s.outboxPub.StartRun(context.Background())
	}
	if s.searchIndexer != nil {
		go s.searchIndexer.Bootstrap(context.Background())
	}
	s.log.Info("http_listen", "addr", s.cfg.HTTP.Addr, "env", s.cfg.App.Env)
	if err := s.http.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return fmt.Errorf("httpserver: listen: %w", err)
	}
	return nil
}

// Shutdown gracefully stops the HTTP server and the queue client.
func (s *Server) Shutdown(ctx context.Context) error {
	if s.outboxStop != nil {
		s.outboxStop()
	}
	if s.queueClient != nil {
		_ = s.queueClient.Close()
	}
	err := s.http.Shutdown(ctx)
	// Mobile receipts still being read in the background (#780): give them
	// the rest of the shutdown time.
	if s.receipts != nil {
		if werr := s.receipts.WaitReads(ctx); werr != nil {
			s.log.Warn("receipt_reads_unfinished_at_shutdown", "error", werr)
		}
	}
	return err
}

func (s *Server) handleAppConfig(w http.ResponseWriter, r *http.Request) {
	settingsSvc := settingsusecase.New(s.queries)
	letterhead, _ := settingsSvc.PublicLetterhead(r.Context())

	registrationEnabled := false
	passwordLogin := true
	passwordRegister := false
	passkeyLogin := true
	if s.authSettings != nil {
		if p, err := s.authSettings.Policy(r.Context()); err == nil {
			registrationEnabled = p.RegistrationEnabled
			passwordLogin = p.PasswordLoginEnabled
			passwordRegister = p.RegistrationEnabled && p.PasswordRegisterEnabled
			passkeyLogin = p.PasskeyLoginEnabled
		}
	}

	githubLogin, githubRegister := false, false
	if s.githubSvc != nil {
		githubLogin, _ = s.githubSvc.IsAuthEnabled(r.Context())
		reg, _ := s.githubSvc.IsRegisterEnabled(r.Context())
		githubRegister = registrationEnabled && reg
	}

	method := func(login, register bool) map[string]bool {
		return map[string]bool{"login": login, "register": register}
	}
	oauthMethod := func(provider string) map[string]bool {
		login, register := false, false
		if s.oauthProvSvc != nil {
			login, _ = s.oauthProvSvc.IsLoginEnabled(r.Context(), provider)
			reg, _ := s.oauthProvSvc.IsRegisterEnabled(r.Context(), provider)
			register = registrationEnabled && reg
		}
		return method(login, register)
	}

	responseJSON := map[string]any{
		"mode":                 "platform",
		"name":                 s.cfg.App.Name,
		"vapid_configured":     s.cfg.VAPID.PublicKey != "" && s.cfg.VAPID.PrivateKey != "",
		"github_auth_enabled":  githubLogin, // legacy
		"registration_enabled": registrationEnabled,
		"auth_methods": map[string]any{
			"password": method(passwordLogin, passwordRegister),
			"passkey":  map[string]bool{"login": passkeyLogin},
			"github":   method(githubLogin, githubRegister),
			"google":   oauthMethod("google"),
			"facebook": oauthMethod("facebook"),
			"apple":    oauthMethod("apple"),
		},
		"letterhead": letterhead,
		// The frontend mounts the /t/{slug} shell only when tenancy is on.
		"tenancy": map[string]bool{
			"enabled":    s.cfg.Tenancy.Enabled,
			"self_serve": s.cfg.Tenancy.Enabled && s.cfg.Tenancy.SelfServe,
		},
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"data":    responseJSON,
	})
}

func (s *Server) handleHealthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleReadyz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	checks := map[string]string{
		"postgres": "ok",
		"redis":    "ok",
	}
	ready := true

	if err := database.Ping(ctx, s.db); err != nil {
		checks["postgres"] = "down"
		ready = false
	}
	if err := cache.Ping(ctx, s.redis); err != nil {
		checks["redis"] = "down"
		ready = false
	}

	if s.storage != nil {
		if err := s.storage.Ping(ctx); err != nil {
			s.log.Warn("readyz_storage_soft_check", "error", err)
		}
	}
	if s.searchClient != nil && s.searchClient.Enabled() {
		if err := s.searchClient.Ping(ctx); err != nil {
			checks["meilisearch"] = "down"
			s.log.Warn("readyz_meilisearch_soft_check", "error", err)
		} else {
			checks["meilisearch"] = "ok"
		}
	}

	status := http.StatusOK
	state := "ready"
	if !ready {
		status = http.StatusServiceUnavailable
		state = "not_ready"
	}

	writeJSON(w, status, map[string]any{
		"status": state,
		"checks": checks,
	})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func newCopilotHandler(q copilotmodule.Queries, ai copilotmodule.AI, accounts copilotmodule.AccountChanger, log *slog.Logger) *copilotmodule.Handler {
	svc := copilotmodule.NewService(q)
	return copilotmodule.NewHandler(svc, copilotmodule.NewPlans(svc, copilotmodule.NewAIPlanner(ai, accounts), log))
}

// communicationHandler builds the İletişim merkezi handler; the public
// e-mail tracking routes share the API's rate limiter (#780 D).
func communicationHandler(svc *communicationmodule.Service, l communicationmodule.RateLimiter) *communicationmodule.Handler {
	h := communicationmodule.NewHandler(svc)
	h.SetRateLimiter(l)
	return h
}

// agentDocsStore keeps a nil driver nil (the service then refuses uploads
// with STORAGE_UNAVAILABLE instead of panicking).
func agentDocsStore(d storage.Driver) agentdocs.ObjectStore {
	if d == nil {
		return nil
	}
	return d
}

// agentDocsPool keeps a nil pool nil (no savepoints without a database).
func agentDocsPool(p *pgxpool.Pool) database.Pool {
	if p == nil {
		return nil
	}
	return p
}

// agentTasksHandler is the desktop helper's task queue; without a database
// the routes answer 503, without storage bulk exports cannot be claimed.
// agentTaskReports wires the report pulls of the helper (Luca'dan mizan /
// bordro çek): the agent document import and the asker's notification.
type agentTaskReports struct {
	docs        *agentdocs.Service
	notifier    agenttasksmodule.Notifier
	frontendURL string
	log         *slog.Logger
}

func agentTasksHandler(p *pgxpool.Pool, st storage.Driver, receipts *receiptsusecase.Service, rep agentTaskReports) *agenttasksmodule.Handler {
	if p == nil {
		return agenttasksmodule.NewHandler(nil, nil)
	}
	var b *agenttasksmodule.Builder
	var files agenttasksmodule.Downloader
	if st != nil {
		d := Deps{DB: p, Queries: database.QueriesFor(p)}
		b = &agenttasksmodule.Builder{Lists: lucalistsmodule.New(p).WithPlanGate(exportPlanGate(d)).WithPlanKnown(exportPlanKnown(d)), Store: st}
		if receipts != nil {
			b.Expenses = receipts
		}
		files = st
	}
	svc := agenttasksmodule.New(p, b)
	if st != nil && rep.docs != nil {
		svc.WithReports(rep.docs, rep.notifier, rep.frontendURL, rep.log)
	}
	return agenttasksmodule.NewHandler(svc, files)
}

// lucaListsHandler is the Luca list export handler; without a database the
// route answers 503 (nil service).
func lucaListsHandler(deps Deps) *lucalistsmodule.Handler {
	if deps.DB == nil {
		return lucalistsmodule.NewHandler(nil)
	}
	return lucalistsmodule.NewHandler(lucalistsmodule.New(deps.DB).WithPlanGate(exportPlanGate(deps)).WithPlanKnown(exportPlanKnown(deps)))
}

// exportPlanGate is the pre-export account check (#319): it normalizes
// codes, refuses accounts missing from the active plan and group accounts,
// and records the result as a warning. The journal export, the Luca list
// files and the expenses' Luca file all use it (#780), so a document is
// refused or written the same way on every screen.
func exportPlanGate(deps Deps) func(ctx context.Context, scope engagementctx.Scope, driver string, entries []accountingexport.Entry, block bool) ([]accountingexport.Issue, error) {
	planCfg := warningsrepository.NewConfig(deps.Queries)
	return accountplanusecase.NewGate(accountplanusecase.New(accountplanrepository.New(deps.DB, deps.Queries)),
		warningsengine.New(warningsrepository.NewWarnings(deps.Queries), planCfg), planCfg).ExportGate()
}

// exportPlanKnown tells whether the engagement has an account plan loaded
// for the program: without one exportPlanGate checks nothing, and the Luca
// files' reports say so ("plan bilinmiyor") instead of looking checked.
func exportPlanKnown(deps Deps) accountingexport.PlanKnown {
	svc := accountplanusecase.New(accountplanrepository.New(deps.DB, deps.Queries))
	return func(ctx context.Context, scope engagementctx.Scope, driver string) (bool, error) {
		res, err := svc.Check(ctx, accountplanusecase.Subject{OrganizationID: scope.OrganizationID, EngagementID: scope.ID}, driver, nil)
		return res.PlanLoaded, err
	}
}

// bankEnv picks a bank's service and token URL for a connection environment.
func bankEnv(e config.BankAPIEndpoints, env string) [2]string {
	if env == bankws.EnvTest {
		return [2]string{e.TestURL, e.TestTokenURL}
	}
	return [2]string{e.ProductionURL, e.ProductionTokenURL}
}

// legislationHandler: the office's Mevzuat page (#1167); fetching runs in
// the worker.
func legislationHandler(deps Deps, cfg config.Config, ai legislationmodule.Summarizer, log *slog.Logger) *legislationmodule.Handler {
	if deps.DB == nil {
		return legislationmodule.NewHandler(nil, nil, nil, "")
	}
	var files brandkitmodule.Files
	if deps.Storage != nil {
		files = deps.Storage
	}
	return legislationmodule.NewHandler(legislationmodule.New(deps.DB, nil, ai, legislationmodule.Config{
		BaseURL: cfg.Legislation.BaseURL, AISummary: cfg.Legislation.AISummary, AIDailyMax: cfg.Legislation.AIDailyMax,
	}, log), brandkitmodule.New(deps.DB), files, cfg.Auth.FrontendURL)
}

// brandKitHandler: the office's brand kit (Kurumsal kimlik, #1167).
func brandKitHandler(deps Deps) *brandkitmodule.Handler {
	if deps.DB == nil {
		return brandkitmodule.NewHandler(nil, nil)
	}
	var files brandkitmodule.Files
	if deps.Storage != nil {
		files = deps.Storage
	}
	return brandkitmodule.NewHandler(brandkitmodule.New(deps.DB), files)
}

// officeSiteHandler: the office's public web site (O1).
// The site carries the brand kit and the latest legislation posts, and
// takes "Mükellefimiz olun" applications (#1167).
func officeSiteHandler(deps Deps, cfg config.Config, limiter *ratelimit.Limiter) *officesitemodule.Handler {
	if deps.DB == nil {
		return officesitemodule.NewHandler(nil, nil)
	}
	var files officesitemodule.Files
	if deps.Storage != nil {
		files = deps.Storage
	}
	svc := officesitemodule.New(deps.DB, cfg.Sites.BaseDomain, cfg.Auth.FrontendURL).
		WithBrand(brandkitmodule.New(deps.DB), legislationmodule.New(deps.DB, nil, nil, legislationmodule.Config{}, nil))
	return officesitemodule.NewHandler(svc, files).WithLimiter(limiter)
}

// newLedgers builds the Defterler service: the e-defter berat warnings are
// refreshed after every change (#1167) and "Entegratörden çek" follows the
// integrator catalog (entegrator.SupportsLedgerFetch; none yet).
func newLedgers(q *db.Queries, store ledgersmodule.ObjectStore, log *slog.Logger, e *warningsengine.Engine) *ledgersmodule.Service {
	svc := ledgersmodule.New(q, store, log)
	return svc.WithWarnings(ledgersmodule.NewChecker(svc, q, e)).
		WithFetchSupport(func(ctx context.Context, taxpayerID int64) bool {
			conns, err := q.ListSourceConnections(ctx, taxpayerID)
			if err != nil {
				return false
			}
			for _, c := range conns {
				if c.Status != "disabled" && entegrator.SupportsLedgerFetch(c.SourceSystem) {
					return true
				}
			}
			return false
		})
}

// easytradeReceipts gives the month screen an Easytrade expense's receipt
// image (#1167); "no receipt" becomes officedash's own error.
type easytradeReceipts struct{ svc *easytrade.Service }

func (a easytradeReceipts) ExpenseReceipt(ctx context.Context, taxpayerID int64, sourceID string) ([]byte, string, error) {
	img, media, err := a.svc.ExpenseReceipt(ctx, taxpayerID, sourceID)
	if errors.Is(err, easytrade.ErrNoReceipt) {
		return nil, "", officedashmodule.ErrSourceNoReceipt
	}
	return img, media, err
}
