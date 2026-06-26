package kafka

import (
	"context"
	"fmt"
	"time"

	kafkago "github.com/segmentio/kafka-go"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"

	"remarka/internal/infra/profiler"
)

const producerTracerName = "remarka/kafka/producer"

// Producer публикует сообщения в Kafka.
type Producer struct {
	brokers []string
	writer  *kafkago.Writer
}

// NewProducer создаёт Producer. brokers — список адресов брокеров.
func NewProducer(brokers []string) *Producer {
	brokerList := append([]string(nil), brokers...)
	writer := &kafkago.Writer{
		Addr:                   kafkago.TCP(brokerList...),
		Balancer:               &kafkago.Hash{},
		AllowAutoTopicCreation: true,
	}
	return &Producer{brokers: brokerList, writer: writer}
}

// Publish отправляет сообщение в указанный топик.
// key используется для партиционирования.
func (p *Producer) Publish(ctx context.Context, topic string, key, value []byte) error {
	started := time.Now()
	ctx, span := otel.Tracer(producerTracerName).Start(ctx, "kafka.Publish",
		trace.WithSpanKind(trace.SpanKindProducer),
		trace.WithAttributes(
			attribute.String("messaging.system", "kafka"),
			attribute.String("messaging.destination", topic),
		),
	)
	defer span.End()

	headers := make([]kafkago.Header, 0)
	carrier := kafkaHeaderCarrier{headers: &headers}
	otel.GetTextMapPropagator().Inject(ctx, carrier)

	msg := kafkago.Message{
		Topic:   topic,
		Key:     key,
		Value:   value,
		Headers: headers,
	}

	valuePreview := profiler.NewBodyPreview("application/json", value, 2048)
	if err := p.writer.WriteMessages(ctx, msg); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "kafka publish failed")
		wrapped := fmt.Errorf("kafka publish to %s: %w", topic, err)
		profiler.RecordKafka(ctx, profiler.KafkaEvent{
			Topic:      topic,
			Key:        string(key),
			Value:      valuePreview,
			Size:       len(value),
			DurationMs: float64(time.Since(started).Microseconds()) / 1000,
			StartedAt:  started.Format(time.RFC3339Nano),
			Error:      wrapped.Error(),
		})
		return wrapped
	}
	profiler.RecordKafka(ctx, profiler.KafkaEvent{
		Topic:      topic,
		Key:        string(key),
		Value:      valuePreview,
		Size:       len(value),
		DurationMs: float64(time.Since(started).Microseconds()) / 1000,
		StartedAt:  started.Format(time.RFC3339Nano),
	})
	return nil
}

// Ping проверяет TCP-доступность хотя бы одного Kafka broker.
func (p *Producer) Ping(ctx context.Context) error {
	if len(p.brokers) == 0 {
		return fmt.Errorf("kafka brokers are not configured")
	}

	var lastErr error
	for _, broker := range p.brokers {
		conn, err := kafkago.DialContext(ctx, "tcp", broker)
		if err != nil {
			lastErr = err
			continue
		}
		return conn.Close()
	}
	return fmt.Errorf("kafka brokers unavailable: %w", lastErr)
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

// Close закрывает writer.
func (p *Producer) Close() error {
	return p.writer.Close()
}
