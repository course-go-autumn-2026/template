package create

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"uuid"

	"github.com/go-chi/chi/v5"
	openapi "github.com/oapi-codegen/runtime/types"
	"go.uber.org/mock/gomock"

	api "github.com/isOdin-l/HSE_GolangCourse.git/api/generated"
	"github.com/isOdin-l/HSE_GolangCourse.git/internal/domain/trip"
	"github.com/isOdin-l/HSE_GolangCourse.git/internal/http/domainerror"
	"github.com/isOdin-l/HSE_GolangCourse.git/internal/http/middleware"
)

const validBody = `{"user_id":"5cb72c04-7650-45c9-a79b-bcdba0631e0c","driver_id":"8860b315-ec86-42eb-a17c-7c163d721ff5","start_point":{"latitude":59.9398,"longitude":30.3146},"end_point":{"latitude":59.929,"longitude":30.3626},"price":1450}`

type strictServer struct {
	api.StrictServerInterface

	handler *Handler
}

func (s strictServer) CreateTrip(ctx context.Context, req api.CreateTripRequestObject) (api.CreateTripResponseObject, error) {
	return s.handler.CreateTrip(ctx, req)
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

func TestHandlerCreateTrip(t *testing.T) {
	tripID := uuid.NewV7()

	tests := []struct {
		name  string
		setup func(t *testing.T, uc *Mockusecase)
		body  string
		check func(t *testing.T, rec *httptest.ResponseRecorder)
	}{
		{
			name: "success returns 201 with location and json",
			setup: func(t *testing.T, uc *Mockusecase) {
				uc.EXPECT().Create(gomock.Any(), gomock.Any()).DoAndReturn(
					func(_ context.Context, tr trip.Trip) (trip.Trip, error) {
						tr.ID = tripID
						return tr, nil
					},
				)
			},
			body: validBody,
			check: func(t *testing.T, rec *httptest.ResponseRecorder) {
				if rec.Code != http.StatusCreated {
					t.Fatalf("status = %d, want %d", rec.Code, http.StatusCreated)
				}
				if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
					t.Errorf("content-type = %q, want application/json", ct)
				}
				wantLocation := "/api/v1/trips/" + tripID.String()
				if loc := rec.Header().Get("Location"); loc != wantLocation {
					t.Errorf("location = %q, want %q", loc, wantLocation)
				}

				var body api.Trip
				if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
					t.Fatalf("decode body: %v", err)
				}
				if body.Id != openapi.UUID(tripID) {
					t.Errorf("body id = %q, want %q", body.Id, tripID)
				}
				if body.Status != api.Active {
					t.Errorf("body status = %q, want %q", body.Status, api.Active)
				}
				if body.Price != 1450 {
					t.Errorf("body price = %d, want 1450", body.Price)
				}
			},
		},
		{
			name: "driver busy returns 409 problem",
			setup: func(t *testing.T, uc *Mockusecase) {
				uc.EXPECT().Create(gomock.Any(), gomock.Any()).Return(trip.Trip{}, trip.ErrDriverBusy)
			},
			body: validBody,
			check: func(t *testing.T, rec *httptest.ResponseRecorder) {
				expectProblem(t, rec, http.StatusConflict, "driver_busy")
			},
		},
		{
			name:  "invalid trip returns 400 problem",
			setup: func(t *testing.T, uc *Mockusecase) {},
			body:  `{"user_id":"5cb72c04-7650-45c9-a79b-bcdba0631e0c","driver_id":"8860b315-ec86-42eb-a17c-7c163d721ff5","start_point":{"latitude":59.9398,"longitude":30.3146},"end_point":{"latitude":59.929,"longitude":30.3626},"price":-1}`,
			check: func(t *testing.T, rec *httptest.ResponseRecorder) {
				expectProblem(t, rec, http.StatusBadRequest, "invalid_request")
			},
		},
		{
			name: "internal error hides details",
			setup: func(t *testing.T, uc *Mockusecase) {
				uc.EXPECT().Create(gomock.Any(), gomock.Any()).Return(trip.Trip{}, errors.New("secret db failure"))
			},
			body: validBody,
			check: func(t *testing.T, rec *httptest.ResponseRecorder) {
				expectProblem(t, rec, http.StatusInternalServerError, "internal_error")
				if strings.Contains(rec.Body.String(), "secret db failure") {
					t.Errorf("internal error leaked to client: %s", rec.Body.String())
				}
			},
		},
		{
			name:  "invalid json returns 400 problem",
			setup: func(t *testing.T, uc *Mockusecase) {},
			body:  `{"user_id":`,
			check: func(t *testing.T, rec *httptest.ResponseRecorder) {
				expectProblem(t, rec, http.StatusBadRequest, "invalid_request")
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			uc := NewMockusecase(ctrl)
			tt.setup(t, uc)

			req := httptest.NewRequest(http.MethodPost, "/api/v1/trips", strings.NewReader(tt.body))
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
