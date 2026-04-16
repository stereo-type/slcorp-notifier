package ratelimit

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// Limiter реализует Redis sliding window rate limiter.
// Использует INCR + EXPIRE — счётчик на окно.
type Limiter struct {
	redis  *redis.Client
	limit  int           // максимальное количество запросов
	window time.Duration // длина окна
}

// New создаёт Limiter.
func New(redis *redis.Client, limit int, window time.Duration) *Limiter {
	return &Limiter{redis: redis, limit: limit, window: window}
}

// Allow возвращает true если пользователь в рамках лимита.
// При ошибке Redis — fail open (возвращает true).
func (l *Limiter) Allow(ctx context.Context, userID string) (bool, error) {
	key := fmt.Sprintf("ratelimit:%s", userID)

	pipe := l.redis.Pipeline()
	incr := pipe.Incr(ctx, key)
	pipe.Expire(ctx, key, l.window)
	if _, err := pipe.Exec(ctx); err != nil {
		return true, err // fail open при ошибке Redis
	}

	return incr.Val() <= int64(l.limit), nil
}
