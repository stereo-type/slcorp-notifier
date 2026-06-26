package redis

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
)

// RateCounter реализует интерфейс ratelimit.Counter поверх Redis.
type RateCounter struct {
	client *redis.Client
}

// NewRateCounter создаёт RateCounter.
func NewRateCounter(client *redis.Client) *RateCounter {
	return &RateCounter{client: client}
}

// IncrExpire атомарно инкрементирует счётчик и выставляет TTL если ключ новый.
func (r *RateCounter) IncrExpire(ctx context.Context, key string, ttl time.Duration) (int64, error) {
	pipe := r.client.Pipeline()
	incr := pipe.Incr(ctx, key)
	pipe.Expire(ctx, key, ttl)
	if _, err := pipe.Exec(ctx); err != nil {
		return 0, err
	}
	return incr.Val(), nil
}
