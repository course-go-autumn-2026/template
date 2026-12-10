package list

import (
	"fmt"
	"net/http"
	"uuid"

	"github.com/oapi-codegen/runtime/types"

	api "github.com/isOdin-l/HSE_GolangCourse.git/api/generated"
	"github.com/isOdin-l/HSE_GolangCourse.git/internal/domain/trip"
	"github.com/isOdin-l/HSE_GolangCourse.git/internal/http/domainerror"
)

const tripsPath = "/api/v1/trips"

func respondWithError(urlPath string, err error) api.ListTripPositionsResponseObject {
	status, problem := domainerror.Problem(urlPath, err)
	switch status {
	case http.StatusBadRequest:
		return api.ListTripPositions400ApplicationProblemPlusJSONResponse{
			BadRequestApplicationProblemPlusJSONResponse: api.BadRequestApplicationProblemPlusJSONResponse(problem),
		}
	case http.StatusNotFound:
		return api.ListTripPositions404ApplicationProblemPlusJSONResponse{
			TripNotFoundApplicationProblemPlusJSONResponse: api.TripNotFoundApplicationProblemPlusJSONResponse(problem),
		}
	default:
		return api.ListTripPositions500ApplicationProblemPlusJSONResponse{
			InternalErrorApplicationProblemPlusJSONResponse: api.InternalErrorApplicationProblemPlusJSONResponse(problem),
		}
	}
}

func toPositionsApi(positions []trip.Position) api.TripPositionsResponse {
	out := make([]api.TripPosition, 0, len(positions))
	for _, position := range positions {
		out = append(out, api.TripPosition{
			Id:     position.ID,
			TripId: types.UUID(position.TripID),
			Coordinates: api.Coordinates{
				Latitude:  position.Coordinates.Latitude,
				Longitude: position.Coordinates.Longitude,
			},
			RecordedAt: position.RecordedAt,
		})
	}

	return api.TripPositionsResponse{Positions: out}
}

func positionsPath(tripID uuid.UUID) string {
	return fmt.Sprintf("%s/%s/positions", tripsPath, tripID.String())
}
