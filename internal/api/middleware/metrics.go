package middleware

import (
	"fmt"
	"net/http"
	"time"

	"notifier/internal/infra/telemetry"
)

// Metrics возвращает middleware, который инкрементирует Prometheus-счётчики HTTP.
func Metrics(m *telemetry.Metrics) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			rw := &responseWriter{ResponseWriter: w, status: http.StatusOK}

			next.ServeHTTP(rw, r)

			status := fmt.Sprintf("%d", rw.status)
			elapsed := time.Since(start).Seconds()

			m.HTTPRequestsTotal.WithLabelValues(r.Method, r.URL.Path, status).Inc()
			m.HTTPRequestDuration.WithLabelValues(r.Method, r.URL.Path).Observe(elapsed)
		})
	}
}
