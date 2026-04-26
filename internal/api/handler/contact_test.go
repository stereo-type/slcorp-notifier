package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"notifier/internal/api/handler"
	"notifier/internal/domain"
	"notifier/internal/storage/postgres"
)

type mockContactStore struct {
	contacts []postgres.UserContact
	upserted []domain.Contact
}

func (m *mockContactStore) Upsert(_ context.Context, _ string, c domain.Contact) error {
	m.upserted = append(m.upserted, c)
	return nil
}

func (m *mockContactStore) ListByUserID(_ context.Context, _ string) ([]postgres.UserContact, error) {
	return m.contacts, nil
}

func (m *mockContactStore) Delete(_ context.Context, _, _ string) error { return nil }

type mockLinkStore struct{ savedTokens []string }

func (m *mockLinkStore) Save(_ context.Context, token, _ string, _ time.Duration) error {
	m.savedTokens = append(m.savedTokens, token)
	return nil
}

func TestContactHandler_Create_Telegram(t *testing.T) {
	store := &mockContactStore{}
	linkStore := &mockLinkStore{}
	h := handler.NewContactHandler(store, linkStore, "mybot", zap.NewNop())

	body, _ := json.Marshal(map[string]any{
		"user_id": "user-1",
		"type":    "telegram",
		"data":    map[string]any{"chat_id": float64(123456789), "username": "john"},
	})
	req := httptest.NewRequest(http.MethodPost, "/v1/contacts", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	h.Create(rec, req)
	require.Equal(t, http.StatusCreated, rec.Code)
	require.Len(t, store.upserted, 1)
	tc, ok := store.upserted[0].(*domain.TelegramContact)
	require.True(t, ok)
	require.Equal(t, int64(123456789), tc.ChatID)
	require.Equal(t, "john", tc.Username)
}

func TestContactHandler_Create_InvalidType(t *testing.T) {
	h := handler.NewContactHandler(&mockContactStore{}, &mockLinkStore{}, "bot", zap.NewNop())
	body, _ := json.Marshal(map[string]any{"user_id": "u1", "type": "fax", "data": map[string]any{}})
	req := httptest.NewRequest(http.MethodPost, "/v1/contacts", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	h.Create(rec, req)
	require.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestContactHandler_Create_InvalidTelegramContact(t *testing.T) {
	h := handler.NewContactHandler(&mockContactStore{}, &mockLinkStore{}, "bot", zap.NewNop())
	body, _ := json.Marshal(map[string]any{
		"user_id": "u1",
		"type":    "telegram",
		"data":    map[string]any{"chat_id": float64(0)},
	})
	req := httptest.NewRequest(http.MethodPost, "/v1/contacts", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	h.Create(rec, req)
	require.Equal(t, http.StatusUnprocessableEntity, rec.Code)
}

func TestContactHandler_List(t *testing.T) {
	store := &mockContactStore{
		contacts: []postgres.UserContact{
			{ID: "id-1", UserID: "u1", Contact: &domain.TelegramContact{ChatID: 99}},
		},
	}
	h := handler.NewContactHandler(store, &mockLinkStore{}, "bot", zap.NewNop())

	req := httptest.NewRequest(http.MethodGet, "/v1/contacts?user_id=u1", nil)
	rec := httptest.NewRecorder()
	h.List(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	var result []map[string]string
	json.NewDecoder(rec.Body).Decode(&result)
	require.Len(t, result, 1)
	require.Equal(t, "telegram", result[0]["type"])
	require.Equal(t, "99", result[0]["address"])
}

func TestContactHandler_GenerateLink(t *testing.T) {
	linkStore := &mockLinkStore{}
	h := handler.NewContactHandler(&mockContactStore{}, linkStore, "mybot", zap.NewNop())

	body, _ := json.Marshal(map[string]string{"user_id": "user-2"})
	req := httptest.NewRequest(http.MethodPost, "/v1/contacts/telegram/link", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	h.GenerateLink(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	var resp map[string]string
	json.NewDecoder(rec.Body).Decode(&resp)
	require.Contains(t, resp["link"], "https://t.me/mybot?start=")
	require.NotEmpty(t, linkStore.savedTokens)
}

func TestContactHandler_GenerateLink_MissingUserID(t *testing.T) {
	h := handler.NewContactHandler(&mockContactStore{}, &mockLinkStore{}, "bot", zap.NewNop())
	body, _ := json.Marshal(map[string]string{})
	req := httptest.NewRequest(http.MethodPost, "/v1/contacts/telegram/link", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	h.GenerateLink(rec, req)
	require.Equal(t, http.StatusBadRequest, rec.Code)
}
