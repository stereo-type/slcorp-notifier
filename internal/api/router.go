package api

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.uber.org/zap"

	httpSwagger "github.com/swaggo/http-swagger"

	"notifier/internal/api/handler"
	"notifier/internal/api/middleware"
	"notifier/internal/infra/telemetry"
)

// NewRouter собирает chi router со всеми маршрутами и middleware.
func NewRouter(
	apiKey string,
	logger *zap.Logger,
	metrics *telemetry.Metrics,
	notifHandler *handler.NotificationHandler,
	healthHandler *handler.HealthHandler,
	wsHandler *handler.WebSocketHandler,
	prefsHandler *handler.PreferencesHandler,
	templateHandler *handler.TemplateHandler,
	attachmentHandler *handler.AttachmentHandler,
	bulkHandler *handler.BulkHandler,
) http.Handler {
	r := chi.NewRouter()

	// Глобальные middleware
	r.Use(chimiddleware.Recoverer)
	r.Use(middleware.Tracing)
	r.Use(middleware.RequestID)
	r.Use(middleware.Logger(logger))
	r.Use(middleware.Metrics(metrics))

	// Health endpoints — без авторизации
	r.Get("/healthz", healthHandler.Healthz)
	r.Get("/readyz", healthHandler.Readyz)

	// Metrics endpoint — без авторизации
	r.Handle("/metrics", promhttp.Handler())

	// Swagger UI — без авторизации
	r.Get("/api/doc/*", httpSwagger.Handler(
		httpSwagger.URL("http://localhost:8087/docs/swagger.json"), // путь к spec
		httpSwagger.DeepLinking(true),
		httpSwagger.DocExpansion("none"),
		httpSwagger.DomID("swagger-ui"),
	))

	// Docs spec — без авторизации
	r.Get("/docs/*", func(w http.ResponseWriter, r *http.Request) {
		http.StripPrefix("/docs/", http.FileServer(http.Dir("./docs"))).ServeHTTP(w, r)
	})

	// API v1 — с авторизацией
	r.Group(func(r chi.Router) {
		r.Use(middleware.APIKeyAuth(apiKey))

		r.Post("/v1/notifications", notifHandler.Send)
		r.Get("/v1/notifications", notifHandler.List)
		r.Get("/v1/notifications/{id}", notifHandler.Get)
		r.Get("/v1/ws", wsHandler.Connect)

		r.Get("/v1/preferences/{user_id}", prefsHandler.Get)
		r.Put("/v1/preferences/{user_id}", prefsHandler.Upsert)

		r.Get("/v1/templates", templateHandler.List)
		r.Post("/v1/templates", templateHandler.Create)
		r.Get("/v1/templates/{id}", templateHandler.GetByID)
		r.Put("/v1/templates/{id}", templateHandler.Update)
		r.Delete("/v1/templates/{id}", templateHandler.Delete)
		r.Post("/v1/templates/{id}/preview", templateHandler.Preview)

		r.Post("/v1/attachments/presign", attachmentHandler.Presign)

		r.Post("/v1/notifications/bulk", bulkHandler.SendBulk)
		r.Get("/v1/notifications/bulk/{bulk_id}", bulkHandler.GetBulkStatus)
	})

	return r
}
