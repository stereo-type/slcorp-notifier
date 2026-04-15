package handler

import (
	"net/http"

	"github.com/gorilla/websocket"
	"go.uber.org/zap"

	"notifier/internal/worker/inapp"
)

// WebSocketHandler обрабатывает WebSocket соединения.
type WebSocketHandler struct {
	hub    *inapp.Hub
	logger *zap.Logger
}

// NewWebSocketHandler создаёт handler.
func NewWebSocketHandler(hub *inapp.Hub, logger *zap.Logger) *WebSocketHandler {
	return &WebSocketHandler{
		hub:    hub,
		logger: logger,
	}
}

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin: func(r *http.Request) bool {
		return true // Разрешить все origins (можно сделать проверку через конфиг)
	},
}

// Connect обрабатывает GET /v1/ws?user_id=...
// Connect godoc
// @Summary WebSocket подключение для in-app уведомлений
// @Description Upgrade на WebSocket и получать уведомления в реальном времени.
// @Tags notifications
// @Param user_id query string true "ID пользователя"
// @Success 101
// @Failure 400 {object} dto.ErrorResponse
// @Router /v1/ws [get]
func (h *WebSocketHandler) Connect(w http.ResponseWriter, r *http.Request) {
	userID := r.URL.Query().Get("user_id")
	if userID == "" {
		writeError(w, http.StatusBadRequest, "user_id is required")
		return
	}

	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		h.logger.Error("websocket upgrade", zap.Error(err))
		return
	}

	// Регистрируем клиента в hub
	h.hub.Register(userID, conn)
}
