package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"go.uber.org/zap"

	"notifier/internal/api/handler"
	"notifier/internal/core/notification"
	"notifier/internal/domain"
	outboxpkg "notifier/internal/infra/outbox"
)

// --- mocks для store ---

type mockStore struct{}

func (m *mockStore) CreateNotification(_ context.Context, _ *domain.Notification) error { return nil }
func (m *mockStore) GetNotificationByID(_ context.Context, id uuid.UUID) (*domain.Notification, error) {
	return &domain.Notification{
		ID:        id,
		UserID:    "usr-1",
		Type:      "order.shipped",
		Status:    domain.StatusDelivered,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}, nil
}
func (m *mockStore) GetNotificationByIdempotencyKey(_ context.Context, _ string) (*domain.Notification, error) {
	return nil, nil
}
func (m *mockStore) UpdateNotificationStatus(_ context.Context, _ uuid.UUID, _ domain.Status) error {
	return nil
}
func (m *mockStore) ListNotificationsByUserID(_ context.Context, _ string, _ int, _ *time.Time) ([]*domain.Notification, error) {
	return []*domain.Notification{}, nil
}
func (m *mockStore) CreateNotificationChannel(_ context.Context, _ *domain.NotificationChannel) error {
	return nil
}
func (m *mockStore) UpdateChannelStatus(_ context.Context, _ uuid.UUID, _ domain.Status, _, _, _ string) error {
	return nil
}
func (m *mockStore) GetChannelsByNotificationID(_ context.Context, _ uuid.UUID) ([]*domain.NotificationChannel, error) {
	return nil, nil
}
func (m *mockStore) UpsertUserPreference(_ context.Context, _ *domain.UserPreference) error {
	return nil
}
func (m *mockStore) GetPreferencesByUserID(_ context.Context, _ string) ([]*domain.UserPreference, error) {
	return nil, nil
}
func (m *mockStore) UpsertQuietHours(_ context.Context, _ *domain.QuietHours) error { return nil }
func (m *mockStore) GetQuietHours(_ context.Context, _ string) (*domain.QuietHours, error) {
	return nil, nil
}
func (m *mockStore) UpsertOptOut(_ context.Context, _ *domain.OptOut) error { return nil }
func (m *mockStore) GetOptOutsByUserID(_ context.Context, _ string) ([]*domain.OptOut, error) {
	return nil, nil
}
func (m *mockStore) DeleteOptOut(_ context.Context, _, _ string) error { return nil }
func (m *mockStore) ListScheduledNotifications(_ context.Context, _ time.Time, _ int) ([]*domain.Notification, error) {
	return nil, nil
}
func (m *mockStore) TemplateExists(_ context.Context, _ uuid.UUID) (bool, error) { return true, nil }
func (m *mockStore) CreateNotificationBundle(_ context.Context, _ *domain.Notification, _ []*domain.NotificationChannel, _ []*outboxpkg.Event) error {
	return nil
}

// --- mock dedup/resolver/producer для service ---

type noop struct{}

func (n *noop) Check(_ context.Context, _ string) (string, bool, error) { return "", false, nil }
func (n *noop) Register(_ context.Context, _, _ string) error           { return nil }
func (n *noop) Resolve(_ context.Context, _, _ string) ([]domain.Channel, error) {
	return []domain.Channel{domain.ChannelEmail}, nil
}
func (n *noop) Publish(_ context.Context, _ string, _, _ []byte) error { return nil }

func newTestHandler() *handler.NotificationHandler {
	store := &mockStore{}
	n := &noop{}
	svc := notification.New(store, n, n, zap.NewNop())
	return handler.NewNotificationHandler(svc, store)
}

func TestSendHandler_Success(t *testing.T) {
	h := newTestHandler()

	body, _ := json.Marshal(map[string]any{
		"user_id":   "usr-1",
		"type":      "order.shipped",
		"to":        "user@example.com",
		"body_text": "Your order shipped",
	})

	req := httptest.NewRequest(http.MethodPost, "/v1/notifications", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()

	h.Send(rr, req)

	if rr.Code != http.StatusAccepted {
		t.Errorf("want 202, got %d: %s", rr.Code, rr.Body.String())
	}

	var resp map[string]any
	if err := json.NewDecoder(rr.Body).Decode(&resp); err != nil {
		t.Fatal("response is not valid JSON")
	}
	if resp["notification_id"] == "" {
		t.Error("notification_id should not be empty")
	}
}

func TestSendHandler_MissingUserID(t *testing.T) {
	h := newTestHandler()

	body, _ := json.Marshal(map[string]any{"type": "order.shipped"})
	req := httptest.NewRequest(http.MethodPost, "/v1/notifications", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()

	h.Send(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("want 400, got %d", rr.Code)
	}
}

func TestGetHandler_Success(t *testing.T) {
	h := newTestHandler()

	notifID := uuid.NewString()
	req := httptest.NewRequest(http.MethodGet, "/v1/notifications/"+notifID, nil)

	// Chi router нужен для URLParam
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", notifID)
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))

	rr := httptest.NewRecorder()
	h.Get(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("want 200, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestListHandler_MissingUserID(t *testing.T) {
	h := newTestHandler()

	req := httptest.NewRequest(http.MethodGet, "/v1/notifications", nil)
	rr := httptest.NewRecorder()
	h.List(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("want 400, got %d", rr.Code)
	}
}
