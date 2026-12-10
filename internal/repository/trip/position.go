package trip

import (
	"context"
	"time"
	"uuid"

	domain "github.com/isOdin-l/HSE_GolangCourse.git/internal/domain/trip"
)

func (r *Repository) GetForUpdate(ctx context.Context, id uuid.UUID) (domain.Trip, error) {
	return r.queries.GetTripForUpdate(ctx, id)
}

func (r *Repository) SavePosition(ctx context.Context, position domain.Position) (domain.Position, error) {
	return r.queries.InsertTripPosition(ctx, position)
}

func (r *Repository) TouchLastPosition(ctx context.Context, id uuid.UUID, recordedAt time.Time) error {
	return r.queries.UpdateTripLastPosition(ctx, id, recordedAt)
}

func (r *Repository) ListPositions(ctx context.Context, id uuid.UUID) ([]domain.Position, error) {
	return r.queries.ListTripPositions(ctx, id)
}
