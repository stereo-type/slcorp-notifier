package middleware

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"go.uber.org/zap"

	"remarka/internal/infra/profiler"
)

// Logger логирует каждый HTTP-запрос: метод, путь, статус, латентность.
func Logger(logger *zap.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if skipRequestLog(r.URL.Path) {
				next.ServeHTTP(w, r)
				return
			}

			start := time.Now()
			rw := &responseWriter{ResponseWriter: w, status: http.StatusOK}

			next.ServeHTTP(rw, r)

			latency := time.Since(start)
			requestID := GetRequestID(r.Context())
			profiler.RecordLog(r.Context(), profiler.LogEvent{
				Level:   "info",
				Message: "http request",
				Fields: map[string]string{
					"method":     r.Method,
					"path":       r.URL.Path,
					"status":     fmt.Sprintf("%d", rw.status),
					"latency":    latency.String(),
					"request_id": requestID,
				},
				StartedAt: time.Now().Format(time.RFC3339Nano),
			})
			logger.Info("http request",
				zap.String("method", r.Method),
				zap.String("path", r.URL.Path),
				zap.Int("status", rw.status),
				zap.Duration("latency", latency),
				zap.String("request_id", requestID),
			)
		})
	}
}

func skipRequestLog(path string) bool {
	return strings.HasPrefix(path, "/debug/profiler/api/") ||
		strings.HasPrefix(path, "/debug/pprof")
}

// responseWriter оборачивает http.ResponseWriter для захвата статус-кода.
type responseWriter struct {
	http.ResponseWriter
	status int
}

func (rw *responseWriter) WriteHeader(status int) {
	rw.status = status
	rw.ResponseWriter.WriteHeader(status)
}
