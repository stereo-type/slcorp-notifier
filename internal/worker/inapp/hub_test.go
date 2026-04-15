package inapp

import (
	"io"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"go.uber.org/zap"

	"notifier/internal/domain"
)

func TestHubBroadcast(t *testing.T) {
	logger, _ := zap.NewProduction()
	hub := NewHub(logger)
	defer hub.Close()

	userID := "user123"

	// Создаём фейковое WebSocket соединение
	client := &Client{
		userID: userID,
		conn:   &fakeConn{},
		send:   make(chan *domain.Message, 10),
	}

	hub.clients[userID] = client

	// Создаём тестовое сообщение
	msg := &domain.Message{
		UserID:   userID,
		To:       "user@example.com",
		Subject:  "Test",
		BodyText: "Test message",
	}

	// Отправляем сообщение
	hub.Broadcast(userID, msg)

	// Проверяем что сообщение попало в канал send
	select {
	case received := <-client.send:
		assert.Equal(t, msg.UserID, received.UserID)
		assert.Equal(t, msg.To, received.To)
	case <-time.After(time.Second):
		t.Fatal("timeout waiting for message")
	}
}

func TestHubRegisterUnregister(t *testing.T) {
	logger, _ := zap.NewProduction()
	hub := NewHub(logger)
	defer hub.Close()

	userID := "user123"
	conn := &fakeConn{}

	client := hub.Register(userID, conn)
	assert.NotNil(t, client)

	// Проверяем что клиент был зарегистрирован
	hub.mu.RLock()
	_, exists := hub.clients[userID]
	hub.mu.RUnlock()
	assert.True(t, exists)

	// Unregister
	hub.Unregister(userID)

	// Проверяем что клиент был удален
	hub.mu.RLock()
	_, exists = hub.clients[userID]
	hub.mu.RUnlock()
	assert.False(t, exists)
}

// fakeConn — фейковое WebSocket соединение для тестов
type fakeConn struct {
	closed   bool
	messages [][]byte
}

func (f *fakeConn) ReadMessage() (messageType int, data []byte, err error) {
	return websocket.TextMessage, []byte{}, nil
}

func (f *fakeConn) WriteMessage(messageType int, data []byte) error {
	f.messages = append(f.messages, data)
	return nil
}

func (f *fakeConn) NextWriter(messageType int) (io.WriteCloser, error) {
	return &fakeWriter{messages: &f.messages}, nil
}

func (f *fakeConn) SetReadDeadline(t time.Time) error {
	return nil
}

func (f *fakeConn) SetWriteDeadline(t time.Time) error {
	return nil
}

func (f *fakeConn) SetPongHandler(func(string) error) {}

func (f *fakeConn) Close() error {
	f.closed = true
	return nil
}

func (f *fakeConn) RemoteAddr() interface{} {
	return "127.0.0.1:1234"
}

type fakeWriter struct {
	messages *[][]byte
	buffer   []byte
}

func (f *fakeWriter) Write(p []byte) (int, error) {
	f.buffer = append(f.buffer, p...)
	return len(p), nil
}

func (f *fakeWriter) Close() error {
	if len(f.buffer) > 0 {
		*f.messages = append(*f.messages, f.buffer)
	}
	return nil
}
