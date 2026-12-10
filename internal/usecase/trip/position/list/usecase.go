package list

import (
	"context"
	"uuid"

	"github.com/isOdin-l/HSE_GolangCourse.git/internal/domain/trip"
)

type UseCase struct {
	repo repository
}

func New(repo repository) *UseCase {
	return &UseCase{repo: repo}
}

func (uc *UseCase) List(ctx context.Context, tripID uuid.UUID) ([]trip.Position, error) {
	if _, err := uc.repo.Get(ctx, tripID); err != nil {
		return nil, err
	}

	return uc.repo.ListPositions(ctx, tripID)
}
