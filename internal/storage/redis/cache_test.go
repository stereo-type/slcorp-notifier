package redis_test

import (
	"context"
	"testing"
	"time"

	redisstore "notification-service/internal/storage/redis"
)

func TestCache_SetAndGetJSON(t *testing.T) {
	client := newTestClient(t)
	cache := redisstore.NewCache(client)
	ctx := context.Background()

	type payload struct {
		Name string
		Age  int
	}

	in := payload{Name: "Alice", Age: 30}
	if err := cache.SetJSON(ctx, "user:1", in, time.Minute); err != nil {
		t.Fatalf("SetJSON error: %v", err)
	}

	var out payload
	found, err := cache.GetJSON(ctx, "user:1", &out)
	if err != nil {
		t.Fatalf("GetJSON error: %v", err)
	}
	if !found {
		t.Fatal("want found=true, got false")
	}
	if out != in {
		t.Errorf("want %+v, got %+v", in, out)
	}
}

func TestCache_GetJSON_NotFound(t *testing.T) {
	client := newTestClient(t)
	cache := redisstore.NewCache(client)
	ctx := context.Background()

	var out map[string]any
	found, err := cache.GetJSON(ctx, "missing", &out)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if found {
		t.Error("want found=false, got true")
	}
}
