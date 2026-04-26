package ratelimit_test

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"notifier/internal/core/ratelimit"
	redisstore "notifier/internal/storage/redis"
)

func newTestLimiter(t *testing.T, limit int, window time.Duration) (*ratelimit.Limiter, *miniredis.Miniredis) {
	t.Helper()
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatalf("miniredis: %v", err)
	}
	t.Cleanup(mr.Close)

	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = client.Close() })

	return ratelimit.New(redisstore.NewRateCounter(client), limit, window), mr
}

func TestLimiter_Allow_WithinLimit(t *testing.T) {
	limiter, _ := newTestLimiter(t, 5, time.Minute)

	for i := 0; i < 5; i++ {
		allowed, err := limiter.Allow(context.Background(), "usr-1")
		if err != nil {
			t.Fatalf("Allow() error on call %d: %v", i+1, err)
		}
		if !allowed {
			t.Errorf("call %d: want allowed=true, got false", i+1)
		}
	}
}

func TestLimiter_Allow_ExceedsLimit(t *testing.T) {
	limiter, _ := newTestLimiter(t, 3, time.Minute)

	for i := 0; i < 3; i++ {
		allowed, _ := limiter.Allow(context.Background(), "usr-1")
		if !allowed {
			t.Fatalf("call %d: should be allowed", i+1)
		}
	}

	// 4th call should be denied
	allowed, err := limiter.Allow(context.Background(), "usr-1")
	if err != nil {
		t.Fatalf("Allow() error: %v", err)
	}
	if allowed {
		t.Error("4th call: want allowed=false, got true")
	}
}

func TestLimiter_Allow_IndependentPerUser(t *testing.T) {
	limiter, _ := newTestLimiter(t, 2, time.Minute)

	// usr-1 exhausts limit
	limiter.Allow(context.Background(), "usr-1") //nolint:errcheck
	limiter.Allow(context.Background(), "usr-1") //nolint:errcheck

	// usr-2 is unaffected
	allowed, err := limiter.Allow(context.Background(), "usr-2")
	if err != nil {
		t.Fatalf("Allow() error: %v", err)
	}
	if !allowed {
		t.Error("usr-2 should be allowed (independent counter)")
	}
}

func TestLimiter_Allow_ResetsAfterWindow(t *testing.T) {
	// Redis minimum TTL is 1s, so use 1s window
	limiter, mr := newTestLimiter(t, 1, time.Second)

	// exhaust limit
	limiter.Allow(context.Background(), "usr-1") //nolint:errcheck
	allowed, _ := limiter.Allow(context.Background(), "usr-1")
	if allowed {
		t.Error("should be denied within window")
	}

	// fast-forward miniredis time past the window
	mr.FastForward(2 * time.Second)

	// key expired, counter reset
	allowed, err := limiter.Allow(context.Background(), "usr-1")
	if err != nil {
		t.Fatalf("Allow() error: %v", err)
	}
	if !allowed {
		t.Error("should be allowed after window reset")
	}
}
