package routing_test

import (
	"context"
	"testing"
	"time"

	"notifier/internal/core/routing"
	"notifier/internal/domain"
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

// --- QuietHoursActive tests ---

func TestQuietHoursActive_Disabled(t *testing.T) {
	qh := &domain.QuietHours{Enabled: false, StartTime: "22:00", EndTime: "08:00"}
	active, _ := routing.QuietHoursActive(qh, time.Date(2024, 1, 1, 23, 0, 0, 0, time.UTC))
	if active {
		t.Error("expected quiet hours inactive when disabled")
	}
}

func TestQuietHoursActive_Nil(t *testing.T) {
	active, _ := routing.QuietHoursActive(nil, time.Now())
	if active {
		t.Error("expected quiet hours inactive for nil")
	}
}

func TestQuietHoursActive_SameDayPeriod_Inside(t *testing.T) {
	qh := &domain.QuietHours{
		Enabled:   true,
		Timezone:  "UTC",
		StartTime: "10:00",
		EndTime:   "12:00",
	}
	now := time.Date(2024, 1, 1, 11, 0, 0, 0, time.UTC)
	active, end := routing.QuietHoursActive(qh, now)
	if !active {
		t.Error("expected quiet hours active at 11:00 (10:00-12:00)")
	}
	expectedEnd := time.Date(2024, 1, 1, 12, 0, 0, 0, time.UTC)
	if !end.Equal(expectedEnd) {
		t.Errorf("expected end=%v, got %v", expectedEnd, end)
	}
}

func TestQuietHoursActive_SameDayPeriod_Outside(t *testing.T) {
	qh := &domain.QuietHours{
		Enabled:   true,
		Timezone:  "UTC",
		StartTime: "10:00",
		EndTime:   "12:00",
	}
	now := time.Date(2024, 1, 1, 13, 0, 0, 0, time.UTC)
	active, _ := routing.QuietHoursActive(qh, now)
	if active {
		t.Error("expected quiet hours inactive at 13:00")
	}
}

func TestQuietHoursActive_OvernightPeriod_Inside_Evening(t *testing.T) {
	qh := &domain.QuietHours{
		Enabled:   true,
		Timezone:  "UTC",
		StartTime: "22:00",
		EndTime:   "08:00",
	}
	now := time.Date(2024, 1, 1, 23, 30, 0, 0, time.UTC)
	active, _ := routing.QuietHoursActive(qh, now)
	if !active {
		t.Error("expected quiet hours active at 23:30 (22:00-08:00)")
	}
}

func TestQuietHoursActive_OvernightPeriod_Inside_Morning(t *testing.T) {
	qh := &domain.QuietHours{
		Enabled:   true,
		Timezone:  "UTC",
		StartTime: "22:00",
		EndTime:   "08:00",
	}
	now := time.Date(2024, 1, 2, 6, 0, 0, 0, time.UTC)
	active, end := routing.QuietHoursActive(qh, now)
	if !active {
		t.Error("expected quiet hours active at 06:00 (22:00-08:00)")
	}
	expectedEnd := time.Date(2024, 1, 2, 8, 0, 0, 0, time.UTC)
	if !end.Equal(expectedEnd) {
		t.Errorf("expected end=%v, got %v", expectedEnd, end)
	}
}

func TestQuietHoursActive_OvernightPeriod_Outside(t *testing.T) {
	qh := &domain.QuietHours{
		Enabled:   true,
		Timezone:  "UTC",
		StartTime: "22:00",
		EndTime:   "08:00",
	}
	now := time.Date(2024, 1, 1, 15, 0, 0, 0, time.UTC)
	active, _ := routing.QuietHoursActive(qh, now)
	if active {
		t.Error("expected quiet hours inactive at 15:00")
	}
}

// mockPrefsStoreWithQH — mock с поддержкой quiet hours.
type mockPrefsStoreWithQH struct {
	mockPrefsStore
	qh *domain.QuietHours
}

func (m *mockPrefsStoreWithQH) GetQuietHours(_ context.Context, _ string) (*domain.QuietHours, error) {
	return m.qh, nil
}

func TestResolver_QuietHours_ReturnsEnd(t *testing.T) {
	store := &mockPrefsStoreWithQH{
		qh: &domain.QuietHours{
			UserID:    "usr-1",
			Enabled:   true,
			Timezone:  "UTC",
			StartTime: "00:00",
			EndTime:   "23:59",
		},
	}
	r := routing.New(store, &noopCache{}, []domain.Channel{domain.ChannelEmail})

	result, err := r.ResolveWithQuietHours(context.Background(), "usr-1", "order.created")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.QuietHoursEnd == nil {
		t.Error("expected QuietHoursEnd to be set")
	}
}
