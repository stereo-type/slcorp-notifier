package notification_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"notifier/internal/core/notification"
	"notifier/internal/domain"
)

// --- mocks ---

type mockStore struct {
	created  []*domain.Notification
	channels []*domain.NotificationChannel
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

type mockProducer struct {
	published []string
}

func (m *mockProducer) Publish(_ context.Context, topic string, _, _ []byte) error {
	m.published = append(m.published, topic)
	return nil
}

// --- тесты ---

func newTestService(store *mockStore, dedup *mockDedup, resolver *mockResolver, producer *mockProducer) *notification.Service {
	return notification.New(store, dedup, resolver, producer, zap.NewNop())
}

func TestService_Send_CreatesNotificationAndPublishes(t *testing.T) {
	store := &mockStore{}
	dedup := newMockDedup()
	resolver := &mockResolver{channels: []domain.Channel{domain.ChannelEmail}}
	producer := &mockProducer{}

	svc := newTestService(store, dedup, resolver, producer)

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
	if len(producer.published) != 1 {
		t.Errorf("want 1 kafka message published, got %d", len(producer.published))
	}
}

func TestService_Send_Idempotent(t *testing.T) {
	store := &mockStore{}
	dedup := newMockDedup()
	resolver := &mockResolver{channels: []domain.Channel{domain.ChannelEmail}}
	producer := &mockProducer{}

	svc := newTestService(store, dedup, resolver, producer)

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
	producer := &mockProducer{}

	svc := newTestService(store, dedup, resolver, producer)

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

	if len(producer.published) != 2 {
		t.Errorf("want 2 kafka messages (sms+push), got %d", len(producer.published))
	}
}
