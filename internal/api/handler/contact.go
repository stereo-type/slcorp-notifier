package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"go.uber.org/zap"

	"notifier/internal/domain"
	"notifier/internal/storage/postgres"
)

// ContactStoreInterface — операции с контактами пользователей.
type ContactStoreInterface interface {
	Upsert(ctx context.Context, userID string, c domain.Contact) error
	ListByUserID(ctx context.Context, userID string) ([]postgres.UserContact, error)
	Delete(ctx context.Context, contactID, userID string) error
}

// LinkStoreInterface — операции с deep link токенами.
type LinkStoreInterface interface {
	Save(ctx context.Context, token, userID string, ttl time.Duration) error
}

// ContactHandler обрабатывает запросы к /v1/contacts.
type ContactHandler struct {
	store       ContactStoreInterface
	linkStore   LinkStoreInterface
	botUsername string
	logger      *zap.Logger
}

func NewContactHandler(store ContactStoreInterface, linkStore LinkStoreInterface, botUsername string, logger *zap.Logger) *ContactHandler {
	return &ContactHandler{store: store, linkStore: linkStore, botUsername: botUsername, logger: logger}
}

type createContactRequest struct {
	UserID string         `json:"user_id" validate:"required"`
	Type   string         `json:"type"    validate:"required"`
	Data   map[string]any `json:"data"`
}

// Create godoc
// @Summary Создать или обновить контакт пользователя
// @Tags contacts
// @Accept json
// @Produce json
// @Param request body createContactRequest true "Данные контакта"
// @Success 201
// @Failure 400 {object} dto.ErrorResponse
// @Failure 422 {object} dto.ErrorResponse
// @Security BearerAuth
// @Router /v1/contacts [post]
func (h *ContactHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req createContactRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.UserID == "" {
		writeError(w, http.StatusBadRequest, "user_id is required")
		return
	}

	contact, err := parseContactFromRequest(req.Type, req.Data)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	if err := contact.Validate(); err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}

	if err := h.store.Upsert(r.Context(), req.UserID, contact); err != nil {
		h.logger.Error("upsert contact", zap.Error(err))
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	w.WriteHeader(http.StatusCreated)
}

// List godoc
// @Summary Список контактов пользователя
// @Tags contacts
// @Produce json
// @Param user_id query string true "ID пользователя"
// @Success 200
// @Security BearerAuth
// @Router /v1/contacts [get]
func (h *ContactHandler) List(w http.ResponseWriter, r *http.Request) {
	userID := r.URL.Query().Get("user_id")
	if userID == "" {
		writeError(w, http.StatusBadRequest, "user_id is required")
		return
	}

	contacts, err := h.store.ListByUserID(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	type item struct {
		ID      string `json:"id"`
		Type    string `json:"type"`
		Address string `json:"address"`
	}

	result := make([]item, 0, len(contacts))
	for _, uc := range contacts {
		result = append(result, item{
			ID:      uc.ID,
			Type:    string(uc.Contact.Type()),
			Address: uc.Contact.PrimaryAddress(),
		})
	}

	writeJSON(w, http.StatusOK, result)
}

// Delete godoc
// @Summary Удалить контакт
// @Tags contacts
// @Param id path string true "Contact ID"
// @Param user_id query string true "ID пользователя"
// @Success 204
// @Failure 404 {object} dto.ErrorResponse
// @Security BearerAuth
// @Router /v1/contacts/{id} [delete]
func (h *ContactHandler) Delete(w http.ResponseWriter, r *http.Request) {
	contactID := chi.URLParam(r, "id")
	if contactID == "" {
		writeError(w, http.StatusBadRequest, "missing contact id")
		return
	}
	userID := r.URL.Query().Get("user_id")
	if userID == "" {
		writeError(w, http.StatusBadRequest, "user_id is required")
		return
	}

	if err := h.store.Delete(r.Context(), contactID, userID); err != nil {
		writeError(w, http.StatusNotFound, "contact not found")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

type generateLinkRequest struct {
	UserID string `json:"user_id"`
}

// GenerateLink создаёт Telegram deep link для привязки chat_id.
// @Summary Сгенерировать Telegram deep link
// @Tags contacts
// @Accept json
// @Produce json
// @Param request body generateLinkRequest true "ID пользователя"
// @Success 200
// @Security BearerAuth
// @Router /v1/contacts/telegram/link [post]
func (h *ContactHandler) GenerateLink(w http.ResponseWriter, r *http.Request) {
	var req generateLinkRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.UserID == "" {
		writeError(w, http.StatusBadRequest, "user_id is required")
		return
	}

	token := uuid.New().String()
	if err := h.linkStore.Save(r.Context(), token, req.UserID, 24*time.Hour); err != nil {
		h.logger.Error("save link token", zap.Error(err))
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	link := fmt.Sprintf("https://t.me/%s?start=%s", h.botUsername, token)
	writeJSON(w, http.StatusOK, map[string]string{"link": link})
}

func parseContactFromRequest(contactType string, data map[string]any) (domain.Contact, error) {
	switch domain.ContactType(contactType) {
	case domain.ContactTypeEmail:
		addr, _ := data["address"].(string)
		return &domain.EmailContact{Address: addr}, nil
	case domain.ContactTypePhone:
		num, _ := data["number"].(string)
		cc, _ := data["country_code"].(string)
		return &domain.PhoneContact{Number: num, CountryCode: cc}, nil
	case domain.ContactTypeTelegram:
		chatID, _ := data["chat_id"].(float64)
		username, _ := data["username"].(string)
		return &domain.TelegramContact{ChatID: int64(chatID), Username: username}, nil
	default:
		return nil, fmt.Errorf("unknown contact type: %s", contactType)
	}
}
