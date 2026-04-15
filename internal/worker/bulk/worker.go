package bulk

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"notifier/internal/core/notification"
	kafkamsg "notifier/internal/infra/kafka"
	"notifier/internal/storage/postgres"
)

const (
	batchSize    = 500
	batchPause   = 100 * time.Millisecond
	errorThresh  = 0.10 // 10%
)

// KafkaConsumer читает сообщения из Kafka.
type KafkaConsumer interface {
	Consume(ctx context.Context, handler kafkamsg.HandlerFunc) error
}

// NotificationService отправляет уведомления.
type NotificationService interface {
	Send(ctx context.Context, req *notification.SendRequest) (*notification.SendResponse, error)
}

// BulkWorker читает из notifications.bulk и fan-out'ит уведомления.
type BulkWorker struct {
	consumer    KafkaConsumer
	notifSvc    NotificationService
	bulkStore   postgres.BulkJobStore
	logger      *zap.Logger
}

// New создаёт BulkWorker.
func New(
	consumer KafkaConsumer,
	notifSvc NotificationService,
	bulkStore postgres.BulkJobStore,
	logger *zap.Logger,
) *BulkWorker {
	return &BulkWorker{
		consumer:  consumer,
		notifSvc:  notifSvc,
		bulkStore: bulkStore,
		logger:    logger,
	}
}

// Run запускает цикл обработки bulk сообщений.
func (w *BulkWorker) Run(ctx context.Context) error {
	w.logger.Info("bulk worker started")
	return w.consumer.Consume(ctx, w.handle)
}

func (w *BulkWorker) handle(ctx context.Context, msg kafkamsg.ConsumedMessage) error {
	var bulk kafkamsg.BulkMessage
	if err := json.Unmarshal(msg.Value, &bulk); err != nil {
		w.logger.Error("unmarshal bulk message", zap.Error(err))
		return nil // не блокируем очередь на битом сообщении
	}

	bulkID, err := uuid.Parse(bulk.BulkID)
	if err != nil {
		w.logger.Error("parse bulk_id", zap.Error(err))
		return nil
	}

	now := time.Now().UTC()
	// Обновить статус на running
	if err := w.bulkStore.UpdateBulkJobStatus(ctx, bulkID, "running", 0, 0, nil); err != nil {
		w.logger.Warn("update bulk job status to running", zap.Error(err))
	}

	total := len(bulk.Recipients)
	var totalSent, totalFailed int

	// Обработка пачками по batchSize
	for i := 0; i < total; i += batchSize {
		end := i + batchSize
		if end > total {
			end = total
		}
		batch := bulk.Recipients[i:end]

		sent, failed := w.processBatch(ctx, &bulk, batch)
		totalSent += sent
		totalFailed += failed

		// Пауза между пачками (если ещё есть следующие)
		if end < total {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(batchPause):
			}
		}
	}

	// Определить финальный статус
	finalStatus := "completed"
	if total > 0 && float64(totalFailed)/float64(total) > errorThresh {
		finalStatus = "failed"
	}

	completedAt := time.Now().UTC()
	if err := w.bulkStore.UpdateBulkJobStatus(ctx, bulkID, finalStatus, totalSent, totalFailed, &completedAt); err != nil {
		w.logger.Error("update bulk job final status", zap.Error(err))
	}

	w.logger.Info("bulk job processed",
		zap.String("bulk_id", bulk.BulkID),
		zap.String("status", finalStatus),
		zap.Int("total", total),
		zap.Int("sent", totalSent),
		zap.Int("failed", totalFailed),
		zap.Duration("elapsed", time.Since(now)),
	)

	return nil
}

func (w *BulkWorker) processBatch(ctx context.Context, bulk *kafkamsg.BulkMessage, recipients []kafkamsg.Recipient) (sent, failed int) {
	for _, r := range recipients {
		// Слить данные: базовые + per-recipient overrides
		data := mergeMaps(bulk.Data, r.Data)

		req := &notification.SendRequest{
			UserID: r.UserID,
			Type:   bulk.Type,
			To:     r.To,
			Data:   data,
		}
		if bulk.TemplateID != "" {
			tid, err := uuid.Parse(bulk.TemplateID)
			if err == nil {
				req.TemplateID = &tid
			}
		}

		if _, err := w.notifSvc.Send(ctx, req); err != nil {
			w.logger.Warn("bulk send failed for recipient",
				zap.String("bulk_id", bulk.BulkID),
				zap.String("user_id", r.UserID),
				zap.Error(err),
			)
			failed++
		} else {
			sent++
		}
	}
	return sent, failed
}

func mergeMaps(base, override map[string]any) map[string]any {
	result := make(map[string]any, len(base)+len(override))
	for k, v := range base {
		result[k] = v
	}
	for k, v := range override {
		result[k] = v
	}
	return result
}
