package email

import (
	"context"
	"fmt"
	"net/http"

	"github.com/sendgrid/sendgrid-go"
	"github.com/sendgrid/sendgrid-go/helpers/mail"
	"notification-service/internal/domain"
	"notification-service/internal/provider"
)

// Убеждаемся что SendGridProvider реализует интерфейс.
var _ provider.Provider = (*SendGridProvider)(nil)

// SendGridProvider отправляет email через SendGrid API.
type SendGridProvider struct {
	client *sendgrid.Client
	apiKey string
	from   string // email отправителя
}

// NewSendGridProvider создаёт провайдер с заданным API ключом.
// from — email-адрес отправителя, например "noreply@example.com".
func NewSendGridProvider(apiKey, from string) *SendGridProvider {
	return &SendGridProvider{
		client: sendgrid.NewSendClient(apiKey),
		apiKey: apiKey,
		from:   from,
	}
}

// NewSendGridProviderWithHost создаёт провайдер с кастомным host (для тестов).
func NewSendGridProviderWithHost(apiKey, from, host string) *SendGridProvider {
	client := sendgrid.NewSendClient(apiKey)
	client.Request.BaseURL = host
	return &SendGridProvider{client: client, apiKey: apiKey, from: from}
}

func (p *SendGridProvider) Name() string            { return "sendgrid" }
func (p *SendGridProvider) Channel() domain.Channel { return domain.ChannelEmail }

func (p *SendGridProvider) Send(ctx context.Context, msg *domain.Message) (string, error) {
	m := mail.NewV3Mail()
	m.SetFrom(mail.NewEmail("", p.from))
	m.Subject = msg.Subject

	to := mail.NewEmail("", msg.To)
	content := mail.NewContent("text/plain", msg.BodyText)
	if msg.BodyHTML != "" {
		content = mail.NewContent("text/html", msg.BodyHTML)
	}

	personalization := mail.NewPersonalization()
	personalization.AddTos(to)
	m.AddPersonalizations(personalization)
	m.AddContent(content)

	// Добавляем custom args для трейсинга
	m.SetCustomArg("notification_id", msg.NotificationID.String())

	resp, err := p.client.SendWithContext(ctx, m)
	if err != nil {
		return "", fmt.Errorf("sendgrid send: %w", err)
	}

	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("sendgrid error %d: %s", resp.StatusCode, resp.Body)
	}

	// SendGrid возвращает Message-ID в заголовке X-Message-Id
	// resp.Headers имеет тип map[string][]string
	var messageID string
	if vals := resp.Headers["X-Message-Id"]; len(vals) > 0 {
		messageID = vals[0]
	}
	return messageID, nil
}

func (p *SendGridProvider) HealthCheck(ctx context.Context) error {
	req := sendgrid.GetRequest(p.apiKey, "/v3/scopes", "https://api.sendgrid.com")
	req.Method = http.MethodGet

	resp, err := sendgrid.MakeRequestWithContext(ctx, req)
	if err != nil {
		return fmt.Errorf("sendgrid health check: %w", err)
	}
	if resp.StatusCode >= 400 {
		return fmt.Errorf("sendgrid health check failed: status %d", resp.StatusCode)
	}
	return nil
}
