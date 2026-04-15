package dto

import "time"

// PresignRequest — тело запроса POST /v1/attachments/presign.
type PresignRequest struct {
	Filename    string `json:"filename"    validate:"required"`
	ContentType string `json:"content_type" validate:"required"`
	SizeBytes   int64  `json:"size_bytes"  validate:"required,min=1"`
}

// PresignResponse — ответ с presigned PUT URL.
type PresignResponse struct {
	AttachmentID string    `json:"attachment_id"`
	UploadURL    string    `json:"upload_url"`
	StorageKey   string    `json:"storage_key"`
	ExpiresAt    time.Time `json:"expires_at"`
}
