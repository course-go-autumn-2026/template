package list

import (
	"context"
	"uuid"

	api "github.com/isOdin-l/HSE_GolangCourse.git/api/generated"
)

type Handler struct {
	uc usecase
}

func New(uc usecase) *Handler {
	return &Handler{uc: uc}
}

func (h *Handler) ListTripPositions(ctx context.Context, request api.ListTripPositionsRequestObject) (api.ListTripPositionsResponseObject, error) {
	tripID := uuid.UUID(request.TripId)

	positions, err := h.uc.List(ctx, tripID)
	if err != nil {
		return respondWithError(positionsPath(tripID), err), nil
	}

	return api.ListTripPositions200JSONResponse(toPositionsApi(positions)), nil
}
