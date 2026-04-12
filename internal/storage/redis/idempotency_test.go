package redis_test

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	goredis "github.com/redis/go-redis/v9"

	redisstore "notification-service/internal/storage/redis"
)

func newTestClient(t *testing.T) *goredis.Client {
	t.Helper()
	mr := miniredis.RunT(t)
	return goredis.NewClient(&goredis.Options{Addr: mr.Addr()})
}

func TestIdempotencyStore_SetIfNotExists(t *testing.T) {
	client := newTestClient(t)
	store := redisstore.NewIdempotencyStore(client)
	ctx := context.Background()

	// Первая запись — должна пройти
	ok, err := store.SetIfNotExists(ctx, "key1", "notif-001", time.Minute)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !ok {
		t.Error("want true (new key), got false")
	}

	// Повторная запись — ключ уже есть
	ok, err = store.SetIfNotExists(ctx, "key1", "notif-002", time.Minute)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ok {
		t.Error("want false (duplicate key), got true")
	}
}

func TestIdempotencyStore_Get(t *testing.T) {
	client := newTestClient(t)
	store := redisstore.NewIdempotencyStore(client)
	ctx := context.Background()

	// Несуществующий ключ
	val, err := store.Get(ctx, "missing")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if val != "" {
		t.Errorf("want empty string, got %q", val)
	}

	// Записать и получить
	_, _ = store.SetIfNotExists(ctx, "key2", "notif-123", time.Minute)
	val, err = store.Get(ctx, "key2")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if val != "notif-123" {
		t.Errorf("want %q, got %q", "notif-123", val)
	}
}
