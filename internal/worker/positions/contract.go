package positions

import (
	"context"
	"time"
	"uuid"

	"github.com/isOdin-l/HSE_GolangCourse.git/internal/domain/trip"
)

type staleTripsReader interface {
	ListStaleTrips(ctx context.Context, staleAfter time.Duration) ([]trip.StaleTrip, error)
}

type staleTripChecker interface {
	IsStaleTrip(ctx context.Context, id uuid.UUID, staleAfter time.Duration) (bool, error)
}

type staleMetrics interface {
	StaleCheck(ctx context.Context, result string)
}

type workerMetrics interface {
	WorkersActive(ctx context.Context, delta int64)
	PositionRequest(ctx context.Context, result string, duration time.Duration)
	PositionRequestCancelled(ctx context.Context)
}

type positionRequester interface {
	RequestPosition(ctx context.Context, recipientID, tripID uuid.UUID) error
}

type eventLogger interface {
	Warn(ctx context.Context, msg string, args ...any)
	Error(ctx context.Context, msg string, args ...any)
}
