package provider_test

import (
	"context"
	"errors"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"notifier/internal/domain"
	"notifier/internal/provider"
)

// failingProvider всегда возвращает ошибку при Send.
type failingProvider struct {
	name  string
	calls int
	err   error
}

func (p *failingProvider) Name() string                        { return p.name }
func (p *failingProvider) Channel() domain.Channel             { return domain.ChannelEmail }
func (p *failingProvider) HealthCheck(_ context.Context) error { return nil }
func (p *failingProvider) Send(_ context.Context, _ *domain.Message) (string, error) {
	p.calls++
	return "", p.err
}

// successProvider всегда возвращает успех.
type successProvider struct {
	name  string
	calls int
}

func (p *successProvider) Name() string                        { return p.name }
func (p *successProvider) Channel() domain.Channel             { return domain.ChannelEmail }
func (p *successProvider) HealthCheck(_ context.Context) error { return nil }
func (p *successProvider) Send(_ context.Context, _ *domain.Message) (string, error) {
	p.calls++
	return "ext-id-ok", nil
}

func newTestCBMetric() *prometheus.GaugeVec {
	return prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "test_cb_state",
	}, []string{"provider"})
}

func TestCBProvider_OpensAfter5Failures(t *testing.T) {
	fp := &failingProvider{name: "test-prov", err: errors.New("connection refused")}
	cbMetric := newTestCBMetric()
	cbp := provider.NewCBProvider(fp, cbMetric)

	ctx := context.Background()
	msg := &domain.Message{}

	// Первые 5 вызовов должны дойти до провайдера и вернуть обычную ошибку.
	for i := 0; i < 5; i++ {
		_, err := cbp.Send(ctx, msg)
		require.Error(t, err)
		assert.False(t, errors.Is(err, provider.ErrCircuitOpen),
			"call %d: expected non-CB error, got ErrCircuitOpen", i+1)
	}

	assert.Equal(t, 5, fp.calls, "all 5 calls should reach the underlying provider")

	// 6-й вызов: CB должен быть открыт → ErrCircuitOpen без обращения к провайдеру.
	_, err := cbp.Send(ctx, msg)
	require.Error(t, err)
	assert.True(t, errors.Is(err, provider.ErrCircuitOpen), "expected ErrCircuitOpen after CB opens")
	assert.Equal(t, 5, fp.calls, "6th call must not reach the underlying provider")
}

func TestCBProvider_SuccessfulSendWorks(t *testing.T) {
	sp := &successProvider{name: "ok-prov"}
	cbp := provider.NewCBProvider(sp, newTestCBMetric())

	extID, err := cbp.Send(context.Background(), &domain.Message{})
	require.NoError(t, err)
	assert.Equal(t, "ext-id-ok", extID)
	assert.Equal(t, 1, sp.calls)
}

func TestRegistryWithCB_FailoverToSecondProvider(t *testing.T) {
	cbMetric := newTestCBMetric()
	reg := provider.NewRegistryWithCB(cbMetric)

	fp := &failingProvider{name: "primary", err: errors.New("down")}
	sp := &successProvider{name: "backup"}

	reg.Register(fp, 1)
	reg.Register(sp, 2)

	providers := reg.Get(domain.ChannelEmail)
	require.Len(t, providers, 2)

	ctx := context.Background()
	msg := &domain.Message{}

	// Сломать primary 5 раз → открыть CB.
	for i := 0; i < 5; i++ {
		_, _ = providers[0].Send(ctx, msg)
	}

	// Теперь primary должен вернуть ErrCircuitOpen.
	_, err := providers[0].Send(ctx, msg)
	assert.True(t, errors.Is(err, provider.ErrCircuitOpen))

	// Backup должен работать нормально.
	extID, err := providers[1].Send(ctx, msg)
	require.NoError(t, err)
	assert.Equal(t, "ext-id-ok", extID)
}
