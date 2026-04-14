package telemetry

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// Metrics содержит все Prometheus метрики сервиса.
type Metrics struct {
	// Уведомления
	NotificationSentTotal *prometheus.CounterVec
	NotificationLatency   *prometheus.HistogramVec

	// Воркеры
	WorkerQueueLag        *prometheus.GaugeVec
	WorkerProcessDuration *prometheus.HistogramVec
	WorkerErrorsTotal     *prometheus.CounterVec

	// Провайдеры
	ProviderSendTotal *prometheus.CounterVec
	ProviderLatency   *prometheus.HistogramVec
	ProviderCBState   *prometheus.GaugeVec

	// HTTP
	HTTPRequestsTotal   *prometheus.CounterVec
	HTTPRequestDuration *prometheus.HistogramVec
}

// NewMetrics регистрирует и возвращает все метрики.
func NewMetrics() *Metrics {
	return &Metrics{
		NotificationSentTotal: promauto.NewCounterVec(prometheus.CounterOpts{
			Namespace: "notifier",
			Name:      "notifications_sent_total",
			Help:      "Total notifications sent by channel, type, priority and status",
		}, []string{"channel", "type", "priority", "status"}),

		NotificationLatency: promauto.NewHistogramVec(prometheus.HistogramOpts{
			Namespace: "notifier",
			Name:      "notification_latency_seconds",
			Help:      "Notification delivery latency by channel and provider",
			Buckets:   prometheus.DefBuckets,
		}, []string{"channel", "provider"}),

		WorkerQueueLag: promauto.NewGaugeVec(prometheus.GaugeOpts{
			Namespace: "notifier",
			Name:      "worker_queue_lag",
			Help:      "Kafka consumer group lag by topic",
		}, []string{"topic", "consumer_group"}),

		WorkerProcessDuration: promauto.NewHistogramVec(prometheus.HistogramOpts{
			Namespace: "notifier",
			Name:      "worker_processing_duration_seconds",
			Help:      "Worker message processing duration",
			Buckets:   prometheus.DefBuckets,
		}, []string{"worker_type"}),

		WorkerErrorsTotal: promauto.NewCounterVec(prometheus.CounterOpts{
			Namespace: "notifier",
			Name:      "worker_errors_total",
			Help:      "Total worker errors by type, provider and error type",
		}, []string{"worker_type", "provider", "error_type"}),

		ProviderSendTotal: promauto.NewCounterVec(prometheus.CounterOpts{
			Namespace: "notifier",
			Name:      "provider_send_total",
			Help:      "Total provider send attempts by provider, channel and status",
		}, []string{"provider", "channel", "status"}),

		ProviderLatency: promauto.NewHistogramVec(prometheus.HistogramOpts{
			Namespace: "notifier",
			Name:      "provider_latency_seconds",
			Help:      "Provider send latency",
			Buckets:   prometheus.DefBuckets,
		}, []string{"provider"}),

		ProviderCBState: promauto.NewGaugeVec(prometheus.GaugeOpts{
			Namespace: "notifier",
			Name:      "provider_circuit_breaker_state",
			Help:      "Circuit breaker state: 0=closed, 1=open, 2=half-open",
		}, []string{"provider"}),

		HTTPRequestsTotal: promauto.NewCounterVec(prometheus.CounterOpts{
			Namespace: "notifier",
			Name:      "http_requests_total",
			Help:      "Total HTTP requests by method, path and status",
		}, []string{"method", "path", "status"}),

		HTTPRequestDuration: promauto.NewHistogramVec(prometheus.HistogramOpts{
			Namespace: "notifier",
			Name:      "http_request_duration_seconds",
			Help:      "HTTP request duration",
			Buckets:   prometheus.DefBuckets,
		}, []string{"method", "path"}),
	}
}
