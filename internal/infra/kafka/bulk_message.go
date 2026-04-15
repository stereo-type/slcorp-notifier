package kafka

// BulkMessage — сообщение публикуемое в notifications.bulk.
type BulkMessage struct {
	BulkID     string         `json:"bulk_id"`
	Type       string         `json:"type"`
	TemplateID string         `json:"template_id,omitempty"`
	Data       map[string]any `json:"data,omitempty"`
	Recipients []Recipient    `json:"recipients"`
}

// Recipient — получатель в bulk рассылке.
type Recipient struct {
	UserID string         `json:"user_id"`
	To     string         `json:"to"`
	Data   map[string]any `json:"data,omitempty"` // per-recipient overrides
}
