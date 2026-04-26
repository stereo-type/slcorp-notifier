package dlq_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"notifier/internal/domain"
	kafkamsg "notifier/internal/infra/kafka"
	outboxpkg "notifier/internal/infra/outbox"
	"notifier/internal/provider"
	dlqworker "notifier/internal/worker/dlq"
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
	lastErrMsg string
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
func (m *mockStore) UpdateChannelStatus(_ context.Context, _ uuid.UUID, status domain.Status, _, extID, errMsg string) error {
	m.lastStatus = status
	m.lastExtID = extID
	m.lastErrMsg = errMsg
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

// --- helpers ---

func makeMessage(t *testing.T, channel string) kafkamsg.ConsumedMessage {
	t.Helper()
	km := kafkamsg.Message{
		NotificationID: uuid.NewString(),
		ChannelID:      uuid.NewString(),
		UserID:         "usr-1",
		Channel:        channel,
		Priority:       "normal",
		To:             "user@example.com",
		ContactType:    "email",
		ContactData:    map[string]string{"address": "user@example.com"},
		Subject:        "Test",
		BodyText:       "Hello",
		Metadata:       kafkamsg.Metadata{Type: "order.shipped", Attempt: 1, MaxAttempts: 3},
		CreatedAt:      time.Now(),
	}
	data, _ := json.Marshal(km)
	return kafkamsg.ConsumedMessage{Value: data}
}

// --- tests ---

func TestDLQWorker_RedeliversSuccessfully(t *testing.T) {
	reg := provider.NewRegistry()
	p := &mockProvider{name: "sendgrid", channel: domain.ChannelEmail, extID: "ext-001"}
	reg.Register(p, 1)

	store := &mockStore{}
	consumer := &mockConsumer{messages: []kafkamsg.ConsumedMessage{makeMessage(t, "email")}}

	w := dlqworker.New(consumer, reg, store, zap.NewNop())
	w.WithMaxRetries(2)

	if err := w.Run(context.Background()); err != nil {
		t.Fatalf("Run() error: %v", err)
	}

	if store.lastStatus != domain.StatusDelivered {
		t.Errorf("want status=delivered, got %q", store.lastStatus)
	}
	if store.lastExtID != "ext-001" {
		t.Errorf("want extID=ext-001, got %q", store.lastExtID)
	}
	if p.called != 1 {
		t.Errorf("want provider called 1 time, got %d", p.called)
	}
}

func TestDLQWorker_PermanentlyFailsWhenAllProvidersFail(t *testing.T) {
	reg := provider.NewRegistry()
	p := &mockProvider{
		name:    "sendgrid",
		channel: domain.ChannelEmail,
		err:     errors.New("provider down"),
	}
	reg.Register(p, 1)

	store := &mockStore{}
	consumer := &mockConsumer{messages: []kafkamsg.ConsumedMessage{makeMessage(t, "email")}}

	w := dlqworker.New(consumer, reg, store, zap.NewNop())
	w.WithMaxRetries(2)

	// Run returns the last error
	_ = w.Run(context.Background())

	if store.lastStatus != domain.StatusPermanentlyFailed {
		t.Errorf("want status=permanently_failed, got %q", store.lastStatus)
	}
	// Provider should be called maxRetries times
	if p.called != 2 {
		t.Errorf("want provider called 2 times (maxRetries), got %d", p.called)
	}
}

func TestDLQWorker_NoProviders_PermanentlyFails(t *testing.T) {
	reg := provider.NewRegistry() // empty registry
	store := &mockStore{}
	consumer := &mockConsumer{messages: []kafkamsg.ConsumedMessage{makeMessage(t, "email")}}

	w := dlqworker.New(consumer, reg, store, zap.NewNop())

	if err := w.Run(context.Background()); err != nil {
		t.Fatalf("Run() error: %v", err)
	}

	if store.lastStatus != domain.StatusPermanentlyFailed {
		t.Errorf("want status=permanently_failed, got %q", store.lastStatus)
	}
}

func TestDLQWorker_InvalidMessage_Skipped(t *testing.T) {
	reg := provider.NewRegistry()
	store := &mockStore{}
	consumer := &mockConsumer{messages: []kafkamsg.ConsumedMessage{
		{Value: []byte("not valid json")},
	}}

	w := dlqworker.New(consumer, reg, store, zap.NewNop())

	if err := w.Run(context.Background()); err != nil {
		t.Fatalf("Run() error: %v", err)
	}

	// Store should not be called for invalid messages
	if store.lastStatus != "" {
		t.Errorf("want no store update for invalid message, got status=%q", store.lastStatus)
	}
}
