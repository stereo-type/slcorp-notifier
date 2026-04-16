package scheduler

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"notifier/internal/domain"
	kafkamsg "notifier/internal/infra/kafka"
)

// SchedulerStore — интерфейс хранилища для планировщика.
type SchedulerStore interface {
	ListScheduledNotifications(ctx context.Context, before time.Time, limit int) ([]*domain.Notification, error)
	GetChannelsByNotificationID(ctx context.Context, notificationID uuid.UUID) ([]*domain.NotificationChannel, error)
	UpdateNotificationStatus(ctx context.Context, id uuid.UUID, status domain.Status) error
}

// SchedulerProducer публикует сообщения в Kafka.
type SchedulerProducer interface {
	Publish(ctx context.Context, topic string, key, value []byte) error
}

// Scheduler периодически проверяет запланированные уведомления и публикует их в Kafka.
type Scheduler struct {
	store    SchedulerStore
	producer SchedulerProducer
	logger   *zap.Logger
	interval time.Duration
}

// New создаёт Scheduler с интервалом 30 секунд.
func New(store SchedulerStore, producer SchedulerProducer, logger *zap.Logger) *Scheduler {
	return &Scheduler{
		store:    store,
		producer: producer,
		logger:   logger,
		interval: 30 * time.Second,
	}
}

// Run запускает планировщик. Блокирует до отмены ctx.
func (s *Scheduler) Run(ctx context.Context) error {
	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()

	s.logger.Info("scheduler started", zap.Duration("interval", s.interval))

	// Первый тик сразу при старте
	s.tick(ctx)

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			s.tick(ctx)
		}
	}
}

func (s *Scheduler) tick(ctx context.Context) {
	notifications, err := s.store.ListScheduledNotifications(ctx, time.Now().UTC(), 100)
	if err != nil {
		s.logger.Error("list scheduled notifications", zap.Error(err))
		return
	}

	if len(notifications) == 0 {
		return
	}

	s.logger.Info("dispatching scheduled notifications", zap.Int("count", len(notifications)))

	for _, n := range notifications {
		if err := s.dispatch(ctx, n); err != nil {
			s.logger.Error("dispatch scheduled notification",
				zap.String("notification_id", n.ID.String()),
				zap.Error(err),
			)
			continue
		}

		if err := s.store.UpdateNotificationStatus(ctx, n.ID, domain.StatusQueued); err != nil {
			s.logger.Error("update scheduled notification status",
				zap.String("notification_id", n.ID.String()),
				zap.Error(err),
			)
		}
	}
}

func (s *Scheduler) dispatch(ctx context.Context, n *domain.Notification) error {
	channels, err := s.store.GetChannelsByNotificationID(ctx, n.ID)
	if err != nil {
		return fmt.Errorf("get channels: %w", err)
	}

	// Извлечь поля доставки из data (если они были сохранены при создании)
	var to, subject, bodyHTML, bodyText string
	if delivery, ok := n.Data["_delivery"].(map[string]any); ok {
		to, _ = delivery["to"].(string)
		subject, _ = delivery["subject"].(string)
		bodyHTML, _ = delivery["body_html"].(string)
		bodyText, _ = delivery["body_text"].(string)
	}

	for _, ch := range channels {
		topic := channelToTopic(ch.Channel)
		if topic == "" {
			s.logger.Warn("unknown channel, skipping",
				zap.String("channel", string(ch.Channel)),
				zap.String("notification_id", n.ID.String()),
			)
			continue
		}

		msg := kafkamsg.Message{
			NotificationID: n.ID.String(),
			UserID:         n.UserID,
			Channel:        string(ch.Channel),
			Priority:       string(n.Priority),
			To:             to,
			Subject:        subject,
			BodyHTML:       bodyHTML,
			BodyText:       bodyText,
			Metadata: kafkamsg.Metadata{
				Type:        n.Type,
				Attempt:     1,
				MaxAttempts: 3,
			},
			CreatedAt: n.CreatedAt,
		}
		if n.TemplateID != nil {
			msg.Metadata.TemplateID = n.TemplateID.String()
		}

		value, err := json.Marshal(msg)
		if err != nil {
			return fmt.Errorf("marshal message for channel %s: %w", ch.Channel, err)
		}

		if err := s.producer.Publish(ctx, topic, []byte(n.UserID), value); err != nil {
			return fmt.Errorf("publish channel %s: %w", ch.Channel, err)
		}

		s.logger.Info("scheduled notification dispatched",
			zap.String("notification_id", n.ID.String()),
			zap.String("channel", string(ch.Channel)),
			zap.String("topic", topic),
		)
	}

	return nil
}

func channelToTopic(ch domain.Channel) string {
	switch ch {
	case domain.ChannelEmail:
		return kafkamsg.TopicEmail
	case domain.ChannelSMS:
		return kafkamsg.TopicSMS
	case domain.ChannelPush:
		return kafkamsg.TopicPush
	case domain.ChannelInApp:
		return kafkamsg.TopicInApp
	}
	return ""
}
