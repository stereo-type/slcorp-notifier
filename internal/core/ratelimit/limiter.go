package ratelimit

import (
	"context"
	"fmt"
	"time"
)

// Counter — абстракция над Redis для атомарного инкремента со сроком жизни.
type Counter interface {
	IncrExpire(ctx context.Context, key string, ttl time.Duration) (int64, error)
}

// Limiter реализует Redis sliding window rate limiter.
// Использует INCR + EXPIRE — счётчик на окно.
type Limiter struct {
	store  Counter
	limit  int
	window time.Duration
}

// New создаёт Limiter.
func New(store Counter, limit int, window time.Duration) *Limiter {
	return &Limiter{store: store, limit: limit, window: window}
}

// Allow возвращает true если пользователь в рамках лимита.
// При ошибке хранилища — fail open (возвращает true).
func (l *Limiter) Allow(ctx context.Context, userID string) (bool, error) {
	key := fmt.Sprintf("ratelimit:%s", userID)
	count, err := l.store.IncrExpire(ctx, key, l.window)
	if err != nil {
		return true, err // fail open при ошибке
	}
	return count <= int64(l.limit), nil
}
