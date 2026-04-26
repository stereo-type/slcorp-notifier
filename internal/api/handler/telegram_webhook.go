package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"go.uber.org/zap"

	"notifier/internal/domain"
)

// WebhookLinkStore получает и удаляет deep link токены.
type WebhookLinkStore interface {
	Get(ctx context.Context, token string) (string, error)
	Delete(ctx context.Context, token string) error
}

// WebhookContactUpsert создаёт или обновляет контакт пользователя.
type WebhookContactUpsert interface {
	Upsert(ctx context.Context, userID string, c domain.Contact) error
}

// TelegramWebhookHandler обрабатывает обновления от Telegram Bot API.
type TelegramWebhookHandler struct {
	linkStore    WebhookLinkStore
	contactStore WebhookContactUpsert
	secret       string // X-Telegram-Bot-Api-Secret-Token
	logger       *zap.Logger
}

func NewTelegramWebhookHandler(
	linkStore WebhookLinkStore,
	contactStore WebhookContactUpsert,
	secret string,
	logger *zap.Logger,
) *TelegramWebhookHandler {
	return &TelegramWebhookHandler{
		linkStore:    linkStore,
		contactStore: contactStore,
		secret:       secret,
		logger:       logger,
	}
}

type telegramUpdate struct {
	UpdateID int `json:"update_id"`
	Message  *struct {
		From *struct {
			ID       int64  `json:"id"`
			Username string `json:"username"`
		} `json:"from"`
		Chat struct {
			ID int64 `json:"id"`
		} `json:"chat"`
		Text string `json:"text"`
	} `json:"message"`
}

// Handle godoc
// @Summary Telegram Bot webhook
// @Description Принимает обновления от Telegram, регистрирует chat_id через deep link токен
// @Tags telegram
// @Accept json
// @Success 200
// @Router /telegram/webhook [post]
func (h *TelegramWebhookHandler) Handle(w http.ResponseWriter, r *http.Request) {
	if h.secret != "" && r.Header.Get("X-Telegram-Bot-Api-Secret-Token") != h.secret {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	var update telegramUpdate
	if err := json.NewDecoder(r.Body).Decode(&update); err != nil {
		// Telegram ожидает 200 даже при ошибках — иначе будет retry-шторм
		w.WriteHeader(http.StatusOK)
		return
	}

	if update.Message == nil {
		w.WriteHeader(http.StatusOK)
		return
	}

	text := strings.TrimSpace(update.Message.Text)
	if !strings.HasPrefix(text, "/start ") && text != "/start" {
		w.WriteHeader(http.StatusOK)
		return
	}

	token := strings.TrimSpace(strings.TrimPrefix(text, "/start"))
	if token == "" {
		w.WriteHeader(http.StatusOK)
		return
	}

	chatID := update.Message.Chat.ID
	username := ""
	if update.Message.From != nil {
		username = update.Message.From.Username
	}

	userID, err := h.linkStore.Get(r.Context(), token)
	if err != nil {
		h.logger.Warn("telegram link token not found or expired",
			zap.String("token", token),
			zap.Error(err),
		)
		w.WriteHeader(http.StatusOK)
		return
	}

	contact := &domain.TelegramContact{ChatID: chatID, Username: username}
	if err := h.contactStore.Upsert(r.Context(), userID, contact); err != nil {
		h.logger.Error("upsert telegram contact", zap.Error(err))
		w.WriteHeader(http.StatusOK)
		return
	}

	_ = h.linkStore.Delete(r.Context(), token)

	h.logger.Info("telegram contact registered",
		zap.String("user_id", userID),
		zap.Int64("chat_id", chatID),
	)

	w.WriteHeader(http.StatusOK)
}
