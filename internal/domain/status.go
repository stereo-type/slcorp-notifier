package domain

type Status string

const (
	StatusQueued            Status = "queued"
	StatusScheduled         Status = "scheduled"
	StatusDispatched        Status = "dispatched"
	StatusDelivered         Status = "delivered"
	StatusFailed            Status = "failed"
	StatusPermanentlyFailed Status = "permanently_failed"
)

func (s Status) IsValid() bool {
	switch s {
	case StatusQueued, StatusScheduled, StatusDispatched, StatusDelivered, StatusFailed, StatusPermanentlyFailed:
		return true
	}
	return false
}
