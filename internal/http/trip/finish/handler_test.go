package finish

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/go-chi/chi/v5"
	openapi "github.com/oapi-codegen/runtime/types"
	"go.uber.org/mock/gomock"

	api "github.com/isOdin-l/HSE_GolangCourse.git/api/generated"
	"github.com/isOdin-l/HSE_GolangCourse.git/internal/domain/trip"
	"github.com/isOdin-l/HSE_GolangCourse.git/internal/http/domainerror"
	"github.com/isOdin-l/HSE_GolangCourse.git/internal/http/middleware"
)

type strictServer struct {
	api.StrictServerInterface

	handler *Handler
}

func (s strictServer) FinishTrip(ctx context.Context, req api.FinishTripRequestObject) (api.FinishTripResponseObject, error) {
	return s.handler.FinishTrip(ctx, req)
}

func newRouter(h *Handler) http.Handler {
	strict := api.NewStrictHandlerWithOptions(strictServer{handler: h}, nil, api.StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  writeInvalidRequest,
		ResponseErrorHandlerFunc: writeInternalError,
	})

	r := chi.NewRouter()
	api.HandlerWithOptions(strict, api.ChiServerOptions{
		BaseRouter:       r,
		ErrorHandlerFunc: writeInvalidRequest,
	})

	return r
}

func writeInvalidRequest(w http.ResponseWriter, r *http.Request, _ error) {
	status, problem := domainerror.Invalid(r.URL.Path)
	middleware.WriteProblem(w, status, problem)
}

func writeInternalError(w http.ResponseWriter, r *http.Request, _ error) {
	status, problem := domainerror.Internal(r.URL.Path)
	middleware.WriteProblem(w, status, problem)
}

func TestHandlerFinishTrip(t *testing.T) {
	tripID := uuid.NewV7()
	finishedAt := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	path := "/api/v1/trips/" + tripID.String() + "/finish"

	completed := trip.RestoreTrip(
		tripID, uuid.NewV7(), uuid.NewV7(),
		trip.Coordinates{}, trip.Coordinates{},
		1200,
		trip.StatusCompleted,
		time.Date(2026, 11, 10, 9, 0, 0, 0, time.UTC),
		&finishedAt,
		nil,
	)

	tests := []struct {
		name  string
		setup func(uc *Mockusecase)
		path  string
		check func(t *testing.T, rec *httptest.ResponseRecorder)
	}{
		{
			name: "success returns 200 with json",
			setup: func(uc *Mockusecase) {
				uc.EXPECT().Finish(gomock.Any(), tripID, gomock.Any()).Return(completed, nil)
			},
			path: path,
			check: func(t *testing.T, rec *httptest.ResponseRecorder) {
				if rec.Code != http.StatusOK {
					t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
				}
				if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
					t.Errorf("content-type = %q, want application/json", ct)
				}

				var body api.Trip
				if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
					t.Fatalf("decode body: %v", err)
				}
				if body.Id != openapi.UUID(tripID) {
					t.Errorf("body id = %q, want %q", body.Id, tripID)
				}
				if body.Status != api.Completed {
					t.Errorf("body status = %q, want %q", body.Status, api.Completed)
				}
				if body.FinishedAt == nil || !body.FinishedAt.Equal(finishedAt) {
					t.Errorf("body finished_at = %v, want %v", body.FinishedAt, finishedAt)
				}
			},
		},
		{
			name: "completed trip returns 409 problem",
			setup: func(uc *Mockusecase) {
				uc.EXPECT().Finish(gomock.Any(), tripID, gomock.Any()).Return(trip.Trip{}, trip.ErrTripCompleted)
			},
			path: path,
			check: func(t *testing.T, rec *httptest.ResponseRecorder) {
				expectProblem(t, rec, http.StatusConflict, "trip_completed")
			},
		},
		{
			name: "not found returns 404 problem",
			setup: func(uc *Mockusecase) {
				uc.EXPECT().Finish(gomock.Any(), tripID, gomock.Any()).Return(trip.Trip{}, trip.ErrTripNotFound)
			},
			path: path,
			check: func(t *testing.T, rec *httptest.ResponseRecorder) {
				expectProblem(t, rec, http.StatusNotFound, "trip_not_found")
			},
		},
		{
			name: "internal error hides details",
			setup: func(uc *Mockusecase) {
				uc.EXPECT().Finish(gomock.Any(), tripID, gomock.Any()).Return(trip.Trip{}, errors.New("secret db failure"))
			},
			path: path,
			check: func(t *testing.T, rec *httptest.ResponseRecorder) {
				expectProblem(t, rec, http.StatusInternalServerError, "internal_error")
				if strings.Contains(rec.Body.String(), "secret db failure") {
					t.Errorf("internal error leaked to client: %s", rec.Body.String())
				}
			},
		},
		{
			name:  "invalid trip id returns 400 problem",
			setup: func(uc *Mockusecase) {},
			path:  "/api/v1/trips/not-a-uuid/finish",
			check: func(t *testing.T, rec *httptest.ResponseRecorder) {
				expectProblem(t, rec, http.StatusBadRequest, "invalid_request")
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			uc := NewMockusecase(ctrl)
			tt.setup(uc)

			req := httptest.NewRequest(http.MethodPost, tt.path, nil)
			rec := httptest.NewRecorder()

			newRouter(New(uc)).ServeHTTP(rec, req)

			tt.check(t, rec)
		})
	}
}

func expectProblem(t *testing.T, rec *httptest.ResponseRecorder, wantStatus int, wantCode string) {
	t.Helper()

	if rec.Code != wantStatus {
		t.Fatalf("status = %d, want %d", rec.Code, wantStatus)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/problem+json" {
		t.Errorf("content-type = %q, want application/problem+json", ct)
	}

	var problem api.Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
		t.Fatalf("decode problem: %v", err)
	}
	if problem.Code != wantCode {
		t.Errorf("problem code = %q, want %q", problem.Code, wantCode)
	}
	if int(problem.Status) != wantStatus {
		t.Errorf("problem status = %d, want %d", problem.Status, wantStatus)
	}
}
