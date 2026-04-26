package handler

import (
	"context"
	"encoding/json"
	"net/http"

	"notifier/internal/core/auth"
	"notifier/internal/domain"

	"github.com/go-chi/chi/v5"
)

type clientStore interface {
	Create(ctx context.Context, c *domain.Client) error
	List(ctx context.Context) ([]*domain.Client, error)
	Revoke(ctx context.Context, id string) error
}

type AdminHandler struct {
	store clientStore
}

func NewAdminHandler(store clientStore) *AdminHandler {
	return &AdminHandler{store: store}
}

var validScopes = map[string]struct{}{
	"notifications:write": {},
	"notifications:read":  {},
	"bulk:write":          {},
	"templates:write":     {},
	"templates:read":      {},
	"preferences:write":   {},
	"preferences:read":    {},
	"attachments:write":   {},
	"contacts:read":       {},
	"contacts:write":      {},
}

// createClientRequest godoc
// @Description Допустимые значения scopes: notifications:write, notifications:read, bulk:write, templates:write, templates:read, preferences:write, preferences:read, attachments:write
// @example {"client_id":"my-service","client_secret":"supersecret","name":"My Service","scopes":["notifications:write","notifications:read"]}
type createClientRequest struct {
	ClientID     string   `json:"client_id"     example:"my-service"`
	ClientSecret string   `json:"client_secret" example:"supersecret"`
	Name         string   `json:"name"          example:"My Service"`
	Scopes       []string `json:"scopes"        example:"notifications:write,notifications:read"`
}

type createClientResponse struct {
	ID       string   `json:"id"`
	ClientID string   `json:"client_id"`
	Name     string   `json:"name"`
	Scopes   []string `json:"scopes"`
}

// Create godoc
// @Summary Создать OAuth2 клиента
// @Tags admin
// @Accept json
// @Produce json
// @Param request body createClientRequest true "Данные клиента"
// @Success 201 {object} createClientResponse
// @Failure 400 {object} dto.ErrorResponse
// @Security AdminKey
// @Router /v1/admin/clients [post]
func (h *AdminHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req createClientRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.ClientID == "" || req.ClientSecret == "" || req.Name == "" {
		writeError(w, http.StatusBadRequest, "client_id, client_secret and name are required")
		return
	}
	if len(req.Scopes) == 0 {
		writeError(w, http.StatusBadRequest, "at least one scope is required")
		return
	}
	for _, s := range req.Scopes {
		if _, ok := validScopes[s]; !ok {
			writeError(w, http.StatusBadRequest, "unknown scope: "+s)
			return
		}
	}

	hash, err := auth.HashSecret(req.ClientSecret)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	client := &domain.Client{
		ClientID:         req.ClientID,
		ClientSecretHash: hash,
		Name:             req.Name,
		Scopes:           req.Scopes,
	}
	if err := h.store.Create(r.Context(), client); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create client")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(createClientResponse{
		ID:       client.ID,
		ClientID: client.ClientID,
		Name:     client.Name,
		Scopes:   client.Scopes,
	})
}

// List godoc
// @Summary Список OAuth2 клиентов
// @Tags admin
// @Produce json
// @Success 200 {array} createClientResponse
// @Security AdminKey
// @Router /v1/admin/clients [get]
func (h *AdminHandler) List(w http.ResponseWriter, r *http.Request) {
	clients, err := h.store.List(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list clients")
		return
	}

	resp := make([]createClientResponse, 0, len(clients))
	for _, c := range clients {
		resp = append(resp, createClientResponse{
			ID:       c.ID,
			ClientID: c.ClientID,
			Name:     c.Name,
			Scopes:   c.Scopes,
		})
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

// Revoke godoc
// @Summary Отозвать OAuth2 клиента
// @Tags admin
// @Param id path string true "Client UUID"
// @Success 204
// @Failure 500 {object} dto.ErrorResponse
// @Security AdminKey
// @Router /v1/admin/clients/{id} [delete]
func (h *AdminHandler) Revoke(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := h.store.Revoke(r.Context(), id); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to revoke client")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
