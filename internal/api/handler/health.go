package handler

import (
	"context"
	"net/http"
	"time"

	"remarka/internal/api/dto"
)

type Checker interface {
	Ping(ctx context.Context) error
}

type HealthHandler struct {
	checkers map[string]Checker
}

func NewHealthHandler(checkers map[string]Checker) *HealthHandler {
	return &HealthHandler{checkers: checkers}
}

func (h *HealthHandler) LiveStatus() dto.HealthResponse {
	return dto.HealthResponse{Status: "ok"}
}

func (h *HealthHandler) ReadyStatus(ctx context.Context) (dto.ReadyResponse, int) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	results := make(map[string]string, len(h.checkers))
	allOK := true

	for name, checker := range h.checkers {
		if err := checker.Ping(ctx); err != nil {
			results[name] = "unavailable: " + err.Error()
			allOK = false
			continue
		}
		results[name] = "ok"
	}

	if len(results) == 0 {
		results["app"] = "ok"
	}

	status := http.StatusOK
	if !allOK {
		status = http.StatusServiceUnavailable
	}
	return dto.ReadyResponse{Status: results}, status
}

func (h *HealthHandler) Live(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, h.LiveStatus())
}

func (h *HealthHandler) Ready(w http.ResponseWriter, r *http.Request) {
	body, status := h.ReadyStatus(r.Context())
	writeJSON(w, status, body)
}
