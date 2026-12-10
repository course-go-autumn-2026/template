package get

import (
	"fmt"
	"uuid"

	"github.com/oapi-codegen/runtime/types"

	api "github.com/isOdin-l/HSE_GolangCourse.git/api/generated"
	"github.com/isOdin-l/HSE_GolangCourse.git/internal/domain/trip"
)

const tripsPath = "/api/v1/trips"

func toTripApi(t trip.Trip) api.Trip {
	return api.Trip{
		Id:             types.UUID(t.ID),
		UserId:         types.UUID(t.UserID),
		DriverId:       types.UUID(t.DriverID),
		StartPoint:     api.Coordinates{Latitude: t.StartCoordinates.Latitude, Longitude: t.StartCoordinates.Longitude},
		EndPoint:       api.Coordinates{Latitude: t.EndCoordinates.Latitude, Longitude: t.EndCoordinates.Longitude},
		Price:          t.Price,
		Status:         api.TripStatus(t.Status),
		StartedAt:      t.StartedAt,
		FinishedAt:     t.FinishedAt,
		LastPositionAt: t.LastPositionAt,
	}
}

func location(tripId uuid.UUID) string {
	return fmt.Sprintf("%s/%s", tripsPath, tripId.String())
}
