package api

import (
	"context"
	"net/http"
	httppprof "net/http/pprof"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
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
	"remarka/internal/modules/users"
)

type RouterDeps struct {
	Logger          *zap.Logger
	Metrics         *telemetry.Metrics
	Health          *handler.HealthHandler
	Users           users.Repository
	ProfilerStore   *profiler.Store
	ProfilerHandler *profiler.Handler
	ProfilerEnabled bool
}

type emptyInput struct{}

type healthOutput struct {
	Body dto.HealthResponse
}

type readyOutput struct {
	Status int `status:"200"`
	Body   dto.ReadyResponse
}

type appInfoOutput struct {
	Body dto.AppInfoResponse
}

func NewRouter(deps RouterDeps) http.Handler {
	r := chi.NewRouter()

	r.Use(chimiddleware.Recoverer)
	r.Use(middleware.RequestID)
	r.Use(middleware.Tracing)
	if deps.ProfilerStore != nil {
		r.Use(profiler.Middleware(deps.ProfilerStore))
	}
	r.Use(middleware.Logger(deps.Logger))
	r.Use(middleware.Metrics(deps.Metrics))

	r.Handle("/metrics", promhttp.Handler())

	if deps.ProfilerHandler != nil {
		r.Handle("/debug/profiler", deps.ProfilerHandler)
		r.Handle("/debug/profiler/*", deps.ProfilerHandler)
	}
	if deps.ProfilerEnabled {
		registerPprof(r)
	}

	api := humachi.New(r, humaConfig())
	registerOperations(api, deps.Health)
	users.RegisterAPI(api, deps.Users)

	return otelhttp.NewHandler(r, "remarka-http")
}

func humaConfig() huma.Config {
	config := huma.DefaultConfig("Remarka API", "0.1.0")
	config.Info.Description = "Generated API contract for Remarka backend."
	config.OpenAPIPath = "/api/openapi"
	config.DocsPath = "/api/docs"
	config.DocsRenderer = huma.DocsRendererScalar
	config.SchemasPath = "/api/schemas"
	config.Servers = []*huma.Server{{URL: "http://localhost:8080", Description: "Local development"}}
	config.Tags = []*huma.Tag{
		{Name: "System", Description: "Application metadata and bootstrap endpoints."},
		{Name: "Health", Description: "Liveness and readiness probes."},
		{Name: "Users", Description: "CRM users and staff accounts."},
	}
	return config
}

func registerOperations(api huma.API, health *handler.HealthHandler) {
	registerLive(api, health, "/health/live", false)
	registerLive(api, health, "/healthz", true)
	registerReady(api, health, "/health/ready", false)
	registerReady(api, health, "/readyz", true)
	registerAppInfo(api)
}

func registerLive(api huma.API, health *handler.HealthHandler, path string, hidden bool) {
	huma.Get(api, path, func(ctx context.Context, input *emptyInput) (*healthOutput, error) {
		return &healthOutput{Body: health.LiveStatus()}, nil
	}, func(op *huma.Operation) {
		op.OperationID = operationID(path, "live")
		op.Tags = []string{"Health"}
		op.Summary = "Liveness probe"
		op.Description = "Returns 200 when the API process is alive."
		op.Hidden = hidden
	})
}

func registerReady(api huma.API, health *handler.HealthHandler, path string, hidden bool) {
	huma.Get(api, path, func(ctx context.Context, input *emptyInput) (*readyOutput, error) {
		body, status := health.ReadyStatus(ctx)
		return &readyOutput{Status: status, Body: body}, nil
	}, func(op *huma.Operation) {
		op.OperationID = operationID(path, "ready")
		op.Tags = []string{"Health"}
		op.Summary = "Readiness probe"
		op.Description = "Checks runtime dependencies and returns 503 when at least one dependency is unavailable."
		op.Errors = []int{http.StatusServiceUnavailable}
		op.Hidden = hidden
	})
}

func registerAppInfo(api huma.API) {
	huma.Get(api, "/v1", func(ctx context.Context, input *emptyInput) (*appInfoOutput, error) {
		return &appInfoOutput{Body: dto.AppInfoResponse{Name: "remarka", Version: "0.1.0", Status: "skeleton"}}, nil
	}, func(op *huma.Operation) {
		op.OperationID = "getAppInfo"
		op.Tags = []string{"System"}
		op.Summary = "API root"
		op.Description = "Returns basic application metadata for smoke checks and clients."
	})
}

func operationID(path, suffix string) string {
	switch path {
	case "/health/live":
		return "getHealthLive"
	case "/healthz":
		return "getHealthz"
	case "/health/ready":
		return "getHealthReady"
	case "/readyz":
		return "getReadyz"
	default:
		return suffix
	}
}

func registerPprof(r chi.Router) {
	r.Get("/debug/pprof", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/debug/pprof/", http.StatusMovedPermanently)
	})
	r.Get("/debug/pprof/", httppprof.Index)
	r.Get("/debug/pprof/cmdline", httppprof.Cmdline)
	r.Get("/debug/pprof/profile", httppprof.Profile)
	r.Get("/debug/pprof/symbol", httppprof.Symbol)
	r.Post("/debug/pprof/symbol", httppprof.Symbol)
	r.Get("/debug/pprof/trace", httppprof.Trace)
	r.HandleFunc("/debug/pprof/*", httppprof.Index)
}
