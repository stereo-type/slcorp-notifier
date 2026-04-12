package domain

import (
	"time"

	"github.com/google/uuid"
)

type Attachment struct {
	ID          uuid.UUID
	Filename    string
	ContentType string
	SizeBytes   int64
	StorageKey  string
	ExpiresAt   *time.Time
	CreatedAt   time.Time
}
