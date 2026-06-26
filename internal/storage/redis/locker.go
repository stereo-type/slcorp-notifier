package redis

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
)

// DistributedLocker реализует интерфейс scheduler.Locker поверх Redis SET NX.
type DistributedLocker struct {
	client *redis.Client
}

// NewLocker создаёт DistributedLocker.
func NewLocker(client *redis.Client) *DistributedLocker {
	return &DistributedLocker{client: client}
}

// TryLock пытается захватить lock через SET NX EX.
// Возвращает true если lock получен.
func (l *DistributedLocker) TryLock(ctx context.Context, key, value string, ttl time.Duration) (bool, error) {
	return l.client.SetNX(ctx, key, value, ttl).Result()
}
