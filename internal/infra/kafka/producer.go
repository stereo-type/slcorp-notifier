package kafka

import (
	"context"
	"fmt"

	kafkago "github.com/segmentio/kafka-go"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

const producerTracerName = "notifier/kafka/producer"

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
// Инжектирует trace context в заголовки Kafka-сообщения.
func (p *Producer) Publish(ctx context.Context, topic string, key, value []byte) error {
	ctx, span := otel.Tracer(producerTracerName).Start(ctx, "kafka.Publish",
		trace.WithSpanKind(trace.SpanKindProducer),
		trace.WithAttributes(
			attribute.String("messaging.system", "kafka"),
			attribute.String("messaging.destination", topic),
		),
	)
	defer span.End()

	// Инжектировать trace context в заголовки Kafka-сообщения
	headers := make([]kafkago.Header, 0)
	carrier := kafkaHeaderCarrier{headers: &headers}
	otel.GetTextMapPropagator().Inject(ctx, carrier)

	msg := kafkago.Message{
		Topic:   topic,
		Key:     key,
		Value:   value,
		Headers: headers,
	}

	err := p.writer.WriteMessages(ctx, msg)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "kafka publish failed")
		return fmt.Errorf("kafka publish to %s: %w", topic, err)
	}
	return nil
}

// kafkaHeaderCarrier реализует propagation.TextMapCarrier для Kafka-заголовков.
type kafkaHeaderCarrier struct {
	headers *[]kafkago.Header
}

func (c kafkaHeaderCarrier) Get(key string) string {
	for _, h := range *c.headers {
		if h.Key == key {
			return string(h.Value)
		}
	}
	return ""
}

func (c kafkaHeaderCarrier) Set(key, value string) {
	*c.headers = append(*c.headers, kafkago.Header{Key: key, Value: []byte(value)})
}

func (c kafkaHeaderCarrier) Keys() []string {
	keys := make([]string, len(*c.headers))
	for i, h := range *c.headers {
		keys[i] = h.Key
	}
	return keys
}

// ExtractFromKafkaHeaders извлекает trace context из Kafka-заголовков.
func ExtractFromKafkaHeaders(ctx context.Context, headers []kafkago.Header) context.Context {
	return otel.GetTextMapPropagator().Extract(ctx, propagation.MapCarrier(headersToMap(headers)))
}

func headersToMap(headers []kafkago.Header) map[string]string {
	m := make(map[string]string, len(headers))
	for _, h := range headers {
		m[h.Key] = string(h.Value)
	}
	return m
}

// Ping проверяет доступность хотя бы одного брокера Kafka.
// Реализует интерфейс handler.Checker.
func (p *Producer) Ping(ctx context.Context) error {
	// Используем transport чтобы не создавать лишних соединений
	addr := p.writer.Addr
	if addr == nil {
		return fmt.Errorf("kafka: no brokers configured")
	}
	conn, err := kafkago.DialContext(ctx, "tcp", addr.String())
	if err != nil {
		return fmt.Errorf("kafka ping: %w", err)
	}
	return conn.Close()
}

// Close закрывает writer.
func (p *Producer) Close() error {
	return p.writer.Close()
}
