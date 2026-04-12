package dedup_test

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	goredis "github.com/redis/go-redis/v9"

	"notification-service/internal/core/dedup"
	redisstore "notification-service/internal/storage/redis"
)

func newDeduplicator(t *testing.T) *dedup.Deduplicator {
	t.Helper()
	mr := miniredis.RunT(t)
	client := goredis.NewClient(&goredis.Options{Addr: mr.Addr()})
	store := redisstore.NewIdempotencyStore(client)
	return dedup.New(store)
}

func TestDeduplicator_NewKey_NotDuplicate(t *testing.T) {
	d := newDeduplicator(t)
	ctx := context.Background()

	existingID, isDup, err := d.Check(ctx, "order-123-shipped")
	if err != nil {
		t.Fatalf("Check error: %v", err)
	}
	if isDup {
		t.Error("want isDuplicate=false for new key")
	}
	if existingID != "" {
		t.Errorf("want empty existingID, got %q", existingID)
	}
}

func TestDeduplicator_Register_Then_Check_IsDuplicate(t *testing.T) {
	d := newDeduplicator(t)
	ctx := context.Background()

	key := "payment-failed-456"
	notifID := "ntf-abc-123"

	if err := d.Register(ctx, key, notifID); err != nil {
		t.Fatalf("Register error: %v", err)
	}

	existingID, isDup, err := d.Check(ctx, key)
	if err != nil {
		t.Fatalf("Check error: %v", err)
	}
	if !isDup {
		t.Error("want isDuplicate=true after Register")
	}
	if existingID != notifID {
		t.Errorf("want existingID=%q, got %q", notifID, existingID)
	}
}

func TestDeduplicator_EmptyKey_NeverDuplicate(t *testing.T) {
	d := newDeduplicator(t)
	ctx := context.Background()

	_, isDup, err := d.Check(ctx, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if isDup {
		t.Error("empty key should never be duplicate")
	}

	if err := d.Register(ctx, "", "ntf-xyz"); err != nil {
		t.Fatalf("Register with empty key should not error: %v", err)
	}
}

func TestDeduplicator_TTL(t *testing.T) {
	mr := miniredis.RunT(t)
	client := goredis.NewClient(&goredis.Options{Addr: mr.Addr()})
	store := redisstore.NewIdempotencyStore(client)
	d := dedup.New(store)
	ctx := context.Background()

	key := "ttl-test"
	_ = d.Register(ctx, key, "ntf-ttl")

	// Проматываем время вперёд на 25 часов
	mr.FastForward(25 * time.Hour)

	_, isDup, err := d.Check(ctx, key)
	if err != nil {
		t.Fatalf("Check error: %v", err)
	}
	if isDup {
		t.Error("key should have expired after 25 hours")
	}
}
