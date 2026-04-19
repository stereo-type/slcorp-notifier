package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"notifier/internal/api/dto"
	"notifier/internal/core/template"
	"notifier/internal/domain"
)

// TemplateStore — хранилище шаблонов.
type TemplateStore interface {
	CreateTemplate(ctx context.Context, t *domain.Template) error
	GetTemplateByID(ctx context.Context, id uuid.UUID) (*domain.Template, error)
	ListTemplates(ctx context.Context) ([]*domain.Template, error)
	UpdateTemplate(ctx context.Context, t *domain.Template) error
	DeleteTemplate(ctx context.Context, id uuid.UUID) error
}

// TemplateHandler обрабатывает HTTP запросы шаблонов.
type TemplateHandler struct {
	store    TemplateStore
	renderer *template.Renderer
}

// NewTemplateHandler создаёт TemplateHandler.
func NewTemplateHandler(store TemplateStore, renderer *template.Renderer) *TemplateHandler {
	return &TemplateHandler{store: store, renderer: renderer}
}

// List обрабатывает GET /v1/templates.
// @Summary Список шаблонов
// @Tags templates
// @Produce json
// @Success 200 {object} dto.ListTemplatesResponse
// @Failure 500 {object} dto.ErrorResponse
// @Security BearerAuth
// @Router /v1/templates [get]
func (h *TemplateHandler) List(w http.ResponseWriter, r *http.Request) {
	templates, err := h.store.ListTemplates(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "fetch templates failed")
		return
	}

	items := make([]dto.TemplateResponse, 0, len(templates))
	for _, t := range templates {
		items = append(items, toTemplateDTO(t))
	}

	writeJSON(w, http.StatusOK, dto.ListTemplatesResponse{
		Templates: items,
		Count:     len(items),
	})
}

// Create обрабатывает POST /v1/templates.
// @Summary Создать шаблон
// @Tags templates
// @Accept json
// @Produce json
// @Param request body dto.CreateTemplateRequest true "Данные шаблона"
// @Success 201 {object} dto.TemplateResponse
// @Failure 400 {object} dto.ErrorResponse
// @Failure 500 {object} dto.ErrorResponse
// @Security BearerAuth
// @Router /v1/templates [post]
func (h *TemplateHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req dto.CreateTemplateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}
	if err := validate.Struct(&req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	now := time.Now().UTC()
	t := &domain.Template{
		ID:        uuid.New(),
		Name:      req.Name,
		Type:      req.Type,
		Channel:   domain.Channel(req.Channel),
		Version:   1,
		Subject:   req.Subject,
		BodyHTML:  req.BodyHTML,
		BodyText:  req.BodyText,
		Variables: req.Variables,
		IsActive:  true,
		CreatedAt: now,
		UpdatedAt: now,
	}

	if err := h.store.CreateTemplate(r.Context(), t); err != nil {
		writeError(w, http.StatusInternalServerError, "create template failed")
		return
	}

	writeJSON(w, http.StatusCreated, toTemplateDTO(t))
}

// GetByID обрабатывает GET /v1/templates/{id}.
// @Summary Получить шаблон по ID
// @Tags templates
// @Produce json
// @Param id path string true "UUID шаблона"
// @Success 200 {object} dto.TemplateResponse
// @Failure 400 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Failure 500 {object} dto.ErrorResponse
// @Security BearerAuth
// @Router /v1/templates/{id} [get]
func (h *TemplateHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	id, err := parseTemplateID(w, r)
	if err != nil {
		return
	}

	t, err := h.store.GetTemplateByID(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "fetch template failed")
		return
	}
	if t == nil {
		writeError(w, http.StatusNotFound, "template not found")
		return
	}

	writeJSON(w, http.StatusOK, toTemplateDTO(t))
}

// Update обрабатывает PUT /v1/templates/{id} — создаёт новую версию (version+1).
// @Summary Обновить шаблон (создаёт новую версию)
// @Tags templates
// @Accept json
// @Produce json
// @Param id path string true "UUID шаблона"
// @Param request body dto.UpdateTemplateRequest true "Данные шаблона"
// @Success 200 {object} dto.TemplateResponse
// @Failure 400 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Failure 500 {object} dto.ErrorResponse
// @Security BearerAuth
// @Router /v1/templates/{id} [put]
func (h *TemplateHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, err := parseTemplateID(w, r)
	if err != nil {
		return
	}

	var req dto.UpdateTemplateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}
	if err := validate.Struct(&req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	// Fetch the existing template to get the current version.
	existing, err := h.store.GetTemplateByID(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "fetch template failed")
		return
	}
	if existing == nil {
		writeError(w, http.StatusNotFound, "template not found")
		return
	}

	updated := &domain.Template{
		ID:        id,
		Name:      req.Name,
		Type:      req.Type,
		Channel:   domain.Channel(req.Channel),
		Version:   existing.Version + 1,
		Subject:   req.Subject,
		BodyHTML:  req.BodyHTML,
		BodyText:  req.BodyText,
		Variables: req.Variables,
		IsActive:  true,
	}

	if err := h.store.UpdateTemplate(r.Context(), updated); err != nil {
		writeError(w, http.StatusInternalServerError, "update template failed")
		return
	}

	writeJSON(w, http.StatusOK, toTemplateDTO(updated))
}

// Delete обрабатывает DELETE /v1/templates/{id} — мягкое удаление (is_active=false).
// @Summary Удалить шаблон (soft delete)
// @Tags templates
// @Produce json
// @Param id path string true "UUID шаблона"
// @Success 204
// @Failure 400 {object} dto.ErrorResponse
// @Failure 500 {object} dto.ErrorResponse
// @Security BearerAuth
// @Router /v1/templates/{id} [delete]
func (h *TemplateHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, err := parseTemplateID(w, r)
	if err != nil {
		return
	}

	if err := h.store.DeleteTemplate(r.Context(), id); err != nil {
		writeError(w, http.StatusInternalServerError, "delete template failed")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// Preview обрабатывает POST /v1/templates/{id}/preview.
// @Summary Предпросмотр шаблона с тестовыми данными
// @Tags templates
// @Accept json
// @Produce json
// @Param id path string true "UUID шаблона"
// @Param request body dto.PreviewTemplateRequest true "Тестовые данные"
// @Success 200 {object} dto.PreviewTemplateResponse
// @Failure 400 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Failure 500 {object} dto.ErrorResponse
// @Security BearerAuth
// @Router /v1/templates/{id}/preview [post]
func (h *TemplateHandler) Preview(w http.ResponseWriter, r *http.Request) {
	id, err := parseTemplateID(w, r)
	if err != nil {
		return
	}

	var req dto.PreviewTemplateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}

	t, err := h.store.GetTemplateByID(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "fetch template failed")
		return
	}
	if t == nil {
		writeError(w, http.StatusNotFound, "template not found")
		return
	}

	subject, bodyHTML, bodyText, err := h.renderer.Render(t, req.Data)
	if err != nil {
		writeError(w, http.StatusBadRequest, "render failed: "+err.Error())
		return
	}

	writeJSON(w, http.StatusOK, dto.PreviewTemplateResponse{
		Subject:  subject,
		BodyHTML: bodyHTML,
		BodyText: bodyText,
	})
}

// --- helpers ---

func parseTemplateID(w http.ResponseWriter, r *http.Request) (uuid.UUID, error) {
	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid template id")
		return uuid.UUID{}, err
	}
	return id, nil
}

func toTemplateDTO(t *domain.Template) dto.TemplateResponse {
	return dto.TemplateResponse{
		ID:        t.ID.String(),
		Name:      t.Name,
		Type:      t.Type,
		Channel:   string(t.Channel),
		Version:   t.Version,
		Subject:   t.Subject,
		BodyHTML:  t.BodyHTML,
		BodyText:  t.BodyText,
		Variables: t.Variables,
		IsActive:  t.IsActive,
		CreatedAt: t.CreatedAt,
		UpdatedAt: t.UpdatedAt,
	}
}
