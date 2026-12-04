package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/config"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/logging"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/metrics"
	logsusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/logs/usecase"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/observability"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/fieldcrypt"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/queue"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/tracing"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/workerapp"

	"github.com/hibiken/asynq"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		_, _ = os.Stderr.WriteString("config load failed: " + err.Error() + "\n")
		os.Exit(1)
	}

	log := logging.New(cfg.Log.Level, cfg.Log.Format)
	flushSentry, err := observability.Init(cfg.Sentry, "worker")
	if err != nil {
		log.Warn("sentry_init_failed", "error", err)
	} else if observability.Enabled() {
		log.Info("sentry_enabled", "environment", cfg.Sentry.Environment, "traces_sample_rate", cfg.Sentry.TracesSampleRate)
	}
	defer flushSentry()
	// exit flushes pending error events before leaving (os.Exit skips defers).
	exit := func(code int) {
		flushSentry()
		os.Exit(code)
	}
	log = slog.New(observability.NewSlogHandler(log.Handler()))
	if !cfg.Queue.Enabled {
		log.Error("queue_disabled")
		exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	// OpenTelemetry (#179): off unless OTEL_EXPORTER_OTLP_ENDPOINT is set.
	if shutdownTracing, err := tracing.Init(ctx, cfg.Tracing, "worker"); err != nil {
		log.Warn("tracing_init_failed", "error", err)
	} else {
		if cfg.Tracing.Endpoint != "" {
			log.Info("tracing_enabled", "service", cfg.Tracing.ServiceName, "sample_ratio", cfg.Tracing.SampleRatio)
		}
		defer func() {
			sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = shutdownTracing(sctx)
		}()
	}

	// Alan düzeyinde şifreleme (#168): ham banka/fatura verisi FIELD_ENCRYPTION_KEY
	// ile mühürlenir. Anahtar geçersizse başlama; düz metin yazmak sessizce olmasın.
	if fc, err := fieldcrypt.Install(cfg.Encryption); err != nil {
		log.Error("field_encryption_init_failed", "error", err)
		exit(1)
	} else if fc == nil {
		log.Warn("field_encryption_disabled")
	}
	pool, err := database.NewPostgresPool(ctx, cfg.DB)
	if err != nil {
		log.Error("database_init_failed", "error", err)
		exit(1)
	}
	defer pool.Close()

	persist := logging.Attach(log, logsusecase.New(database.NewQueries(pool)))
	// Outermost: the app_logs table and the error tracker get scrubbed
	// records too, with request and office ids (#179).
	log = slog.New(logging.Redact(persist.Logger().Handler()))
	defer persist.Close()

	// Prometheus metrics with queue depth (#179).
	inspector := asynq.NewInspector(asynq.RedisClientOpt{Addr: cfg.Redis.Addr, Password: cfg.Redis.Password, DB: cfg.Redis.DB})
	defer func() { _ = inspector.Close() }()
	metrics.Default.MustRegister(metrics.NewQueueCollector(inspector, queue.AllQueues()))
	if err := metrics.Default.Serve(ctx, cfg.Metrics.WorkerAddr, cfg.Metrics.Token, log); err != nil {
		log.Warn("metrics_listen_failed", "addr", cfg.Metrics.WorkerAddr, "error", err)
	}

	if err := workerapp.Run(ctx, cfg, log, pool); err != nil {
		log.Error("worker_failed", "error", err)
		exit(1)
	}
}
