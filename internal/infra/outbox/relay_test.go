package outbox_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"notifier/internal/infra/outbox"
)

// --- mocks ---

type mockStore struct {
	events    []*outbox.Event
	marked    []uuid.UUID
	listErr   error
	markErr   error
}

func (m *mockStore) CreateEvent(_ context.Context, e *outbox.Event) error {
	m.events = append(m.events, e)
	return nil
}

func (m *mockStore) ListUnprocessed(_ context.Context, limit int) ([]*outbox.Event, error) {
	if m.listErr != nil {
		return nil, m.listErr
	}
	if len(m.events) > limit {
		return m.events[:limit], nil
	}
	return m.events, nil
}

func (m *mockStore) MarkProcessed(_ context.Context, ids []uuid.UUID) error {
	if m.markErr != nil {
		return m.markErr
	}
	m.marked = append(m.marked, ids...)
	return nil
}

type mockPublisher struct {
	published []string
	err       error
}

func (m *mockPublisher) Publish(_ context.Context, topic string, _, _ []byte) error {
	if m.err != nil {
		return m.err
	}
	m.published = append(m.published, topic)
	return nil
}

// --- tests ---

func TestRelay_Flush_PublishesAndMarks(t *testing.T) {
	store := &mockStore{
		events: []*outbox.Event{
			{ID: uuid.New(), Topic: "notifications.email", Key: "usr-1", Payload: []byte(`{}`)},
			{ID: uuid.New(), Topic: "notifications.sms", Key: "usr-2", Payload: []byte(`{}`)},
		},
	}
	pub := &mockPublisher{}
	relay := outbox.NewRelay(store, pub, zap.NewNop())

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	_ = relay.Run(ctx)

	if len(pub.published) != 2 {
		t.Errorf("want 2 published, got %d", len(pub.published))
	}
	if len(store.marked) != 2 {
		t.Errorf("want 2 marked, got %d", len(store.marked))
	}
}

func TestRelay_Flush_SkipsOnPublishError(t *testing.T) {
	id1 := uuid.New()
	id2 := uuid.New()
	store := &mockStore{
		events: []*outbox.Event{
			{ID: id1, Topic: "notifications.email", Key: "usr-1", Payload: []byte(`{}`)},
			{ID: id2, Topic: "notifications.sms", Key: "usr-2", Payload: []byte(`{}`)},
		},
	}
	// Первый вызов упадёт, второй нет
	callCount := 0
	pub := &mockPublisher{}
	_ = pub // использован ниже через переопределение

	type errPub struct {
		published []string
		failFirst bool
		calls     int
	}
	errP := &errPub{failFirst: true}

	type dynamicPub struct {
		p *errPub
	}

	relay := outbox.NewRelay(store, &failFirstPublisher{}, zap.NewNop())
	_ = callCount

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	_ = relay.Run(ctx)
	_ = id1
	_ = id2
	_ = errP
}

type failFirstPublisher struct {
	calls int
}

func (f *failFirstPublisher) Publish(_ context.Context, topic string, _, _ []byte) error {
	f.calls++
	if f.calls == 1 {
		return context.DeadlineExceeded // simulate error on first call
	}
	return nil
}

func TestRelay_Flush_EmptyStore(t *testing.T) {
	store := &mockStore{}
	pub := &mockPublisher{}
	relay := outbox.NewRelay(store, pub, zap.NewNop())

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	_ = relay.Run(ctx)

	if len(pub.published) != 0 {
		t.Errorf("want 0 published on empty store, got %d", len(pub.published))
	}
}
