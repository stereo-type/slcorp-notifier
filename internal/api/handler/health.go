package handler

import (
	"context"
	"net/http"
	"time"

	"notifier/internal/api/dto"
)

// Checker — интерфейс для проверки готовности зависимостей.
type Checker interface {
	Ping(ctx context.Context) error
}

// HealthHandler обрабатывает /healthz и /readyz.
type HealthHandler struct {
	checkers map[string]Checker
}

// NewHealthHandler создаёт handler. checkers — зависимости для /readyz.
func NewHealthHandler(checkers map[string]Checker) *HealthHandler {
	return &HealthHandler{checkers: checkers}
}

// Healthz godoc
// @Summary Проверка живости сервиса
// @Description Всегда возвращает 200 OK — сервис жив.
// @Tags health
// @Produce json
// @Success 200 {object} dto.HealthResponse
// @Router /healthz [get]
func (h *HealthHandler) Healthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, dto.HealthResponse{Status: "ok"})
}

// Readyz проверяет зависимости и возвращает 200 если все доступны.
// Readyz godoc
// @Summary Проверка готовности зависимостей
// @Description Проверяет Postgres и Redis. Возвращает 200 если все OK, иначе 503.
// @Tags health
// @Produce json
// @Success 200 {object} dto.ReadyResponse
// @Failure 503 {object} dto.ReadyResponse
// @Router /readyz [get]
func (h *HealthHandler) Readyz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()

	results := make(map[string]string)
	allOK := true

	for name, checker := range h.checkers {
		if err := checker.Ping(ctx); err != nil {
			results[name] = "unavailable: " + err.Error()
			allOK = false
		} else {
			results[name] = "ok"
		}
	}

	status := http.StatusOK
	if !allOK {
		status = http.StatusServiceUnavailable
	}
	writeJSON(w, status, dto.ReadyResponse{Status: results})
}
