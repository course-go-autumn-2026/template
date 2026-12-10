package trip

import (
	"time"
	"uuid"
)

type Position struct {
	ID          int64
	TripID      uuid.UUID
	Coordinates Coordinates
	RecordedAt  time.Time
}

func NewPosition(
	tripID uuid.UUID,
	coordinates Coordinates,
	recordedAt time.Time,
) (Position, error) {
	position := Position{
		TripID:      tripID,
		Coordinates: coordinates,
		RecordedAt:  recordedAt,
	}

	if err := validatePosition(position); err != nil {
		return Position{}, err
	}

	return position, nil
}

func validatePosition(pos Position) error {
	if pos.TripID == uuid.Nil() {
		return &ValidationError{Field: "trip_id", Reason: reasonNotEmpty}
	}
	if pos.RecordedAt.IsZero() {
		return &ValidationError{Field: "recorded_at", Reason: "is required"}
	}
	if pos.RecordedAt.After(time.Now().Add(time.Minute)) {
		return &ValidationError{Field: "recorded_at", Reason: "must not be in the future"}
	}
	if err := validateCoordinates("coordinates", pos.Coordinates); err != nil {
		return err
	}

	return nil
}
