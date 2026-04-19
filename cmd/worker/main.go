package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"go.uber.org/zap"

	"notifier/internal/core/dedup"
	"notifier/internal/core/notification"
	"notifier/internal/core/routing"
	"notifier/internal/core/scheduler"
	"notifier/internal/domain"
	"notifier/internal/infra/config"
	"notifier/internal/infra/kafka"
	outboxpkg "notifier/internal/infra/outbox"
	"notifier/internal/infra/telemetry"
	"notifier/internal/provider"
	emailprovider "notifier/internal/provider/email"
	pushprovider "notifier/internal/provider/push"
	smsprovider "notifier/internal/provider/sms"
	chstore "notifier/internal/storage/clickhouse"
	pgstore "notifier/internal/storage/postgres"
	redisstore "notifier/internal/storage/redis"
	bulkworker "notifier/internal/worker/bulk"
	dlqworker "notifier/internal/worker/dlq"
	emailworker "notifier/internal/worker/email"
	pushworker "notifier/internal/worker/push"
	smsworker "notifier/internal/worker/sms"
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
	bulkStore := pgstore.NewBulkJobStore(pool)

	// Kafka producer (для DLQ и outbox relay)
	dlqProducer := kafka.NewProducer(cfg.Kafka.Brokers)
	defer dlqProducer.Close() //nolint:errcheck

	// Outbox relay (отдельный producer для outbox)
	outboxKafkaProducer := kafka.NewProducer(cfg.Kafka.Brokers)
	defer outboxKafkaProducer.Close() //nolint:errcheck
	outboxStore := outboxpkg.NewStore(pool)
	outboxRelay := outboxpkg.NewRelay(outboxStore, outboxKafkaProducer, logger)

	// Metrics + providers registry с circuit breaker
	metrics := telemetry.NewMetrics()
	registry := provider.NewRegistryWithCB(metrics.ProviderCBState)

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

	if cfg.Providers.SMS.Twilio.AccountSID != "" {
		twilioProvider := smsprovider.NewTwilioProvider(
			cfg.Providers.SMS.Twilio.AccountSID,
			cfg.Providers.SMS.Twilio.AuthToken,
			cfg.Providers.SMS.Twilio.FromNumber,
		)
		registry.Register(twilioProvider, 1)
	}

	// Redis (для dedup в notification service, используется bulk worker)
	redisClient, err := redisstore.NewClient(cfg.Redis.Addr, cfg.Redis.Password, cfg.Redis.DB)
	if err != nil {
		return fmt.Errorf("redis: %w", err)
	}
	defer redisClient.Close()

	idempotencyStore := redisstore.NewIdempotencyStore(redisClient)
	cacheStore := redisstore.NewCache(redisClient)

	// Notification service (используется bulk worker)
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

	// ClickHouse (опционально — аналитика)
	var chWriter *chstore.Writer
	if cfg.ClickHouse.Addr != "" {
		chConn, err := chstore.NewClient(ctx, cfg.ClickHouse.Addr, cfg.ClickHouse.Database, cfg.ClickHouse.Username, cfg.ClickHouse.Password)
		if err != nil {
			logger.Warn("clickhouse init failed, analytics disabled", zap.Error(err))
		} else {
			defer chConn.Close() //nolint:errcheck
			chWriter = chstore.NewWriter(chConn)
			logger.Info("clickhouse analytics enabled", zap.String("addr", cfg.ClickHouse.Addr))
		}
	}

	// Email worker
	emailConsumer := kafka.NewConsumer(cfg.Kafka.Brokers, kafka.TopicEmail, cfg.Kafka.ConsumerGroup)
	emailW := emailworker.New(emailConsumer, registry, store, dlqProducer, logger)
	if chWriter != nil {
		emailW.WithEventWriter(chWriter)
	}

	// Push worker
	pushConsumer := kafka.NewConsumer(cfg.Kafka.Brokers, kafka.TopicPush, cfg.Kafka.ConsumerGroup)
	pushW := pushworker.New(pushConsumer, registry, store, dlqProducer, logger)
	if chWriter != nil {
		pushW.WithEventWriter(chWriter)
	}

	// SMS worker
	smsConsumer := kafka.NewConsumer(cfg.Kafka.Brokers, kafka.TopicSMS, cfg.Kafka.ConsumerGroup)
	smsW := smsworker.New(smsConsumer, registry, store, dlqProducer, logger)
	if chWriter != nil {
		smsW.WithEventWriter(chWriter)
	}

	// DLQ worker
	dlqConsumer := kafka.NewConsumer(cfg.Kafka.Brokers, kafka.TopicDLQ, cfg.Kafka.ConsumerGroup+"-dlq")
	dlqW := dlqworker.New(dlqConsumer, registry, store, logger)

	// Bulk worker
	bulkConsumer := kafka.NewConsumer(cfg.Kafka.Brokers, kafka.TopicBulk, cfg.Kafka.ConsumerGroup)
	bulkW := bulkworker.New(bulkConsumer, notifService, bulkStore, logger)

	// Scheduler (отложенная отправка)
	sched := scheduler.New(store, dlqProducer, logger).
		WithLeaderElection(redisstore.NewLocker(redisClient))

	// Graceful shutdown
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM, syscall.SIGINT)

	errCh := make(chan error, 7)

	go func() {
		if err := outboxRelay.Run(ctx); err != nil {
			errCh <- fmt.Errorf("outbox relay: %w", err)
		}
	}()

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

	go func() {
		if err := smsW.Run(ctx); err != nil {
			errCh <- fmt.Errorf("sms worker: %w", err)
		}
	}()

	go func() {
		if err := bulkW.Run(ctx); err != nil {
			errCh <- fmt.Errorf("bulk worker: %w", err)
		}
	}()

	go func() {
		if err := sched.Run(ctx); err != nil {
			errCh <- fmt.Errorf("scheduler: %w", err)
		}
	}()

	go func() {
		if err := dlqW.Run(ctx); err != nil {
			errCh <- fmt.Errorf("dlq worker: %w", err)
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
