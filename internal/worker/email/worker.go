package email

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"notifier/internal/domain"
	kafkamsg "notifier/internal/infra/kafka"
	"notifier/internal/provider"
	chstore "notifier/internal/storage/clickhouse"
)

// NotificationStore обновляет статусы доставки.
type NotificationStore interface {
	UpdateChannelStatus(ctx context.Context, id uuid.UUID, status domain.Status, provider, externalID, errMsg string) error
	UpdateNotificationStatus(ctx context.Context, id uuid.UUID, status domain.Status) error
}

// KafkaConsumer читает сообщения из Kafka.
type KafkaConsumer interface {
	Consume(ctx context.Context, handler kafkamsg.HandlerFunc) error
}

// KafkaProducer публикует в DLQ.
type KafkaProducer interface {
	Publish(ctx context.Context, topic string, key, value []byte) error
}

// EventWriter записывает аналитические события.
type EventWriter interface {
	WriteEvent(ctx context.Context, event chstore.NotificationEvent) error
}

// EmailWorker читает из notifications.email и отправляет через провайдеров.
//
//nolint:revive
type EmailWorker struct {
	consumer    KafkaConsumer
	registry    *provider.Registry
	store       NotificationStore
	producer    KafkaProducer
	eventWriter EventWriter // nil — аналитика отключена
	logger      *zap.Logger
}

// New создаёт EmailWorker.
func New(
	consumer KafkaConsumer,
	registry *provider.Registry,
	store NotificationStore,
	producer KafkaProducer,
	logger *zap.Logger,
) *EmailWorker {
	return &EmailWorker{
		consumer: consumer,
		registry: registry,
		store:    store,
		producer: producer,
		logger:   logger,
	}
}

// WithEventWriter подключает запись аналитических событий.
func (w *EmailWorker) WithEventWriter(ew EventWriter) *EmailWorker {
	w.eventWriter = ew
	return w
}

// Run запускает цикл обработки сообщений. Блокирует до отмены ctx
// и дожидается завершения текущего in-flight сообщения перед выходом.
func (w *EmailWorker) Run(ctx context.Context) error {
	w.logger.Info("email worker started")
	var wg sync.WaitGroup
	err := w.consumer.Consume(ctx, func(ctx context.Context, msg kafkamsg.ConsumedMessage) error {
		wg.Add(1)
		defer wg.Done()
		return w.handle(ctx, msg)
	})
	wg.Wait()
	return err
}

func (w *EmailWorker) handle(ctx context.Context, msg kafkamsg.ConsumedMessage) error {
	var km kafkamsg.Message
	if err := json.Unmarshal(msg.Value, &km); err != nil {
		w.logger.Error("unmarshal kafka message", zap.Error(err))
		return nil // не блокируем очередь на битом сообщении
	}

	domainMsg := kafkaToDomain(&km)
	providers := w.registry.Get(domain.ChannelEmail)

	channelID, err := uuid.Parse(km.ChannelID)
	if err != nil {
		w.logger.Error("parse channel_id", zap.Error(err))
		return nil
	}

	var lastErr error
	for _, p := range providers {
		extID, err := w.sendWithRetry(ctx, p, domainMsg, km.Metadata.MaxAttempts)
		if err != nil {
			if errors.Is(err, provider.ErrCircuitOpen) {
				w.logger.Debug("circuit breaker open, skipping provider",
					zap.String("provider", p.Name()),
				)
			} else {
				w.logger.Warn("provider failed",
					zap.String("provider", p.Name()),
					zap.Error(err),
				)
			}
			lastErr = err
			continue
		}

		// Успех
		notifID, _ := uuid.Parse(km.NotificationID)
		_ = w.store.UpdateChannelStatus(ctx, channelID, domain.StatusDelivered, p.Name(), extID, "")
		_ = w.store.UpdateNotificationStatus(ctx, notifID, domain.StatusDelivered)
		w.writeEvent(ctx, &km, p.Name(), "delivered")
		w.logger.Info("email delivered",
			zap.String("notification_id", km.NotificationID),
			zap.String("provider", p.Name()),
			zap.String("external_id", extID),
		)
		return nil
	}

	// Все провайдеры упали — отправить в DLQ
	notifID, _ := uuid.Parse(km.NotificationID)
	_ = w.store.UpdateChannelStatus(ctx, channelID, domain.StatusFailed, "", "", fmt.Sprintf("%v", lastErr))
	_ = w.store.UpdateNotificationStatus(ctx, notifID, domain.StatusFailed)
	w.writeEvent(ctx, &km, "", "failed")
	_ = w.producer.Publish(ctx, kafkamsg.TopicDLQ, []byte(km.UserID), msg.Value)
	w.logger.Error("all providers failed, sent to DLQ",
		zap.String("notification_id", km.NotificationID),
		zap.Error(lastErr),
	)
	return lastErr
}

// sendWithRetry пытается отправить maxAttempts раз с exponential backoff.
// Если провайдер возвращает ErrCircuitOpen — retry не выполняется.
func (w *EmailWorker) sendWithRetry(ctx context.Context, p provider.Provider, msg *domain.Message, maxAttempts int) (string, error) {
	if maxAttempts <= 0 {
		maxAttempts = 3
	}
	backoff := time.Second
	var lastErr error
	for i := 0; i < maxAttempts; i++ {
		extID, err := p.Send(ctx, msg)
		if err == nil {
			return extID, nil
		}
		if errors.Is(err, provider.ErrCircuitOpen) {
			return "", err
		}
		lastErr = err
		if i < maxAttempts-1 {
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

func (w *EmailWorker) writeEvent(ctx context.Context, km *kafkamsg.Message, providerName, status string) {
	if w.eventWriter == nil {
		return
	}
	event := chstore.NotificationEvent{
		EventTime:      time.Now().UTC(),
		NotificationID: km.NotificationID,
		UserID:         km.UserID,
		Type:           km.Metadata.Type,
		Channel:        km.Channel,
		Provider:       providerName,
		Status:         status,
	}
	go func() {
		if err := w.eventWriter.WriteEvent(context.Background(), event); err != nil {
			w.logger.Warn("clickhouse write event failed", zap.Error(err))
		}
	}()
}

func kafkaToDomain(km *kafkamsg.Message) *domain.Message {
	notifID, _ := uuid.Parse(km.NotificationID)
	contact := domain.ContactFromKafka(km.ContactType, km.To, km.ContactData)
	return &domain.Message{
		NotificationID: notifID,
		UserID:         km.UserID,
		Channel:        domain.Channel(km.Channel),
		Priority:       domain.Priority(km.Priority),
		To:             contact.PrimaryAddress(),
		Contact:        contact,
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
