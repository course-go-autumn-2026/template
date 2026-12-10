package save

//go:generate go tool mockgen -source ${GOFILE} -destination mocks_test.go -package ${GOPACKAGE}

import (
	"context"
	"time"
	"uuid"

	"github.com/isOdin-l/HSE_GolangCourse.git/internal/domain/trip"
)

type repository interface {
	GetForUpdate(ctx context.Context, id uuid.UUID) (trip.Trip, error)
	SavePosition(ctx context.Context, position trip.Position) (trip.Position, error)
	TouchLastPosition(ctx context.Context, id uuid.UUID, recordedAt time.Time) error
}

type txManager interface {
	Do(ctx context.Context, fn func(ctx context.Context) error) error
}

type pendingRequests interface {
	Cancel(tripID uuid.UUID)
}

type tripMetrics interface {
	PositionSaved(ctx context.Context)
}

type eventLogger interface {
	Info(ctx context.Context, msg string, args ...any)
}
