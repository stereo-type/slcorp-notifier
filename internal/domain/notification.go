package domain

import (
	"time"

	"github.com/google/uuid"
)

type Notification struct {
	ID             uuid.UUID             `json:"notification_id"`
	IdempotencyKey string                `json:"idempotency_key,omitempty"`
	UserID         string                `json:"user_id"`
	Type           string                `json:"type"`
	Priority       Priority              `json:"priority"`
	Status         Status                `json:"status"`
	TemplateID     *uuid.UUID            `json:"template_id,omitempty"`
	Data           map[string]any        `json:"data,omitempty"`
	BulkID         *uuid.UUID            `json:"bulk_id,omitempty"`
	ScheduledAt    *time.Time            `json:"scheduled_at,omitempty"`
	CreatedAt      time.Time             `json:"created_at"`
	UpdatedAt      time.Time             `json:"updated_at"`
	Channels       []NotificationChannel `json:"channels,omitempty"`
}

type NotificationChannel struct {
	ID             uuid.UUID  `json:"id"`
	NotificationID uuid.UUID  `json:"notification_id"`
	Channel        Channel    `json:"channel"`
	Provider       string     `json:"provider,omitempty"`
	Status         Status     `json:"status"`
	ExternalID     string     `json:"external_id,omitempty"`
	ErrorMessage   string     `json:"error_message,omitempty"`
	Attempts       int        `json:"attempts"`
	SentAt         *time.Time `json:"sent_at,omitempty"`
	DeliveredAt    *time.Time `json:"delivered_at,omitempty"`
	OpenedAt       *time.Time `json:"opened_at,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}
