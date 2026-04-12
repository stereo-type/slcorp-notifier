package domain

import (
	"time"

	"github.com/google/uuid"
)

type Notification struct {
	ID             uuid.UUID
	IdempotencyKey string
	UserID         string
	Type           string
	Priority       Priority
	Status         Status
	TemplateID     *uuid.UUID
	Data           map[string]any
	BulkID         *uuid.UUID
	ScheduledAt    *time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
	Channels       []NotificationChannel
}

type NotificationChannel struct {
	ID             uuid.UUID
	NotificationID uuid.UUID
	Channel        Channel
	Provider       string
	Status         Status
	ExternalID     string
	ErrorMessage   string
	Attempts       int
	SentAt         *time.Time
	DeliveredAt    *time.Time
	OpenedAt       *time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
}
