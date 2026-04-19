package dto

import "time"

// PreferenceRule — одно правило канала по glob-паттерну.
type PreferenceRule struct {
	TypePattern string   `json:"type_pattern" validate:"required"              example:"order_*"`
	Channels    []string `json:"channels"     validate:"required,min=1" enums:"email,sms,push,inapp"`
}

// QuietHoursDTO — тихие часы пользователя.
type QuietHoursDTO struct {
	Enabled   bool   `json:"enabled"    example:"true"`
	Timezone  string `json:"timezone"   example:"Europe/Moscow"`
	StartTime string `json:"start_time" example:"22:00"`
	EndTime   string `json:"end_time"   example:"08:00"`
}

// UpsertPreferencesRequest — тело PUT /v1/preferences/{user_id}.
type UpsertPreferencesRequest struct {
	Channels   []PreferenceRule `json:"channels"`
	QuietHours *QuietHoursDTO   `json:"quiet_hours"`
	OptOuts    []string         `json:"opt_outs" example:"promo_*,newsletter"`
}

// PreferencesResponse — ответ GET /v1/preferences/{user_id}.
type PreferencesResponse struct {
	UserID     string           `json:"user_id"`
	Channels   []PreferenceRule `json:"channels"`
	QuietHours *QuietHoursDTO   `json:"quiet_hours,omitempty"`
	OptOuts    []string         `json:"opt_outs"`
	UpdatedAt  time.Time        `json:"updated_at"`
}
