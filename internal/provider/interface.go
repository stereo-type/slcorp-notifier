package provider

import (
	"context"

	"notification-service/internal/domain"
)

// Provider — единый интерфейс для всех провайдеров уведомлений.
type Provider interface {
	// Name возвращает уникальный идентификатор провайдера (например "sendgrid").
	Name() string

	// Channel возвращает канал доставки (email, sms, push и т.д.).
	Channel() domain.Channel

	// Send отправляет уведомление.
	// Возвращает external_id от провайдера и ошибку.
	Send(ctx context.Context, msg *domain.Message) (externalID string, err error)

	// HealthCheck проверяет доступность провайдера.
	HealthCheck(ctx context.Context) error
}
