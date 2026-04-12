package dedup

import (
	"context"
	"time"
)

const defaultTTL = 24 * time.Hour

// Store — минимальный интерфейс для хранения ключей идемпотентности.
type Store interface {
	SetIfNotExists(ctx context.Context, key, value string, ttl time.Duration) (bool, error)
	Get(ctx context.Context, key string) (string, error)
}

// Deduplicator проверяет и регистрирует ключи идемпотентности.
type Deduplicator struct {
	store Store
	ttl   time.Duration
}

// New создаёт Deduplicator с TTL 24 часа.
func New(store Store) *Deduplicator {
	return &Deduplicator{store: store, ttl: defaultTTL}
}

// Check проверяет является ли запрос дубликатом.
// Возвращает (existingID, true, nil) если дубликат.
// Возвращает ("", false, nil) если новый ключ.
func (d *Deduplicator) Check(ctx context.Context, key string) (existingID string, isDuplicate bool, err error) {
	if key == "" {
		return "", false, nil
	}

	val, err := d.store.Get(ctx, key)
	if err != nil {
		return "", false, err
	}
	if val != "" {
		return val, true, nil
	}
	return "", false, nil
}

// Register сохраняет пару ключ→notificationID.
// Если ключ уже существует — не перезаписывает.
func (d *Deduplicator) Register(ctx context.Context, key, notificationID string) error {
	if key == "" {
		return nil
	}
	_, err := d.store.SetIfNotExists(ctx, key, notificationID, d.ttl)
	return err
}
