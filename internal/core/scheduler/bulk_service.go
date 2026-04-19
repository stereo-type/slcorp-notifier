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
)

// KafkaProducer публикует сообщения в Kafka.
type KafkaProducer interface {
	Publish(ctx context.Context, topic string, key, value []byte) error
}

// BulkStore — интерфейс хранилища для bulk заданий.
type BulkStore interface {
	CreateBulkJob(ctx context.Context, job *domain.BulkJob) error
}

// Recipient — получатель в bulk рассылке.
type Recipient struct {
	UserID string
	To     string
	Data   map[string]any
}

// BulkSendRequest — запрос на создание bulk задания.
type BulkSendRequest struct {
	IdempotencyKey string
	Type           string
	TemplateID     *uuid.UUID
	Data           map[string]any
	Recipients     []Recipient
}

// BulkService управляет bulk рассылками.
type BulkService struct {
	store    BulkStore
	producer KafkaProducer
	logger   *zap.Logger
}

// NewBulkService создаёт BulkService.
func NewBulkService(store BulkStore, producer KafkaProducer, logger *zap.Logger) *BulkService {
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
		Status:         "pending",
		CreatedAt:      now,
	}

	if err := s.store.CreateBulkJob(ctx, job); err != nil {
		return nil, fmt.Errorf("create bulk job: %w", err)
	}

	kafkaRecipients := make([]kafkamsg.Recipient, len(req.Recipients))
	for i, r := range req.Recipients {
		kafkaRecipients[i] = kafkamsg.Recipient{
			UserID: r.UserID,
			To:     r.To,
			Data:   r.Data,
		}
	}

	msg := kafkamsg.BulkMessage{
		BulkID:     job.ID.String(),
		Type:       req.Type,
		Data:       req.Data,
		Recipients: kafkaRecipients,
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
