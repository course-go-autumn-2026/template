package list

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

func (s strictServer) ListTripPositions(ctx context.Context, req api.ListTripPositionsRequestObject) (api.ListTripPositionsResponseObject, error) {
	return s.handler.ListTripPositions(ctx, req)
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

func TestHandlerListTripPositions(t *testing.T) {
	tripID := uuid.NewV7()
	recordedAt := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	path := "/api/v1/trips/" + tripID.String() + "/positions"
	positions := []trip.Position{
		{
			ID:          1,
			TripID:      tripID,
			Coordinates: trip.NewCoordinates(59.93, 30.31),
			RecordedAt:  recordedAt,
		},
		{
			ID:          2,
			TripID:      tripID,
			Coordinates: trip.NewCoordinates(59.94, 30.32),
			RecordedAt:  recordedAt.Add(time.Second),
		},
	}

	tests := []struct {
		name  string
		setup func(uc *Mockusecase)
		check func(t *testing.T, rec *httptest.ResponseRecorder)
	}{
		{
			name: "success returns ordered positions",
			setup: func(uc *Mockusecase) {
				uc.EXPECT().List(gomock.Any(), tripID).Return(positions, nil)
			},
			check: func(t *testing.T, rec *httptest.ResponseRecorder) {
				if rec.Code != http.StatusOK {
					t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
				}
				var response api.TripPositionsResponse
				if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
					t.Fatalf("decode body: %v", err)
				}
				if len(response.Positions) != 2 {
					t.Fatalf("positions = %d, want 2", len(response.Positions))
				}
				if response.Positions[0].Id != 1 || response.Positions[1].Id != 2 {
					t.Errorf("positions order = %+v, want ids 1,2", response.Positions)
				}
				if response.Positions[0].TripId != openapi.UUID(tripID) {
					t.Errorf("trip_id = %s, want %s", response.Positions[0].TripId, tripID)
				}
			},
		},
		{
			name: "empty route returns empty array",
			setup: func(uc *Mockusecase) {
				uc.EXPECT().List(gomock.Any(), tripID).Return([]trip.Position{}, nil)
			},
			check: func(t *testing.T, rec *httptest.ResponseRecorder) {
				if rec.Code != http.StatusOK {
					t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
				}
				if strings.TrimSpace(rec.Body.String()) != `{"positions":[]}` {
					t.Errorf("body = %s, want empty positions array", rec.Body.String())
				}
			},
		},
		{
			name: "missing trip returns 404",
			setup: func(uc *Mockusecase) {
				uc.EXPECT().List(gomock.Any(), tripID).Return(nil, trip.ErrTripNotFound)
			},
			check: func(t *testing.T, rec *httptest.ResponseRecorder) {
				expectProblem(t, rec, http.StatusNotFound, "trip_not_found")
			},
		},
		{
			name: "internal error hides details",
			setup: func(uc *Mockusecase) {
				uc.EXPECT().List(gomock.Any(), tripID).Return(nil, errors.New("secret db failure"))
			},
			check: func(t *testing.T, rec *httptest.ResponseRecorder) {
				expectProblem(t, rec, http.StatusInternalServerError, "internal_error")
				if strings.Contains(rec.Body.String(), "secret db failure") {
					t.Errorf("internal error leaked to client: %s", rec.Body.String())
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			uc := NewMockusecase(ctrl)
			tt.setup(uc)

			req := httptest.NewRequest(http.MethodGet, path, nil)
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
