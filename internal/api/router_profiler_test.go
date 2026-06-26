package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.uber.org/zap"

	"remarka/internal/api/handler"
	"remarka/internal/infra/profiler"
	"remarka/internal/infra/telemetry"
)

var testMetrics = telemetry.NewMetrics()

func TestProfilerRecordsHTTPRequest(t *testing.T) {
	store := profiler.NewStore()
	shutdown, err := telemetry.InitTracer(context.Background(), "test-api", "", profiler.NewExporter(store))
	if err != nil {
		t.Fatalf("init tracer: %v", err)
	}
	defer func() { _ = shutdown(context.Background()) }()

	router := NewRouter(RouterDeps{
		Logger:          zap.NewNop(),
		Metrics:         testMetrics,
		Health:          handler.NewHealthHandler(nil),
		ProfilerHandler: profiler.NewHandler(store),
		ProfilerEnabled: true,
	})

	req := httptest.NewRequest(http.MethodGet, "/health/live", nil)
	res := httptest.NewRecorder()
	router.ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("health status = %d", res.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/debug/profiler/api/traces", nil)
	res = httptest.NewRecorder()
	router.ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("profiler status = %d", res.Code)
	}

	var traces []struct {
		Method string `json:"method"`
		Path   string `json:"path"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &traces); err != nil {
		t.Fatalf("decode traces: %v", err)
	}
	if len(traces) == 0 {
		t.Fatalf("expected profiler traces, got empty response: %s", res.Body.String())
	}
	if traces[0].Method != http.MethodGet || traces[0].Path != "/health/live" {
		t.Fatalf("unexpected first trace: %+v", traces[0])
	}
}

func TestGeneratedOpenAPIAndScalarDocs(t *testing.T) {
	router := NewRouter(RouterDeps{
		Logger:          zap.NewNop(),
		Metrics:         testMetrics,
		Health:          handler.NewHealthHandler(nil),
		ProfilerEnabled: true,
	})

	req := httptest.NewRequest(http.MethodGet, "/api/docs", nil)
	res := httptest.NewRecorder()
	router.ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("docs status = %d, body = %s", res.Code, res.Body.String())
	}
	if body := res.Body.String(); !strings.Contains(body, "/api/openapi.json") {
		t.Fatalf("docs page does not reference generated OpenAPI spec: %s", body)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/openapi.yaml", nil)
	res = httptest.NewRecorder()
	router.ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("openapi status = %d, body = %s", res.Code, res.Body.String())
	}
	body := res.Body.String()
	for _, expected := range []string{"openapi: 3.1.0", "title: Remarka API", "/health/live:", "/health/ready:", "/v1:", "/v1/users:"} {
		if !strings.Contains(body, expected) {
			t.Fatalf("generated spec does not contain %q:\n%s", expected, body)
		}
	}
}
