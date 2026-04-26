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
	outboxpkg "notifier/internal/infra/outbox"
)

const tracerName = "notifier/notification"

// ErrRateLimitExceeded возвращается когда пользователь превысил частотный лимит.
var ErrRateLimitExceeded = fmt.Errorf("rate limit exceeded")

// ErrTemplateNotFound возвращается когда template_id не найден.
var ErrTemplateNotFound = fmt.Errorf("template not found")

// NotificationStore — интерфейс хранилища для сервиса уведомлений.
type NotificationStore interface {
	CreateNotificationBundle(ctx context.Context, n *domain.Notification, channels []*domain.NotificationChannel, events []*outboxpkg.Event) error
	TemplateExists(ctx context.Context, id uuid.UUID) (bool, error)
}

// Deduplicator проверяет и регистрирует ключи идемпотентности.
type Deduplicator interface {
	Check(ctx context.Context, key string) (existingID string, isDuplicate bool, err error)
	Register(ctx context.Context, key, notificationID string) error
}

// ChannelResolver разрешает список каналов для пользователя.
type ChannelResolver interface {
	Resolve(ctx context.Context, userID, notifType string) ([]domain.Channel, error)
}

// RateLimiter ограничивает частоту отправки уведомлений на пользователя.
type RateLimiter interface {
	Allow(ctx context.Context, userID string) (bool, error)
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
	Contact  domain.Contact // опциональный типизированный контакт
	To       string         // устаревшее, используется если Contact == nil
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

// ContactLookup находит контакт пользователя по типу канала.
type ContactLookup interface {
	GetByUserIDAndType(ctx context.Context, userID string, contactType domain.ContactType) (domain.Contact, error)
}

// Service — основной сервис отправки уведомлений.
type Service struct {
	store        NotificationStore
	dedup        Deduplicator
	resolver     ChannelResolver
	rateLimiter  RateLimiter  // nil — rate limiting отключён
	contactStore ContactLookup // nil — автолукап контактов отключён
	logger       *zap.Logger
}

// New создаёт Service.
func New(
	store NotificationStore,
	dedup Deduplicator,
	resolver ChannelResolver,
	logger *zap.Logger,
) *Service {
	return &Service{
		store:    store,
		dedup:    dedup,
		resolver: resolver,
		logger:   logger,
	}
}

// WithRateLimiter подключает rate limiter к сервису.
func (s *Service) WithRateLimiter(l RateLimiter) *Service {
	s.rateLimiter = l
	return s
}

// WithContactStore подключает автоматический поиск контактов пользователя.
func (s *Service) WithContactStore(cs ContactLookup) *Service {
	s.contactStore = cs
	return s
}

// Send принимает запрос, атомарно сохраняет в БД и создаёт outbox-события.
func (s *Service) Send(ctx context.Context, req *SendRequest) (*SendResponse, error) {
	ctx, span := otel.Tracer(tracerName).Start(ctx, "notification.Send")
	defer span.End()

	span.SetAttributes(
		attribute.String("user_id", req.UserID),
		attribute.String("type", req.Type),
		attribute.String("priority", string(req.Priority)),
	)

	// 0. Проверить rate limit
	if s.rateLimiter != nil {
		allowed, err := s.rateLimiter.Allow(ctx, req.UserID)
		if err != nil {
			s.logger.Warn("rate limiter error, fail open", zap.Error(err))
		} else if !allowed {
			span.SetStatus(codes.Error, "rate limit exceeded")
			return nil, ErrRateLimitExceeded
		}
	}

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

	// 2. Проверить template_id если передан
	if req.TemplateID != nil {
		exists, err := s.store.TemplateExists(ctx, *req.TemplateID)
		if err != nil {
			span.RecordError(err)
			return nil, fmt.Errorf("check template: %w", err)
		}
		if !exists {
			return nil, ErrTemplateNotFound
		}
	}

	// 4. Resolve channels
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

	// 5. Создать объект уведомления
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

	span.SetAttributes(attribute.String("notification_id", notif.ID.String()))

	// 6. Создать записи каналов
	channelRecs := make([]*domain.NotificationChannel, 0, len(channels))
	for _, ch := range channels {
		channelRec := &domain.NotificationChannel{
			ID:             uuid.New(),
			NotificationID: notif.ID,
			Channel:        ch,
			Status:         domain.StatusQueued,
			CreatedAt:      now,
			UpdatedAt:      now,
		}
		channelRecs = append(channelRecs, channelRec)
	}

	// 7. Собрать outbox-события (только для не-scheduled уведомлений)
	var outboxEvents []*outboxpkg.Event
	if req.ScheduledAt == nil {
		outboxEvents = s.buildOutboxEvents(ctx, notif, channelRecs, req)
	}

	// 8. Атомарно сохранить всё в БД
	if err := s.store.CreateNotificationBundle(ctx, notif, channelRecs, outboxEvents); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "create notification bundle failed")
		return nil, fmt.Errorf("create notification bundle: %w", err)
	}

	// 9. Зарегистрировать idempotency key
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
		zap.Int("outbox_events", len(outboxEvents)),
	)

	return &SendResponse{
		NotificationID: notif.ID.String(),
		Status:         notif.Status,
		Channels:       channels,
	}, nil
}

// buildOutboxEvents создаёт outbox-события для каждого канала уведомления.
func (s *Service) buildOutboxEvents(ctx context.Context, notif *domain.Notification, channels []*domain.NotificationChannel, req *SendRequest) []*outboxpkg.Event {
	events := make([]*outboxpkg.Event, 0, len(channels))
	for _, ch := range channels {
		topic := channelToTopic(ch.Channel)
		if topic == "" {
			s.logger.Warn("unknown channel, skipping outbox event",
				zap.String("channel", string(ch.Channel)),
			)
			continue
		}

		contact := s.resolveContact(ctx, req, ch.Channel)
		contactType, contactData := domain.ContactToKafka(contact)

		to := req.To
		if contact != nil {
			to = contact.PrimaryAddress()
		}

		msg := kafkamsg.Message{
			NotificationID: notif.ID.String(),
			ChannelID:      ch.ID.String(),
			UserID:         notif.UserID,
			Channel:        string(ch.Channel),
			Priority:       string(notif.Priority),
			To:             to,
			ContactType:    contactType,
			ContactData:    contactData,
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
			s.logger.Error("marshal outbox event payload",
				zap.String("channel", string(ch.Channel)),
				zap.Error(err),
			)
			continue
		}

		events = append(events, &outboxpkg.Event{
			ID:      uuid.New(),
			Topic:   topic,
			Key:     notif.UserID,
			Payload: value,
		})
	}
	return events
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
	case domain.ChannelTelegram:
		return kafkamsg.TopicTelegram
	}
	return ""
}

// resolveContact возвращает Contact для данного канала.
// Приоритет: явный Contact из req → автолукап из contactStore.
func (s *Service) resolveContact(ctx context.Context, req *SendRequest, ch domain.Channel) domain.Contact {
	if req.Contact != nil {
		return req.Contact
	}
	if s.contactStore == nil {
		return nil
	}
	ct := channelToContactType(ch)
	if ct == "" {
		return nil
	}
	c, err := s.contactStore.GetByUserIDAndType(ctx, req.UserID, ct)
	if err != nil {
		return nil
	}
	return c
}

func channelToContactType(ch domain.Channel) domain.ContactType {
	switch ch {
	case domain.ChannelEmail:
		return domain.ContactTypeEmail
	case domain.ChannelSMS:
		return domain.ContactTypePhone
	case domain.ChannelTelegram:
		return domain.ContactTypeTelegram
	}
	return ""
}
