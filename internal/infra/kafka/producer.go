package kafka

import (
	"context"
	"fmt"

	kafkago "github.com/segmentio/kafka-go"
)

// Producer публикует сообщения в Kafka.
type Producer struct {
	writer *kafkago.Writer
}

// NewProducer создаёт Producer. brokers — список адресов брокеров.
func NewProducer(brokers []string) *Producer {
	writer := &kafkago.Writer{
		Addr:                   kafkago.TCP(brokers...),
		Balancer:               &kafkago.Hash{}, // партиционирование по ключу
		AllowAutoTopicCreation: true,
	}
	return &Producer{writer: writer}
}

// Publish отправляет сообщение в указанный топик.
// key используется для партиционирования (обычно user_id).
func (p *Producer) Publish(ctx context.Context, topic string, key, value []byte) error {
	err := p.writer.WriteMessages(ctx, kafkago.Message{
		Topic: topic,
		Key:   key,
		Value: value,
	})
	if err != nil {
		return fmt.Errorf("kafka publish to %s: %w", topic, err)
	}
	return nil
}

// Close закрывает writer.
func (p *Producer) Close() error {
	return p.writer.Close()
}
