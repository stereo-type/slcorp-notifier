package domain

import (
	"time"

	"github.com/google/uuid"
)

// BulkJob представляет задание для массовой рассылки уведомлений.
type BulkJob struct {
	ID             uuid.UUID
	IdempotencyKey string
	Type           string
	TemplateID     *uuid.UUID
	Data           map[string]any
	Total          int
	Sent           int
	Failed         int
	Status         string     // pending, running, completed, failed
	ScheduledAt    *time.Time
	StartedAt      *time.Time
	CompletedAt    *time.Time
	CreatedAt      time.Time
}
