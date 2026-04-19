package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"

	"notifier/internal/domain"
	outboxpkg "notifier/internal/infra/outbox"
)

// AttachmentStore — интерфейс для работы с вложениями в PostgreSQL.
type AttachmentStore interface {
	CreateAttachment(ctx context.Context, a *domain.Attachment) error
}

// TemplateStore — интерфейс для работы с шаблонами в PostgreSQL.
type TemplateStore interface {
	CreateTemplate(ctx context.Context, t *domain.Template) error
	GetTemplateByID(ctx context.Context, id uuid.UUID) (*domain.Template, error)
	ListTemplates(ctx context.Context) ([]*domain.Template, error)
	// UpdateTemplate создаёт новую версию шаблона (version+1) и деактивирует предыдущую.
	UpdateTemplate(ctx context.Context, t *domain.Template) error
	// DeleteTemplate выполняет мягкое удаление (is_active=false).
	DeleteTemplate(ctx context.Context, id uuid.UUID) error
}

// NotificationStore — интерфейс для работы с уведомлениями в PostgreSQL.
type NotificationStore interface {
	CreateNotification(ctx context.Context, n *domain.Notification) error
	GetNotificationByID(ctx context.Context, id uuid.UUID) (*domain.Notification, error)
	GetNotificationByIdempotencyKey(ctx context.Context, key string) (*domain.Notification, error)
	UpdateNotificationStatus(ctx context.Context, id uuid.UUID, status domain.Status) error
	ListNotificationsByUserID(ctx context.Context, userID string, limit int, cursor *time.Time) ([]*domain.Notification, error)

	CreateNotificationChannel(ctx context.Context, ch *domain.NotificationChannel) error
	UpdateChannelStatus(ctx context.Context, id uuid.UUID, status domain.Status, provider, externalID, errMsg string) error
	GetChannelsByNotificationID(ctx context.Context, notificationID uuid.UUID) ([]*domain.NotificationChannel, error)

	// Scheduled notifications
	ListScheduledNotifications(ctx context.Context, before time.Time, limit int) ([]*domain.Notification, error)

	// CreateNotificationBundle атомарно создаёт уведомление, его каналы и outbox-события
	// в одной PostgreSQL-транзакции.
	CreateNotificationBundle(ctx context.Context, n *domain.Notification, channels []*domain.NotificationChannel, events []*outboxpkg.Event) error

	TemplateExists(ctx context.Context, id uuid.UUID) (bool, error)

	// Preferences
	UpsertUserPreference(ctx context.Context, p *domain.UserPreference) error
	GetPreferencesByUserID(ctx context.Context, userID string) ([]*domain.UserPreference, error)
	UpsertQuietHours(ctx context.Context, qh *domain.QuietHours) error
	GetQuietHours(ctx context.Context, userID string) (*domain.QuietHours, error)
	UpsertOptOut(ctx context.Context, o *domain.OptOut) error
	GetOptOutsByUserID(ctx context.Context, userID string) ([]*domain.OptOut, error)
	DeleteOptOut(ctx context.Context, userID, typePattern string) error
}
