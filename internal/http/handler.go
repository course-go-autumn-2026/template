package handler

import (
	"context"
	"log/slog"

	api "github.com/isOdin-l/HSE_GolangCourse.git/api/generated"
	"github.com/isOdin-l/HSE_GolangCourse.git/internal/http/trip/create"
	"github.com/isOdin-l/HSE_GolangCourse.git/internal/http/trip/finish"
	"github.com/isOdin-l/HSE_GolangCourse.git/internal/http/trip/get"
	positionCreate "github.com/isOdin-l/HSE_GolangCourse.git/internal/http/trip/position/create"
	positionList "github.com/isOdin-l/HSE_GolangCourse.git/internal/http/trip/position/list"
	"github.com/isOdin-l/HSE_GolangCourse.git/internal/http/trip/ready"
)

type (
	TripCreateHandler     = create.Handler
	TripGetHandler        = get.Handler
	TripFinishHandler     = finish.Handler
	TripReadyHandler      = ready.Handler
	PositionCreateHandler = positionCreate.Handler
	PositionListHandler   = positionList.Handler
)

type Handler struct {
	*TripCreateHandler
	*TripGetHandler
	*TripFinishHandler
	*TripReadyHandler
	*PositionCreateHandler
	*PositionListHandler

	log *slog.Logger
}

func New(
	createTrip *create.Handler,
	getTrip *get.Handler,
	finishTrip *finish.Handler,
	createPosition *positionCreate.Handler,
	listPositions *positionList.Handler,
	readyCheck *ready.Handler,
	log *slog.Logger,
) *Handler {
	return &Handler{
		TripCreateHandler:     createTrip,
		TripGetHandler:        getTrip,
		TripFinishHandler:     finishTrip,
		TripReadyHandler:      readyCheck,
		PositionCreateHandler: createPosition,
		PositionListHandler:   listPositions,
		log:                   log,
	}
}

func (h *Handler) Health(_ context.Context, _ api.HealthRequestObject) (api.HealthResponseObject, error) { //nolint:unparam
	return api.Health200JSONResponse(api.HealthResponse{Status: api.Ok}), nil
}
