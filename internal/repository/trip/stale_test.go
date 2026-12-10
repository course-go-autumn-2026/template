package trip

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"go.uber.org/mock/gomock"

	domain "github.com/isOdin-l/HSE_GolangCourse.git/internal/domain/trip"
)

func TestRepositoryIsStaleTrip(t *testing.T) {
	staleAfter := time.Minute
	tripID := uuid.NewV7()

	t.Run("delegates to queries", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		db := NewMockdatabase(ctrl)
		queries := NewMocksqlQueries(ctrl)
		queries.EXPECT().IsStaleTrip(gomock.Any(), tripID, staleAfter).Return(true, nil)

		got, err := New(db, queries).IsStaleTrip(context.Background(), tripID, staleAfter)
		if err != nil {
			t.Fatalf("IsStaleTrip: %v", err)
		}
		if !got {
			t.Error("IsStaleTrip = false, want true")
		}
	})

	t.Run("propagates query error", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		db := NewMockdatabase(ctrl)
		queries := NewMocksqlQueries(ctrl)
		wantErr := errors.New("query failed")
		queries.EXPECT().IsStaleTrip(gomock.Any(), tripID, staleAfter).Return(false, wantErr)

		if _, err := New(db, queries).IsStaleTrip(context.Background(), tripID, staleAfter); !errors.Is(err, wantErr) {
			t.Fatalf("IsStaleTrip error = %v, want %v", err, wantErr)
		}
	})
}

func TestRepositoryListStaleTrips(t *testing.T) {
	staleAfter := time.Minute
	expected := []domain.StaleTrip{
		{ID: uuid.NewV7(), DriverID: uuid.NewV7(), SilentSince: time.Now().Add(-2 * time.Hour)},
	}

	t.Run("delegates to queries", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		db := NewMockdatabase(ctrl)
		queries := NewMocksqlQueries(ctrl)
		queries.EXPECT().ListStaleTrips(gomock.Any(), staleAfter).Return(expected, nil)

		got, err := New(db, queries).ListStaleTrips(context.Background(), staleAfter)
		if err != nil {
			t.Fatalf("ListStaleTrips: %v", err)
		}
		if len(got) != 1 || got[0].ID != expected[0].ID {
			t.Errorf("got = %+v, want %+v", got, expected)
		}
	})

	t.Run("propagates query error", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		db := NewMockdatabase(ctrl)
		queries := NewMocksqlQueries(ctrl)
		wantErr := errors.New("query failed")
		queries.EXPECT().ListStaleTrips(gomock.Any(), staleAfter).Return(nil, wantErr)

		if _, err := New(db, queries).ListStaleTrips(context.Background(), staleAfter); !errors.Is(err, wantErr) {
			t.Fatalf("ListStaleTrips error = %v, want %v", err, wantErr)
		}
	})
}
