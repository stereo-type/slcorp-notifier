package clickhouse

import (
	"context"
	"fmt"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
)

// NotificationEvent — событие доставки уведомления для аналитики.
type NotificationEvent struct {
	EventTime      time.Time
	NotificationID string
	UserID         string
	Type           string
	Channel        string
	Provider       string
	Status         string
	LatencyMs      uint32
}

// Writer выполняет батч-запись событий в ClickHouse.
type Writer struct {
	conn driver.Conn
}

// NewWriter создаёт Writer.
func NewWriter(conn driver.Conn) *Writer {
	return &Writer{conn: conn}
}

// WriteEvent записывает одно событие в таблицу notification_events.
func (w *Writer) WriteEvent(ctx context.Context, event NotificationEvent) error {
	if err := w.conn.AsyncInsert(ctx, `
		INSERT INTO notification_events
			(event_time, notification_id, user_id, type, channel, provider, status, latency_ms)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		false, // wait_for_async_insert=false: асинхронная запись
		event.EventTime,
		event.NotificationID,
		event.UserID,
		event.Type,
		event.Channel,
		event.Provider,
		event.Status,
		event.LatencyMs,
	); err != nil {
		return fmt.Errorf("clickhouse write event: %w", err)
	}
	return nil
}

// WriteBatch записывает пачку событий одним INSERT.
func (w *Writer) WriteBatch(ctx context.Context, events []NotificationEvent) error {
	if len(events) == 0 {
		return nil
	}

	batch, err := w.conn.PrepareBatch(ctx, `
		INSERT INTO notification_events
			(event_time, notification_id, user_id, type, channel, provider, status, latency_ms)`)
	if err != nil {
		return fmt.Errorf("prepare batch: %w", err)
	}

	for _, e := range events {
		if err := batch.Append(
			e.EventTime,
			e.NotificationID,
			e.UserID,
			e.Type,
			e.Channel,
			e.Provider,
			e.Status,
			e.LatencyMs,
		); err != nil {
			return fmt.Errorf("append event: %w", err)
		}
	}

	if err := batch.Send(); err != nil {
		return fmt.Errorf("send batch: %w", err)
	}

	return nil
}
