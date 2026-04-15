package postgres

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"notifier/internal/domain"
)

// BulkJobStore — интерфейс для работы с bulk_jobs в PostgreSQL.
type BulkJobStore interface {
	CreateBulkJob(ctx context.Context, job *domain.BulkJob) error
	GetBulkJob(ctx context.Context, id uuid.UUID) (*domain.BulkJob, error)
	UpdateBulkJobStatus(ctx context.Context, id uuid.UUID, status string, sent, failed int, completedAt *time.Time) error
}

type pgBulkJobStore struct {
	pool *pgxpool.Pool
}

// NewBulkJobStore создаёт реализацию BulkJobStore.
func NewBulkJobStore(pool *pgxpool.Pool) BulkJobStore {
	return &pgBulkJobStore{pool: pool}
}

func (s *pgBulkJobStore) CreateBulkJob(ctx context.Context, job *domain.BulkJob) error {
	dataJSON, err := json.Marshal(job.Data)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO bulk_jobs
			(id, idempotency_key, type, template_id, data, total, sent, failed, status, scheduled_at, created_at)
		VALUES
			($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		ON CONFLICT (id) DO NOTHING`,
		job.ID,
		nullableString(job.IdempotencyKey),
		job.Type,
		job.TemplateID,
		dataJSON,
		job.Total,
		job.Sent,
		job.Failed,
		job.Status,
		job.ScheduledAt,
		job.CreatedAt,
	)
	return err
}

func (s *pgBulkJobStore) GetBulkJob(ctx context.Context, id uuid.UUID) (*domain.BulkJob, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT id, COALESCE(idempotency_key,''), type, template_id, data,
		       total, sent, failed, status,
		       scheduled_at, started_at, completed_at, created_at
		FROM bulk_jobs
		WHERE id = $1`, id)

	var job domain.BulkJob
	var dataJSON []byte
	if err := row.Scan(
		&job.ID,
		&job.IdempotencyKey,
		&job.Type,
		&job.TemplateID,
		&dataJSON,
		&job.Total,
		&job.Sent,
		&job.Failed,
		&job.Status,
		&job.ScheduledAt,
		&job.StartedAt,
		&job.CompletedAt,
		&job.CreatedAt,
	); err != nil {
		return nil, err
	}
	if len(dataJSON) > 0 {
		_ = json.Unmarshal(dataJSON, &job.Data)
	}
	return &job, nil
}

func (s *pgBulkJobStore) UpdateBulkJobStatus(ctx context.Context, id uuid.UUID, status string, sent, failed int, completedAt *time.Time) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE bulk_jobs
		SET status = $2, sent = $3, failed = $4, completed_at = $5
		WHERE id = $1`,
		id, status, sent, failed, completedAt,
	)
	return err
}

// nullableString возвращает nil если строка пустая, иначе указатель на строку.
func nullableString(s string) interface{} {
	if s == "" {
		return nil
	}
	return s
}
