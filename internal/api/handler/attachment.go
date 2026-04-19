package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"

	"notifier/internal/api/dto"
	"notifier/internal/domain"
)

const presignTTL = 30 * time.Minute

// S3Client — интерфейс S3-клиента для хендлера (для тестирования).
type S3Client interface {
	GeneratePresignedURL(ctx context.Context, key string, ttl time.Duration) (string, error)
}

// AttachmentStore — интерфейс хранилища вложений для хендлера.
type AttachmentStore interface {
	CreateAttachment(ctx context.Context, a *domain.Attachment) error
}

// AttachmentHandler обрабатывает HTTP запросы вложений.
type AttachmentHandler struct {
	s3    S3Client
	store AttachmentStore
}

// NewAttachmentHandler создаёт AttachmentHandler.
func NewAttachmentHandler(s3 S3Client, store AttachmentStore) *AttachmentHandler {
	return &AttachmentHandler{s3: s3, store: store}
}

// Presign обрабатывает POST /v1/attachments/presign.
// @Summary Создать presigned URL для загрузки вложения
// @Tags attachments
// @Accept json
// @Produce json
// @Param request body dto.PresignRequest true "Данные вложения"
// @Success 201 {object} dto.PresignResponse
// @Failure 400 {object} dto.ErrorResponse
// @Failure 500 {object} dto.ErrorResponse
// @Security BearerAuth
// @Router /v1/attachments/presign [post]
func (h *AttachmentHandler) Presign(w http.ResponseWriter, r *http.Request) {
	var req dto.PresignRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}
	if err := validate.Struct(&req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	id := uuid.New()
	storageKey := fmt.Sprintf("attachments/%s/%s", id, req.Filename)
	now := time.Now().UTC()
	expiresAt := now.Add(presignTTL)

	uploadURL, err := h.s3.GeneratePresignedURL(r.Context(), storageKey, presignTTL)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "generate presigned url failed")
		return
	}

	attachment := &domain.Attachment{
		ID:          id,
		Filename:    req.Filename,
		ContentType: req.ContentType,
		SizeBytes:   req.SizeBytes,
		StorageKey:  storageKey,
		ExpiresAt:   &expiresAt,
		CreatedAt:   now,
	}

	if err := h.store.CreateAttachment(r.Context(), attachment); err != nil {
		writeError(w, http.StatusInternalServerError, "save attachment failed")
		return
	}

	writeJSON(w, http.StatusCreated, dto.PresignResponse{
		AttachmentID: id.String(),
		UploadURL:    uploadURL,
		StorageKey:   storageKey,
		ExpiresAt:    expiresAt,
	})
}
