package redis

import (
	"context"
	"errors"
	"time"

	"github.com/redis/go-redis/v9"
)

// IdempotencyStore хранит ключи идемпотентности в Redis.
type IdempotencyStore struct {
	client *redis.Client
}

func NewIdempotencyStore(client *redis.Client) *IdempotencyStore {
	return &IdempotencyStore{client: client}
}

// SetIfNotExists записывает key→value только если ключ не существует.
// Возвращает true если запись произошла (новый ключ), false если ключ уже был.
func (s *IdempotencyStore) SetIfNotExists(ctx context.Context, key, value string, ttl time.Duration) (bool, error) {
	ok, err := s.client.SetNX(ctx, idempotencyKey(key), value, ttl).Result() //nolint:staticcheck
	if err != nil {
		return false, err
	}
	return ok, nil
}

// Get возвращает значение по ключу. Возвращает "", nil если ключ не найден.
func (s *IdempotencyStore) Get(ctx context.Context, key string) (string, error) {
	val, err := s.client.Get(ctx, idempotencyKey(key)).Result()
	if errors.Is(err, redis.Nil) {
		return "", nil
	}
	return val, err
}

func idempotencyKey(key string) string {
	return "idempotency:" + key
}
