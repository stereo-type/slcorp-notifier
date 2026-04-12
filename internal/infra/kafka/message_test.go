package kafka_test

import (
	"encoding/json"
	"testing"
	"time"

	"notification-service/internal/infra/kafka"
)

func TestMessageSerialization(t *testing.T) {
	msg := kafka.Message{
		NotificationID: "ntf-001",
		UserID:         "usr-123",
		Channel:        "email",
		Priority:       "high",
		To:             "user@example.com",
		Subject:        "Test subject",
		BodyText:       "Hello world",
		Metadata: kafka.Metadata{
			Type:        "order.shipped",
			TemplateID:  "tpl-1",
			Attempt:     1,
			MaxAttempts: 3,
		},
		CreatedAt: time.Now().UTC().Truncate(time.Second),
	}

	data, err := json.Marshal(msg)
	if err != nil {
		t.Fatalf("marshal error: %v", err)
	}

	var got kafka.Message
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}

	if got.NotificationID != msg.NotificationID {
		t.Errorf("NotificationID: want %q, got %q", msg.NotificationID, got.NotificationID)
	}
	if got.Channel != msg.Channel {
		t.Errorf("Channel: want %q, got %q", msg.Channel, got.Channel)
	}
	if got.Metadata.MaxAttempts != msg.Metadata.MaxAttempts {
		t.Errorf("Metadata.MaxAttempts: want %d, got %d", msg.Metadata.MaxAttempts, got.Metadata.MaxAttempts)
	}
}

func TestTopicConstants(t *testing.T) {
	topics := []string{
		kafka.TopicEmail,
		kafka.TopicSMS,
		kafka.TopicPush,
		kafka.TopicInApp,
		kafka.TopicBulk,
		kafka.TopicDLQ,
	}
	for _, topic := range topics {
		if topic == "" {
			t.Error("empty topic constant found")
		}
	}
}
