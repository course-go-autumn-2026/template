package trip

//go:generate go tool mockgen -source ${GOFILE} -destination mocks_test.go -package ${GOPACKAGE}

import (
	"context"
	"time"
	"uuid"

	"github.com/isOdin-l/HSE_GolangCourse.git/internal/domain/trip"
)

type database interface {
	Ping(ctx context.Context) error
}

type sqlQueries interface {
	GetTrip(ctx context.Context, id uuid.UUID) (trip.Trip, error)
	GetTripForUpdate(ctx context.Context, id uuid.UUID) (trip.Trip, error)
	InsertTrip(ctx context.Context, t trip.Trip) error
	InsertTripStatusChange(ctx context.Context, event trip.StatusEvent) error
	InsertTripPosition(ctx context.Context, position trip.Position) (trip.Position, error)
	UpdateTripLastPosition(ctx context.Context, id uuid.UUID, recordedAt time.Time) error
	ListTripPositions(ctx context.Context, id uuid.UUID) ([]trip.Position, error)
	ListStaleTrips(ctx context.Context, staleAfter time.Duration) ([]trip.StaleTrip, error)
	IsStaleTrip(ctx context.Context, id uuid.UUID, staleAfter time.Duration) (bool, error)
	UpdateTrip(ctx context.Context, t trip.Trip) error
}
