package sdk

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// Client — HTTP-клиент для Notification Service API.
type Client struct {
	baseURL    string
	apiKey     string
	httpClient *http.Client
}

// Option — опция для Client.
type Option func(*Client)

// WithHTTPClient устанавливает кастомный HTTP-клиент.
func WithHTTPClient(c *http.Client) Option {
	return func(cl *Client) {
		cl.httpClient = c
	}
}

// WithTimeout устанавливает таймаут HTTP-клиента.
func WithTimeout(d time.Duration) Option {
	return func(cl *Client) {
		cl.httpClient.Timeout = d
	}
}

// New создаёт Client.
func New(baseURL, apiKey string, opts ...Option) *Client {
	c := &Client{
		baseURL: baseURL,
		apiKey:  apiKey,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// Send отправляет уведомление.
func (c *Client) Send(ctx context.Context, req *SendRequest) (*SendResponse, error) {
	var resp SendResponse
	if err := c.do(ctx, http.MethodPost, "/v1/notifications", req, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// GetStatus возвращает статус уведомления по ID.
func (c *Client) GetStatus(ctx context.Context, notificationID string) (*Notification, error) {
	var resp Notification
	if err := c.do(ctx, http.MethodGet, "/v1/notifications/"+notificationID, nil, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// SendBulk создаёт bulk рассылку.
func (c *Client) SendBulk(ctx context.Context, req *BulkRequest) (*BulkResponse, error) {
	var resp BulkResponse
	if err := c.do(ctx, http.MethodPost, "/v1/notifications/bulk", req, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// GetBulkStatus возвращает статус bulk задания.
func (c *Client) GetBulkStatus(ctx context.Context, bulkID string) (*BulkStatus, error) {
	var resp BulkStatus
	if err := c.do(ctx, http.MethodGet, "/v1/notifications/bulk/"+bulkID, nil, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// do выполняет HTTP запрос к API.
func (c *Client) do(ctx context.Context, method, path string, body, out any) error {
	var buf *bytes.Buffer
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("marshal request: %w", err)
		}
		buf = bytes.NewBuffer(b)
	} else {
		buf = &bytes.Buffer{}
	}

	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, buf)
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.apiKey)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("http request: %w", err)
	}
	defer resp.Body.Close() //nolint:errcheck

	if resp.StatusCode >= 400 {
		var errResp errorResponse
		_ = json.NewDecoder(resp.Body).Decode(&errResp)
		if errResp.Error != "" {
			return fmt.Errorf("api error %d: %s", resp.StatusCode, errResp.Error)
		}
		return fmt.Errorf("api error: status %d", resp.StatusCode)
	}

	if out != nil {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			return fmt.Errorf("decode response: %w", err)
		}
	}

	return nil
}
