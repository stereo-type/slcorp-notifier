package notification

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.uber.org/zap"

	"notifier/internal/domain"
	kafkamsg "notifier/internal/infra/kafka"
	"notifier/internal/storage/postgres"
)

const tracerName = "notifier/notification"

// Deduplicator проверяет и регистрирует ключи идемпотентности.
type Deduplicator interface {
	Check(ctx context.Context, key string) (existingID string, isDuplicate bool, err error)
	Register(ctx context.Context, key, notificationID string) error
}

// ChannelResolver разрешает список каналов для пользователя.
type ChannelResolver interface {
	Resolve(ctx context.Context, userID, notifType string) ([]domain.Channel, error)
}

// KafkaProducer публикует сообщения в Kafka.
type KafkaProducer interface {
	Publish(ctx context.Context, topic string, key, value []byte) error
}

// SendRequest — запрос на отправку уведомления.
type SendRequest struct {
	IdempotencyKey string
	UserID         string
	Type           string
	Priority       domain.Priority
	Channels       []domain.Channel // если пусто — берётся из настроек
	TemplateID     *uuid.UUID
	Data           map[string]any
	ScheduledAt    *time.Time
	// Уже отрендеренный контент (используется если TemplateID не задан)
	To       string
	Subject  string
	BodyHTML string
	BodyText string
}

// SendResponse — ответ на запрос отправки.
type SendResponse struct {
	NotificationID string
	Status         domain.Status
	Channels       []domain.Channel
}

// Service — основной сервис отправки уведомлений.
type Service struct {
	store    postgres.NotificationStore
	dedup    Deduplicator
	resolver ChannelResolver
	producer KafkaProducer
	logger   *zap.Logger
}

// New создаёт Service.
func New(
	store postgres.NotificationStore,
	dedup Deduplicator,
	resolver ChannelResolver,
	producer KafkaProducer,
	logger *zap.Logger,
) *Service {
	return &Service{
		store:    store,
		dedup:    dedup,
		resolver: resolver,
		producer: producer,
		logger:   logger,
	}
}

// Send принимает запрос, сохраняет в БД и публикует в Kafka.
func (s *Service) Send(ctx context.Context, req *SendRequest) (*SendResponse, error) {
	ctx, span := otel.Tracer(tracerName).Start(ctx, "notification.Send")
	defer span.End()

	span.SetAttributes(
		attribute.String("user_id", req.UserID),
		attribute.String("type", req.Type),
		attribute.String("priority", string(req.Priority)),
	)

	// 1. Проверить idempotency
	if req.IdempotencyKey != "" {
		existingID, isDup, err := s.dedup.Check(ctx, req.IdempotencyKey)
		if err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, "dedup check failed")
			return nil, fmt.Errorf("dedup check: %w", err)
		}
		if isDup {
			s.logger.Debug("duplicate notification", zap.String("idempotency_key", req.IdempotencyKey))
			return &SendResponse{
				NotificationID: existingID,
				Status:         domain.StatusQueued,
			}, nil
		}
	}

	// 2. Resolve channels
	channels := req.Channels
	if len(channels) == 0 {
		var err error
		channels, err = s.resolver.Resolve(ctx, req.UserID, req.Type)
		if err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, "resolve channels failed")
			return nil, fmt.Errorf("resolve channels: %w", err)
		}
	}

	// 3. Создать запись в БД
	now := time.Now().UTC()
	notif := &domain.Notification{
		ID:             uuid.New(),
		IdempotencyKey: req.IdempotencyKey,
		UserID:         req.UserID,
		Type:           req.Type,
		Priority:       req.Priority,
		Status:         domain.StatusQueued,
		TemplateID:     req.TemplateID,
		Data:           req.Data,
		ScheduledAt:    req.ScheduledAt,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if req.ScheduledAt != nil {
		notif.Status = domain.StatusScheduled
	}

	if err := s.store.CreateNotification(ctx, notif); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "create notification failed")
		return nil, fmt.Errorf("create notification: %w", err)
	}

	span.SetAttributes(attribute.String("notification_id", notif.ID.String()))

	// 4. Создать записи каналов и опубликовать в Kafka
	for _, ch := range channels {
		channelRec := &domain.NotificationChannel{
			ID:             uuid.New(),
			NotificationID: notif.ID,
			Channel:        ch,
			Status:         domain.StatusQueued,
			CreatedAt:      now,
			UpdatedAt:      now,
		}
		if err := s.store.CreateNotificationChannel(ctx, channelRec); err != nil {
			s.logger.Error("create channel record failed",
				zap.String("channel", string(ch)),
				zap.Error(err),
			)
			continue
		}

		// Публикуем только если не scheduled
		if req.ScheduledAt == nil {
			if err := s.publishToKafka(ctx, notif, channelRec.ID, ch, req); err != nil {
				s.logger.Error("publish to kafka failed",
					zap.String("channel", string(ch)),
					zap.Error(err),
				)
			}
		}
	}

	// 5. Зарегистрировать idempotency key
	if req.IdempotencyKey != "" {
		if err := s.dedup.Register(ctx, req.IdempotencyKey, notif.ID.String()); err != nil {
			s.logger.Warn("register idempotency key failed", zap.Error(err))
		}
	}

	s.logger.Info("notification queued",
		zap.String("notification_id", notif.ID.String()),
		zap.String("user_id", req.UserID),
		zap.String("type", req.Type),
		zap.Int("channels", len(channels)),
	)

	return &SendResponse{
		NotificationID: notif.ID.String(),
		Status:         notif.Status,
		Channels:       channels,
	}, nil
}

func (s *Service) publishToKafka(ctx context.Context, notif *domain.Notification, _ uuid.UUID, ch domain.Channel, req *SendRequest) error {
	topic := channelToTopic(ch)
	if topic == "" {
		return fmt.Errorf("unknown channel: %s", ch)
	}

	msg := kafkamsg.Message{
		NotificationID: notif.ID.String(),
		UserID:         notif.UserID,
		Channel:        string(ch),
		Priority:       string(notif.Priority),
		To:             req.To,
		Subject:        req.Subject,
		BodyHTML:       req.BodyHTML,
		BodyText:       req.BodyText,
		Metadata: kafkamsg.Metadata{
			Type:        notif.Type,
			Attempt:     1,
			MaxAttempts: 3,
		},
		CreatedAt: notif.CreatedAt,
	}
	if req.TemplateID != nil {
		msg.Metadata.TemplateID = req.TemplateID.String()
	}

	value, err := json.Marshal(msg)
	if err != nil {
		return fmt.Errorf("marshal kafka message: %w", err)
	}

	return s.producer.Publish(ctx, topic, []byte(notif.UserID), value)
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
