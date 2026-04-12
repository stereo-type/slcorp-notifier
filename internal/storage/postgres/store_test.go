package postgres_test

import (
	"testing"

	"notification-service/internal/storage/postgres"
)

// TestNotificationStoreInterface проверяет что pgNotificationStore реализует интерфейс.
// Это compile-time проверка — если не скомпилируется, тест не пройдёт.
func TestNotificationStoreInterface(t *testing.T) {
	// Проверяем что NewNotificationStore возвращает NotificationStore
	var _ postgres.NotificationStore = postgres.NewNotificationStore(nil)
}
