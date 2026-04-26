package notification_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"notifier/internal/core/notification"
	"notifier/internal/domain"
	outboxpkg "notifier/internal/infra/outbox"
)

// --- mocks ---

type mockStore struct {
	created  []*domain.Notification
	channels []*domain.NotificationChannel
	events   []*outboxpkg.Event
}

func (m *mockStore) CreateNotification(_ context.Context, n *domain.Notification) error {
	m.created = append(m.created, n)
	return nil
}
func (m *mockStore) GetNotificationByID(_ context.Context, _ uuid.UUID) (*domain.Notification, error) {
	return nil, nil
}
func (m *mockStore) GetNotificationByIdempotencyKey(_ context.Context, _ string) (*domain.Notification, error) {
	return nil, nil
}
func (m *mockStore) UpdateNotificationStatus(_ context.Context, _ uuid.UUID, _ domain.Status) error {
	return nil
}
func (m *mockStore) ListNotificationsByUserID(_ context.Context, _ string, _ int, _ *time.Time) ([]*domain.Notification, error) {
	return nil, nil
}
func (m *mockStore) CreateNotificationChannel(_ context.Context, ch *domain.NotificationChannel) error {
	m.channels = append(m.channels, ch)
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
func (m *mockStore) CreateNotificationBundle(_ context.Context, n *domain.Notification, channels []*domain.NotificationChannel, events []*outboxpkg.Event) error {
	m.created = append(m.created, n)
	m.channels = append(m.channels, channels...)
	m.events = append(m.events, events...)
	return nil
}

type mockDedup struct {
	registered map[string]string
}

func newMockDedup() *mockDedup {
	return &mockDedup{registered: make(map[string]string)}
}
func (m *mockDedup) Check(_ context.Context, key string) (string, bool, error) {
	id, ok := m.registered[key]
	return id, ok, nil
}
func (m *mockDedup) Register(_ context.Context, key, id string) error {
	m.registered[key] = id
	return nil
}

type mockResolver struct {
	channels []domain.Channel
}

func (m *mockResolver) Resolve(_ context.Context, _, _ string) ([]domain.Channel, error) {
	return m.channels, nil
}

// --- тесты ---

func newTestService(store *mockStore, dedup *mockDedup, resolver *mockResolver) *notification.Service {
	return notification.New(store, dedup, resolver, zap.NewNop())
}

func TestService_Send_CreatesNotificationAndOutboxEvents(t *testing.T) {
	store := &mockStore{}
	dedup := newMockDedup()
	resolver := &mockResolver{channels: []domain.Channel{domain.ChannelEmail}}

	svc := newTestService(store, dedup, resolver)

	resp, err := svc.Send(context.Background(), &notification.SendRequest{
		UserID:   "usr-1",
		Type:     "order.shipped",
		Priority: domain.PriorityHigh,
		To:       "user@example.com",
		Subject:  "Shipped!",
		BodyText: "Your order is on the way",
	})
	if err != nil {
		t.Fatalf("Send() error: %v", err)
	}

	if resp.NotificationID == "" {
		t.Error("NotificationID should not be empty")
	}
	if resp.Status != domain.StatusQueued {
		t.Errorf("Status = %q, want %q", resp.Status, domain.StatusQueued)
	}
	if len(store.created) != 1 {
		t.Errorf("want 1 notification created, got %d", len(store.created))
	}
	if len(store.channels) != 1 {
		t.Errorf("want 1 channel record, got %d", len(store.channels))
	}
	// Outbox event should be created instead of direct Kafka publish
	if len(store.events) != 1 {
		t.Errorf("want 1 outbox event, got %d", len(store.events))
	}
}

func TestService_Send_Idempotent(t *testing.T) {
	store := &mockStore{}
	dedup := newMockDedup()
	resolver := &mockResolver{channels: []domain.Channel{domain.ChannelEmail}}

	svc := newTestService(store, dedup, resolver)

	req := &notification.SendRequest{
		IdempotencyKey: "order-123-shipped",
		UserID:         "usr-1",
		Type:           "order.shipped",
		Priority:       domain.PriorityNormal,
		To:             "user@example.com",
		BodyText:       "hello",
	}

	resp1, err := svc.Send(context.Background(), req)
	if err != nil {
		t.Fatalf("first Send() error: %v", err)
	}

	resp2, err := svc.Send(context.Background(), req)
	if err != nil {
		t.Fatalf("second Send() error: %v", err)
	}

	if resp1.NotificationID != resp2.NotificationID {
		t.Errorf("duplicate should return same ID: %q != %q", resp1.NotificationID, resp2.NotificationID)
	}
	if len(store.created) != 1 {
		t.Errorf("want exactly 1 notification in store, got %d", len(store.created))
	}
}

func TestService_Send_UsesExplicitChannels(t *testing.T) {
	store := &mockStore{}
	dedup := newMockDedup()
	resolver := &mockResolver{channels: []domain.Channel{domain.ChannelEmail}}

	svc := newTestService(store, dedup, resolver)

	_, err := svc.Send(context.Background(), &notification.SendRequest{
		UserID:   "usr-1",
		Type:     "order.shipped",
		Channels: []domain.Channel{domain.ChannelSMS, domain.ChannelPush},
		To:       "+71234567890",
		BodyText: "Shipped",
	})
	if err != nil {
		t.Fatalf("Send() error: %v", err)
	}

	if len(store.events) != 2 {
		t.Errorf("want 2 outbox events (sms+push), got %d", len(store.events))
	}
}

func TestService_Send_ScheduledNoOutboxEvents(t *testing.T) {
	store := &mockStore{}
	dedup := newMockDedup()
	resolver := &mockResolver{channels: []domain.Channel{domain.ChannelEmail}}

	svc := newTestService(store, dedup, resolver)

	future := time.Now().Add(time.Hour)
	_, err := svc.Send(context.Background(), &notification.SendRequest{
		UserID:      "usr-1",
		Type:        "order.shipped",
		To:          "user@example.com",
		BodyText:    "hello",
		ScheduledAt: &future,
	})
	if err != nil {
		t.Fatalf("Send() error: %v", err)
	}

	// Scheduled notifications must NOT produce outbox events (scheduler handles them later)
	if len(store.events) != 0 {
		t.Errorf("want 0 outbox events for scheduled notification, got %d", len(store.events))
	}
}

func TestService_Send_RateLimitExceeded(t *testing.T) {
	store := &mockStore{}
	dedup := newMockDedup()
	resolver := &mockResolver{channels: []domain.Channel{domain.ChannelEmail}}

	svc := newTestService(store, dedup, resolver)
	svc.WithRateLimiter(&blockingLimiter{})

	_, err := svc.Send(context.Background(), &notification.SendRequest{
		UserID:   "usr-1",
		Type:     "order.shipped",
		BodyText: "hello",
	})
	if err == nil {
		t.Fatal("expected rate limit error, got nil")
	}
	if err != notification.ErrRateLimitExceeded {
		t.Errorf("want ErrRateLimitExceeded, got %v", err)
	}
}

type blockingLimiter struct{}

func (b *blockingLimiter) Allow(_ context.Context, _ string) (bool, error) {
	return false, nil
}
