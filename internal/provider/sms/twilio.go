package sms

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"notifier/internal/domain"
	"notifier/internal/provider"
)

// Убеждаемся что TwilioProvider реализует интерфейс.
var _ provider.Provider = (*TwilioProvider)(nil)

// TwilioProvider — SMS провайдер через Twilio API.
type TwilioProvider struct {
	accountSID string
	authToken  string
	fromNumber string
	httpClient *http.Client
}

// NewTwilioProvider создаёт Twilio провайдер.
func NewTwilioProvider(accountSID, authToken, fromNumber string) *TwilioProvider {
	return &TwilioProvider{
		accountSID: accountSID,
		authToken:  authToken,
		fromNumber: fromNumber,
		httpClient: &http.Client{},
	}
}

// Name возвращает имя провайдера.
func (p *TwilioProvider) Name() string {
	return "twilio"
}

// Channel возвращает канал.
func (p *TwilioProvider) Channel() domain.Channel {
	return domain.ChannelSMS
}

// Send отправляет SMS через Twilio.
func (p *TwilioProvider) Send(ctx context.Context, msg *domain.Message) (string, error) {
	// Использовать bodyText как текст СМС
	body := msg.BodyText
	if body == "" {
		body = msg.BodyHTML // fallback на HTML если text пуст
	}

	url := fmt.Sprintf("https://api.twilio.com/2010-04-01/Accounts/%s/Messages.json", p.accountSID)

	data := map[string]string{
		"From": p.fromNumber,
		"To":   msg.To,
		"Body": body,
	}

	jsonData, _ := json.Marshal(data)

	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewBuffer(jsonData))
	if err != nil {
		return "", fmt.Errorf("create request: %w", err)
	}

	req.SetBasicAuth(p.accountSID, p.authToken)
	req.Header.Set("Content-Type", "application/json")

	resp, err := p.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		body, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("twilio error: status=%d, body=%s", resp.StatusCode, string(body))
	}

	var result struct {
		SID string `json:"sid"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", fmt.Errorf("decode response: %w", err)
	}

	return result.SID, nil
}

// HealthCheck проверяет доступность Twilio API.
func (p *TwilioProvider) HealthCheck(ctx context.Context) error {
	url := fmt.Sprintf("https://api.twilio.com/2010-04-01/Accounts/%s.json", p.accountSID)

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}

	req.SetBasicAuth(p.accountSID, p.authToken)

	resp, err := p.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("health check: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("twilio healthcheck failed: status=%d", resp.StatusCode)
	}

	return nil
}
