package list

//go:generate go tool mockgen -source ${GOFILE} -destination mocks_test.go -package ${GOPACKAGE}

import (
	"context"
	"uuid"

	"github.com/isOdin-l/HSE_GolangCourse.git/internal/domain/trip"
)

type usecase interface {
	List(ctx context.Context, tripID uuid.UUID) ([]trip.Position, error)
}
