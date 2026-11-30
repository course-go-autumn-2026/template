package trip

import (
	"errors"
	"time"
	"uuid"
)

type Status string

const (
	StatusActive    Status = "active"
	StatusCompleted Status = "completed"
)

type Trip struct {
	ID               uuid.UUID
	UserID           uuid.UUID
	DriverID         uuid.UUID
	StartCoordinates Coordinates
	EndCoordinates   Coordinates
	Price            int64
	Status           Status
	StartedAt        time.Time
	FinishedAt       *time.Time
}

type Coordinates struct {
	Latitude  float64
	Longitude float64
}

func NewTrip(
	userID, driverID uuid.UUID,
	start, end Coordinates,
	price int64,
) Trip {
	return Trip{
		ID:               uuid.NewV7(),
		UserID:           userID,
		DriverID:         driverID,
		StartCoordinates: start,
		EndCoordinates:   end,
		Price:            price,
		Status:           StatusActive,
		StartedAt:        time.Now().UTC(),
	}
}

func RestoreTrip(
	id, userID, driverID uuid.UUID,
	start, end Coordinates,
	price int64,
	status Status,
	startedAt time.Time,
	finishedAt *time.Time,
) Trip {
	return Trip{
		ID:               id,
		UserID:           userID,
		DriverID:         driverID,
		StartCoordinates: start,
		EndCoordinates:   end,
		Price:            price,
		Status:           status,
		StartedAt:        startedAt,
		FinishedAt:       finishedAt,
	}
}

func NewCoordinates(latitude, longitude float64) Coordinates {
	return Coordinates{
		Latitude:  latitude,
		Longitude: longitude,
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
