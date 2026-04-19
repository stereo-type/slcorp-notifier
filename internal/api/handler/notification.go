package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"

	"notifier/internal/api/dto"
	"notifier/internal/core/notification"
	"notifier/internal/domain"
)

var validate = validator.New()

// NotificationSender отправляет уведомления.
type NotificationSender interface {
	Send(ctx context.Context, req *notification.SendRequest) (*notification.SendResponse, error)
}

// NotificationQueryStore читает данные уведомлений.
type NotificationQueryStore interface {
	GetNotificationByID(ctx context.Context, id uuid.UUID) (*domain.Notification, error)
	GetChannelsByNotificationID(ctx context.Context, notificationID uuid.UUID) ([]*domain.NotificationChannel, error)
	ListNotificationsByUserID(ctx context.Context, userID string, limit int, cursor *time.Time) ([]*domain.Notification, error)
}

// NotificationHandler обрабатывает HTTP запросы уведомлений.
type NotificationHandler struct {
	service NotificationSender
	store   NotificationQueryStore
}

// NewNotificationHandler создаёт handler.
func NewNotificationHandler(service NotificationSender, store NotificationQueryStore) *NotificationHandler {
	return &NotificationHandler{service: service, store: store}
}

// Send обрабатывает POST /v1/notifications.
// Send godoc
// @Summary Отправить уведомление
// @Description Создаёт уведомление, проверяет дедупликацию, маршрутизирует каналы и публикует в Kafka.
// @Tags notifications
// @Accept json
// @Produce json
// @Param request body dto.SendRequest true "Данные уведомления"
// @Success 202 {object} dto.SendResponse
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 500 {object} dto.ErrorResponse
// @Security BearerAuth
// @Router /v1/notifications [post]
func (h *NotificationHandler) Send(w http.ResponseWriter, r *http.Request) {
	var req dto.SendRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}
	if err := validate.Struct(&req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	priority := domain.Priority(req.Priority)
	if req.Priority == "" {
		priority = domain.PriorityNormal
	}

	channels := make([]domain.Channel, len(req.Channels))
	for i, ch := range req.Channels {
		channels[i] = domain.Channel(ch)
	}

	svcReq := &notification.SendRequest{
		IdempotencyKey: req.IdempotencyKey,
		UserID:         req.UserID,
		Type:           req.Type,
		Priority:       priority,
		Channels:       channels,
		Data:           req.Data,
		ScheduledAt:    req.ScheduledAt,
		To:             req.To,
		Subject:        req.Subject,
		BodyHTML:       req.BodyHTML,
		BodyText:       req.BodyText,
	}
	if req.TemplateID != nil {
		id, err := uuid.Parse(*req.TemplateID)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid template_id")
			return
		}
		svcReq.TemplateID = &id
	}

	resp, err := h.service.Send(r.Context(), svcReq)
	if err != nil {
		switch {
		case errors.Is(err, notification.ErrRateLimitExceeded):
			writeError(w, http.StatusTooManyRequests, "rate limit exceeded")
		case errors.Is(err, notification.ErrTemplateNotFound):
			writeError(w, http.StatusBadRequest, "template_id not found")
		default:
			writeError(w, http.StatusInternalServerError, "send failed: "+err.Error())
		}
		return
	}

	channelsStr := make([]string, len(resp.Channels))
	for i, ch := range resp.Channels {
		channelsStr[i] = string(ch)
	}

	writeJSON(w, http.StatusAccepted, dto.SendResponse{
		NotificationID: resp.NotificationID,
		Status:         string(resp.Status),
		Channels:       channelsStr,
		CreatedAt:      time.Now().UTC(),
	})
}

// Get обрабатывает GET /v1/notifications/{id}.
// Get godoc
// @Summary Получить уведомление по ID
// @Description Возвращает детали уведомления и статус каналов.
// @Tags notifications
// @Produce json
// @Param id path string true "UUID уведомления"
// @Success 200 {object} dto.GetResponse
// @Failure 400 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Failure 500 {object} dto.ErrorResponse
// @Security BearerAuth
// @Router /v1/notifications/{id} [get]
func (h *NotificationHandler) Get(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid notification id")
		return
	}

	notif, err := h.store.GetNotificationByID(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "fetch failed")
		return
	}
	if notif == nil {
		writeError(w, http.StatusNotFound, "notification not found")
		return
	}

	channels, _ := h.store.GetChannelsByNotificationID(r.Context(), id)

	writeJSON(w, http.StatusOK, dto.GetResponse{
		NotificationID: notif.ID.String(),
		UserID:         notif.UserID,
		Type:           notif.Type,
		Status:         string(notif.Status),
		Channels:       channels,
		CreatedAt:      notif.CreatedAt,
	})
}

// List обрабатывает GET /v1/notifications?user_id=...&limit=...
// List godoc
// @Summary Список уведомлений пользователя
// @Description Возвращает список уведомлений с пагинацией.
// @Tags notifications
// @Produce json
// @Param user_id query string true "ID пользователя"
// @Param status query string false "Фильтр по статусу (queued, delivered и т.д.)"
// @Param limit query int false "Лимит (макс 100)" default(20)
// @Param cursor query string false "Курсор для пагинации"
// @Success 200 {object} dto.ListResponse
// @Failure 400 {object} dto.ErrorResponse
// @Failure 500 {object} dto.ErrorResponse
// @Security BearerAuth
// @Router /v1/notifications [get]
func (h *NotificationHandler) List(w http.ResponseWriter, r *http.Request) {
	userID := r.URL.Query().Get("user_id")
	if userID == "" {
		writeError(w, http.StatusBadRequest, "user_id is required")
		return
	}

	limit := 20
	if l := r.URL.Query().Get("limit"); l != "" {
		if v, err := strconv.Atoi(l); err == nil && v > 0 && v <= 100 {
			limit = v
		}
	}

	notifs, err := h.store.ListNotificationsByUserID(r.Context(), userID, limit, nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "fetch failed")
		return
	}

	writeJSON(w, http.StatusOK, dto.ListResponse{
		Notifications: notifs,
		Count:         len(notifs),
	})
}
