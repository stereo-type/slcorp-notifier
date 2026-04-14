package dto

import "time"

// SendRequest — тело запроса POST /v1/notifications.
type SendRequest struct {
	IdempotencyKey string         `json:"idempotency_key"`
	UserID         string         `json:"user_id" validate:"required"`
	Type           string         `json:"type" validate:"required"`
	Priority       string         `json:"priority"`
	Channels       []string       `json:"channels"`
	TemplateID     *string        `json:"template_id"`
	Data           map[string]any `json:"data"`
	ScheduledAt    *time.Time     `json:"schedule_at"`
	To             string         `json:"to"`
	Subject        string         `json:"subject"`
	BodyHTML       string         `json:"body_html"`
	BodyText       string         `json:"body_text"`
}

// SendResponse — ответ POST /v1/notifications.
type SendResponse struct {
	NotificationID string    `json:"notification_id"`
	Status         string    `json:"status"`
	Channels       []string  `json:"channels"`
	CreatedAt      time.Time `json:"created_at"`
}

// GetResponse — ответ GET /v1/notifications/{id}.
type GetResponse struct {
	NotificationID string      `json:"notification_id"`
	UserID         string      `json:"user_id"`
	Type           string      `json:"type"`
	Status         string      `json:"status"`
	Channels       interface{} `json:"channels"` // массив каналов
	CreatedAt      time.Time   `json:"created_at"`
}

// ListResponse — ответ GET /v1/notifications.
type ListResponse struct {
	Notifications interface{} `json:"notifications"` // массив уведомлений
	Count         int         `json:"count"`
}
