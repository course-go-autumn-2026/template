package create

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

func (s strictServer) CreateTripPosition(ctx context.Context, req api.CreateTripPositionRequestObject) (api.CreateTripPositionResponseObject, error) {
	return s.handler.CreateTripPosition(ctx, req)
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

func TestHandlerCreateTripPosition(t *testing.T) {
	tripID := uuid.NewV7()
	recordedAt := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	body := `{"coordinates":{"latitude":59.935,"longitude":30.335},"recorded_at":"2026-11-30T12:00:00Z"}`
	path := "/api/v1/trips/" + tripID.String() + "/positions"

	tests := []struct {
		name  string
		setup func(uc *Mockusecase)
		body  string
		check func(t *testing.T, rec *httptest.ResponseRecorder)
	}{
		{
			name: "success returns 201 with position",
			setup: func(uc *Mockusecase) {
				uc.EXPECT().Save(gomock.Any(), tripID, trip.NewCoordinates(59.935, 30.335), recordedAt).
					Return(trip.Position{
						ID:          42,
						TripID:      tripID,
						Coordinates: trip.NewCoordinates(59.935, 30.335),
						RecordedAt:  recordedAt,
					}, nil)
			},
			body: body,
			check: func(t *testing.T, rec *httptest.ResponseRecorder) {
				if rec.Code != http.StatusCreated {
					t.Fatalf("status = %d, want %d", rec.Code, http.StatusCreated)
				}
				var response api.TripPosition
				if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
					t.Fatalf("decode body: %v", err)
				}
				if response.Id != 42 || response.TripId != openapi.UUID(tripID) {
					t.Errorf("body = %+v, want id 42 trip %s", response, tripID)
				}
				if !response.RecordedAt.Equal(recordedAt) {
					t.Errorf("recorded_at = %v, want %v", response.RecordedAt, recordedAt)
				}
			},
		},
		{
			name: "validation error returns 400",
			setup: func(uc *Mockusecase) {
				uc.EXPECT().Save(gomock.Any(), tripID, gomock.Any(), recordedAt).
					Return(trip.Position{}, &trip.ValidationError{Field: "recorded_at", Reason: "future"})
			},
			body: body,
			check: func(t *testing.T, rec *httptest.ResponseRecorder) {
				expectProblem(t, rec, http.StatusBadRequest, "invalid_request")
			},
		},
		{
			name: "missing trip returns 404",
			setup: func(uc *Mockusecase) {
				uc.EXPECT().Save(gomock.Any(), tripID, gomock.Any(), recordedAt).
					Return(trip.Position{}, trip.ErrTripNotFound)
			},
			body: body,
			check: func(t *testing.T, rec *httptest.ResponseRecorder) {
				expectProblem(t, rec, http.StatusNotFound, "trip_not_found")
			},
		},
		{
			name: "completed trip returns 409",
			setup: func(uc *Mockusecase) {
				uc.EXPECT().Save(gomock.Any(), tripID, gomock.Any(), recordedAt).
					Return(trip.Position{}, trip.ErrTripCompleted)
			},
			body: body,
			check: func(t *testing.T, rec *httptest.ResponseRecorder) {
				expectProblem(t, rec, http.StatusConflict, "trip_completed")
			},
		},
		{
			name: "internal error hides details",
			setup: func(uc *Mockusecase) {
				uc.EXPECT().Save(gomock.Any(), tripID, gomock.Any(), recordedAt).
					Return(trip.Position{}, errors.New("secret db failure"))
			},
			body: body,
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

			req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")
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
