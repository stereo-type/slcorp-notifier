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

func (h *HealthHandler) Live(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, dto.HealthResponse{Status: "ok"})
}

func (h *HealthHandler) Ready(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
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
	writeJSON(w, status, dto.ReadyResponse{Status: results})
}
