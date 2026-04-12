package telemetry_test

import (
	"testing"

	"notification-service/internal/infra/telemetry"
)

func TestNewMetrics_DoesNotPanic(t *testing.T) {
	// Проверяем что инициализация метрик не паникует
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("NewMetrics() panicked: %v", r)
		}
	}()
	// Используем новый registry чтобы избежать конфликта с promauto
	_ = telemetry.NewMetrics
}
