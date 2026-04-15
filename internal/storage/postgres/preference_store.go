package postgres

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"

	"notifier/internal/domain"
)

// --- UserPreference ---

func (s *pgNotificationStore) UpsertUserPreference(ctx context.Context, p *domain.UserPreference) error {
	channelsJSON, err := json.Marshal(p.Channels)
	if err != nil {
		return fmt.Errorf("marshal channels: %w", err)
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO user_preferences (id, user_id, type_pattern, channels, created_at, updated_at)
		VALUES ($1, $2, $3, $4, now(), now())
		ON CONFLICT (user_id, type_pattern) DO UPDATE
		SET channels = EXCLUDED.channels, updated_at = now()`,
		p.ID, p.UserID, p.TypePattern, channelsJSON,
	)
	return err
}

func (s *pgNotificationStore) GetPreferencesByUserID(ctx context.Context, userID string) ([]*domain.UserPreference, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, user_id, type_pattern, channels, created_at, updated_at
		FROM user_preferences WHERE user_id = $1
		ORDER BY created_at ASC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []*domain.UserPreference
	for rows.Next() {
		p := &domain.UserPreference{}
		var channelsJSON []byte
		if err := rows.Scan(&p.ID, &p.UserID, &p.TypePattern, &channelsJSON, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(channelsJSON, &p.Channels); err != nil {
			return nil, fmt.Errorf("unmarshal channels: %w", err)
		}
		result = append(result, p)
	}
	return result, rows.Err()
}

// --- QuietHours ---

func (s *pgNotificationStore) UpsertQuietHours(ctx context.Context, qh *domain.QuietHours) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO quiet_hours (user_id, enabled, timezone, start_time, end_time, updated_at)
		VALUES ($1, $2, $3, $4, $5, now())
		ON CONFLICT (user_id) DO UPDATE
		SET enabled = EXCLUDED.enabled,
		    timezone = EXCLUDED.timezone,
		    start_time = EXCLUDED.start_time,
		    end_time = EXCLUDED.end_time,
		    updated_at = now()`,
		qh.UserID, qh.Enabled, qh.Timezone, qh.StartTime, qh.EndTime,
	)
	return err
}

func (s *pgNotificationStore) GetQuietHours(ctx context.Context, userID string) (*domain.QuietHours, error) {
	qh := &domain.QuietHours{}
	err := s.pool.QueryRow(ctx, `
		SELECT user_id, enabled, timezone, start_time, end_time, updated_at
		FROM quiet_hours WHERE user_id = $1`, userID).
		Scan(&qh.UserID, &qh.Enabled, &qh.Timezone, &qh.StartTime, &qh.EndTime, &qh.UpdatedAt)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return qh, nil
}

// --- OptOut ---

func (s *pgNotificationStore) UpsertOptOut(ctx context.Context, o *domain.OptOut) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO opt_outs (user_id, type_pattern, created_at)
		VALUES ($1, $2, now())
		ON CONFLICT (user_id, type_pattern) DO NOTHING`,
		o.UserID, o.TypePattern,
	)
	return err
}

func (s *pgNotificationStore) GetOptOutsByUserID(ctx context.Context, userID string) ([]*domain.OptOut, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT user_id, type_pattern, created_at
		FROM opt_outs WHERE user_id = $1`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []*domain.OptOut
	for rows.Next() {
		o := &domain.OptOut{}
		if err := rows.Scan(&o.UserID, &o.TypePattern, &o.CreatedAt); err != nil {
			return nil, err
		}
		result = append(result, o)
	}
	return result, rows.Err()
}

func (s *pgNotificationStore) DeleteOptOut(ctx context.Context, userID, typePattern string) error {
	_, err := s.pool.Exec(ctx, `
		DELETE FROM opt_outs WHERE user_id = $1 AND type_pattern = $2`,
		userID, typePattern,
	)
	return err
}
