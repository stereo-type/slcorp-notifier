package handler

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
	"notification-service/internal/core/notification"
	"notification-service/internal/domain"
	"notification-service/internal/storage/postgres"
)

var validate = validator.New()

// NotificationHandler обрабатывает HTTP запросы уведомлений.
type NotificationHandler struct {
	service *notification.Service
	store   postgres.NotificationStore
}

// NewNotificationHandler создаёт handler.
func NewNotificationHandler(service *notification.Service, store postgres.NotificationStore) *NotificationHandler {
	return &NotificationHandler{service: service, store: store}
}

// sendRequest — тело запроса POST /v1/notifications.
type sendRequest struct {
	IdempotencyKey string         `json:"idempotency_key"`
	UserID         string         `json:"user_id" validate:"required"`
	Type           string         `json:"type" validate:"required"`
	Priority       string         `json:"priority"`
	Channels       []string       `json:"channels"`
	TemplateID     *string        `json:"template_id"`
	Data           map[string]any `json:"data"`
	ScheduledAt    *time.Time     `json:"schedule_at"`
	To             string         `json:"to"`
	Subject        string         `json:"subject"`
	BodyHTML       string         `json:"body_html"`
	BodyText       string         `json:"body_text"`
}

// Send обрабатывает POST /v1/notifications.
func (h *NotificationHandler) Send(w http.ResponseWriter, r *http.Request) {
	var req sendRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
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
		writeError(w, http.StatusInternalServerError, "send failed")
		return
	}

	writeJSON(w, http.StatusAccepted, map[string]any{
		"notification_id": resp.NotificationID,
		"status":          string(resp.Status),
		"channels":        resp.Channels,
		"created_at":      time.Now().UTC(),
	})
}

// Get обрабатывает GET /v1/notifications/{id}.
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

	writeJSON(w, http.StatusOK, map[string]any{
		"notification_id": notif.ID,
		"user_id":         notif.UserID,
		"type":            notif.Type,
		"status":          string(notif.Status),
		"channels":        channels,
		"created_at":      notif.CreatedAt,
	})
}

// List обрабатывает GET /v1/notifications?user_id=...&limit=...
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

	writeJSON(w, http.StatusOK, map[string]any{
		"notifications": notifs,
		"count":         len(notifs),
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
