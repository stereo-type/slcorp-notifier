package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"notifier/internal/domain"
)

type pgTemplateStore struct {
	pool *pgxpool.Pool
}

// NewTemplateStore создаёт реализацию TemplateStore.
func NewTemplateStore(pool *pgxpool.Pool) TemplateStore {
	return &pgTemplateStore{pool: pool}
}

func (s *pgTemplateStore) CreateTemplate(ctx context.Context, t *domain.Template) error {
	vars, err := marshalVariables(t.Variables)
	if err != nil {
		return fmt.Errorf("create template: marshal variables: %w", err)
	}

	_, err = s.pool.Exec(ctx, `
		INSERT INTO templates
			(id, name, type, channel, version, subject, body_html, body_text, variables, is_active, created_at, updated_at)
		VALUES
			($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`,
		t.ID, t.Name, t.Type, string(t.Channel), t.Version,
		t.Subject, t.BodyHTML, t.BodyText, vars, t.IsActive,
		t.CreatedAt, t.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("create template: %w", err)
	}
	return nil
}

func (s *pgTemplateStore) GetTemplateByID(ctx context.Context, id uuid.UUID) (*domain.Template, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT id, name, type, channel, version, subject, body_html, body_text, variables, is_active, created_at, updated_at
		FROM templates WHERE id = $1`, id)
	return scanTemplate(row)
}

func (s *pgTemplateStore) ListTemplates(ctx context.Context) ([]*domain.Template, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, name, type, channel, version, subject, body_html, body_text, variables, is_active, created_at, updated_at
		FROM templates
		WHERE is_active = true
		ORDER BY created_at DESC`)
	if err != nil {
		return nil, fmt.Errorf("list templates: %w", err)
	}
	defer rows.Close()

	var result []*domain.Template
	for rows.Next() {
		t, err := scanTemplate(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, t)
	}
	return result, rows.Err()
}

// UpdateTemplate creates a new row with version+1 and marks the old row is_active=false.
func (s *pgTemplateStore) UpdateTemplate(ctx context.Context, t *domain.Template) error {
	vars, err := marshalVariables(t.Variables)
	if err != nil {
		return fmt.Errorf("update template: marshal variables: %w", err)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("update template: begin tx: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	// Deactivate the old version.
	_, err = tx.Exec(ctx, `
		UPDATE templates SET is_active = false, updated_at = $2 WHERE id = $1`,
		t.ID, time.Now().UTC(),
	)
	if err != nil {
		return fmt.Errorf("update template: deactivate old: %w", err)
	}

	// Insert the new version with a new UUID.
	newID := uuid.New()
	now := time.Now().UTC()
	_, err = tx.Exec(ctx, `
		INSERT INTO templates
			(id, name, type, channel, version, subject, body_html, body_text, variables, is_active, created_at, updated_at)
		VALUES
			($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`,
		newID, t.Name, t.Type, string(t.Channel), t.Version,
		t.Subject, t.BodyHTML, t.BodyText, vars, true,
		now, now,
	)
	if err != nil {
		return fmt.Errorf("update template: insert new version: %w", err)
	}

	// Return the new ID via pointer so the caller gets updated data.
	t.ID = newID
	t.CreatedAt = now
	t.UpdatedAt = now
	t.IsActive = true

	return tx.Commit(ctx)
}

func (s *pgTemplateStore) DeleteTemplate(ctx context.Context, id uuid.UUID) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE templates SET is_active = false, updated_at = now() WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("delete template: %w", err)
	}
	return nil
}

// --- helpers ---

func scanTemplate(row scannable) (*domain.Template, error) {
	t := &domain.Template{}
	var channel string
	var varsRaw []byte

	err := row.Scan(
		&t.ID, &t.Name, &t.Type, &channel, &t.Version,
		&t.Subject, &t.BodyHTML, &t.BodyText, &varsRaw, &t.IsActive,
		&t.CreatedAt, &t.UpdatedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("scan template: %w", err)
	}

	t.Channel = domain.Channel(channel)

	if len(varsRaw) > 0 {
		if err := json.Unmarshal(varsRaw, &t.Variables); err != nil {
			return nil, fmt.Errorf("scan template: unmarshal variables: %w", err)
		}
	}

	return t, nil
}

func marshalVariables(vars map[string]any) ([]byte, error) {
	if vars == nil {
		return []byte("{}"), nil
	}
	b, err := json.Marshal(vars)
	if err != nil {
		return nil, err
	}
	return b, nil
}
