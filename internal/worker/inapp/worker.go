package inapp

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"notifier/internal/domain"
	kafkamsg "notifier/internal/infra/kafka"
)

// InAppWorker читает из notifications.inapp и пушит в WebSocket hub.
type InAppWorker struct {
	consumer KafkaConsumer
	hub      *Hub
	logger   *zap.Logger
}

// KafkaConsumer читает сообщения из Kafka.
type KafkaConsumer interface {
	Consume(ctx context.Context, handler kafkamsg.HandlerFunc) error
}

// New создаёт In-App воркер.
func New(consumer KafkaConsumer, hub *Hub, logger *zap.Logger) *InAppWorker {
	return &InAppWorker{
		consumer: consumer,
		hub:      hub,
		logger:   logger,
	}
}

// Run запускает цикл обработки сообщений.
func (w *InAppWorker) Run(ctx context.Context) error {
	w.logger.Info("in-app worker started")
	return w.consumer.Consume(ctx, w.handle)
}

func (w *InAppWorker) handle(ctx context.Context, msg kafkamsg.ConsumedMessage) error {
	var km kafkamsg.Message
	if err := json.Unmarshal(msg.Value, &km); err != nil {
		w.logger.Error("unmarshal kafka message", zap.Error(err))
		return nil
	}

	domainMsg := kafkaToDomain(&km)

	// Отправить сообщение пользователю через WebSocket hub
	w.hub.Broadcast(km.UserID, domainMsg)
	w.logger.Info("in-app message broadcast", zap.String("user_id", km.UserID))

	return nil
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
			Type:       km.Metadata.Type,
			TemplateID: km.Metadata.TemplateID,
			Attempt:    km.Metadata.Attempt,
		},
	}
}
