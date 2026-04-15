package dto

import "time"

// BulkRecipient — получатель в bulk рассылке.
type BulkRecipient struct {
	UserID string         `json:"user_id" validate:"required"`
	To     string         `json:"to"`
	Data   map[string]any `json:"data,omitempty"`
}

// SendBulkRequest — тело запроса POST /v1/notifications/bulk.
type SendBulkRequest struct {
	IdempotencyKey string          `json:"idempotency_key"`
	Type           string          `json:"type" validate:"required"`
	TemplateID     *string         `json:"template_id,omitempty"`
	Data           map[string]any  `json:"data,omitempty"`
	Recipients     []BulkRecipient `json:"recipients" validate:"required,min=1"`
}

// SendBulkResponse — ответ POST /v1/notifications/bulk.
type SendBulkResponse struct {
	BulkID string `json:"bulk_id"`
	Status string `json:"status"`
	Total  int    `json:"total"`
}

// BulkStatusResponse — ответ GET /v1/notifications/bulk/{bulk_id}.
type BulkStatusResponse struct {
	BulkID      string     `json:"bulk_id"`
	Status      string     `json:"status"`
	Total       int        `json:"total"`
	Sent        int        `json:"sent"`
	Failed      int        `json:"failed"`
	CreatedAt   time.Time  `json:"created_at"`
	CompletedAt *time.Time `json:"completed_at,omitempty"`
}
