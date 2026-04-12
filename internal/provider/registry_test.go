package provider_test

import (
	"context"
	"testing"

	"notification-service/internal/domain"
	"notification-service/internal/provider"
)

// mockProvider — тестовая заглушка провайдера.
type mockProvider struct {
	name    string
	channel domain.Channel
}

func (m *mockProvider) Name() string                                              { return m.name }
func (m *mockProvider) Channel() domain.Channel                                   { return m.channel }
func (m *mockProvider) Send(_ context.Context, _ *domain.Message) (string, error) { return "ext-id", nil }
func (m *mockProvider) HealthCheck(_ context.Context) error                       { return nil }

func TestRegistry_Register_And_Get_Order(t *testing.T) {
	reg := provider.NewRegistry()

	p1 := &mockProvider{name: "sendgrid", channel: domain.ChannelEmail}
	p2 := &mockProvider{name: "ses", channel: domain.ChannelEmail}
	p3 := &mockProvider{name: "postmark", channel: domain.ChannelEmail}

	// Регистрируем в случайном порядке приоритетов
	reg.Register(p3, 3)
	reg.Register(p1, 1)
	reg.Register(p2, 2)

	providers := reg.Get(domain.ChannelEmail)
	if len(providers) != 3 {
		t.Fatalf("want 3 providers, got %d", len(providers))
	}
	if providers[0].Name() != "sendgrid" {
		t.Errorf("want first provider = sendgrid, got %s", providers[0].Name())
	}
	if providers[1].Name() != "ses" {
		t.Errorf("want second provider = ses, got %s", providers[1].Name())
	}
	if providers[2].Name() != "postmark" {
		t.Errorf("want third provider = postmark, got %s", providers[2].Name())
	}
}

func TestRegistry_Get_EmptyChannel(t *testing.T) {
	reg := provider.NewRegistry()
	providers := reg.Get(domain.ChannelSMS)
	if len(providers) != 0 {
		t.Errorf("want empty slice, got %d providers", len(providers))
	}
}

func TestRegistry_DifferentChannels(t *testing.T) {
	reg := provider.NewRegistry()

	emailP := &mockProvider{name: "sendgrid", channel: domain.ChannelEmail}
	smsP := &mockProvider{name: "twilio", channel: domain.ChannelSMS}

	reg.Register(emailP, 1)
	reg.Register(smsP, 1)

	if len(reg.Get(domain.ChannelEmail)) != 1 {
		t.Error("want 1 email provider")
	}
	if len(reg.Get(domain.ChannelSMS)) != 1 {
		t.Error("want 1 sms provider")
	}
	if reg.Get(domain.ChannelEmail)[0].Name() != "sendgrid" {
		t.Error("wrong email provider")
	}
}
