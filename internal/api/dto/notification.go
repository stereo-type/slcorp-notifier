package dto

import "time"

// SendRequest — тело запроса POST /v1/notifications.
type SendRequest struct {
	IdempotencyKey string         `json:"idempotency_key"  example:"order-123-email"`
	UserID         string         `json:"user_id"          validate:"required"                        example:"user-456"`
	Type           string         `json:"type"             validate:"required"                        example:"order_confirmation"`
	Priority       string         `json:"priority"         enums:"critical,high,normal,low"           example:"normal"`
	Channels       []string       `json:"channels"         enums:"email,sms,push,inapp"`
	TemplateID     *string        `json:"template_id"      example:"550e8400-e29b-41d4-a716-446655440000"`
	Data           map[string]any `json:"data"`
	ScheduledAt    *time.Time     `json:"schedule_at"      example:"2024-01-15T10:00:00Z"`
	To             string         `json:"to"               example:"user@example.com"`
	Subject        string         `json:"subject"          example:"Ваш заказ подтверждён"`
	BodyHTML       string         `json:"body_html"        example:"<p>Спасибо за заказ!</p>"`
	BodyText       string         `json:"body_text"        example:"Спасибо за заказ!"`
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
