package outbox

import (
	"time"

	"github.com/google/uuid"
)

// Event представляет запись в таблице outbox_events.
type Event struct {
	ID          uuid.UUID
	Topic       string
	Key         string
	Payload     []byte
	Processed   bool
	CreatedAt   time.Time
	ProcessedAt *time.Time
}
