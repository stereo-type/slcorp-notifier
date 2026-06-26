package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	goredis "github.com/redis/go-redis/v9"
	"go.uber.org/zap"

	"remarka/internal/api"
	"remarka/internal/api/handler"
	"remarka/internal/infra/config"
	"remarka/internal/infra/database"
	"remarka/internal/infra/kafka"
	"remarka/internal/infra/profiler"
	"remarka/internal/infra/telemetry"
	"remarka/internal/modules/users"
	redisstore "remarka/internal/storage/redis"
)

type sqlChecker struct{ db *sql.DB }

func (c sqlChecker) Ping(ctx context.Context) error { return c.db.PingContext(ctx) }

type redisChecker struct{ client *goredis.Client }

func (c redisChecker) Ping(ctx context.Context) error { return c.client.Ping(ctx).Err() }

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "api failed: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	logger, err := zap.NewProduction()
	if err != nil {
		return fmt.Errorf("init logger: %w", err)
	}
	defer logger.Sync() //nolint:errcheck

	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var profilerStore *profiler.Store
	var profilerHandler *profiler.Handler
	if cfg.Profiler.Enabled {
		profilerStore = profiler.NewStore()
		profilerHandler = profiler.NewHandler(profilerStore)
		shutdownTracer, err := telemetry.InitTracer(ctx, cfg.App.Name+"-api", cfg.Observability.OTelEndpoint, profiler.NewExporter(profilerStore))
		if err != nil {
			logger.Warn("otel tracer init failed", zap.Error(err))
		} else {
			defer func() { _ = shutdownTracer(context.Background()) }()
		}
	} else {
		shutdownTracer, err := telemetry.InitTracer(ctx, cfg.App.Name+"-api", cfg.Observability.OTelEndpoint)
		if err != nil {
			logger.Warn("otel tracer init failed", zap.Error(err))
		} else {
			defer func() { _ = shutdownTracer(context.Background()) }()
		}
	}

	readiness := make(map[string]handler.Checker)
	var userRepo users.Repository

	if cfg.Postgres.DSN != "" {
		gormDB, err := database.NewGORM(cfg.Postgres.DSN)
		if err != nil {
			return fmt.Errorf("open postgres: %w", err)
		}
		sqlDB, err := gormDB.DB()
		if err != nil {
			return fmt.Errorf("postgres sql db: %w", err)
		}
		defer sqlDB.Close() //nolint:errcheck
		readiness["postgres"] = sqlChecker{db: sqlDB}
		userRepo = users.NewRepository(gormDB)
	}

	var redisClient *goredis.Client
	if cfg.Redis.Addr != "" {
		redisClient, err = redisstore.NewClient(cfg.Redis.Addr, cfg.Redis.Password, cfg.Redis.DB)
		if err != nil {
			return fmt.Errorf("open redis: %w", err)
		}
		defer redisClient.Close() //nolint:errcheck
		readiness["redis"] = redisChecker{client: redisClient}
	}

	var kafkaProducer *kafka.Producer
	if len(cfg.Kafka.Brokers) > 0 {
		kafkaProducer = kafka.NewProducer(cfg.Kafka.Brokers)
		defer kafkaProducer.Close() //nolint:errcheck
		readiness["kafka"] = kafkaProducer
	}

	healthHandler := handler.NewHealthHandler(readiness)
	router := api.NewRouter(api.RouterDeps{
		Logger:          logger,
		Metrics:         telemetry.NewMetrics(),
		Health:          healthHandler,
		Users:           userRepo,
		ProfilerStore:   profilerStore,
		ProfilerHandler: profilerHandler,
		ProfilerEnabled: cfg.Profiler.Enabled,
	})

	server := &http.Server{
		Addr:         fmt.Sprintf(":%d", cfg.Server.Port),
		Handler:      router,
		ReadTimeout:  cfg.Server.ReadTimeout,
		WriteTimeout: cfg.Server.WriteTimeout,
		IdleTimeout:  cfg.Server.IdleTimeout,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("api server starting", zap.String("addr", server.Addr))
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)

	select {
	case sig := <-stop:
		logger.Info("shutdown signal received", zap.String("signal", sig.String()))
	case err := <-errCh:
		logger.Error("api server error", zap.Error(err))
		cancel()
	}

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()
	return server.Shutdown(shutdownCtx)
}
