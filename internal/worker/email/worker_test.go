package email_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"notifier/internal/domain"
	kafkamsg "notifier/internal/infra/kafka"
	outboxpkg "notifier/internal/infra/outbox"
	"notifier/internal/provider"
	emailworker "notifier/internal/worker/email"
)

// --- mocks ---

type mockConsumer struct {
	messages []kafkamsg.ConsumedMessage
}

func (m *mockConsumer) Consume(ctx context.Context, handler kafkamsg.HandlerFunc) error {
	for _, msg := range m.messages {
		if err := handler(ctx, msg); err != nil {
			return err
		}
	}
	return nil
}

type mockProvider struct {
	name    string
	channel domain.Channel
	extID   string
	err     error
	called  int
}

func (m *mockProvider) Name() string                        { return m.name }
func (m *mockProvider) Channel() domain.Channel             { return m.channel }
func (m *mockProvider) HealthCheck(_ context.Context) error { return nil }
func (m *mockProvider) Send(_ context.Context, _ *domain.Message) (string, error) {
	m.called++
	return m.extID, m.err
}

type mockStore struct {
	lastStatus domain.Status
	lastExtID  string
}

func (m *mockStore) CreateNotification(_ context.Context, _ *domain.Notification) error { return nil }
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
func (m *mockStore) CreateNotificationChannel(_ context.Context, _ *domain.NotificationChannel) error {
	return nil
}
func (m *mockStore) UpdateChannelStatus(_ context.Context, _ uuid.UUID, status domain.Status, _, extID, _ string) error {
	m.lastStatus = status
	m.lastExtID = extID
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
func (m *mockStore) CreateNotificationBundle(_ context.Context, _ *domain.Notification, _ []*domain.NotificationChannel, _ []*outboxpkg.Event) error {
	return nil
}

type mockProducer struct{ published int }

func (m *mockProducer) Publish(_ context.Context, _ string, _, _ []byte) error {
	m.published++
	return nil
}

func makeMessage(t *testing.T) kafkamsg.ConsumedMessage {
	t.Helper()
	km := kafkamsg.Message{
		NotificationID: uuid.NewString(),
		ChannelID:      uuid.NewString(),
		UserID:         "usr-1",
		Channel:        "email",
		Priority:       "high",
		To:             "user@example.com",
		ContactType:    "email",
		ContactData:    map[string]string{"address": "user@example.com"},
		Subject:        "Test",
		BodyText:       "Hello",
		Metadata:       kafkamsg.Metadata{Type: "order.shipped", Attempt: 1, MaxAttempts: 1},
		CreatedAt:      time.Now(),
	}
	data, _ := json.Marshal(km)
	return kafkamsg.ConsumedMessage{Value: data}
}

func TestEmailWorker_Send_Success(t *testing.T) {
	reg := provider.NewRegistry()
	p := &mockProvider{name: "sendgrid", channel: domain.ChannelEmail, extID: "msg-001"}
	reg.Register(p, 1)

	store := &mockStore{}
	producer := &mockProducer{}
	consumer := &mockConsumer{messages: []kafkamsg.ConsumedMessage{makeMessage(t)}}

	w := emailworker.New(consumer, reg, store, producer, zap.NewNop())
	if err := w.Run(context.Background()); err != nil {
		t.Fatalf("Run() error: %v", err)
	}

	if store.lastStatus != domain.StatusDelivered {
		t.Errorf("want status=delivered, got %q", store.lastStatus)
	}
	if store.lastExtID != "msg-001" {
		t.Errorf("want extID=msg-001, got %q", store.lastExtID)
	}
	if producer.published != 0 {
		t.Error("should not publish to DLQ on success")
	}
}
