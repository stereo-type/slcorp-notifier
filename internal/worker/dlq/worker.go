package dlq

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"notifier/internal/domain"
	kafkamsg "notifier/internal/infra/kafka"
	"notifier/internal/provider"
)

const (
	defaultMaxRetries = 3
)

// KafkaConsumer читает сообщения из Kafka.
type KafkaConsumer interface {
	Consume(ctx context.Context, handler kafkamsg.HandlerFunc) error
}

// NotificationStore обновляет статусы доставки.
type NotificationStore interface {
	UpdateChannelStatus(ctx context.Context, id uuid.UUID, status domain.Status, provider, externalID, errMsg string) error
	UpdateNotificationStatus(ctx context.Context, id uuid.UUID, status domain.Status) error
}

// DLQWorker читает из notifications.dlq и повторно пытается доставить уведомления.
// При исчерпании попыток маркирует канал как permanently_failed.
type DLQWorker struct {
	consumer   KafkaConsumer
	registry   *provider.Registry
	store      NotificationStore
	logger     *zap.Logger
	maxRetries int
}

// New создаёт DLQWorker.
func New(
	consumer KafkaConsumer,
	registry *provider.Registry,
	store NotificationStore,
	logger *zap.Logger,
) *DLQWorker {
	return &DLQWorker{
		consumer:   consumer,
		registry:   registry,
		store:      store,
		logger:     logger,
		maxRetries: defaultMaxRetries,
	}
}

// WithMaxRetries задаёт максимальное количество повторных попыток.
func (w *DLQWorker) WithMaxRetries(n int) *DLQWorker {
	w.maxRetries = n
	return w
}

// Run запускает цикл обработки DLQ-сообщений. Блокирует до отмены ctx.
func (w *DLQWorker) Run(ctx context.Context) error {
	w.logger.Info("dlq worker started", zap.Int("max_retries", w.maxRetries))
	return w.consumer.Consume(ctx, w.handle)
}

func (w *DLQWorker) handle(ctx context.Context, msg kafkamsg.ConsumedMessage) error {
	var km kafkamsg.Message
	if err := json.Unmarshal(msg.Value, &km); err != nil {
		w.logger.Error("dlq: unmarshal kafka message", zap.Error(err))
		return nil // не блокируем очередь на битом сообщении
	}

	channelID, err := uuid.Parse(km.ChannelID)
	if err != nil {
		w.logger.Error("dlq: parse channel_id", zap.Error(err))
		return nil
	}

	notifID, _ := uuid.Parse(km.NotificationID)
	ch := domain.Channel(km.Channel)
	providers := w.registry.Get(ch)
	if len(providers) == 0 {
		w.logger.Warn("dlq: no providers for channel",
			zap.String("channel", km.Channel),
			zap.String("notification_id", km.NotificationID),
		)
		_ = w.store.UpdateChannelStatus(ctx, channelID, domain.StatusPermanentlyFailed, "", "",
			fmt.Sprintf("no providers for channel: %s", km.Channel))
		_ = w.store.UpdateNotificationStatus(ctx, notifID, domain.StatusPermanentlyFailed)
		return nil
	}

	domainMsg := kafkaToDomain(&km)

	var lastErr error
	for _, p := range providers {
		extID, err := w.sendWithRetry(ctx, p, domainMsg)
		if err != nil {
			if errors.Is(err, provider.ErrCircuitOpen) {
				w.logger.Debug("dlq: circuit breaker open, skipping provider",
					zap.String("provider", p.Name()),
				)
			} else {
				w.logger.Warn("dlq: provider failed",
					zap.String("provider", p.Name()),
					zap.String("notification_id", km.NotificationID),
					zap.Error(err),
				)
			}
			lastErr = err
			continue
		}

		// Успех
		_ = w.store.UpdateChannelStatus(ctx, channelID, domain.StatusDelivered, p.Name(), extID, "")
		_ = w.store.UpdateNotificationStatus(ctx, notifID, domain.StatusDelivered)
		w.logger.Info("dlq: notification re-delivered",
			zap.String("notification_id", km.NotificationID),
			zap.String("channel", km.Channel),
			zap.String("provider", p.Name()),
			zap.String("external_id", extID),
		)
		return nil
	}

	// Все провайдеры исчерпаны — помечаем как permanently_failed
	errMsg := "all providers failed after dlq retry"
	if lastErr != nil {
		errMsg = fmt.Sprintf("%s: %v", errMsg, lastErr)
	}
	_ = w.store.UpdateChannelStatus(ctx, channelID, domain.StatusPermanentlyFailed, "", "", errMsg)
	_ = w.store.UpdateNotificationStatus(ctx, notifID, domain.StatusPermanentlyFailed)
	w.logger.Error("dlq: all providers exhausted, marking permanently_failed",
		zap.String("notification_id", km.NotificationID),
		zap.String("channel", km.Channel),
		zap.Error(lastErr),
	)
	return lastErr
}

// sendWithRetry пытается отправить maxRetries раз с exponential backoff.
func (w *DLQWorker) sendWithRetry(ctx context.Context, p provider.Provider, msg *domain.Message) (string, error) {
	backoff := time.Second
	var lastErr error
	for i := 0; i < w.maxRetries; i++ {
		extID, err := p.Send(ctx, msg)
		if err == nil {
			return extID, nil
		}
		if errors.Is(err, provider.ErrCircuitOpen) {
			return "", err
		}
		lastErr = err
		if i < w.maxRetries-1 {
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-time.After(backoff):
			}
			backoff *= 2
		}
	}
	return "", lastErr
}

func kafkaToDomain(km *kafkamsg.Message) *domain.Message {
	notifID, _ := uuid.Parse(km.NotificationID)
	return &domain.Message{
		NotificationID: notifID,
		UserID:         km.UserID,
		Channel:        domain.Channel(km.Channel),
		Priority:       domain.Priority(km.Priority),
		To:             km.To,
		Subject:        km.Subject,
		BodyHTML:       km.BodyHTML,
		BodyText:       km.BodyText,
		Metadata: domain.MessageMetadata{
			Type:        km.Metadata.Type,
			TemplateID:  km.Metadata.TemplateID,
			Attempt:     km.Metadata.Attempt,
			MaxAttempts: km.Metadata.MaxAttempts,
		},
	}
}
