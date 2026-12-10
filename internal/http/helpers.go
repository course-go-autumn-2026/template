package handler

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
	"uuid"

	"github.com/isOdin-l/HSE_GolangCourse.git/internal/http/domainerror"
	"github.com/isOdin-l/HSE_GolangCourse.git/internal/http/middleware"
)

const tripsPath = "/api/v1/trips"

func (h *Handler) StrictJSONBody(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			next.ServeHTTP(w, r)
			return
		}

		switch {
		case r.URL.Path == tripsPath:
			var probe tripRequest
			if err := decodeStrictBody(r, &probe); err != nil {
				h.InvalidRequest(w, r, err)
				return
			}
			if err := validateTripData(probe); err != nil {
				h.InvalidRequest(w, r, err)
				return
			}
		case isPositionPath(r.URL.Path):
			var probe positionRequest
			if err := decodeStrictBody(r, &probe); err != nil {
				h.InvalidRequest(w, r, err)
				return
			}
			if err := validatePositionData(probe); err != nil {
				h.InvalidRequest(w, r, err)
				return
			}
		default:
			next.ServeHTTP(w, r)
			return
		}

		next.ServeHTTP(w, r)
	})
}

func decodeStrictBody(r *http.Request, dst any) error {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return err
	}
	r.Body = io.NopCloser(bytes.NewReader(body))

	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()

	if err := dec.Decode(dst); err != nil {
		return err
	}
	if dec.More() {
		return errors.New("unexpected trailing data")
	}

	return nil
}

func isPositionPath(path string) bool {
	if !strings.HasPrefix(path, tripsPath+"/") || !strings.HasSuffix(path, "/positions") {
		return false
	}

	middle := strings.TrimSuffix(strings.TrimPrefix(path, tripsPath+"/"), "/positions")

	return middle != "" && !strings.Contains(middle, "/")
}

type coordinatesRequest struct {
	Latitude  *float64 `json:"latitude"`
	Longitude *float64 `json:"longitude"`
}

type tripRequest struct {
	UserId     *uuid.UUID          `json:"user_id"`
	DriverId   *uuid.UUID          `json:"driver_id"`
	StartPoint *coordinatesRequest `json:"start_point"`
	EndPoint   *coordinatesRequest `json:"end_point"`
	Price      *int64              `json:"price"`
}

type positionRequest struct {
	Coordinates *coordinatesRequest `json:"coordinates"`
	RecordedAt  *time.Time          `json:"recorded_at"`
}

func validatePositionData(p positionRequest) error {
	if p.Coordinates == nil || p.Coordinates.Latitude == nil || p.Coordinates.Longitude == nil {
		return errors.New("coordinates with latitude and longitude are required")
	}
	if p.RecordedAt == nil {
		return errors.New("recorded_at is required")
	}

	return nil
}

func validateTripData(b tripRequest) error {
	if b.UserId == nil || *b.UserId == uuid.Nil() {
		return errors.New("user_id must be a non-empty UUID")
	}
	if b.DriverId == nil || *b.DriverId == uuid.Nil() {
		return errors.New("driver_id must be a non-empty UUID")
	}
	if b.StartPoint == nil || b.StartPoint.Latitude == nil || b.StartPoint.Longitude == nil {
		return errors.New("start_point with latitude and longitude is required")
	}
	if b.EndPoint == nil || b.EndPoint.Latitude == nil || b.EndPoint.Longitude == nil {
		return errors.New("end_point with latitude and longitude is required")
	}
	if b.Price == nil {
		return errors.New("price is required")
	}
	if !validCoordinates(*b.StartPoint.Latitude, *b.StartPoint.Longitude) {
		return errors.New("start_point out of range")
	}
	if !validCoordinates(*b.EndPoint.Latitude, *b.EndPoint.Longitude) {
		return errors.New("end_point out of range")
	}
	if *b.Price < 0 {
		return errors.New("price must not be negative")
	}

	return nil
}

func validCoordinates(lat, lng float64) bool {
	return lat >= -90 && lat <= 90 && lng >= -180 && lng <= 180
}

func (h *Handler) InvalidRequest(w http.ResponseWriter, r *http.Request, _ error) {
	status, problem := domainerror.Invalid(r.URL.Path)
	middleware.WriteProblem(w, status, problem)
}

func (h *Handler) InternalError(w http.ResponseWriter, r *http.Request, err error) {
	h.log.ErrorContext(r.Context(), "internal error", "error", err, "method", r.Method, "path", r.URL.Path)
	status, problem := domainerror.Internal(r.URL.Path)
	middleware.WriteProblem(w, status, problem)
}
