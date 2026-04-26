package main

// @title Notification Service API
// @version 1.0
// @description Сервис для отправки уведомлений (email, push, SMS, in-app). Поддерживает дедупликацию, маршрутизацию и асинхронную обработку.
// @contact.name Support
// @contact.email support@example.com
// @license.name MIT
// @host localhost:8087
// @BasePath /
// @securityDefinitions.apikey BearerAuth
// @in header
// @name Authorization
// @description Вставьте JWT токен в формате: Bearer {token}
// @securityDefinitions.apikey AdminKey
// @in header
// @name X-Admin-Key

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	goredis "github.com/redis/go-redis/v9"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"go.uber.org/zap"
	"google.golang.org/grpc"

	"notifier/internal/infra/profiler"

	"notifier/internal/api"
	grpcserver "notifier/internal/api/grpc"
	pb "notifier/internal/api/grpc/pb/notification/v1"
	"notifier/internal/api/handler"
	"notifier/internal/core/auth"
	"notifier/internal/core/dedup"
	"notifier/internal/core/notification"
	"notifier/internal/core/ratelimit"
	"notifier/internal/core/routing"
	"notifier/internal/core/scheduler"
	coretemplate "notifier/internal/core/template"
	"notifier/internal/domain"
	"notifier/internal/infra/config"
	"notifier/internal/infra/kafka"
	outboxpkg "notifier/internal/infra/outbox"
	s3client "notifier/internal/infra/s3"
	"notifier/internal/infra/telemetry"
	"notifier/internal/provider"
	emailprovider "notifier/internal/provider/email"
	tgprovider "notifier/internal/provider/telegram"
	pgstore "notifier/internal/storage/postgres"
	redisstore "notifier/internal/storage/redis"
	inappworker "notifier/internal/worker/inapp"
	tgworker "notifier/internal/worker/telegram"
)

// redisChecker адаптирует redis.Client к интерфейсу handler.Checker.
type redisChecker struct{ c *goredis.Client }

func (r *redisChecker) Ping(ctx context.Context) error { return r.c.Ping(ctx).Err() }

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	// Logger
	logger, err := zap.NewProduction()
	if err != nil {
		return fmt.Errorf("init logger: %w", err)
	}
	defer logger.Sync() //nolint:errcheck

	// Metrics
	metrics := telemetry.NewMetrics()

	// Config
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Profiler — встроенный веб-профайлер на /debug/profiler
	profilerStore := profiler.NewStore()
	profilerExp := profiler.NewExporter(profilerStore)
	profilerHandler := profiler.NewHandler(profilerStore)

	logger.Info("profiler enabled", zap.String("url", "http://localhost:8087/debug/profiler"))

	// OpenTelemetry tracer — всегда включён (профайлер работает даже без Jaeger)
	shutdownTracer, err := telemetry.InitTracer(ctx, "notifier-api", cfg.Server.OtelEndpoint, profilerExp)
	if err != nil {
		logger.Warn("otel tracer init failed, tracing disabled", zap.Error(err))
	} else {
		defer func() { _ = shutdownTracer(context.Background()) }()
	}

	// PostgreSQL
	pool, err := pgstore.NewPool(ctx,
		cfg.Postgres.DSN,
		cfg.Postgres.MaxOpenConns,
		cfg.Postgres.MaxIdleConns,
		cfg.Postgres.ConnMaxLifetime,
	)
	if err != nil {
		return fmt.Errorf("postgres: %w", err)
	}
	defer pool.Close()

	store := pgstore.NewNotificationStore(pool)
	templateStore := pgstore.NewTemplateStore(pool)
	attachmentStore := pgstore.NewAttachmentStore(pool)
	bulkStore := pgstore.NewBulkJobStore(pool)

	// Redis
	redisClient, err := redisstore.NewClient(cfg.Redis.Addr, cfg.Redis.Password, cfg.Redis.DB)
	if err != nil {
		return fmt.Errorf("redis: %w", err)
	}
	defer redisClient.Close()

	idempotencyStore := redisstore.NewIdempotencyStore(redisClient)
	cacheStore := redisstore.NewCache(redisClient)

	// Kafka producer
	kafkaProducer := kafka.NewProducer(cfg.Kafka.Brokers)
	defer kafkaProducer.Close() //nolint:errcheck

	// Providers
	registry := provider.NewRegistry()
	if cfg.Providers.Email.SendGrid.APIKey != "" {
		sgProvider := emailprovider.NewSendGridProvider(
			cfg.Providers.Email.SendGrid.APIKey,
			"noreply@example.com",
		)
		registry.Register(sgProvider, 1)
	}
	if cfg.Providers.Telegram.BotToken != "" {
		registry.Register(tgprovider.NewProvider(cfg.Providers.Telegram.BotToken), 1)
	}

	// Contact store + Telegram link store
	contactStore := pgstore.NewContactStore(pool)
	telegramLinkStore := redisstore.NewTelegramLinkStore(redisClient)

	// Core services
	deduplicator := dedup.New(idempotencyStore)

	defaults := make([]domain.Channel, len(cfg.Defaults.Channels))
	for i, ch := range cfg.Defaults.Channels {
		defaults[i] = domain.Channel(ch)
	}
	if len(defaults) == 0 {
		defaults = []domain.Channel{domain.ChannelEmail}
	}

	resolver := routing.New(store, cacheStore, defaults)
	notifService := notification.New(store, deduplicator, resolver, logger)

	// Rate limiter: 60 уведомлений в час на пользователя
	rateLimiter := ratelimit.New(redisstore.NewRateCounter(redisClient), 60, time.Hour)
	notifService.WithRateLimiter(rateLimiter)
	notifService.WithContactStore(contactStore)

	// Outbox relay
	outboxStore := outboxpkg.NewStore(pool)
	outboxRelay := outboxpkg.NewRelay(outboxStore, kafkaProducer, logger)

	// Bulk service
	bulkService := scheduler.NewBulkService(bulkStore, kafkaProducer, logger)

	// Handlers
	notifHandler := handler.NewNotificationHandler(notifService, store)
	bulkHandler := handler.NewBulkHandler(bulkService, bulkStore)
	healthHandler := handler.NewHealthHandler(map[string]handler.Checker{
		"postgres": pool,
		"redis":    &redisChecker{redisClient},
		"kafka":    kafkaProducer,
	})
	prefsHandler := handler.NewPreferencesHandler(store)

	renderer := coretemplate.NewRenderer()
	templateHandler := handler.NewTemplateHandler(templateStore, renderer)

	// S3 client
	s3Cfg := cfg.S3
	var attachmentS3Client handler.S3Client
	if s3Cfg.Bucket != "" {
		c, err := s3client.New(ctx,
			s3Cfg.Region,
			s3Cfg.Bucket,
			s3Cfg.Endpoint,
			s3Cfg.AccessKeyID,
			s3Cfg.SecretAccessKey,
		)
		if err != nil {
			return fmt.Errorf("s3 client: %w", err)
		}
		attachmentS3Client = c
	}

	attachmentHandler := handler.NewAttachmentHandler(attachmentS3Client, attachmentStore)
	contactHandler := handler.NewContactHandler(contactStore, telegramLinkStore, cfg.Providers.Telegram.BotUsername, logger)
	telegramWebhookHandler := handler.NewTelegramWebhookHandler(telegramLinkStore, contactStore, cfg.Providers.Telegram.WebhookSecret, logger)

	// In-App WebSocket hub
	inappHub := inappworker.NewHub(logger)
	defer inappHub.Close() //nolint:errcheck

	wsHandler := handler.NewWebSocketHandler(inappHub, logger)

	// Kafka consumer для in-app worker
	inappConsumer := kafka.NewConsumer(cfg.Kafka.Brokers, kafka.TopicInApp, cfg.Kafka.ConsumerGroup)
	inappW := inappworker.New(inappConsumer, inappHub, logger)

	// Telegram Kafka consumer + worker
	tgConsumer := kafka.NewConsumer(cfg.Kafka.Brokers, kafka.TopicTelegram, cfg.Kafka.ConsumerGroup)
	tgW := tgworker.New(tgConsumer, registry, store, kafkaProducer, logger)

	// Auth
	clientStore := pgstore.NewClientStore(pool)
	authSvc := auth.NewService(clientStore, cfg.Server.JWTSecret, cfg.Server.JWTExpiry)
	authHandler := handler.NewAuthHandler(authSvc)
	adminHandler := handler.NewAdminHandler(clientStore)

	// Router
	router := api.NewRouter(authSvc, cfg.Server.AdminKey, logger, metrics, profilerHandler, authHandler, adminHandler, notifHandler, healthHandler, wsHandler, prefsHandler, templateHandler, attachmentHandler, bulkHandler, contactHandler, telegramWebhookHandler)

	// HTTP server
	srv := &http.Server{
		Addr:         fmt.Sprintf(":%d", cfg.Server.Port),
		Handler:      router,
		ReadTimeout:  cfg.Server.ReadTimeout,
		WriteTimeout: cfg.Server.WriteTimeout,
	}

	// gRPC server
	grpcSrv := grpc.NewServer(
		grpc.StatsHandler(otelgrpc.NewServerHandler()),
	)
	notifGRPCServer := grpcserver.NewNotificationServer(notifService, store, bulkStore)
	pb.RegisterNotificationServiceServer(grpcSrv, notifGRPCServer)

	grpcPort := cfg.Server.GRPCPort
	if grpcPort == 0 {
		grpcPort = 9090
	}
	grpcAddr := fmt.Sprintf(":%d", grpcPort)

	// Graceful shutdown
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM, syscall.SIGINT)

	errCh := make(chan error, 3)

	// Запустить outbox relay
	go func() {
		if err := outboxRelay.Run(ctx); err != nil {
			errCh <- fmt.Errorf("outbox relay: %w", err)
		}
	}()

	// Запустить in-app worker в горутине
	go func() {
		if err := inappW.Run(ctx); err != nil {
			errCh <- fmt.Errorf("in-app worker: %w", err)
		}
	}()

	// Запустить telegram worker в горутине
	go func() {
		if err := tgW.Run(ctx); err != nil {
			errCh <- fmt.Errorf("telegram worker: %w", err)
		}
	}()

	go func() {
		logger.Info("api server starting", zap.String("addr", srv.Addr))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server error", zap.Error(err))
		}
	}()

	go func() {
		lis, err := net.Listen("tcp", grpcAddr)
		if err != nil {
			errCh <- fmt.Errorf("grpc listen: %w", err)
			return
		}
		logger.Info("grpc server starting", zap.String("addr", grpcAddr))
		if err := grpcSrv.Serve(lis); err != nil {
			logger.Error("grpc server error", zap.Error(err))
		}
	}()

	select {
	case <-stop:
		logger.Info("shutting down")
	case err := <-errCh:
		logger.Error("worker error", zap.Error(err))
	}

	grpcSrv.GracefulStop()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	return srv.Shutdown(shutdownCtx)
}
