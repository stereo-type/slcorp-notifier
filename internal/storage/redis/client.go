package redis

import (
	"context"
	"fmt"

	"github.com/redis/go-redis/v9"

	"remarka/internal/infra/profiler"
)

// NewClient создаёт и проверяет подключение к Redis.
func NewClient(addr, password string, db int) (*redis.Client, error) {
	client := redis.NewClient(&redis.Options{
		Addr:     addr,
		Password: password,
		DB:       db,
	})

	client.AddHook(profiler.RedisHook{})

	ctx := context.Background()
	if err := client.Ping(ctx).Err(); err != nil {
		return nil, fmt.Errorf("redis ping: %w", err)
	}

	return client, nil
}
