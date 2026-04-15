package dto

import "time"

// PreferenceRule — одно правило канала по glob-паттерну.
type PreferenceRule struct {
	TypePattern string   `json:"type_pattern" validate:"required"`
	Channels    []string `json:"channels" validate:"required,min=1"`
}

// QuietHoursDTO — тихие часы пользователя.
type QuietHoursDTO struct {
	Enabled   bool   `json:"enabled"`
	Timezone  string `json:"timezone"`
	StartTime string `json:"start_time"` // "HH:MM"
	EndTime   string `json:"end_time"`   // "HH:MM"
}

// UpsertPreferencesRequest — тело PUT /v1/preferences/{user_id}.
type UpsertPreferencesRequest struct {
	Channels   []PreferenceRule `json:"channels"`
	QuietHours *QuietHoursDTO   `json:"quiet_hours"`
	OptOuts    []string         `json:"opt_outs"` // type_pattern
}

// PreferencesResponse — ответ GET /v1/preferences/{user_id}.
type PreferencesResponse struct {
	UserID     string           `json:"user_id"`
	Channels   []PreferenceRule `json:"channels"`
	QuietHours *QuietHoursDTO   `json:"quiet_hours,omitempty"`
	OptOuts    []string         `json:"opt_outs"`
	UpdatedAt  time.Time        `json:"updated_at"`
}
