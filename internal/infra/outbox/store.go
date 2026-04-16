package outbox

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Store — интерфейс хранилища outbox.
type Store interface {
	CreateEvent(ctx context.Context, e *Event) error
	ListUnprocessed(ctx context.Context, limit int) ([]*Event, error)
	MarkProcessed(ctx context.Context, ids []uuid.UUID) error
}

type pgStore struct{ pool *pgxpool.Pool }

// NewStore создаёт реализацию Store на основе pgxpool.
func NewStore(pool *pgxpool.Pool) Store { return &pgStore{pool: pool} }

func (s *pgStore) CreateEvent(ctx context.Context, e *Event) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO outbox_events (id, topic, key, payload)
		VALUES ($1, $2, $3, $4)`,
		e.ID, e.Topic, e.Key, e.Payload)
	return err
}

func (s *pgStore) ListUnprocessed(ctx context.Context, limit int) ([]*Event, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, topic, key, payload, created_at
		FROM outbox_events
		WHERE processed = false
		ORDER BY created_at ASC
		LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var events []*Event
	for rows.Next() {
		e := &Event{}
		if err := rows.Scan(&e.ID, &e.Topic, &e.Key, &e.Payload, &e.CreatedAt); err != nil {
			return nil, err
		}
		events = append(events, e)
	}
	return events, rows.Err()
}

func (s *pgStore) MarkProcessed(ctx context.Context, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	placeholders := make([]string, len(ids))
	for i := range ids {
		placeholders[i] = fmt.Sprintf("$%d", i+1)
	}
	_, err := s.pool.Exec(ctx,
		fmt.Sprintf(`UPDATE outbox_events SET processed = true, processed_at = now() WHERE id IN (%s)`,
			strings.Join(placeholders, ",")),
		args...)
	return err
}
