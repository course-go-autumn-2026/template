package create

//go:generate go tool mockgen -source ${GOFILE} -destination mocks_test.go -package ${GOPACKAGE}

import (
	"context"
	"time"
	"uuid"

	"github.com/isOdin-l/HSE_GolangCourse.git/internal/domain/trip"
)

type usecase interface {
	Save(ctx context.Context, tripID uuid.UUID, coordinates trip.Coordinates, recordedAt time.Time) (trip.Position, error)
}
