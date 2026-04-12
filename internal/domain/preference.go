package domain

import "time"

type UserPreference struct {
	ID          string
	UserID      string
	TypePattern string
	Channels    []Channel
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type QuietHours struct {
	UserID    string
	Enabled   bool
	Timezone  string
	StartTime string // "HH:MM"
	EndTime   string // "HH:MM"
	UpdatedAt time.Time
}

type OptOut struct {
	UserID      string
	TypePattern string
	CreatedAt   time.Time
}
