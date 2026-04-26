package grpc_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	grpcserver "notifier/internal/api/grpc"
	pb "notifier/internal/api/grpc/pb/notification/v1"
	"notifier/internal/core/notification"
	"notifier/internal/domain"
	outboxpkg "notifier/internal/infra/outbox"
)

// --- mocks ---

type mockStore struct{}

func (m *mockStore) CreateNotification(_ context.Context, _ *domain.Notification) error { return nil }
func (m *mockStore) GetNotificationByID(_ context.Context, id uuid.UUID) (*domain.Notification, error) {
	return &domain.Notification{
		ID:        id,
		UserID:    "user-1",
		Type:      "test",
		Priority:  domain.PriorityNormal,
		Status:    domain.StatusQueued,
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
	return nil, nil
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

type mockBulkStore struct{}

func (m *mockBulkStore) CreateBulkJob(_ context.Context, job *domain.BulkJob) error { return nil }
func (m *mockBulkStore) GetBulkJob(_ context.Context, id uuid.UUID) (*domain.BulkJob, error) {
	return &domain.BulkJob{
		ID:     id,
		Status: "completed",
		Total:  10,
		Sent:   9,
		Failed: 1,
	}, nil
}
func (m *mockBulkStore) UpdateBulkJobStatus(_ context.Context, _ uuid.UUID, _ string, _, _ int, _ *time.Time) error {
	return nil
}

type noopDedup struct{}

func (n *noopDedup) Check(_ context.Context, _ string) (string, bool, error) { return "", false, nil }
func (n *noopDedup) Register(_ context.Context, _, _ string) error           { return nil }

type noopResolver struct{}

func (n *noopResolver) Resolve(_ context.Context, _, _ string) ([]domain.Channel, error) {
	return []domain.Channel{domain.ChannelEmail}, nil
}

// --- tests ---

func newTestServer() *grpcserver.NotificationServer {
	store := &mockStore{}
	dedup := &noopDedup{}
	resolver := &noopResolver{}
	svc := notification.New(store, dedup, resolver, zap.NewNop())
	return grpcserver.NewNotificationServer(svc, store, &mockBulkStore{})
}

func TestSendNotification_Success(t *testing.T) {
	srv := newTestServer()
	resp, err := srv.SendNotification(context.Background(), &pb.SendNotificationRequest{
		UserId:  "user-1",
		Type:    "order.shipped",
		To:      "user@example.com",
		Subject: "Your order shipped",
	})
	require.NoError(t, err)
	assert.NotEmpty(t, resp.NotificationId)
	assert.Equal(t, "queued", resp.Status)
}

func TestSendNotification_MissingUserID(t *testing.T) {
	srv := newTestServer()
	_, err := srv.SendNotification(context.Background(), &pb.SendNotificationRequest{
		Type: "order.shipped",
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "user_id")
}

func TestSendNotification_MissingType(t *testing.T) {
	srv := newTestServer()
	_, err := srv.SendNotification(context.Background(), &pb.SendNotificationRequest{
		UserId: "user-1",
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "type")
}

func TestGetNotification_Success(t *testing.T) {
	srv := newTestServer()
	id := uuid.New()
	resp, err := srv.GetNotification(context.Background(), &pb.GetNotificationRequest{
		NotificationId: id.String(),
	})
	require.NoError(t, err)
	assert.Equal(t, id.String(), resp.NotificationId)
	assert.Equal(t, "user-1", resp.UserId)
}

func TestGetNotification_InvalidUUID(t *testing.T) {
	srv := newTestServer()
	_, err := srv.GetNotification(context.Background(), &pb.GetNotificationRequest{
		NotificationId: "not-a-uuid",
	})
	require.Error(t, err)
}

func TestGetBulkStatus_Success(t *testing.T) {
	srv := newTestServer()
	id := uuid.New()
	resp, err := srv.GetBulkStatus(context.Background(), &pb.GetBulkStatusRequest{
		BulkId: id.String(),
	})
	require.NoError(t, err)
	assert.Equal(t, "completed", resp.Status)
	assert.Equal(t, int32(10), resp.Total)
	assert.Equal(t, int32(9), resp.Sent)
	assert.Equal(t, int32(1), resp.Failed)
}
