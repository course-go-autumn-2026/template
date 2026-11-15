package trip

import (
	"time"
	"uuid"
)

type Status string

const (
	StatusActive    Status = "active"
	StatusCompleted Status = "completed"
)

type Trip struct {
	ID             uuid.UUID
	UserID         uuid.UUID
	DriverID       uuid.UUID
	StartLatitude  float64
	StartLongitude float64
	EndLatitude    float64
	EndLongitude   float64
	Price          int64
	Status         Status
	StartedAt      time.Time
	FinishedAt     *time.Time
}

func NewDomainTrip(
	ID, UserID, DriverID uuid.UUID,
	StartLatitude, StartLongitude, EndLatitude, EndLongitude float64,
	Price int64,
	Status Status,
	StartedAt time.Time,
	FinishedAt *time.Time) Trip {
	return Trip{
		ID:             ID,
		UserID:         UserID,
		DriverID:       DriverID,
		StartLatitude:  StartLatitude,
		StartLongitude: StartLongitude,
		EndLatitude:    EndLatitude,
		EndLongitude:   EndLongitude,
		Price:          Price,
		Status:         Status,
		StartedAt:      StartedAt,
		FinishedAt:     FinishedAt,
	}
}

func (t *Trip) Finish(at time.Time) error {
	if t.Status != StatusActive {
		return ErrTripCompleted
	}
	t.Status = StatusCompleted
	t.FinishedAt = &at
	return nil
}

type StatusEvent struct {
	TripID uuid.UUID
	From   *Status
	To     Status
	Reason string
}
