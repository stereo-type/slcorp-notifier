package outbox

import (
	"context"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

// KafkaPublisher публикует сообщения в Kafka.
type KafkaPublisher interface {
	Publish(ctx context.Context, topic string, key, value []byte) error
}

// Relay читает необработанные события из outbox и публикует их в Kafka.
type Relay struct {
	store     Store
	publisher KafkaPublisher
	logger    *zap.Logger
	interval  time.Duration
}

// NewRelay создаёт Relay с интервалом 1 секунда.
func NewRelay(store Store, publisher KafkaPublisher, logger *zap.Logger) *Relay {
	return &Relay{
		store:     store,
		publisher: publisher,
		logger:    logger,
		interval:  time.Second,
	}
}

// Run запускает relay. Блокирует до отмены ctx.
func (r *Relay) Run(ctx context.Context) error {
	ticker := time.NewTicker(r.interval)
	defer ticker.Stop()
	r.logger.Info("outbox relay started")
	r.flush(ctx) // первый flush сразу
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			r.flush(ctx)
		}
	}
}

func (r *Relay) flush(ctx context.Context) {
	events, err := r.store.ListUnprocessed(ctx, 100)
	if err != nil {
		r.logger.Error("outbox list unprocessed", zap.Error(err))
		return
	}
	if len(events) == 0 {
		return
	}
	var processed []uuid.UUID
	for _, e := range events {
		if err := r.publisher.Publish(ctx, e.Topic, []byte(e.Key), e.Payload); err != nil {
			r.logger.Error("outbox publish",
				zap.String("topic", e.Topic),
				zap.String("id", e.ID.String()),
				zap.Error(err),
			)
			continue
		}
		processed = append(processed, e.ID)
	}
	if len(processed) > 0 {
		if err := r.store.MarkProcessed(ctx, processed); err != nil {
			r.logger.Error("outbox mark processed", zap.Error(err))
		}
		r.logger.Info("outbox flushed", zap.Int("count", len(processed)))
	}
}
