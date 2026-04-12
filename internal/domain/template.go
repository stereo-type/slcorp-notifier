package domain

import (
	"time"

	"github.com/google/uuid"
)

type Template struct {
	ID        uuid.UUID
	Name      string
	Type      string
	Channel   Channel
	Version   int
	Subject   string
	BodyHTML  string
	BodyText  string
	Variables map[string]any
	IsActive  bool
	CreatedAt time.Time
	UpdatedAt time.Time
}
