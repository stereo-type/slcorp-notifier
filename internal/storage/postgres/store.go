package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"

	"notifier/internal/domain"
)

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

	// Preferences
	UpsertUserPreference(ctx context.Context, p *domain.UserPreference) error
	GetPreferencesByUserID(ctx context.Context, userID string) ([]*domain.UserPreference, error)
	UpsertQuietHours(ctx context.Context, qh *domain.QuietHours) error
	GetQuietHours(ctx context.Context, userID string) (*domain.QuietHours, error)
	UpsertOptOut(ctx context.Context, o *domain.OptOut) error
	GetOptOutsByUserID(ctx context.Context, userID string) ([]*domain.OptOut, error)
	DeleteOptOut(ctx context.Context, userID, typePattern string) error
}
