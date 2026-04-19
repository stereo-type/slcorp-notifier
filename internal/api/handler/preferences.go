package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"notifier/internal/api/dto"
	"notifier/internal/domain"
)

// PreferencesStore — хранилище пользовательских настроек.
type PreferencesStore interface {
	UpsertUserPreference(ctx context.Context, p *domain.UserPreference) error
	GetPreferencesByUserID(ctx context.Context, userID string) ([]*domain.UserPreference, error)
	UpsertQuietHours(ctx context.Context, qh *domain.QuietHours) error
	GetQuietHours(ctx context.Context, userID string) (*domain.QuietHours, error)
	UpsertOptOut(ctx context.Context, o *domain.OptOut) error
	GetOptOutsByUserID(ctx context.Context, userID string) ([]*domain.OptOut, error)
	DeleteOptOut(ctx context.Context, userID, typePattern string) error
}

// PreferencesHandler обрабатывает запросы настроек пользователей.
type PreferencesHandler struct {
	store PreferencesStore
}

// NewPreferencesHandler создаёт PreferencesHandler.
func NewPreferencesHandler(store PreferencesStore) *PreferencesHandler {
	return &PreferencesHandler{store: store}
}

// Get обрабатывает GET /v1/preferences/{user_id}.
// Get godoc
// @Summary Получить настройки пользователя
// @Description Возвращает настройки каналов, тихие часы и список отписок.
// @Tags preferences
// @Produce json
// @Param user_id path string true "ID пользователя"
// @Success 200 {object} dto.PreferencesResponse
// @Failure 400 {object} dto.ErrorResponse
// @Failure 500 {object} dto.ErrorResponse
// @Security BearerAuth
// @Router /v1/preferences/{user_id} [get]
func (h *PreferencesHandler) Get(w http.ResponseWriter, r *http.Request) {
	userID := chi.URLParam(r, "user_id")
	if userID == "" {
		writeError(w, http.StatusBadRequest, "user_id is required")
		return
	}

	prefs, err := h.store.GetPreferencesByUserID(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "fetch preferences failed")
		return
	}

	qh, err := h.store.GetQuietHours(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "fetch quiet hours failed")
		return
	}

	optOuts, err := h.store.GetOptOutsByUserID(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "fetch opt-outs failed")
		return
	}

	resp := buildPreferencesResponse(userID, prefs, qh, optOuts)
	writeJSON(w, http.StatusOK, resp)
}

// Upsert обрабатывает PUT /v1/preferences/{user_id}.
// Upsert godoc
// @Summary Обновить настройки пользователя
// @Description Upsert каналов, тихих часов и отписок.
// @Tags preferences
// @Accept json
// @Produce json
// @Param user_id path string true "ID пользователя"
// @Param request body dto.UpsertPreferencesRequest true "Настройки"
// @Success 200 {object} dto.PreferencesResponse
// @Failure 400 {object} dto.ErrorResponse
// @Failure 500 {object} dto.ErrorResponse
// @Security BearerAuth
// @Router /v1/preferences/{user_id} [put]
func (h *PreferencesHandler) Upsert(w http.ResponseWriter, r *http.Request) {
	userID := chi.URLParam(r, "user_id")
	if userID == "" {
		writeError(w, http.StatusBadRequest, "user_id is required")
		return
	}

	var req dto.UpsertPreferencesRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}

	ctx := r.Context()

	// Upsert channel preferences
	for _, rule := range req.Channels {
		if rule.TypePattern == "" || len(rule.Channels) == 0 {
			writeError(w, http.StatusBadRequest, "type_pattern and channels are required for each rule")
			return
		}
		channels := make([]domain.Channel, len(rule.Channels))
		for i, ch := range rule.Channels {
			channels[i] = domain.Channel(ch)
		}
		p := &domain.UserPreference{
			ID:          uuid.NewString(),
			UserID:      userID,
			TypePattern: rule.TypePattern,
			Channels:    channels,
		}
		if err := h.store.UpsertUserPreference(ctx, p); err != nil {
			writeError(w, http.StatusInternalServerError, "upsert preference failed")
			return
		}
	}

	// Upsert quiet hours
	if req.QuietHours != nil {
		qh := &domain.QuietHours{
			UserID:    userID,
			Enabled:   req.QuietHours.Enabled,
			Timezone:  req.QuietHours.Timezone,
			StartTime: req.QuietHours.StartTime,
			EndTime:   req.QuietHours.EndTime,
		}
		if err := h.store.UpsertQuietHours(ctx, qh); err != nil {
			writeError(w, http.StatusInternalServerError, "upsert quiet hours failed")
			return
		}
	}

	// Upsert opt-outs
	for _, pattern := range req.OptOuts {
		o := &domain.OptOut{
			UserID:      userID,
			TypePattern: pattern,
		}
		if err := h.store.UpsertOptOut(ctx, o); err != nil {
			writeError(w, http.StatusInternalServerError, "upsert opt-out failed")
			return
		}
	}

	// Return updated preferences
	prefs, err := h.store.GetPreferencesByUserID(ctx, userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "fetch preferences failed")
		return
	}

	qh, err := h.store.GetQuietHours(ctx, userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "fetch quiet hours failed")
		return
	}

	optOuts, err := h.store.GetOptOutsByUserID(ctx, userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "fetch opt-outs failed")
		return
	}

	resp := buildPreferencesResponse(userID, prefs, qh, optOuts)
	writeJSON(w, http.StatusOK, resp)
}

// buildPreferencesResponse конструирует ответ из доменных объектов.
func buildPreferencesResponse(
	userID string,
	prefs []*domain.UserPreference,
	qh *domain.QuietHours,
	optOuts []*domain.OptOut,
) dto.PreferencesResponse {
	rules := make([]dto.PreferenceRule, 0, len(prefs))
	updatedAt := time.Time{}
	for _, p := range prefs {
		chs := make([]string, len(p.Channels))
		for i, ch := range p.Channels {
			chs[i] = string(ch)
		}
		rules = append(rules, dto.PreferenceRule{
			TypePattern: p.TypePattern,
			Channels:    chs,
		})
		if p.UpdatedAt.After(updatedAt) {
			updatedAt = p.UpdatedAt
		}
	}

	var qhDTO *dto.QuietHoursDTO
	if qh != nil {
		qhDTO = &dto.QuietHoursDTO{
			Enabled:   qh.Enabled,
			Timezone:  qh.Timezone,
			StartTime: qh.StartTime,
			EndTime:   qh.EndTime,
		}
		if qh.UpdatedAt.After(updatedAt) {
			updatedAt = qh.UpdatedAt
		}
	}

	optOutPatterns := make([]string, 0, len(optOuts))
	for _, o := range optOuts {
		optOutPatterns = append(optOutPatterns, o.TypePattern)
	}

	if updatedAt.IsZero() {
		updatedAt = time.Now().UTC()
	}

	return dto.PreferencesResponse{
		UserID:     userID,
		Channels:   rules,
		QuietHours: qhDTO,
		OptOuts:    optOutPatterns,
		UpdatedAt:  updatedAt,
	}
}
