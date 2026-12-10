package trip

import (
	"errors"
	"testing"
	"time"
	"uuid"
)

func TestNewTrip(t *testing.T) {
	userID := uuid.NewV7()
	driverID := uuid.NewV7()
	start := Coordinates{Latitude: 59.93, Longitude: 30.31}
	end := Coordinates{Latitude: 60.01, Longitude: 30.26}

	tests := []struct {
		name      string
		userID    uuid.UUID
		driverID  uuid.UUID
		start     Coordinates
		end       Coordinates
		price     int64
		wantField string
	}{
		{name: "valid", userID: userID, driverID: driverID, start: start, end: end, price: 1450},
		{name: "empty user id", userID: uuid.Nil(), driverID: driverID, start: start, end: end, price: 1450, wantField: "user_id"},
		{name: "empty driver id", userID: userID, driverID: uuid.Nil(), start: start, end: end, price: 1450, wantField: "driver_id"},
		{name: "negative price", userID: userID, driverID: driverID, start: start, end: end, price: -1, wantField: "price"},
		{name: "start latitude", userID: userID, driverID: driverID, start: Coordinates{Latitude: 91, Longitude: 30}, end: end, price: 1450, wantField: "start_point.latitude"},
		{name: "start longitude", userID: userID, driverID: driverID, start: Coordinates{Latitude: 59, Longitude: 181}, end: end, price: 1450, wantField: "start_point.longitude"},
		{name: "end latitude", userID: userID, driverID: driverID, start: start, end: Coordinates{Latitude: -91, Longitude: 30}, price: 1450, wantField: "end_point.latitude"},
		{name: "end longitude", userID: userID, driverID: driverID, start: start, end: Coordinates{Latitude: 60, Longitude: -181}, price: 1450, wantField: "end_point.longitude"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NewTrip(tt.userID, tt.driverID, tt.start, tt.end, tt.price)

			if tt.wantField != "" {
				var validationErr *ValidationError
				if !errors.As(err, &validationErr) {
					t.Fatalf("NewTrip error = %v, want *ValidationError", err)
				}
				if validationErr.Field != tt.wantField {
					t.Errorf("validation field = %q, want %q", validationErr.Field, tt.wantField)
				}
				if !errors.Is(err, ErrValidation) {
					t.Error("NewTrip error does not match ErrValidation")
				}
				return
			}

			if err != nil {
				t.Fatalf("NewTrip error = %v, want nil", err)
			}
			if got.ID == uuid.Nil() {
				t.Error("NewTrip id is zero, want generated")
			}
			if got.UserID != tt.userID || got.DriverID != tt.driverID {
				t.Errorf("NewTrip identifiers = %+v, want user=%v driver=%v", got, tt.userID, tt.driverID)
			}
			if got.StartCoordinates != tt.start || got.EndCoordinates != tt.end {
				t.Errorf("NewTrip coordinates = %+v/%+v, want %+v/%+v", got.StartCoordinates, got.EndCoordinates, tt.start, tt.end)
			}
			if got.Price != tt.price {
				t.Errorf("NewTrip price = %d, want %d", got.Price, tt.price)
			}
			if got.Status != StatusActive {
				t.Errorf("NewTrip status = %q, want %q", got.Status, StatusActive)
			}
			if got.StartedAt.IsZero() || got.StartedAt.After(time.Now()) {
				t.Errorf("NewTrip started_at = %v, want now-ish", got.StartedAt)
			}
			if got.FinishedAt != nil {
				t.Errorf("NewTrip finished_at = %v, want nil", got.FinishedAt)
			}
		})
	}
}

func TestFinish(t *testing.T) {
	startedAt := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	finishAt := startedAt.Add(30 * time.Minute)
	alreadyFinishedAt := startedAt.Add(time.Hour)

	newTrip := func(status Status, finishedAt *time.Time) Trip {
		return RestoreTrip(
			uuid.NewV7(), uuid.NewV7(), uuid.NewV7(),
			Coordinates{}, Coordinates{}, 1450,
			status, startedAt, finishedAt, nil,
		)
	}

	tests := []struct {
		name           string
		trip           Trip
		at             time.Time
		wantErr        error
		wantStatus     Status
		wantFinishedAt *time.Time
	}{
		{
			name:           "active trip becomes completed",
			trip:           newTrip(StatusActive, nil),
			at:             finishAt,
			wantStatus:     StatusCompleted,
			wantFinishedAt: &finishAt,
		},
		{
			name:           "completed trip keeps status and finished_at",
			trip:           newTrip(StatusCompleted, &alreadyFinishedAt),
			at:             finishAt,
			wantErr:        ErrTripCompleted,
			wantStatus:     StatusCompleted,
			wantFinishedAt: &alreadyFinishedAt,
		},
		{
			name:           "non-active trip without finished_at stays unchanged",
			trip:           newTrip(Status("cancelled"), nil),
			at:             finishAt,
			wantErr:        ErrTripCompleted,
			wantStatus:     Status("cancelled"),
			wantFinishedAt: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.trip

			err := got.Finish(tt.at)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("Finish error = %v, want %v", err, tt.wantErr)
				}
			} else if err != nil {
				t.Fatalf("Finish error = %v, want nil", err)
			}

			if got.Status != tt.wantStatus {
				t.Errorf("Finish status = %q, want %q", got.Status, tt.wantStatus)
			}

			switch {
			case tt.wantFinishedAt == nil && got.FinishedAt != nil:
				t.Errorf("Finish finished_at = %v, want nil", got.FinishedAt)
			case tt.wantFinishedAt != nil && (got.FinishedAt == nil || !got.FinishedAt.Equal(*tt.wantFinishedAt)):
				t.Errorf("Finish finished_at = %v, want %v", got.FinishedAt, tt.wantFinishedAt)
			}
		})
	}
}
