package list

//go:generate go tool mockgen -source ${GOFILE} -destination mocks_test.go -package ${GOPACKAGE}

import (
	"context"
	"uuid"

	"github.com/isOdin-l/HSE_GolangCourse.git/internal/domain/trip"
)

type repository interface {
	Get(ctx context.Context, id uuid.UUID) (trip.Trip, error)
	ListPositions(ctx context.Context, id uuid.UUID) ([]trip.Position, error)
}
