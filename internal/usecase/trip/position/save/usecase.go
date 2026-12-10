package save

import (
	"context"
	"time"
	"uuid"

	domain "github.com/isOdin-l/HSE_GolangCourse.git/internal/domain/trip"
)

type UseCase struct {
	repo    repository
	tx      txManager
	metrics tripMetrics
	log     eventLogger
	pending pendingRequests
}

func New(repo repository, tx txManager, metrics tripMetrics, log eventLogger, pending pendingRequests) *UseCase {
	return &UseCase{
		repo:    repo,
		tx:      tx,
		metrics: metrics,
		log:     log,
		pending: pending,
	}
}

func (uc *UseCase) Save(
	ctx context.Context,
	tripID uuid.UUID,
	coordinates domain.Coordinates,
	recordedAt time.Time,
) (domain.Position, error) {
	position, err := domain.NewPosition(tripID, coordinates, recordedAt)
	if err != nil {
		return domain.Position{}, err
	}

	err = uc.tx.Do(ctx, func(ctx context.Context) error {
		trip, err := uc.repo.GetForUpdate(ctx, tripID)
		if err != nil {
			return err
		}
		if trip.Status != domain.StatusActive {
			return domain.ErrTripCompleted
		}

		saved, err := uc.repo.SavePosition(ctx, position)
		if err != nil {
			return err
		}
		if err := uc.repo.TouchLastPosition(ctx, tripID, position.RecordedAt); err != nil {
			return err
		}

		position = saved
		return nil
	})
	if err != nil {
		return domain.Position{}, err
	}

	uc.metrics.PositionSaved(ctx)
	uc.pending.Cancel(tripID)
	uc.log.Info(ctx, "trip position saved", "trip_id", tripID, "position_id", position.ID)

	return position, nil
}
