package telegram_test

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"notifier/internal/domain"
	kafkamsg "notifier/internal/infra/kafka"
	"notifier/internal/provider"
	"notifier/internal/worker/telegram"
)

type mockProvider struct {
	name    string
	sendErr error
	sent    []*domain.Message
}

func (m *mockProvider) Name() string                         { return m.name }
func (m *mockProvider) Channel() domain.Channel              { return domain.ChannelTelegram }
func (m *mockProvider) HealthCheck(_ context.Context) error  { return nil }
func (m *mockProvider) Send(_ context.Context, msg *domain.Message) (string, error) {
	m.sent = append(m.sent, msg)
	if m.sendErr != nil {
		return "", m.sendErr
	}
	return "ext-123", nil
}

type mockStore struct{ updated []uuid.UUID }

func (m *mockStore) UpdateChannelStatus(_ context.Context, id uuid.UUID, _ domain.Status, _, _, _ string) error {
	m.updated = append(m.updated, id)
	return nil
}
func (m *mockStore) UpdateNotificationStatus(_ context.Context, _ uuid.UUID, _ domain.Status) error {
	return nil
}

type mockProducer struct{ published int }

func (m *mockProducer) Publish(_ context.Context, _ string, _, _ []byte) error {
	m.published++
	return nil
}

type mockConsumer struct{ msg kafkamsg.ConsumedMessage }

func (m *mockConsumer) Consume(_ context.Context, h kafkamsg.HandlerFunc) error {
	return h(context.Background(), m.msg)
}

func buildKafkaMsg(chatID int64) kafkamsg.ConsumedMessage {
	km := kafkamsg.Message{
		NotificationID: uuid.New().String(),
		ChannelID:      uuid.New().String(),
		UserID:         "user-1",
		Channel:        "telegram",
		ContactType:    "telegram",
		ContactData:    map[string]string{"chat_id": fmt.Sprintf("%d", chatID)},
		BodyText:       "Hello!",
		Metadata:       kafkamsg.Metadata{Type: "test", MaxAttempts: 1},
		CreatedAt:      time.Now(),
	}
	raw, _ := json.Marshal(km)
	return kafkamsg.ConsumedMessage{Value: raw}
}

func TestTelegramWorker_DeliverSuccess(t *testing.T) {
	reg := provider.NewRegistry()
	mp := &mockProvider{name: "telegram-bot"}
	reg.Register(mp, 1)

	st := &mockStore{}
	prod := &mockProducer{}
	cons := &mockConsumer{msg: buildKafkaMsg(123456789)}

	w := telegram.New(cons, reg, st, prod, zap.NewNop())
	err := w.Run(context.Background())
	require.NoError(t, err)
	require.Len(t, mp.sent, 1)
	require.Equal(t, int64(123456789), mp.sent[0].Contact.(*domain.TelegramContact).ChatID)
}

func TestTelegramWorker_DLQOnFailure(t *testing.T) {
	reg := provider.NewRegistry()
	reg.Register(&mockProvider{name: "telegram-bot", sendErr: fmt.Errorf("api error")}, 1)

	prod := &mockProducer{}
	cons := &mockConsumer{msg: buildKafkaMsg(999)}

	w := telegram.New(cons, reg, &mockStore{}, prod, zap.NewNop())
	w.Run(context.Background()) //nolint:errcheck

	require.Equal(t, 1, prod.published)
}

func TestTelegramWorker_InvalidJSON(t *testing.T) {
	reg := provider.NewRegistry()
	cons := &mockConsumer{msg: kafkamsg.ConsumedMessage{Value: []byte("not-json")}}

	w := telegram.New(cons, reg, &mockStore{}, &mockProducer{}, zap.NewNop())
	err := w.Run(context.Background())
	require.NoError(t, err) // битые сообщения не блокируют очередь
}
