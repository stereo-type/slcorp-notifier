package bulk

import (
	"context"
	"encoding/json"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"notifier/internal/core/notification"
	"notifier/internal/domain"
	kafkamsg "notifier/internal/infra/kafka"
	"notifier/internal/storage/postgres"
)

// --- mocks ---

type mockConsumer struct {
	msg kafkamsg.ConsumedMessage
}

func (m *mockConsumer) Consume(ctx context.Context, handler kafkamsg.HandlerFunc) error {
	return handler(ctx, m.msg)
}

type mockNotifService struct {
	callCount atomic.Int32
}

func (m *mockNotifService) Send(_ context.Context, _ *notification.SendRequest) (*notification.SendResponse, error) {
	m.callCount.Add(1)
	return &notification.SendResponse{
		NotificationID: uuid.New().String(),
		Status:         domain.StatusQueued,
	}, nil
}

type nopBulkStore struct{}

func (n *nopBulkStore) CreateBulkJob(_ context.Context, _ *domain.BulkJob) error { return nil }
func (n *nopBulkStore) GetBulkJob(_ context.Context, _ uuid.UUID) (*domain.BulkJob, error) {
	return &domain.BulkJob{}, nil
}
func (n *nopBulkStore) UpdateBulkJobStatus(_ context.Context, _ uuid.UUID, _ string, _, _ int, _ *time.Time) error {
	return nil
}

// Compile-time interface check
var _ postgres.BulkJobStore = (*nopBulkStore)(nil)

// --- tests ---

func TestBulkWorker_FanOut10Recipients(t *testing.T) {
	// Build 10 recipients
	recipients := make([]kafkamsg.Recipient, 10)
	for i := range recipients {
		recipients[i] = kafkamsg.Recipient{
			UserID: uuid.New().String(),
			To:     "user@example.com",
		}
	}

	bulkMsg := kafkamsg.BulkMessage{
		BulkID:     uuid.New().String(),
		Type:       "test",
		Recipients: recipients,
	}
	value, err := json.Marshal(bulkMsg)
	if err != nil {
		t.Fatal(err)
	}

	consumer := &mockConsumer{
		msg: kafkamsg.ConsumedMessage{Value: value},
	}
	svc := &mockNotifService{}
	store := &nopBulkStore{}
	logger, _ := zap.NewDevelopment()

	worker := New(consumer, svc, store, logger)

	ctx := context.Background()
	if err := worker.Run(ctx); err != nil {
		t.Fatalf("Run returned error: %v", err)
	}

	if got := svc.callCount.Load(); got != 10 {
		t.Errorf("expected 10 Send calls, got %d", got)
	}
}
