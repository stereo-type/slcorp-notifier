package scheduler_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"notifier/internal/core/scheduler"
	"notifier/internal/domain"
)

// --- mocks ---

type mockSchedulerStore struct {
	scheduled     []*domain.Notification
	channels      map[uuid.UUID][]*domain.NotificationChannel
	updatedIDs    []uuid.UUID
	updatedStatus domain.Status
}

func (m *mockSchedulerStore) ListScheduledNotifications(_ context.Context, _ time.Time, _ int) ([]*domain.Notification, error) {
	return m.scheduled, nil
}

func (m *mockSchedulerStore) GetChannelsByNotificationID(_ context.Context, id uuid.UUID) ([]*domain.NotificationChannel, error) {
	return m.channels[id], nil
}

func (m *mockSchedulerStore) UpdateNotificationStatus(_ context.Context, id uuid.UUID, status domain.Status) error {
	m.updatedIDs = append(m.updatedIDs, id)
	m.updatedStatus = status
	return nil
}

type mockProducer struct {
	published []publishedMsg
}

type publishedMsg struct {
	topic string
	key   []byte
	value []byte
}

func (m *mockProducer) Publish(_ context.Context, topic string, key, value []byte) error {
	m.published = append(m.published, publishedMsg{topic: topic, key: key, value: value})
	return nil
}

// --- tests ---

func TestScheduler_Tick_DispatchesScheduledNotifications(t *testing.T) {
	notifID := uuid.New()
	channelID := uuid.New()
	now := time.Now().UTC()

	store := &mockSchedulerStore{
		scheduled: []*domain.Notification{
			{
				ID:          notifID,
				UserID:      "user-1",
				Type:        "test",
				Priority:    domain.PriorityNormal,
				Status:      domain.StatusScheduled,
				ScheduledAt: ptrTime(now.Add(-1 * time.Minute)),
				CreatedAt:   now.Add(-2 * time.Minute),
				UpdatedAt:   now.Add(-2 * time.Minute),
			},
		},
		channels: map[uuid.UUID][]*domain.NotificationChannel{
			notifID: {
				{
					ID:             channelID,
					NotificationID: notifID,
					Channel:        domain.ChannelEmail,
					Status:         domain.StatusScheduled,
				},
			},
		},
	}
	producer := &mockProducer{}
	logger := zap.NewNop()

	sched := scheduler.New(store, producer, logger)

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // немедленная отмена — первый тик происходит до ожидания

	err := sched.Run(ctx)
	require.NoError(t, err)

	// Проверяем что сообщение опубликовано в топик email
	require.Len(t, producer.published, 1)
	assert.Equal(t, "notifications.email", producer.published[0].topic)
	assert.Equal(t, []byte("user-1"), producer.published[0].key)

	// Проверяем что статус обновлён до queued
	require.Len(t, store.updatedIDs, 1)
	assert.Equal(t, notifID, store.updatedIDs[0])
	assert.Equal(t, domain.StatusQueued, store.updatedStatus)
}

func TestScheduler_Tick_NoScheduledNotifications(t *testing.T) {
	store := &mockSchedulerStore{
		scheduled: []*domain.Notification{},
		channels:  map[uuid.UUID][]*domain.NotificationChannel{},
	}
	producer := &mockProducer{}
	logger := zap.NewNop()

	sched := scheduler.New(store, producer, logger)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := sched.Run(ctx)
	require.NoError(t, err)

	assert.Empty(t, producer.published)
	assert.Empty(t, store.updatedIDs)
}

func TestScheduler_Tick_MultipleChannels(t *testing.T) {
	notifID := uuid.New()
	now := time.Now().UTC()

	store := &mockSchedulerStore{
		scheduled: []*domain.Notification{
			{
				ID:          notifID,
				UserID:      "user-2",
				Type:        "promo",
				Priority:    domain.PriorityHigh,
				Status:      domain.StatusScheduled,
				ScheduledAt: ptrTime(now.Add(-5 * time.Minute)),
				CreatedAt:   now.Add(-10 * time.Minute),
				UpdatedAt:   now.Add(-10 * time.Minute),
			},
		},
		channels: map[uuid.UUID][]*domain.NotificationChannel{
			notifID: {
				{ID: uuid.New(), NotificationID: notifID, Channel: domain.ChannelEmail},
				{ID: uuid.New(), NotificationID: notifID, Channel: domain.ChannelSMS},
				{ID: uuid.New(), NotificationID: notifID, Channel: domain.ChannelPush},
			},
		},
	}
	producer := &mockProducer{}

	sched := scheduler.New(store, producer, zap.NewNop())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	require.NoError(t, sched.Run(ctx))

	// Три канала → три сообщения в три разных топика
	require.Len(t, producer.published, 3)
	topics := make(map[string]bool)
	for _, p := range producer.published {
		topics[p.topic] = true
	}
	assert.True(t, topics["notifications.email"])
	assert.True(t, topics["notifications.sms"])
	assert.True(t, topics["notifications.push"])

	// Статус обновлён один раз
	assert.Len(t, store.updatedIDs, 1)
}

func TestScheduler_Tick_DeliveryFieldsFromData(t *testing.T) {
	notifID := uuid.New()
	now := time.Now().UTC()

	store := &mockSchedulerStore{
		scheduled: []*domain.Notification{
			{
				ID:          notifID,
				UserID:      "user-3",
				Type:        "order",
				Priority:    domain.PriorityNormal,
				Status:      domain.StatusScheduled,
				ScheduledAt: ptrTime(now.Add(-1 * time.Minute)),
				Data: map[string]any{
					"_delivery": map[string]any{
						"to":        "user@example.com",
						"subject":   "Your order",
						"body_html": "<p>Hello</p>",
						"body_text": "Hello",
					},
				},
				CreatedAt: now.Add(-2 * time.Minute),
				UpdatedAt: now.Add(-2 * time.Minute),
			},
		},
		channels: map[uuid.UUID][]*domain.NotificationChannel{
			notifID: {
				{ID: uuid.New(), NotificationID: notifID, Channel: domain.ChannelEmail},
			},
		},
	}
	producer := &mockProducer{}

	sched := scheduler.New(store, producer, zap.NewNop())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	require.NoError(t, sched.Run(ctx))
	require.Len(t, producer.published, 1)

	// Проверяем что топик правильный
	assert.Equal(t, "notifications.email", producer.published[0].topic)
}

func ptrTime(t time.Time) *time.Time { return &t }
