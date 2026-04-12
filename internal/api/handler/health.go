package handler

import (
	"context"
	"net/http"
	"time"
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

// Healthz всегда возвращает 200 — сервис жив.
func (h *HealthHandler) Healthz(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// Readyz проверяет зависимости и возвращает 200 если все доступны.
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
	writeJSON(w, status, map[string]any{"status": results})
}
