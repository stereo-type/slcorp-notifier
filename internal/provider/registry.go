package provider

import (
	"sort"
	"sync"

	"notification-service/internal/domain"
)

// entry хранит провайдера с его приоритетом.
type entry struct {
	provider Provider
	priority int
}

// Registry реестр провайдеров с поддержкой failover.
// Провайдеры для каждого канала хранятся отсортированными по приоритету (меньше = выше).
type Registry struct {
	mu      sync.RWMutex
	entries map[domain.Channel][]entry
}

// NewRegistry создаёт пустой Registry.
func NewRegistry() *Registry {
	return &Registry{
		entries: make(map[domain.Channel][]entry),
	}
}

// Register регистрирует провайдера с указанным приоритетом.
// priority: 1 — самый высокий, 2 — ниже и т.д.
func (r *Registry) Register(p Provider, priority int) {
	r.mu.Lock()
	defer r.mu.Unlock()

	ch := p.Channel()
	r.entries[ch] = append(r.entries[ch], entry{provider: p, priority: priority})

	// Сортируем по приоритету (меньше = первым)
	sort.Slice(r.entries[ch], func(i, j int) bool {
		return r.entries[ch][i].priority < r.entries[ch][j].priority
	})
}

// Get возвращает список провайдеров для канала в порядке приоритета.
// Возвращает пустой срез если провайдеры не зарегистрированы.
func (r *Registry) Get(channel domain.Channel) []Provider {
	r.mu.RLock()
	defer r.mu.RUnlock()

	entries := r.entries[channel]
	providers := make([]Provider, len(entries))
	for i, e := range entries {
		providers[i] = e.provider
	}
	return providers
}
