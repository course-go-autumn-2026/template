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
	ID               uuid.UUID
	UserID           uuid.UUID
	DriverID         uuid.UUID
	StartCoordinates Coordinates
	EndCoordinates   Coordinates
	Price            int64
	Status           Status
	StartedAt        time.Time
	FinishedAt       *time.Time
	LastPositionAt   *time.Time
}

type Coordinates struct {
	Latitude  float64
	Longitude float64
}

func NewTrip(
	userID, driverID uuid.UUID,
	start, end Coordinates,
	price int64,
) (Trip, error) {
	t := Trip{
		ID:               uuid.NewV7(),
		UserID:           userID,
		DriverID:         driverID,
		StartCoordinates: start,
		EndCoordinates:   end,
		Price:            price,
		Status:           StatusActive,
		StartedAt:        time.Now().UTC(),
	}
	if err := validateTrip(t); err != nil {
		return Trip{}, err
	}

	return t, nil
}

func validateTrip(t Trip) error {
	if t.UserID == uuid.Nil() {
		return &ValidationError{Field: "user_id", Reason: reasonNotEmpty}
	}
	if t.DriverID == uuid.Nil() {
		return &ValidationError{Field: "driver_id", Reason: reasonNotEmpty}
	}
	if t.Price < 0 {
		return &ValidationError{Field: "price", Reason: "must not be negative"}
	}
	if err := validateCoordinates("start_point", t.StartCoordinates); err != nil {
		return err
	}
	if err := validateCoordinates("end_point", t.EndCoordinates); err != nil {
		return err
	}

	return nil
}

func validateCoordinates(field string, c Coordinates) error {
	if c.Latitude < -90 || c.Latitude > 90 {
		return &ValidationError{Field: field + ".latitude", Reason: "must be between -90 and 90"}
	}
	if c.Longitude < -180 || c.Longitude > 180 {
		return &ValidationError{Field: field + ".longitude", Reason: "must be between -180 and 180"}
	}

	return nil
}

func RestoreTrip(
	id, userID, driverID uuid.UUID,
	start, end Coordinates,
	price int64,
	status Status,
	startedAt time.Time,
	finishedAt *time.Time,
	lastPositionAt *time.Time,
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
		LastPositionAt:   lastPositionAt,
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

// StatusEvent описывает один переход статуса поездки.
type StatusEvent struct {
	TripID uuid.UUID
	// Предыдущий статус. nil означает, что статуса ещё не было
	// (создание поездки). Соответствует nullable-колонке from_status.
	From *Status
	// Новый статус. Задан всегда, соответствует NOT NULL to_status.
	To     Status
	Reason string
}
