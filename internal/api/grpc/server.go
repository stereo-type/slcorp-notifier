package grpc

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "notifier/internal/api/grpc/pb/notification/v1"
	"notifier/internal/core/notification"
	"notifier/internal/domain"
	"notifier/internal/storage/postgres"
)

// NotificationServer реализует gRPC-сервис уведомлений.
type NotificationServer struct {
	pb.UnimplementedNotificationServiceServer
	notifService *notification.Service
	bulkStore    postgres.BulkJobStore
	store        postgres.NotificationStore
}

// NewNotificationServer создаёт gRPC сервер.
func NewNotificationServer(
	notifService *notification.Service,
	store postgres.NotificationStore,
	bulkStore postgres.BulkJobStore,
) *NotificationServer {
	return &NotificationServer{
		notifService: notifService,
		store:        store,
		bulkStore:    bulkStore,
	}
}

// SendNotification обрабатывает gRPC запрос на отправку уведомления.
func (s *NotificationServer) SendNotification(ctx context.Context, req *pb.SendNotificationRequest) (*pb.SendNotificationResponse, error) {
	if req.UserId == "" {
		return nil, status.Error(codes.InvalidArgument, "user_id is required")
	}
	if req.Type == "" {
		return nil, status.Error(codes.InvalidArgument, "type is required")
	}

	priority := domain.Priority(req.Priority)
	if priority == "" {
		priority = domain.PriorityNormal
	}

	channels := make([]domain.Channel, len(req.Channels))
	for i, ch := range req.Channels {
		channels[i] = domain.Channel(ch)
	}

	svcReq := &notification.SendRequest{
		IdempotencyKey: req.IdempotencyKey,
		UserID:         req.UserId,
		Type:           req.Type,
		Priority:       priority,
		Channels:       channels,
		To:             req.To,
		Subject:        req.Subject,
		BodyHTML:       req.BodyHtml,
		BodyText:       req.BodyText,
	}

	resp, err := s.notifService.Send(ctx, svcReq)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "send notification: %v", err)
	}

	channelsStr := make([]string, len(resp.Channels))
	for i, ch := range resp.Channels {
		channelsStr[i] = string(ch)
	}

	return &pb.SendNotificationResponse{
		NotificationId: resp.NotificationID,
		Status:         string(resp.Status),
		Channels:       channelsStr,
	}, nil
}

// GetNotification возвращает статус уведомления по ID.
func (s *NotificationServer) GetNotification(ctx context.Context, req *pb.GetNotificationRequest) (*pb.GetNotificationResponse, error) {
	if req.NotificationId == "" {
		return nil, status.Error(codes.InvalidArgument, "notification_id is required")
	}

	id, err := uuid.Parse(req.NotificationId)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, fmt.Sprintf("invalid notification_id: %v", err))
	}

	notif, err := s.store.GetNotificationByID(ctx, id)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "get notification: %v", err)
	}
	if notif == nil {
		return nil, status.Error(codes.NotFound, "notification not found")
	}

	return &pb.GetNotificationResponse{
		NotificationId: notif.ID.String(),
		UserId:         notif.UserID,
		Type:           notif.Type,
		Status:         string(notif.Status),
		CreatedAt:      timestamppb.New(notif.CreatedAt),
	}, nil
}

// GetBulkStatus возвращает статус bulk задания.
func (s *NotificationServer) GetBulkStatus(ctx context.Context, req *pb.GetBulkStatusRequest) (*pb.GetBulkStatusResponse, error) {
	if req.BulkId == "" {
		return nil, status.Error(codes.InvalidArgument, "bulk_id is required")
	}

	id, err := uuid.Parse(req.BulkId)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, fmt.Sprintf("invalid bulk_id: %v", err))
	}

	job, err := s.bulkStore.GetBulkJob(ctx, id)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "get bulk job: %v", err)
	}

	return &pb.GetBulkStatusResponse{
		BulkId:  job.ID.String(),
		Status:  job.Status,
		Total:   int32(job.Total),
		Sent:    int32(job.Sent),
		Failed:  int32(job.Failed),
	}, nil
}
