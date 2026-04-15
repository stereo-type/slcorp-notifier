package routing

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/gobwas/glob"

	"notifier/internal/domain"
)

// QuietHoursActive возвращает true и время окончания тихого периода, если now попадает в тихий период.
func QuietHoursActive(qh *domain.QuietHours, now time.Time) (bool, time.Time) {
	if qh == nil || !qh.Enabled {
		return false, time.Time{}
	}

	loc := time.UTC
	if qh.Timezone != "" {
		if l, err := time.LoadLocation(qh.Timezone); err == nil {
			loc = l
		}
	}
	local := now.In(loc)

	start, err := parseHHMM(qh.StartTime, local)
	if err != nil {
		return false, time.Time{}
	}
	end, err := parseHHMM(qh.EndTime, local)
	if err != nil {
		return false, time.Time{}
	}

	// Overnight period: start > end (e.g. 22:00 – 08:00)
	if start.After(end) {
		if local.Before(end) {
			// We're in the early-morning part — end is today
			return true, end
		}
		if !local.Before(start) {
			// We're in the evening part — end is tomorrow
			return true, end.Add(24 * time.Hour)
		}
		return false, time.Time{}
	}

	// Same-day period
	if !local.Before(start) && local.Before(end) {
		return true, end
	}
	return false, time.Time{}
}

func parseHHMM(hhmm string, ref time.Time) (time.Time, error) {
	var h, m int
	if _, err := fmt.Sscanf(hhmm, "%d:%d", &h, &m); err != nil {
		return time.Time{}, fmt.Errorf("parse time %q: %w", hhmm, err)
	}
	return time.Date(ref.Year(), ref.Month(), ref.Day(), h, m, 0, 0, ref.Location()), nil
}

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

// ResolveResult содержит результат разрешения каналов.
type ResolveResult struct {
	Channels       []domain.Channel
	QuietHoursEnd  *time.Time // не nil, если текущее время в тихих часах
}

// Resolve возвращает список каналов для доставки уведомления пользователю.
// Если пользователь находится в тихом периоде, QuietHoursEnd указывает на время окончания.
func (r *Resolver) Resolve(ctx context.Context, userID, notifType string) ([]domain.Channel, error) {
	result, err := r.ResolveWithQuietHours(ctx, userID, notifType)
	if err != nil {
		return nil, err
	}
	return result.Channels, nil
}

// ResolveWithQuietHours возвращает расширенный результат с информацией о тихих часах.
func (r *Resolver) ResolveWithQuietHours(ctx context.Context, userID, notifType string) (*ResolveResult, error) {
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

	// Проверить тихие часы
	qh, err := r.store.GetQuietHours(ctx, userID)
	if err != nil {
		// Не блокируем доставку при ошибке загрузки тихих часов
		return &ResolveResult{Channels: channels}, nil
	}

	active, endTime := QuietHoursActive(qh, time.Now().UTC())
	if active {
		return &ResolveResult{Channels: channels, QuietHoursEnd: &endTime}, nil
	}

	return &ResolveResult{Channels: channels}, nil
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
