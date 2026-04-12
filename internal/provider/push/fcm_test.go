package push_test

import (
	"testing"

	"notification-service/internal/domain"
	"notification-service/internal/provider/push"
)

func TestFCMProvider_Name_And_Channel(t *testing.T) {
	// NewFCMProviderWithClient(nil) — просто проверяем метаданные без реального клиента
	p := push.NewFCMProviderWithClient(nil)

	if p.Name() != "fcm" {
		t.Errorf("Name() = %q, want %q", p.Name(), "fcm")
	}
	if p.Channel() != domain.ChannelPush {
		t.Errorf("Channel() = %q, want %q", p.Channel(), domain.ChannelPush)
	}
}
