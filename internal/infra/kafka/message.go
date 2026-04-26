package kafka

import "time"

// Message — схема сообщения публикуемого в Kafka топики уведомлений.
type Message struct {
	NotificationID string            `json:"notification_id"`
	ChannelID      string            `json:"channel_id"`
	UserID         string            `json:"user_id"`
	Channel        string            `json:"channel"`
	Priority       string            `json:"priority"`
	To             string            `json:"to"`
	ContactType    string            `json:"contact_type,omitempty"`
	ContactData    map[string]string `json:"contact_data,omitempty"`
	Subject        string            `json:"subject,omitempty"`
	BodyHTML       string            `json:"body_html,omitempty"`
	BodyText       string            `json:"body_text,omitempty"`
	Attachments    []Attachment      `json:"attachments,omitempty"`
	Metadata       Metadata          `json:"metadata"`
	CreatedAt      time.Time         `json:"created_at"`
}

type Attachment struct {
	Filename    string `json:"filename"`
	ContentType string `json:"content_type"`
	StorageKey  string `json:"storage_key"`
}

type Metadata struct {
	Type        string `json:"type"`
	TemplateID  string `json:"template_id,omitempty"`
	Attempt     int    `json:"attempt"`
	MaxAttempts int    `json:"max_attempts"`
}
