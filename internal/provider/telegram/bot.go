package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"

	"notifier/internal/domain"
	"notifier/internal/provider"
)

var _ provider.Provider = (*Provider)(nil)

// Provider отправляет уведомления через Telegram Bot API.
type Provider struct {
	token      string
	apiBaseURL string // https://api.telegram.org по умолчанию
	httpClient *http.Client
}

// NewProvider создаёт Telegram provider.
func NewProvider(botToken string) *Provider {
	return &Provider{
		token:      botToken,
		apiBaseURL: "https://api.telegram.org",
		httpClient: &http.Client{},
	}
}

// NewProviderWithHost создаёт provider с кастомным host (для тестов).
func NewProviderWithHost(botToken, baseURL string) *Provider {
	return &Provider{
		token:      botToken,
		apiBaseURL: baseURL,
		httpClient: &http.Client{},
	}
}

func (p *Provider) Name() string            { return "telegram-bot" }
func (p *Provider) Channel() domain.Channel { return domain.ChannelTelegram }

type sendMessageRequest struct {
	ChatID    int64  `json:"chat_id"`
	Text      string `json:"text"`
	ParseMode string `json:"parse_mode,omitempty"`
}

type apiResponse struct {
	OK          bool            `json:"ok"`
	Result      json.RawMessage `json:"result,omitempty"`
	Description string          `json:"description,omitempty"`
}

type messageResult struct {
	MessageID int `json:"message_id"`
}

func (p *Provider) Send(ctx context.Context, msg *domain.Message) (string, error) {
	tc, ok := msg.Contact.(*domain.TelegramContact)
	if !ok {
		return "", fmt.Errorf("telegram provider: expected *TelegramContact, got %T", msg.Contact)
	}

	text := msg.BodyText
	parseMode := ""
	if msg.BodyHTML != "" {
		text = msg.BodyHTML
		parseMode = "HTML"
	}

	body := sendMessageRequest{
		ChatID:    tc.ChatID,
		Text:      text,
		ParseMode: parseMode,
	}

	payload, err := json.Marshal(body)
	if err != nil {
		return "", fmt.Errorf("marshal sendMessage: %w", err)
	}

	url := fmt.Sprintf("%s/bot%s/sendMessage", p.apiBaseURL, p.token)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return "", fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := p.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("telegram send: %w", err)
	}
	defer resp.Body.Close()

	rawBody, _ := io.ReadAll(resp.Body)
	var apiResp apiResponse
	if err := json.Unmarshal(rawBody, &apiResp); err != nil {
		return "", fmt.Errorf("decode response: %w", err)
	}

	if !apiResp.OK {
		return "", fmt.Errorf("telegram api error: %s", apiResp.Description)
	}

	var result messageResult
	if err := json.Unmarshal(apiResp.Result, &result); err != nil {
		return "", fmt.Errorf("decode result: %w", err)
	}

	return strconv.Itoa(result.MessageID), nil
}

func (p *Provider) HealthCheck(ctx context.Context) error {
	url := fmt.Sprintf("%s/bot%s/getMe", p.apiBaseURL, p.token)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}

	resp, err := p.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("telegram health check: %w", err)
	}
	defer resp.Body.Close()

	var apiResp apiResponse
	if err := json.NewDecoder(resp.Body).Decode(&apiResp); err != nil {
		return fmt.Errorf("decode health response: %w", err)
	}

	if !apiResp.OK {
		return fmt.Errorf("telegram health check failed: %s", apiResp.Description)
	}
	return nil
}
