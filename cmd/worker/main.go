package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"go.uber.org/zap"
	"notification-service/internal/infra/config"
	"notification-service/internal/infra/kafka"
	"notification-service/internal/provider"
	emailprovider "notification-service/internal/provider/email"
	pushprovider "notification-service/internal/provider/push"
	pgstore "notification-service/internal/storage/postgres"
	emailworker "notification-service/internal/worker/email"
	pushworker "notification-service/internal/worker/push"
)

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

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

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

	// Kafka producer (для DLQ)
	dlqProducer := kafka.NewProducer(cfg.Kafka.Brokers)
	defer dlqProducer.Close() //nolint:errcheck

	// Providers registry
	registry := provider.NewRegistry()

	if cfg.Providers.Email.SendGrid.APIKey != "" {
		sgProvider := emailprovider.NewSendGridProvider(
			cfg.Providers.Email.SendGrid.APIKey,
			"noreply@example.com",
		)
		registry.Register(sgProvider, 1)
	}

	if cfg.Providers.Push.FCM.CredentialsFile != "" {
		fcmProvider, err := pushprovider.NewFCMProvider(ctx, cfg.Providers.Push.FCM.CredentialsFile)
		if err != nil {
			logger.Warn("FCM provider init failed, push disabled", zap.Error(err))
		} else {
			registry.Register(fcmProvider, 1)
		}
	}

	// Email worker
	emailConsumer := kafka.NewConsumer(cfg.Kafka.Brokers, kafka.TopicEmail, cfg.Kafka.ConsumerGroup)
	emailW := emailworker.New(emailConsumer, registry, store, dlqProducer, logger)

	// Push worker
	pushConsumer := kafka.NewConsumer(cfg.Kafka.Brokers, kafka.TopicPush, cfg.Kafka.ConsumerGroup)
	pushW := pushworker.New(pushConsumer, registry, store, dlqProducer, logger)

	// Graceful shutdown
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM, syscall.SIGINT)

	errCh := make(chan error, 2)

	go func() {
		if err := emailW.Run(ctx); err != nil {
			errCh <- fmt.Errorf("email worker: %w", err)
		}
	}()

	go func() {
		if err := pushW.Run(ctx); err != nil {
			errCh <- fmt.Errorf("push worker: %w", err)
		}
	}()

	logger.Info("workers started",
		zap.Strings("brokers", cfg.Kafka.Brokers),
		zap.String("consumer_group", cfg.Kafka.ConsumerGroup),
	)

	select {
	case <-stop:
		logger.Info("received shutdown signal")
		cancel()
	case err := <-errCh:
		logger.Error("worker error", zap.Error(err))
		cancel()
	}

	return nil
}
