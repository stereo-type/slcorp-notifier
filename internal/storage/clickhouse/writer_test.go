package clickhouse_test

import (
	"testing"
	"time"

	"notifier/internal/storage/clickhouse"
)

func TestNotificationEvent_Fields(t *testing.T) {
	e := clickhouse.NotificationEvent{
		EventTime:      time.Now(),
		NotificationID: "test-id",
		UserID:         "user-1",
		Type:           "order.shipped",
		Channel:        "email",
		Provider:       "sendgrid",
		Status:         "delivered",
		LatencyMs:      42,
	}
	if e.NotificationID != "test-id" {
		t.Errorf("unexpected notification_id: %s", e.NotificationID)
	}
	if e.LatencyMs != 42 {
		t.Errorf("unexpected latency_ms: %d", e.LatencyMs)
	}
}

func TestNewWriter_NotNil(t *testing.T) {
	w := clickhouse.NewWriter(nil)
	if w == nil {
		t.Fatal("NewWriter returned nil")
	}
}
