package routing_test

import (
	"context"
	"testing"
	"time"

	"notification-service/internal/core/routing"
	"notification-service/internal/domain"
)

// --- mock store ---

type mockPrefsStore struct {
	prefs   []*domain.UserPreference
	optOuts []*domain.OptOut
}

func (m *mockPrefsStore) GetPreferencesByUserID(_ context.Context, _ string) ([]*domain.UserPreference, error) {
	return m.prefs, nil
}
func (m *mockPrefsStore) GetOptOutsByUserID(_ context.Context, _ string) ([]*domain.OptOut, error) {
	return m.optOuts, nil
}
func (m *mockPrefsStore) GetQuietHours(_ context.Context, _ string) (*domain.QuietHours, error) {
	return nil, nil
}

// --- mock cache (всегда miss) ---

type noopCache struct{}

func (c *noopCache) SetJSON(_ context.Context, _ string, _ any, _ time.Duration) error { return nil }
func (c *noopCache) GetJSON(_ context.Context, _ string, _ any) (bool, error)          { return false, nil }

// --- тесты ---

func TestResolver_NoPreferences_UsesDefaults(t *testing.T) {
	defaults := []domain.Channel{domain.ChannelEmail}
	r := routing.New(&mockPrefsStore{}, &noopCache{}, defaults)

	channels, err := r.Resolve(context.Background(), "usr-1", "order.shipped")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(channels) != 1 || channels[0] != domain.ChannelEmail {
		t.Errorf("want [email], got %v", channels)
	}
}

func TestResolver_GlobMatch_OrderStar(t *testing.T) {
	store := &mockPrefsStore{
		prefs: []*domain.UserPreference{
			{TypePattern: "order.*", Channels: []domain.Channel{domain.ChannelPush, domain.ChannelEmail}},
		},
	}
	r := routing.New(store, &noopCache{}, []domain.Channel{domain.ChannelEmail})

	channels, err := r.Resolve(context.Background(), "usr-1", "order.shipped")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(channels) != 2 {
		t.Fatalf("want 2 channels, got %d: %v", len(channels), channels)
	}
	if channels[0] != domain.ChannelPush {
		t.Errorf("want first channel = push, got %q", channels[0])
	}
}

func TestResolver_GlobNoMatch_UsesDefaults(t *testing.T) {
	store := &mockPrefsStore{
		prefs: []*domain.UserPreference{
			{TypePattern: "payment.*", Channels: []domain.Channel{domain.ChannelSMS}},
		},
	}
	defaults := []domain.Channel{domain.ChannelEmail}
	r := routing.New(store, &noopCache{}, defaults)

	channels, err := r.Resolve(context.Background(), "usr-1", "order.shipped")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(channels) != 1 || channels[0] != domain.ChannelEmail {
		t.Errorf("want default [email], got %v", channels)
	}
}

func TestResolver_OptOut_RemovesAllChannels(t *testing.T) {
	store := &mockPrefsStore{
		prefs: []*domain.UserPreference{
			{TypePattern: "promo.*", Channels: []domain.Channel{domain.ChannelEmail}},
		},
		optOuts: []*domain.OptOut{
			{TypePattern: "promo.*"},
		},
	}
	r := routing.New(store, &noopCache{}, []domain.Channel{domain.ChannelEmail})

	channels, err := r.Resolve(context.Background(), "usr-1", "promo.newsletter")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(channels) != 0 {
		t.Errorf("want no channels after opt-out, got %v", channels)
	}
}
