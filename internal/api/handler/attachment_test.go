package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"notifier/internal/api/dto"
	"notifier/internal/api/handler"
	"notifier/internal/domain"
)

// --- mock S3 client ---

type mockS3Client struct {
	url string
	err error
}

func (m *mockS3Client) GeneratePresignedURL(_ context.Context, key string, ttl time.Duration) (string, error) {
	if m.err != nil {
		return "", m.err
	}
	return m.url + "/" + key, nil
}

// --- mock attachment store ---

type mockAttachmentStore struct {
	created *domain.Attachment
	err     error
}

func (m *mockAttachmentStore) CreateAttachment(_ context.Context, a *domain.Attachment) error {
	if m.err != nil {
		return m.err
	}
	m.created = a
	return nil
}

// --- helpers ---

func presignRequest(t *testing.T, h *handler.AttachmentHandler, body any) *httptest.ResponseRecorder {
	t.Helper()
	b, err := json.Marshal(body)
	require.NoError(t, err)

	req := httptest.NewRequest(http.MethodPost, "/v1/attachments/presign", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.Presign(w, req)
	return w
}

// --- tests ---

func TestAttachmentHandler_Presign_Success(t *testing.T) {
	s3 := &mockS3Client{url: "https://s3.example.com"}
	store := &mockAttachmentStore{}
	h := handler.NewAttachmentHandler(s3, store)

	body := dto.PresignRequest{
		Filename:    "report.pdf",
		ContentType: "application/pdf",
		SizeBytes:   1024,
	}

	w := presignRequest(t, h, body)

	assert.Equal(t, http.StatusCreated, w.Code)

	var resp dto.PresignResponse
	require.NoError(t, json.NewDecoder(w.Body).Decode(&resp))

	assert.NotEmpty(t, resp.AttachmentID)
	assert.Contains(t, resp.UploadURL, "https://s3.example.com")
	assert.Contains(t, resp.StorageKey, "report.pdf")
	assert.Contains(t, resp.StorageKey, "attachments/")
	assert.True(t, resp.ExpiresAt.After(time.Now()), "expires_at должен быть в будущем")

	// Убеждаемся, что запись создана в store
	require.NotNil(t, store.created)
	assert.Equal(t, "report.pdf", store.created.Filename)
	assert.Equal(t, "application/pdf", store.created.ContentType)
	assert.Equal(t, int64(1024), store.created.SizeBytes)
}

func TestAttachmentHandler_Presign_BadRequest_MissingFields(t *testing.T) {
	s3 := &mockS3Client{url: "https://s3.example.com"}
	store := &mockAttachmentStore{}
	h := handler.NewAttachmentHandler(s3, store)

	// Пустое тело — нет обязательных полей
	body := map[string]any{}
	w := presignRequest(t, h, body)

	assert.Equal(t, http.StatusBadRequest, w.Code)

	var resp dto.ErrorResponse
	require.NoError(t, json.NewDecoder(w.Body).Decode(&resp))
	assert.NotEmpty(t, resp.Error)
}

func TestAttachmentHandler_Presign_S3Error(t *testing.T) {
	s3 := &mockS3Client{err: errors.New("s3 unavailable")}
	store := &mockAttachmentStore{}
	h := handler.NewAttachmentHandler(s3, store)

	body := dto.PresignRequest{
		Filename:    "photo.jpg",
		ContentType: "image/jpeg",
		SizeBytes:   2048,
	}

	w := presignRequest(t, h, body)

	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestAttachmentHandler_Presign_StoreError(t *testing.T) {
	s3 := &mockS3Client{url: "https://s3.example.com"}
	store := &mockAttachmentStore{err: errors.New("db error")}
	h := handler.NewAttachmentHandler(s3, store)

	body := dto.PresignRequest{
		Filename:    "doc.docx",
		ContentType: "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
		SizeBytes:   4096,
	}

	w := presignRequest(t, h, body)

	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestAttachmentHandler_Presign_InvalidJSON(t *testing.T) {
	s3 := &mockS3Client{url: "https://s3.example.com"}
	store := &mockAttachmentStore{}
	h := handler.NewAttachmentHandler(s3, store)

	req := httptest.NewRequest(http.MethodPost, "/v1/attachments/presign", bytes.NewReader([]byte("not-json")))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.Presign(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}
