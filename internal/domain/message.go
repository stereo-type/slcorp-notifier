package domain

import "github.com/google/uuid"

// Message — то, что публикуется в Kafka и читается воркером.
type Message struct {
	NotificationID uuid.UUID
	UserID         string
	Channel        Channel
	Priority       Priority
	To             string  // сохраняется для обратной совместимости провайдеров
	Contact        Contact // типизированный адрес доставки
	Subject        string
	BodyHTML       string
	BodyText       string
	Attachments    []MessageAttachment
	Metadata       MessageMetadata
}

type MessageAttachment struct {
	Filename    string
	ContentType string
	StorageKey  string
}

type MessageMetadata struct {
	Type        string
	TemplateID  string
	Attempt     int
	MaxAttempts int
}
