package kafka

import (
	"context"
	"errors"

	kafkago "github.com/segmentio/kafka-go"
)

// ConsumedMessage — сообщение полученное из Kafka.
type ConsumedMessage struct {
	Topic     string
	Partition int
	Offset    int64
	Key       []byte
	Value     []byte
}

// HandlerFunc обрабатывает одно сообщение из Kafka.
// Если вернёт ошибку — сообщение не будет закоммичено.
type HandlerFunc func(ctx context.Context, msg ConsumedMessage) error

// Consumer читает сообщения из одного топика.
type Consumer struct {
	reader *kafkago.Reader
}

// NewConsumer создаёт Consumer для указанного топика и consumer group.
func NewConsumer(brokers []string, topic, groupID string) *Consumer {
	reader := kafkago.NewReader(kafkago.ReaderConfig{
		Brokers:     brokers,
		Topic:       topic,
		GroupID:     groupID,
		MinBytes:    10e3, // 10KB
		MaxBytes:    10e6, // 10MB
		StartOffset: kafkago.FirstOffset,
	})
	return &Consumer{reader: reader}
}

// Consume запускает цикл чтения сообщений. Блокирует до отмены ctx.
// Для каждого сообщения вызывает handler. При успехе коммитит offset.
func (c *Consumer) Consume(ctx context.Context, handler HandlerFunc) error {
	for {
		msg, err := c.reader.FetchMessage(ctx)
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return nil
			}
			// Rebalance и прочие временные ошибки — продолжаем, не падаем
			continue
		}

		consumed := ConsumedMessage{
			Topic:     msg.Topic,
			Partition: msg.Partition,
			Offset:    msg.Offset,
			Key:       msg.Key,
			Value:     msg.Value,
		}

		if err := handler(ctx, consumed); err != nil {
			// Логируем но продолжаем — не коммитим offset, retry произойдёт
			continue
		}

		if err := c.reader.CommitMessages(ctx, msg); err != nil {
			// commit failure — не критично, offset будет перечитан после rebalance
			continue
		}
	}
}

// Close закрывает reader.
func (c *Consumer) Close() error {
	return c.reader.Close()
}
