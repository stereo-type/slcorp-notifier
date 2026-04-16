package sdk

import "time"

// SendRequest — запрос на отправку уведомления.
type SendRequest struct {
	IdempotencyKey string            `json:"idempotency_key,omitempty"`
	UserID         string            `json:"user_id"`
	Type           string            `json:"type"`
	Priority       string            `json:"priority,omitempty"`
	Channels       []string          `json:"channels,omitempty"`
	To             string            `json:"to,omitempty"`
	Subject        string            `json:"subject,omitempty"`
	BodyHTML       string            `json:"body_html,omitempty"`
	BodyText       string            `json:"body_text,omitempty"`
	Data           map[string]any    `json:"data,omitempty"`
	ScheduledAt    *time.Time        `json:"scheduled_at,omitempty"`
}

// SendResponse — ответ на запрос отправки уведомления.
type SendResponse struct {
	NotificationID string    `json:"notification_id"`
	Status         string    `json:"status"`
	Channels       []string  `json:"channels"`
	CreatedAt      time.Time `json:"created_at"`
}

// Notification — полная информация об уведомлении.
type Notification struct {
	NotificationID string    `json:"notification_id"`
	UserID         string    `json:"user_id"`
	Type           string    `json:"type"`
	Status         string    `json:"status"`
	CreatedAt      time.Time `json:"created_at"`
}

// BulkRequest — запрос на bulk рассылку.
type BulkRequest struct {
	IdempotencyKey string            `json:"idempotency_key,omitempty"`
	Type           string            `json:"type"`
	TemplateID     string            `json:"template_id,omitempty"`
	Data           map[string]any    `json:"data,omitempty"`
	Recipients     []BulkRecipient   `json:"recipients"`
}

// BulkRecipient — получатель в bulk рассылке.
type BulkRecipient struct {
	UserID string         `json:"user_id"`
	To     string         `json:"to,omitempty"`
	Data   map[string]any `json:"data,omitempty"`
}

// BulkResponse — ответ на запрос bulk рассылки.
type BulkResponse struct {
	BulkID string `json:"bulk_id"`
	Status string `json:"status"`
	Total  int    `json:"total"`
}

// BulkStatus — статус bulk задания.
type BulkStatus struct {
	BulkID string `json:"bulk_id"`
	Status string `json:"status"`
	Total  int    `json:"total"`
	Sent   int    `json:"sent"`
	Failed int    `json:"failed"`
}

// errorResponse — структура ошибки от API.
type errorResponse struct {
	Error string `json:"error"`
}
