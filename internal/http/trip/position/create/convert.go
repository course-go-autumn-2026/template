package create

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

func respondWithError(urlPath string, err error) api.CreateTripPositionResponseObject {
	status, problem := domainerror.Problem(urlPath, err)
	switch status {
	case http.StatusBadRequest:
		return api.CreateTripPosition400ApplicationProblemPlusJSONResponse{
			BadRequestApplicationProblemPlusJSONResponse: api.BadRequestApplicationProblemPlusJSONResponse(problem),
		}
	case http.StatusNotFound:
		return api.CreateTripPosition404ApplicationProblemPlusJSONResponse{
			TripNotFoundApplicationProblemPlusJSONResponse: api.TripNotFoundApplicationProblemPlusJSONResponse(problem),
		}
	case http.StatusConflict:
		return api.CreateTripPosition409ApplicationProblemPlusJSONResponse{
			TripCompletedApplicationProblemPlusJSONResponse: api.TripCompletedApplicationProblemPlusJSONResponse(problem),
		}
	default:
		return api.CreateTripPosition500ApplicationProblemPlusJSONResponse{
			InternalErrorApplicationProblemPlusJSONResponse: api.InternalErrorApplicationProblemPlusJSONResponse(problem),
		}
	}
}

func toPositionApi(position trip.Position) api.TripPosition {
	return api.TripPosition{
		Id:     position.ID,
		TripId: types.UUID(position.TripID),
		Coordinates: api.Coordinates{
			Latitude:  position.Coordinates.Latitude,
			Longitude: position.Coordinates.Longitude,
		},
		RecordedAt: position.RecordedAt,
	}
}

func positionPath(tripID uuid.UUID) string {
	return fmt.Sprintf("%s/%s/positions", tripsPath, tripID.String())
}
