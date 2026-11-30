package trip

import (
	"errors"
	"testing"
	"time"
	"uuid"
)

func TestFinish(t *testing.T) {
	startedAt := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	finishAt := startedAt.Add(30 * time.Minute)
	alreadyFinishedAt := startedAt.Add(time.Hour)

	newTrip := func(status Status, finishedAt *time.Time) Trip {
		return RestoreTrip(
			uuid.NewV7(), uuid.NewV7(), uuid.NewV7(),
			Coordinates{}, Coordinates{}, 1450,
			status, startedAt, finishedAt,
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
