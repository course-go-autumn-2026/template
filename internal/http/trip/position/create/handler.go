package create

import (
	"context"
	"uuid"

	api "github.com/isOdin-l/HSE_GolangCourse.git/api/generated"
	"github.com/isOdin-l/HSE_GolangCourse.git/internal/domain/trip"
	"github.com/isOdin-l/HSE_GolangCourse.git/internal/http/domainerror"
)

type Handler struct {
	uc usecase
}

func New(uc usecase) *Handler {
	return &Handler{uc: uc}
}

func (h *Handler) CreateTripPosition(ctx context.Context, request api.CreateTripPositionRequestObject) (api.CreateTripPositionResponseObject, error) {
	tripID := uuid.UUID(request.TripId)
	urlPath := positionPath(tripID)

	if request.Body == nil {
		_, problem := domainerror.Invalid(urlPath)
		return api.CreateTripPosition400ApplicationProblemPlusJSONResponse{
			BadRequestApplicationProblemPlusJSONResponse: api.BadRequestApplicationProblemPlusJSONResponse(problem),
		}, nil
	}

	position, err := h.uc.Save(
		ctx,
		tripID,
		trip.NewCoordinates(request.Body.Coordinates.Latitude, request.Body.Coordinates.Longitude),
		request.Body.RecordedAt,
	)
	if err != nil {
		return respondWithError(urlPath, err), nil
	}

	return api.CreateTripPosition201JSONResponse(toPositionApi(position)), nil
}
