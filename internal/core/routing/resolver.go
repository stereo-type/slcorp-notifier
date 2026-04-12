package routing

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/gobwas/glob"
	"notification-service/internal/domain"
)

// PreferencesStore загружает пользовательские настройки.
type PreferencesStore interface {
	GetPreferencesByUserID(ctx context.Context, userID string) ([]*domain.UserPreference, error)
	GetOptOutsByUserID(ctx context.Context, userID string) ([]*domain.OptOut, error)
	GetQuietHours(ctx context.Context, userID string) (*domain.QuietHours, error)
}

// CacheStore — кэш для настроек.
type CacheStore interface {
	SetJSON(ctx context.Context, key string, v any, ttl time.Duration) error
	GetJSON(ctx context.Context, key string, v any) (bool, error)
}

// Resolver разрешает список каналов для уведомления.
type Resolver struct {
	store    PreferencesStore
	cache    CacheStore
	defaults []domain.Channel
}

// New создаёт Resolver.
// defaults — каналы по умолчанию если у пользователя нет настроек.
func New(store PreferencesStore, cache CacheStore, defaults []domain.Channel) *Resolver {
	return &Resolver{store: store, cache: cache, defaults: defaults}
}

// Resolve возвращает список каналов для доставки уведомления пользователю.
func (r *Resolver) Resolve(ctx context.Context, userID, notifType string) ([]domain.Channel, error) {
	prefs, err := r.loadPreferences(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("load preferences: %w", err)
	}

	optOuts, err := r.loadOptOuts(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("load opt-outs: %w", err)
	}

	// Найти совпадение по glob-паттерну
	channels := r.matchChannels(prefs, notifType)
	if len(channels) == 0 {
		channels = r.defaults
	}

	// Фильтровать opt-outs
	channels = r.filterOptOuts(channels, optOuts, notifType)

	return channels, nil
}

// matchChannels находит первое совпадение по glob-паттерну.
func (r *Resolver) matchChannels(prefs []*domain.UserPreference, notifType string) []domain.Channel {
	for _, pref := range prefs {
		g, err := glob.Compile(pref.TypePattern)
		if err != nil {
			continue
		}
		if g.Match(notifType) {
			return pref.Channels
		}
	}
	return nil
}

// filterOptOuts убирает каналы от которых пользователь отписался.
func (r *Resolver) filterOptOuts(channels []domain.Channel, optOuts []*domain.OptOut, notifType string) []domain.Channel {
	optOutSet := make(map[string]bool)
	for _, o := range optOuts {
		g, err := glob.Compile(o.TypePattern)
		if err != nil {
			continue
		}
		if g.Match(notifType) {
			// Если opt-out матчит тип — отписка от всего
			return nil
		}
		optOutSet[o.TypePattern] = true
	}

	// Фильтруем каналы (упрощённая логика — opt-out по типу убирает всё)
	_ = optOutSet
	return channels
}

// loadPreferences загружает настройки из кэша или БД.
func (r *Resolver) loadPreferences(ctx context.Context, userID string) ([]*domain.UserPreference, error) {
	cacheKey := "prefs:" + userID

	var prefs []*domain.UserPreference
	found, err := r.cache.GetJSON(ctx, cacheKey, &prefs)
	if err == nil && found {
		return prefs, nil
	}

	prefs, err = r.store.GetPreferencesByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}

	// Сохранить в кэш на 5 минут (игнорируем ошибку кэша)
	data, _ := json.Marshal(prefs)
	_ = data
	_ = r.cache.SetJSON(ctx, cacheKey, prefs, 5*time.Minute)

	return prefs, nil
}

// loadOptOuts загружает opt-outs из БД.
func (r *Resolver) loadOptOuts(ctx context.Context, userID string) ([]*domain.OptOut, error) {
	return r.store.GetOptOutsByUserID(ctx, userID)
}
