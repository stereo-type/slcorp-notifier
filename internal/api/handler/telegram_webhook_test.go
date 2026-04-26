package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"notifier/internal/api/handler"
	"notifier/internal/domain"
)

type mockWebhookLinkStore struct {
	data map[string]string
}

func (m *mockWebhookLinkStore) Get(_ context.Context, token string) (string, error) {
	if v, ok := m.data[token]; ok {
		return v, nil
	}
	return "", errors.New("not found")
}

func (m *mockWebhookLinkStore) Delete(_ context.Context, _ string) error { return nil }

type mockWebhookContactStore struct{ contacts []domain.Contact }

func (m *mockWebhookContactStore) Upsert(_ context.Context, _ string, c domain.Contact) error {
	m.contacts = append(m.contacts, c)
	return nil
}

func buildTelegramUpdate(chatID int64, username, text string) []byte {
	update := map[string]any{
		"update_id": 1,
		"message": map[string]any{
			"message_id": 10,
			"from":       map[string]any{"id": chatID, "username": username},
			"chat":       map[string]any{"id": chatID, "type": "private"},
			"text":       text,
		},
	}
	raw, _ := json.Marshal(update)
	return raw
}

func TestTelegramWebhook_StartCommand(t *testing.T) {
	linkStore := &mockWebhookLinkStore{
		data: map[string]string{"valid-token": "user-42"},
	}
	contactStore := &mockWebhookContactStore{}

	h := handler.NewTelegramWebhookHandler(linkStore, contactStore, "secret", zap.NewNop())

	req := httptest.NewRequest(http.MethodPost, "/telegram/webhook",
		bytes.NewReader(buildTelegramUpdate(999888777, "johndoe", "/start valid-token")))
	req.Header.Set("X-Telegram-Bot-Api-Secret-Token", "secret")
	rec := httptest.NewRecorder()

	h.Handle(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Len(t, contactStore.contacts, 1)
	tc, ok := contactStore.contacts[0].(*domain.TelegramContact)
	require.True(t, ok)
	require.Equal(t, int64(999888777), tc.ChatID)
	require.Equal(t, "johndoe", tc.Username)
}

func TestTelegramWebhook_InvalidSecret(t *testing.T) {
	h := handler.NewTelegramWebhookHandler(
		&mockWebhookLinkStore{data: map[string]string{}},
		&mockWebhookContactStore{},
		"secret", zap.NewNop(),
	)

	req := httptest.NewRequest(http.MethodPost, "/telegram/webhook",
		bytes.NewReader(buildTelegramUpdate(1, "user", "/start tok")))
	req.Header.Set("X-Telegram-Bot-Api-Secret-Token", "wrong-secret")
	rec := httptest.NewRecorder()

	h.Handle(rec, req)
	require.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestTelegramWebhook_NonStartMessage(t *testing.T) {
	contactStore := &mockWebhookContactStore{}
	h := handler.NewTelegramWebhookHandler(
		&mockWebhookLinkStore{data: map[string]string{}},
		contactStore,
		"secret", zap.NewNop(),
	)

	req := httptest.NewRequest(http.MethodPost, "/telegram/webhook",
		bytes.NewReader(buildTelegramUpdate(1, "user", "hello world")))
	req.Header.Set("X-Telegram-Bot-Api-Secret-Token", "secret")
	rec := httptest.NewRecorder()

	h.Handle(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Empty(t, contactStore.contacts)
}

func TestTelegramWebhook_ExpiredToken(t *testing.T) {
	contactStore := &mockWebhookContactStore{}
	h := handler.NewTelegramWebhookHandler(
		&mockWebhookLinkStore{data: map[string]string{}}, // пустой store — токен не найден
		contactStore,
		"secret", zap.NewNop(),
	)

	req := httptest.NewRequest(http.MethodPost, "/telegram/webhook",
		bytes.NewReader(buildTelegramUpdate(1, "user", "/start expired-token")))
	req.Header.Set("X-Telegram-Bot-Api-Secret-Token", "secret")
	rec := httptest.NewRecorder()

	h.Handle(rec, req)
	require.Equal(t, http.StatusOK, rec.Code) // Telegram всегда получает 200
	require.Empty(t, contactStore.contacts)
}

func TestTelegramWebhook_InvalidJSON(t *testing.T) {
	h := handler.NewTelegramWebhookHandler(
		&mockWebhookLinkStore{data: map[string]string{}},
		&mockWebhookContactStore{},
		"secret", zap.NewNop(),
	)

	req := httptest.NewRequest(http.MethodPost, "/telegram/webhook",
		bytes.NewReader([]byte("not-json")))
	req.Header.Set("X-Telegram-Bot-Api-Secret-Token", "secret")
	rec := httptest.NewRecorder()

	h.Handle(rec, req)
	require.Equal(t, http.StatusOK, rec.Code) // не блокируем Telegram retry
}
