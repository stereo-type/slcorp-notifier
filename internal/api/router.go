package api

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.uber.org/zap"
	"notification-service/internal/api/handler"
	"notification-service/internal/api/middleware"
)

// NewRouter собирает chi router со всеми маршрутами и middleware.
func NewRouter(
	apiKey string,
	logger *zap.Logger,
	notifHandler *handler.NotificationHandler,
	healthHandler *handler.HealthHandler,
) http.Handler {
	r := chi.NewRouter()

	// Глобальные middleware
	r.Use(chimiddleware.Recoverer)
	r.Use(middleware.RequestID)
	r.Use(middleware.Logger(logger))

	// Health endpoints — без авторизации
	r.Get("/healthz", healthHandler.Healthz)
	r.Get("/readyz", healthHandler.Readyz)

	// Metrics endpoint — без авторизации
	r.Handle("/metrics", promhttp.Handler())

	// API v1 — с авторизацией
	r.Group(func(r chi.Router) {
		r.Use(middleware.APIKeyAuth(apiKey))

		r.Post("/v1/notifications", notifHandler.Send)
		r.Get("/v1/notifications", notifHandler.List)
		r.Get("/v1/notifications/{id}", notifHandler.Get)
	})

	return r
}
