package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"notifier/internal/domain"
	outboxpkg "notifier/internal/infra/outbox"
)

type pgNotificationStore struct {
	pool *pgxpool.Pool
}

// NewNotificationStore создаёт реализацию NotificationStore.
func NewNotificationStore(pool *pgxpool.Pool) NotificationStore {
	return &pgNotificationStore{pool: pool}
}

func (s *pgNotificationStore) CreateNotification(ctx context.Context, n *domain.Notification) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO notifications
			(id, idempotency_key, user_id, type, priority, status, template_id, data, bulk_id, scheduled_at, created_at, updated_at)
		VALUES
			($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
		ON CONFLICT (id) DO NOTHING`,
		n.ID, nullString(n.IdempotencyKey), n.UserID, n.Type,
		string(n.Priority), string(n.Status),
		n.TemplateID, n.Data, n.BulkID, n.ScheduledAt,
		n.CreatedAt, n.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("create notification: %w", err)
	}
	return nil
}

func (s *pgNotificationStore) GetNotificationByID(ctx context.Context, id uuid.UUID) (*domain.Notification, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT id, idempotency_key, user_id, type, priority, status, template_id, data, bulk_id, scheduled_at, created_at, updated_at
		FROM notifications WHERE id = $1`, id)
	return scanNotification(row)
}

func (s *pgNotificationStore) GetNotificationByIdempotencyKey(ctx context.Context, key string) (*domain.Notification, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT id, idempotency_key, user_id, type, priority, status, template_id, data, bulk_id, scheduled_at, created_at, updated_at
		FROM notifications WHERE idempotency_key = $1`, key)
	return scanNotification(row)
}

func (s *pgNotificationStore) UpdateNotificationStatus(ctx context.Context, id uuid.UUID, status domain.Status) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE notifications SET status = $2, updated_at = now() WHERE id = $1`,
		id, string(status))
	return err
}

func (s *pgNotificationStore) ListNotificationsByUserID(ctx context.Context, userID string, limit int, cursor *time.Time) ([]*domain.Notification, error) {
	var rows pgx.Rows
	var err error

	if cursor != nil {
		rows, err = s.pool.Query(ctx, `
			SELECT id, idempotency_key, user_id, type, priority, status, template_id, data, bulk_id, scheduled_at, created_at, updated_at
			FROM notifications WHERE user_id = $1 AND created_at < $2
			ORDER BY created_at DESC LIMIT $3`, userID, cursor, limit)
	} else {
		rows, err = s.pool.Query(ctx, `
			SELECT id, idempotency_key, user_id, type, priority, status, template_id, data, bulk_id, scheduled_at, created_at, updated_at
			FROM notifications WHERE user_id = $1
			ORDER BY created_at DESC LIMIT $2`, userID, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []*domain.Notification
	for rows.Next() {
		n, err := scanNotification(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, n)
	}
	return result, rows.Err()
}

func (s *pgNotificationStore) CreateNotificationChannel(ctx context.Context, ch *domain.NotificationChannel) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO notification_channels
			(id, notification_id, channel, status, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6)`,
		ch.ID, ch.NotificationID, string(ch.Channel), string(ch.Status), ch.CreatedAt, ch.UpdatedAt,
	)
	return err
}

func (s *pgNotificationStore) UpdateChannelStatus(ctx context.Context, id uuid.UUID, status domain.Status, provider, externalID, errMsg string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE notification_channels
		SET status = $2, provider = $3, external_id = $4, error_message = $5,
		    attempts = attempts + 1, updated_at = now()
		WHERE id = $1`,
		id, string(status), provider, externalID, errMsg,
	)
	return err
}

func (s *pgNotificationStore) GetChannelsByNotificationID(ctx context.Context, notificationID uuid.UUID) ([]*domain.NotificationChannel, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, notification_id, channel, provider, status, external_id, error_message, attempts,
		       sent_at, delivered_at, opened_at, created_at, updated_at
		FROM notification_channels WHERE notification_id = $1`, notificationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []*domain.NotificationChannel
	for rows.Next() {
		ch := &domain.NotificationChannel{}
		var channel, status string
		var provider, externalID, errorMessage *string
		err := rows.Scan(
			&ch.ID, &ch.NotificationID, &channel, &provider, &status,
			&externalID, &errorMessage, &ch.Attempts,
			&ch.SentAt, &ch.DeliveredAt, &ch.OpenedAt,
			&ch.CreatedAt, &ch.UpdatedAt,
		)
		if err != nil {
			return nil, err
		}
		ch.Channel = domain.Channel(channel)
		ch.Status = domain.Status(status)
		if provider != nil {
			ch.Provider = *provider
		}
		if externalID != nil {
			ch.ExternalID = *externalID
		}
		if errorMessage != nil {
			ch.ErrorMessage = *errorMessage
		}
		result = append(result, ch)
	}
	return result, rows.Err()
}

func (s *pgNotificationStore) ListScheduledNotifications(ctx context.Context, before time.Time, limit int) ([]*domain.Notification, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, idempotency_key, user_id, type, priority, status, template_id, data, bulk_id, scheduled_at, created_at, updated_at
		FROM notifications
		WHERE status = 'scheduled' AND scheduled_at <= $1
		ORDER BY scheduled_at ASC
		LIMIT $2`,
		before, limit,
	)
	if err != nil {
		return nil, fmt.Errorf("list scheduled: %w", err)
	}
	defer rows.Close()

	var result []*domain.Notification
	for rows.Next() {
		n, err := scanNotification(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, n)
	}
	return result, rows.Err()
}

func (s *pgNotificationStore) CreateNotificationBundle(ctx context.Context, n *domain.Notification, channels []*domain.NotificationChannel, events []*outboxpkg.Event) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	// Создать уведомление
	_, err = tx.Exec(ctx, `
		INSERT INTO notifications
			(id, idempotency_key, user_id, type, priority, status, template_id, data, bulk_id, scheduled_at, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
		ON CONFLICT (id) DO NOTHING`,
		n.ID, nullString(n.IdempotencyKey), n.UserID, n.Type,
		string(n.Priority), string(n.Status),
		n.TemplateID, n.Data, n.BulkID, n.ScheduledAt,
		n.CreatedAt, n.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert notification: %w", err)
	}

	// Создать каналы
	for _, ch := range channels {
		_, err = tx.Exec(ctx, `
			INSERT INTO notification_channels
				(id, notification_id, channel, status, created_at, updated_at)
			VALUES ($1,$2,$3,$4,$5,$6)`,
			ch.ID, ch.NotificationID, string(ch.Channel), string(ch.Status), ch.CreatedAt, ch.UpdatedAt,
		)
		if err != nil {
			return fmt.Errorf("insert channel %s: %w", ch.Channel, err)
		}
	}

	// Создать outbox-события
	for _, e := range events {
		_, err = tx.Exec(ctx, `
			INSERT INTO outbox_events (id, topic, key, payload)
			VALUES ($1,$2,$3,$4)`,
			e.ID, e.Topic, e.Key, e.Payload,
		)
		if err != nil {
			return fmt.Errorf("insert outbox event: %w", err)
		}
	}

	return tx.Commit(ctx)
}

func (s *pgNotificationStore) TemplateExists(ctx context.Context, id uuid.UUID) (bool, error) {
	var exists bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM templates WHERE id = $1 AND is_active = true)`, id).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("template exists: %w", err)
	}
	return exists, nil
}

// --- helpers ---

type scannable interface {
	Scan(dest ...any) error
}

func scanNotification(row scannable) (*domain.Notification, error) {
	n := &domain.Notification{}
	var priority, status string
	var idempotencyKey *string

	err := row.Scan(
		&n.ID, &idempotencyKey, &n.UserID, &n.Type,
		&priority, &status,
		&n.TemplateID, &n.Data, &n.BulkID, &n.ScheduledAt,
		&n.CreatedAt, &n.UpdatedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("scan notification: %w", err)
	}
	if idempotencyKey != nil {
		n.IdempotencyKey = *idempotencyKey
	}
	n.Priority = domain.Priority(priority)
	n.Status = domain.Status(status)
	return n, nil
}

func nullString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
