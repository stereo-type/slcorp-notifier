package telegram_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"notifier/internal/domain"
	"notifier/internal/provider/telegram"
)

func TestTelegramProvider_Send_Success(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/bottest-token/sendMessage", r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"ok":     true,
			"result": map[string]any{"message_id": 42},
		})
	}))
	defer srv.Close()

	p := telegram.NewProviderWithHost("test-token", srv.URL)
	msg := &domain.Message{
		NotificationID: uuid.New(),
		Contact:        &domain.TelegramContact{ChatID: 123456789},
		BodyText:       "Привет!",
	}

	extID, err := p.Send(context.Background(), msg)
	require.NoError(t, err)
	require.Equal(t, "42", extID)
}

func TestTelegramProvider_Send_HTMLMode(t *testing.T) {
	var capturedBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&capturedBody)
		json.NewEncoder(w).Encode(map[string]any{
			"ok":     true,
			"result": map[string]any{"message_id": 1},
		})
	}))
	defer srv.Close()

	p := telegram.NewProviderWithHost("token", srv.URL)
	msg := &domain.Message{
		NotificationID: uuid.New(),
		Contact:        &domain.TelegramContact{ChatID: 1},
		BodyHTML:       "<b>Bold</b>",
		BodyText:       "Bold",
	}
	_, err := p.Send(context.Background(), msg)
	require.NoError(t, err)
	require.Equal(t, "HTML", capturedBody["parse_mode"])
	require.Equal(t, "<b>Bold</b>", capturedBody["text"])
}

func TestTelegramProvider_Send_WrongContact(t *testing.T) {
	p := telegram.NewProviderWithHost("token", "http://localhost")
	msg := &domain.Message{
		NotificationID: uuid.New(),
		Contact:        &domain.EmailContact{Address: "a@b.com"},
	}
	_, err := p.Send(context.Background(), msg)
	require.Error(t, err)
	require.Contains(t, err.Error(), "expected *TelegramContact")
}

func TestTelegramProvider_Send_APIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{
			"ok":          false,
			"description": "Bad Request: chat not found",
		})
	}))
	defer srv.Close()

	p := telegram.NewProviderWithHost("test-token", srv.URL)
	msg := &domain.Message{
		NotificationID: uuid.New(),
		Contact:        &domain.TelegramContact{ChatID: 999},
		BodyText:       "test",
	}
	_, err := p.Send(context.Background(), msg)
	require.Error(t, err)
	require.Contains(t, err.Error(), "chat not found")
}

func TestTelegramProvider_HealthCheck(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/bottest-token/getMe", r.URL.Path)
		json.NewEncoder(w).Encode(map[string]any{"ok": true})
	}))
	defer srv.Close()

	p := telegram.NewProviderWithHost("test-token", srv.URL)
	require.NoError(t, p.HealthCheck(context.Background()))
}

func TestTelegramProvider_HealthCheck_Fail(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"ok": false, "description": "Unauthorized"})
	}))
	defer srv.Close()

	p := telegram.NewProviderWithHost("bad-token", srv.URL)
	require.Error(t, p.HealthCheck(context.Background()))
}
