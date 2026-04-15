package scheduler

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"notifier/internal/domain"
	kafkamsg "notifier/internal/infra/kafka"
	"notifier/internal/storage/postgres"
)

// KafkaProducer публикует сообщения в Kafka.
type KafkaProducer interface {
	Publish(ctx context.Context, topic string, key, value []byte) error
}

// BulkSendRequest — запрос на создание bulk задания.
type BulkSendRequest struct {
	IdempotencyKey string
	Type           string
	TemplateID     *uuid.UUID
	Data           map[string]any
	Recipients     []kafkamsg.Recipient
}

// BulkService управляет bulk рассылками.
type BulkService struct {
	store    postgres.BulkJobStore
	producer KafkaProducer
	logger   *zap.Logger
}

// NewBulkService создаёт BulkService.
func NewBulkService(store postgres.BulkJobStore, producer KafkaProducer, logger *zap.Logger) *BulkService {
	return &BulkService{
		store:    store,
		producer: producer,
		logger:   logger,
	}
}

// CreateBulkJob создаёт запись в bulk_jobs и публикует BulkMessage в notifications.bulk.
func (s *BulkService) CreateBulkJob(ctx context.Context, req *BulkSendRequest) (*domain.BulkJob, error) {
	now := time.Now().UTC()
	job := &domain.BulkJob{
		ID:             uuid.New(),
		IdempotencyKey: req.IdempotencyKey,
		Type:           req.Type,
		TemplateID:     req.TemplateID,
		Data:           req.Data,
		Total:          len(req.Recipients),
		Sent:           0,
		Failed:         0,
		Status:         "pending",
		CreatedAt:      now,
	}

	if err := s.store.CreateBulkJob(ctx, job); err != nil {
		return nil, fmt.Errorf("create bulk job: %w", err)
	}

	msg := kafkamsg.BulkMessage{
		BulkID:     job.ID.String(),
		Type:       req.Type,
		Data:       req.Data,
		Recipients: req.Recipients,
	}
	if req.TemplateID != nil {
		msg.TemplateID = req.TemplateID.String()
	}

	value, err := json.Marshal(msg)
	if err != nil {
		return nil, fmt.Errorf("marshal bulk message: %w", err)
	}

	if err := s.producer.Publish(ctx, kafkamsg.TopicBulk, []byte(job.ID.String()), value); err != nil {
		return nil, fmt.Errorf("publish bulk message: %w", err)
	}

	s.logger.Info("bulk job created",
		zap.String("bulk_id", job.ID.String()),
		zap.Int("total", job.Total),
		zap.String("type", req.Type),
	)

	return job, nil
}
