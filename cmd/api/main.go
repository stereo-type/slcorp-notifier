package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"go.uber.org/zap"
	"notification-service/internal/api"
	"notification-service/internal/api/handler"
	"notification-service/internal/core/dedup"
	"notification-service/internal/core/notification"
	"notification-service/internal/core/routing"
	"notification-service/internal/domain"
	"notification-service/internal/infra/config"
	"notification-service/internal/infra/kafka"
	"notification-service/internal/provider"
	emailprovider "notification-service/internal/provider/email"
	pgstore "notification-service/internal/storage/postgres"
	redisstore "notification-service/internal/storage/redis"
)

// noopPrefsStore — заглушка для MVP
type noopPrefsStore struct{}

func (n *noopPrefsStore) GetPreferencesByUserID(_ context.Context, _ string) ([]*domain.UserPreference, error) {
	return nil, nil
}
func (n *noopPrefsStore) GetOptOutsByUserID(_ context.Context, _ string) ([]*domain.OptOut, error) {
	return nil, nil
}
func (n *noopPrefsStore) GetQuietHours(_ context.Context, _ string) (*domain.QuietHours, error) {
	return nil, nil
}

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

	// Config
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	ctx := context.Background()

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

	// Core services
	deduplicator := dedup.New(idempotencyStore)

	defaults := make([]domain.Channel, len(cfg.Defaults.Channels))
	for i, ch := range cfg.Defaults.Channels {
		defaults[i] = domain.Channel(ch)
	}
	if len(defaults) == 0 {
		defaults = []domain.Channel{domain.ChannelEmail}
	}

	resolver := routing.New(&noopPrefsStore{}, cacheStore, defaults)
	notifService := notification.New(store, deduplicator, resolver, kafkaProducer, logger)

	// Handlers
	notifHandler := handler.NewNotificationHandler(notifService, store)
	healthHandler := handler.NewHealthHandler(nil) // без checkers в MVP

	// Router
	router := api.NewRouter(cfg.Server.APIKey, logger, notifHandler, healthHandler)

	// HTTP server
	srv := &http.Server{
		Addr:         fmt.Sprintf(":%d", cfg.Server.Port),
		Handler:      router,
		ReadTimeout:  cfg.Server.ReadTimeout,
		WriteTimeout: cfg.Server.WriteTimeout,
	}

	// Graceful shutdown
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM, syscall.SIGINT)

	go func() {
		logger.Info("api server starting", zap.String("addr", srv.Addr))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server error", zap.Error(err))
		}
	}()

	<-stop
	logger.Info("shutting down")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	return srv.Shutdown(shutdownCtx)
}
