package push

import (
	"context"
	"fmt"

	firebase "firebase.google.com/go/v4"
	"firebase.google.com/go/v4/messaging"
	"google.golang.org/api/option"
	"notification-service/internal/domain"
	"notification-service/internal/provider"
)

// Убеждаемся что FCMProvider реализует интерфейс.
var _ provider.Provider = (*FCMProvider)(nil)

// FCMProvider отправляет push-уведомления через Firebase Cloud Messaging.
type FCMProvider struct {
	client *messaging.Client
}

// NewFCMProvider создаёт провайдер из файла credentials.
// credentialsFile — путь к JSON-файлу сервисного аккаунта Firebase.
func NewFCMProvider(ctx context.Context, credentialsFile string) (*FCMProvider, error) {
	app, err := firebase.NewApp(ctx, nil, option.WithCredentialsFile(credentialsFile))
	if err != nil {
		return nil, fmt.Errorf("firebase init: %w", err)
	}

	client, err := app.Messaging(ctx)
	if err != nil {
		return nil, fmt.Errorf("firebase messaging client: %w", err)
	}

	return &FCMProvider{client: client}, nil
}

// NewFCMProviderWithClient создаёт провайдер с готовым клиентом (для тестов).
func NewFCMProviderWithClient(client *messaging.Client) *FCMProvider {
	return &FCMProvider{client: client}
}

func (p *FCMProvider) Name() string            { return "fcm" }
func (p *FCMProvider) Channel() domain.Channel { return domain.ChannelPush }

func (p *FCMProvider) Send(ctx context.Context, msg *domain.Message) (string, error) {
	// msg.To — device token для FCM
	message := &messaging.Message{
		Token: msg.To,
		Notification: &messaging.Notification{
			Title: msg.Subject,
			Body:  msg.BodyText,
		},
		Data: map[string]string{
			"notification_id": msg.NotificationID.String(),
			"type":            msg.Metadata.Type,
		},
	}

	messageID, err := p.client.Send(ctx, message)
	if err != nil {
		return "", fmt.Errorf("fcm send: %w", err)
	}

	return messageID, nil
}

func (p *FCMProvider) HealthCheck(_ context.Context) error {
	// FCM не предоставляет отдельного health-check endpoint.
	// Проверка работоспособности происходит при первой реальной отправке.
	return nil
}
