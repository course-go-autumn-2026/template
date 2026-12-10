package trip

import (
	"context"
	"time"
	"uuid"

	domain "github.com/isOdin-l/HSE_GolangCourse.git/internal/domain/trip"
)

func (r *Repository) ListStaleTrips(ctx context.Context, staleAfter time.Duration) ([]domain.StaleTrip, error) {
	return r.queries.ListStaleTrips(ctx, staleAfter)
}

func (r *Repository) IsStaleTrip(ctx context.Context, id uuid.UUID, staleAfter time.Duration) (bool, error) {
	return r.queries.IsStaleTrip(ctx, id, staleAfter)
}
