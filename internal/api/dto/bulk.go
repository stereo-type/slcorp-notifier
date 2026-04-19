package dto

import "time"

// BulkRecipient — получатель в bulk рассылке.
type BulkRecipient struct {
	UserID string         `json:"user_id" validate:"required" example:"user-123"`
	To     string         `json:"to"                          example:"user@example.com"`
	Data   map[string]any `json:"data,omitempty"`
}

// SendBulkRequest — тело запроса POST /v1/notifications/bulk.
type SendBulkRequest struct {
	IdempotencyKey string          `json:"idempotency_key"   example:"bulk-promo-2024-01"`
	Type           string          `json:"type"              validate:"required"             example:"promo_newsletter"`
	TemplateID     *string         `json:"template_id,omitempty" example:"550e8400-e29b-41d4-a716-446655440000"`
	Data           map[string]any  `json:"data,omitempty"`
	Recipients     []BulkRecipient `json:"recipients"        validate:"required,min=1"`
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
