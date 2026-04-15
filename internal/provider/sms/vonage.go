package sms

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"notifier/internal/domain"
	"notifier/internal/provider"
)

// Убеждаемся что VonageProvider реализует интерфейс.
var _ provider.Provider = (*VonageProvider)(nil)

// VonageProvider — SMS провайдер через Vonage (Nexmo) API.
type VonageProvider struct {
	apiKey     string
	apiSecret  string
	fromNumber string
	httpClient *http.Client
}

// NewVonageProvider создаёт Vonage провайдер.
func NewVonageProvider(apiKey, apiSecret, fromNumber string) *VonageProvider {
	return &VonageProvider{
		apiKey:     apiKey,
		apiSecret:  apiSecret,
		fromNumber: fromNumber,
		httpClient: &http.Client{},
	}
}

// Name возвращает имя провайдера.
func (p *VonageProvider) Name() string {
	return "vonage"
}

// Channel возвращает канал.
func (p *VonageProvider) Channel() domain.Channel {
	return domain.ChannelSMS
}

// Send отправляет SMS через Vonage.
func (p *VonageProvider) Send(ctx context.Context, msg *domain.Message) (string, error) {
	body := msg.BodyText
	if body == "" {
		body = msg.BodyHTML
	}

	endpoint := "https://rest.nexmo.com/sms/json"
	data := url.Values{}
	data.Set("api_key", p.apiKey)
	data.Set("api_secret", p.apiSecret)
	data.Set("from", p.fromNumber)
	data.Set("to", msg.To)
	data.Set("text", body)

	req, err := http.NewRequestWithContext(ctx, "POST", endpoint, nil)
	if err != nil {
		return "", fmt.Errorf("create request: %w", err)
	}

	req.URL.RawQuery = data.Encode()

	resp, err := p.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("vonage error: status=%d, body=%s", resp.StatusCode, string(body))
	}

	var result struct {
		Messages []struct {
			MessageID string `json:"message-id"`
			Status    string `json:"status"`
		} `json:"messages"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", fmt.Errorf("decode response: %w", err)
	}

	if len(result.Messages) == 0 || result.Messages[0].Status != "0" {
		return "", fmt.Errorf("vonage: message not sent")
	}

	return result.Messages[0].MessageID, nil
}

// HealthCheck проверяет доступность Vonage API.
func (p *VonageProvider) HealthCheck(ctx context.Context) error {
	endpoint := fmt.Sprintf("https://rest.nexmo.com/account/get-balance?api_key=%s&api_secret=%s", p.apiKey, p.apiSecret)

	req, err := http.NewRequestWithContext(ctx, "GET", endpoint, nil)
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}

	resp, err := p.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("health check: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("vonage healthcheck failed: status=%d", resp.StatusCode)
	}

	return nil
}
