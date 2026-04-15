package postgres

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"notifier/internal/domain"
)

type pgAttachmentStore struct {
	pool *pgxpool.Pool
}

// NewAttachmentStore создаёт реализацию AttachmentStore.
func NewAttachmentStore(pool *pgxpool.Pool) AttachmentStore {
	return &pgAttachmentStore{pool: pool}
}

// CreateAttachment сохраняет запись о вложении в базе данных.
func (s *pgAttachmentStore) CreateAttachment(ctx context.Context, a *domain.Attachment) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO attachments
			(id, filename, content_type, size_bytes, storage_key, expires_at, created_at)
		VALUES
			($1, $2, $3, $4, $5, $6, $7)`,
		a.ID,
		a.Filename,
		a.ContentType,
		a.SizeBytes,
		a.StorageKey,
		a.ExpiresAt,
		a.CreatedAt,
	)
	return err
}
