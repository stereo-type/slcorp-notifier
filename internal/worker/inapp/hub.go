package inapp

import (
	"encoding/json"
	"io"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"go.uber.org/zap"

	"notifier/internal/domain"
)

// WSConn — интерфейс для WebSocket соединения
type WSConn interface {
	ReadMessage() (messageType int, data []byte, err error)
	WriteMessage(messageType int, data []byte) error
	NextWriter(messageType int) (io.WriteCloser, error)
	SetReadDeadline(t time.Time) error
	SetWriteDeadline(t time.Time) error
	SetPongHandler(h func(string) error)
	Close() error
}

// Client — WebSocket клиент пользователя.
type Client struct {
	userID string
	conn   WSConn
	send   chan *domain.Message
}

// Hub управляет WebSocket соединениями per user_id.
type Hub struct {
	mu      sync.RWMutex
	clients map[string]*Client // userID -> Client
	logger  *zap.Logger
}

// NewHub создаёт новый hub.
func NewHub(logger *zap.Logger) *Hub {
	return &Hub{
		clients: make(map[string]*Client),
		logger:  logger,
	}
}

// Register регистрирует новый WebSocket клиент.
func (h *Hub) Register(userID string, conn WSConn) *Client {
	h.mu.Lock()
	defer h.mu.Unlock()

	// Закрыть старое соединение если оно есть
	if old, exists := h.clients[userID]; exists {
		old.Close()
	}

	client := &Client{
		userID: userID,
		conn:   conn,
		send:   make(chan *domain.Message, 10),
	}

	h.clients[userID] = client
	h.logger.Info("client registered", zap.String("user_id", userID))

	// Запустить read/write goroutines для клиента
	go client.readPump(h)
	go client.writePump()

	return client
}

// Unregister удаляет клиента.
func (h *Hub) Unregister(userID string) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if client, exists := h.clients[userID]; exists {
		delete(h.clients, userID)
		client.Close()
		h.logger.Info("client unregistered", zap.String("user_id", userID))
	}
}

// Broadcast отправляет сообщение пользователю.
func (h *Hub) Broadcast(userID string, msg *domain.Message) {
	h.mu.RLock()
	client, exists := h.clients[userID]
	h.mu.RUnlock()

	if !exists {
		h.logger.Warn("client not connected", zap.String("user_id", userID))
		return
	}

	select {
	case client.send <- msg:
	default:
		h.logger.Warn("client send channel full", zap.String("user_id", userID))
	}
}

// Close закрывает hub.
func (h *Hub) Close() error {
	h.mu.Lock()
	defer h.mu.Unlock()

	for _, client := range h.clients {
		client.Close()
	}
	h.clients = make(map[string]*Client)
	return nil
}

// Client methods

// readPump читает сообщения от клиента (ping/pong).
func (c *Client) readPump(h *Hub) {
	defer func() {
		h.Unregister(c.userID)
		c.conn.Close()
	}()

	c.conn.SetReadDeadline(time.Now().Add(60 * time.Second))
	c.conn.SetPongHandler(func(string) error {
		c.conn.SetReadDeadline(time.Now().Add(60 * time.Second))
		return nil
	})

	for {
		_, _, err := c.conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				h.logger.Error("websocket error", zap.Error(err))
			}
			break
		}
	}
}

// writePump отправляет сообщения клиенту.
func (c *Client) writePump() {
	ticker := time.NewTicker(54 * time.Second)
	defer func() {
		ticker.Stop()
		c.conn.Close()
	}()

	for {
		select {
		case msg, ok := <-c.send:
			c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if !ok {
				c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}

			w, err := c.conn.NextWriter(websocket.TextMessage)
			if err != nil {
				return
			}
			json.NewEncoder(w).Encode(msg)
			w.Close()

		case <-ticker.C:
			c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

// Close закрывает клиента.
func (c *Client) Close() {
	close(c.send)
	c.conn.Close()
}
