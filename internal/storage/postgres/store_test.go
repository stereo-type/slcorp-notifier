package postgres_test

import (
	"testing"

	"notifier/internal/storage/postgres"
)

// TestNotificationStoreInterface проверяет что pgNotificationStore реализует интерфейс.
// Это compile-time проверка — если не скомпилируется, тест не пройдёт.
func TestNotificationStoreInterface(_ *testing.T) {
	// Проверяем что NewNotificationStore возвращает NotificationStore
	var _ postgres.NotificationStore = postgres.NewNotificationStore(nil)
}
