package api

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	httpSwagger "github.com/swaggo/http-swagger"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.uber.org/zap"

	"notifier/internal/api/handler"
	"notifier/internal/api/middleware"
	"notifier/internal/core/auth"
	"notifier/internal/infra/profiler"
	"notifier/internal/infra/telemetry"
)

// NewRouter собирает chi router со всеми маршрутами и middleware.
func NewRouter(
	authSvc *auth.Service,
	adminKey string,
	logger *zap.Logger,
	metrics *telemetry.Metrics,
	profilerHandler *profiler.Handler,
	authHandler *handler.AuthHandler,
	adminHandler *handler.AdminHandler,
	notifHandler *handler.NotificationHandler,
	healthHandler *handler.HealthHandler,
	wsHandler *handler.WebSocketHandler,
	prefsHandler *handler.PreferencesHandler,
	templateHandler *handler.TemplateHandler,
	attachmentHandler *handler.AttachmentHandler,
	bulkHandler *handler.BulkHandler,
	contactHandler *handler.ContactHandler,
	telegramWebhook *handler.TelegramWebhookHandler,
) http.Handler {
	r := chi.NewRouter()

	// Глобальные middleware
	r.Use(chimiddleware.Recoverer)
	r.Use(middleware.RequestID)
	r.Use(middleware.Logger(logger))
	r.Use(middleware.Metrics(metrics))

	// Публичные эндпоинты
	r.Get("/healthz", healthHandler.Healthz)
	r.Get("/readyz", healthHandler.Readyz)
	r.Post("/telegram/webhook", telegramWebhook.Handle)
	r.Handle("/metrics", promhttp.Handler())
	r.Handle("/debug/profiler", profilerHandler)
	r.Handle("/debug/profiler/*", profilerHandler)
	r.Get("/api/doc/*", httpSwagger.Handler(
		httpSwagger.URL("http://localhost:8087/docs/swagger.json"),
		httpSwagger.DeepLinking(true),
		httpSwagger.DocExpansion("none"),
		httpSwagger.DomID("swagger-ui"),
	))
	r.Get("/docs/*", func(w http.ResponseWriter, r *http.Request) {
		http.StripPrefix("/docs/", http.FileServer(http.Dir("./docs"))).ServeHTTP(w, r)
	})

	// OAuth token — публичный
	r.Post("/v1/oauth/token", authHandler.Token)

	// Admin — статический ключ
	r.Group(func(r chi.Router) {
		r.Use(middleware.AdminKeyAuth(adminKey))
		r.Post("/v1/admin/clients", adminHandler.Create)
		r.Get("/v1/admin/clients", adminHandler.List)
		r.Delete("/v1/admin/clients/{id}", adminHandler.Revoke)
	})

	// API v1 — JWT авторизация + scope per route
	r.Group(func(r chi.Router) {
		r.Use(middleware.JWTAuth(authSvc))

		r.With(middleware.RequireScope("notifications:write")).Post("/v1/notifications", notifHandler.Send)
		r.With(middleware.RequireScope("notifications:read")).Get("/v1/notifications", notifHandler.List)
		r.With(middleware.RequireScope("notifications:read")).Get("/v1/notifications/{id}", notifHandler.Get)
		r.With(middleware.RequireScope("notifications:read")).Get("/v1/ws", wsHandler.Connect)

		r.With(middleware.RequireScope("preferences:read")).Get("/v1/preferences/{user_id}", prefsHandler.Get)
		r.With(middleware.RequireScope("preferences:write")).Put("/v1/preferences/{user_id}", prefsHandler.Upsert)

		r.With(middleware.RequireScope("templates:read")).Get("/v1/templates", templateHandler.List)
		r.With(middleware.RequireScope("templates:write")).Post("/v1/templates", templateHandler.Create)
		r.With(middleware.RequireScope("templates:read")).Get("/v1/templates/{id}", templateHandler.GetByID)
		r.With(middleware.RequireScope("templates:write")).Put("/v1/templates/{id}", templateHandler.Update)
		r.With(middleware.RequireScope("templates:write")).Delete("/v1/templates/{id}", templateHandler.Delete)
		r.With(middleware.RequireScope("templates:read")).Post("/v1/templates/{id}/preview", templateHandler.Preview)

		r.With(middleware.RequireScope("attachments:write")).Post("/v1/attachments/presign", attachmentHandler.Presign)

		r.With(middleware.RequireScope("bulk:write")).Post("/v1/notifications/bulk", bulkHandler.SendBulk)
		r.With(middleware.RequireScope("notifications:read")).Get("/v1/notifications/bulk/{bulk_id}", bulkHandler.GetBulkStatus)

		r.With(middleware.RequireScope("contacts:write")).Post("/v1/contacts", contactHandler.Create)
		r.With(middleware.RequireScope("contacts:read")).Get("/v1/contacts", contactHandler.List)
		r.With(middleware.RequireScope("contacts:write")).Delete("/v1/contacts/{id}", contactHandler.Delete)
		r.With(middleware.RequireScope("contacts:write")).Post("/v1/contacts/telegram/link", contactHandler.GenerateLink)
	})

	return otelhttp.NewHandler(r, "notifier-http",
		otelhttp.WithSpanNameFormatter(func(_ string, req *http.Request) string {
			return req.Method + " " + req.URL.Path
		}),
	)
}
