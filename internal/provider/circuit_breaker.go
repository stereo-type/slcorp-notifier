package provider

import (
	"context"
	"errors"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/sony/gobreaker"

	"notifier/internal/domain"
)

// ErrCircuitOpen возвращается, когда circuit breaker открыт и запрос не выполняется.
var ErrCircuitOpen = errors.New("circuit breaker is open")

// cbStateValue отображает gobreaker.State в числовое значение для метрики.
func cbStateValue(s gobreaker.State) float64 {
	switch s {
	case gobreaker.StateClosed:
		return 0
	case gobreaker.StateOpen:
		return 1
	case gobreaker.StateHalfOpen:
		return 2
	default:
		return 0
	}
}

// CBProvider оборачивает Provider в circuit breaker.
// Если CB открыт — Send немедленно возвращает ErrCircuitOpen без retry.
type CBProvider struct {
	wrapped Provider
	cb      *gobreaker.CircuitBreaker
}

// NewCBProvider создаёт CBProvider с настройками по умолчанию:
// открывается после 5 последовательных ошибок, переходит в half-open через 30 секунд.
func NewCBProvider(p Provider, cbMetric *prometheus.GaugeVec) *CBProvider {
	name := p.Name()

	// Инициализировать метрику в закрытом состоянии.
	if cbMetric != nil {
		cbMetric.WithLabelValues(name).Set(0)
	}

	settings := gobreaker.Settings{
		Name:        name,
		MaxRequests: 1,
		Interval:    0,
		Timeout:     30 * time.Second,
		ReadyToTrip: func(counts gobreaker.Counts) bool {
			return counts.ConsecutiveFailures >= 5
		},
		OnStateChange: func(cbName string, from, to gobreaker.State) {
			if cbMetric != nil {
				cbMetric.WithLabelValues(cbName).Set(cbStateValue(to))
			}
		},
	}

	return &CBProvider{
		wrapped: p,
		cb:      gobreaker.NewCircuitBreaker(settings),
	}
}

// Name реализует Provider.
func (c *CBProvider) Name() string { return c.wrapped.Name() }

// Channel реализует Provider.
func (c *CBProvider) Channel() domain.Channel { return c.wrapped.Channel() }

// Send реализует Provider. Если CB открыт — возвращает ErrCircuitOpen сразу.
func (c *CBProvider) Send(ctx context.Context, msg *domain.Message) (string, error) {
	result, err := c.cb.Execute(func() (interface{}, error) {
		return c.wrapped.Send(ctx, msg)
	})
	if err != nil {
		if errors.Is(err, gobreaker.ErrOpenState) || errors.Is(err, gobreaker.ErrTooManyRequests) {
			return "", ErrCircuitOpen
		}
		return "", err
	}
	extID, _ := result.(string)
	return extID, nil
}

// HealthCheck реализует Provider.
func (c *CBProvider) HealthCheck(ctx context.Context) error {
	return c.wrapped.HealthCheck(ctx)
}
