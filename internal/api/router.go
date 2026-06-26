package api

import (
	"encoding/json"
	"html/template"
	"net/http"

	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.uber.org/zap"

	"remarka/internal/api/dto"
	"remarka/internal/api/handler"
	"remarka/internal/api/middleware"
	"remarka/internal/infra/profiler"
	"remarka/internal/infra/telemetry"
)

type RouterDeps struct {
	Logger          *zap.Logger
	Metrics         *telemetry.Metrics
	Health          *handler.HealthHandler
	ProfilerHandler *profiler.Handler
	DocsPath        string
}

func NewRouter(deps RouterDeps) http.Handler {
	r := chi.NewRouter()

	r.Use(chimiddleware.Recoverer)
	r.Use(middleware.RequestID)
	r.Use(middleware.Tracing)
	r.Use(middleware.Logger(deps.Logger))
	r.Use(middleware.Metrics(deps.Metrics))

	r.Get("/health/live", deps.Health.Live)
	r.Get("/health/ready", deps.Health.Ready)
	r.Get("/healthz", deps.Health.Live)
	r.Get("/readyz", deps.Health.Ready)
	r.Handle("/metrics", promhttp.Handler())

	if deps.ProfilerHandler != nil {
		r.Handle("/debug/profiler", deps.ProfilerHandler)
		r.Handle("/debug/profiler/*", deps.ProfilerHandler)
	}

	r.Get("/api/openapi.yaml", serveOpenAPI(deps.DocsPath))
	r.Get("/api/docs", serveDocs)
	r.Get("/v1", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, dto.AppInfoResponse{Name: "remarka", Version: "0.1.0", Status: "skeleton"})
	})

	return otelhttp.NewHandler(r, "remarka-http")
}

func serveOpenAPI(path string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
		http.ServeFile(w, r, path)
	}
}

func serveDocs(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = docsPage.Execute(w, nil)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

var docsPage = template.Must(template.New("docs").Parse(`<!doctype html>
<html lang="ru">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1" />
  <title>Remarka API Docs</title>
  <style>
    body { margin: 0; font-family: Inter, system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif; color: #111827; background: #f8fafc; }
    main { max-width: 920px; margin: 48px auto; padding: 0 24px; }
    h1 { font-size: 28px; margin: 0 0 12px; }
    p { line-height: 1.6; color: #4b5563; }
    a { color: #2563eb; }
    .panel { background: white; border: 1px solid #e5e7eb; border-radius: 8px; padding: 20px; }
    code { background: #eef2ff; padding: 2px 6px; border-radius: 4px; }
  </style>
</head>
<body>
  <main>
    <h1>Remarka API</h1>
    <div class="panel">
      <p>OpenAPI specification is available at <a href="/api/openapi.yaml"><code>/api/openapi.yaml</code></a>.</p>
      <p>This skeleton intentionally keeps API docs static for now. After domain routes appear, wire Swagger UI, Scalar, or generated OpenAPI from handlers.</p>
    </div>
  </main>
</body>
</html>`))
