package redis

import (
	"context"
	"errors"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

const telegramLinkPrefix = "tg:link:"

// TelegramLinkStore хранит deep link токены для привязки Telegram (token → userID).
type TelegramLinkStore struct {
	client *goredis.Client
}

func NewTelegramLinkStore(client *goredis.Client) *TelegramLinkStore {
	return &TelegramLinkStore{client: client}
}

// Save сохраняет токен → userID с заданным TTL.
func (s *TelegramLinkStore) Save(ctx context.Context, token, userID string, ttl time.Duration) error {
	return s.client.Set(ctx, telegramLinkPrefix+token, userID, ttl).Err()
}

// Get возвращает userID по токену. Ошибка если токен не найден или истёк.
func (s *TelegramLinkStore) Get(ctx context.Context, token string) (string, error) {
	userID, err := s.client.Get(ctx, telegramLinkPrefix+token).Result()
	if errors.Is(err, goredis.Nil) {
		return "", errors.New("link token not found or expired")
	}
	return userID, err
}

// Delete удаляет использованный токен.
func (s *TelegramLinkStore) Delete(ctx context.Context, token string) error {
	return s.client.Del(ctx, telegramLinkPrefix+token).Err()
}
