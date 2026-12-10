package list

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"go.uber.org/mock/gomock"

	domain "github.com/isOdin-l/HSE_GolangCourse.git/internal/domain/trip"
)

func TestUseCaseList(t *testing.T) {
	tripID := uuid.NewV7()
	position := domain.Position{
		ID:          1,
		TripID:      tripID,
		Coordinates: domain.NewCoordinates(59.93, 30.31),
		RecordedAt:  time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC),
	}

	t.Run("returns positions for existing trip", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		repo := NewMockrepository(ctrl)
		repo.EXPECT().Get(gomock.Any(), tripID).Return(domain.Trip{}, nil)
		repo.EXPECT().ListPositions(gomock.Any(), tripID).Return([]domain.Position{position}, nil)

		positions, err := New(repo).List(context.Background(), tripID)
		if err != nil {
			t.Fatalf("List: %v", err)
		}
		if len(positions) != 1 || positions[0].ID != position.ID {
			t.Errorf("positions = %+v, want %+v", positions, []domain.Position{position})
		}
	})

	t.Run("propagates trip not found", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		repo := NewMockrepository(ctrl)
		repo.EXPECT().Get(gomock.Any(), tripID).Return(domain.Trip{}, domain.ErrTripNotFound)

		if _, err := New(repo).List(context.Background(), tripID); !errors.Is(err, domain.ErrTripNotFound) {
			t.Fatalf("List error = %v, want ErrTripNotFound", err)
		}
	})
}
