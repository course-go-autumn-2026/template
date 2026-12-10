package save

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"go.uber.org/mock/gomock"

	domain "github.com/isOdin-l/HSE_GolangCourse.git/internal/domain/trip"
)

var (
	testTripID = uuid.NewV7()
	testNow    = time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	testTime   = time.Date(2026, 11, 30, 11, 59, 30, 0, time.UTC)
)

func activeTrip() domain.Trip {
	return domain.RestoreTrip(
		testTripID, uuid.NewV7(), uuid.NewV7(),
		domain.NewCoordinates(59.93, 30.31),
		domain.NewCoordinates(60.01, 30.26),
		1450,
		domain.StatusActive,
		testNow.Add(-time.Hour),
		nil,
		nil,
	)
}

func TestUseCaseSave(t *testing.T) {
	tests := []struct {
		name       string
		recordedAt time.Time
		coords     domain.Coordinates
		setup      func(repo *Mockrepository, tx *MocktxManager, metrics *MocktripMetrics, log *MockeventLogger)
		wantErr    error
		wantID     int64
		wantCancel bool
	}{
		{
			name:       "success saves position and touches trip",
			recordedAt: testTime,
			coords:     domain.NewCoordinates(59.9343, 30.3351),
			setup: func(repo *Mockrepository, tx *MocktxManager, metrics *MocktripMetrics, log *MockeventLogger) {
				tx.EXPECT().Do(gomock.Any(), gomock.Any()).DoAndReturn(
					func(ctx context.Context, fn func(context.Context) error) error { return fn(ctx) },
				)
				repo.EXPECT().GetForUpdate(gomock.Any(), testTripID).Return(activeTrip(), nil)
				repo.EXPECT().SavePosition(gomock.Any(), gomock.Any()).DoAndReturn(
					func(_ context.Context, position domain.Position) (domain.Position, error) {
						position.ID = 42
						return position, nil
					},
				)
				repo.EXPECT().TouchLastPosition(gomock.Any(), testTripID, testTime).Return(nil)
				metrics.EXPECT().PositionSaved(gomock.Any())
				log.EXPECT().Info(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any())
			},
			wantID:     42,
			wantCancel: true,
		},
		{
			name:       "completed trip rejected",
			recordedAt: testTime,
			coords:     domain.NewCoordinates(59.9343, 30.3351),
			setup: func(repo *Mockrepository, tx *MocktxManager, _ *MocktripMetrics, _ *MockeventLogger) {
				tx.EXPECT().Do(gomock.Any(), gomock.Any()).DoAndReturn(
					func(ctx context.Context, fn func(context.Context) error) error { return fn(ctx) },
				)
				completed := activeTrip()
				completed.Status = domain.StatusCompleted
				repo.EXPECT().GetForUpdate(gomock.Any(), testTripID).Return(completed, nil)
			},
			wantErr: domain.ErrTripCompleted,
		},
		{
			name:       "missing trip rejected",
			recordedAt: testTime,
			coords:     domain.NewCoordinates(59.9343, 30.3351),
			setup: func(repo *Mockrepository, tx *MocktxManager, _ *MocktripMetrics, _ *MockeventLogger) {
				tx.EXPECT().Do(gomock.Any(), gomock.Any()).DoAndReturn(
					func(ctx context.Context, fn func(context.Context) error) error { return fn(ctx) },
				)
				repo.EXPECT().GetForUpdate(gomock.Any(), testTripID).Return(domain.Trip{}, domain.ErrTripNotFound)
			},
			wantErr: domain.ErrTripNotFound,
		},
		{
			name:       "touch error rolls back",
			recordedAt: testTime,
			coords:     domain.NewCoordinates(59.9343, 30.3351),
			setup: func(repo *Mockrepository, tx *MocktxManager, _ *MocktripMetrics, _ *MockeventLogger) {
				tx.EXPECT().Do(gomock.Any(), gomock.Any()).DoAndReturn(
					func(ctx context.Context, fn func(context.Context) error) error { return fn(ctx) },
				)
				repo.EXPECT().GetForUpdate(gomock.Any(), testTripID).Return(activeTrip(), nil)
				repo.EXPECT().SavePosition(gomock.Any(), gomock.Any()).Return(domain.Position{}, errors.New("insert failed"))
			},
			wantErr: errors.New("insert failed"),
		},
		{
			name:       "future recorded_at rejected before transaction",
			recordedAt: time.Now().Add(2 * time.Minute),
			coords:     domain.NewCoordinates(59.9343, 30.3351),
			setup: func(_ *Mockrepository, _ *MocktxManager, _ *MocktripMetrics, _ *MockeventLogger) {
			},
			wantErr: domain.ErrValidation,
		},
		{
			name:       "out of range coordinates rejected before transaction",
			recordedAt: testTime,
			coords:     domain.NewCoordinates(91, 30.3351),
			setup: func(_ *Mockrepository, _ *MocktxManager, _ *MocktripMetrics, _ *MockeventLogger) {
			},
			wantErr: domain.ErrValidation,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			repo := NewMockrepository(ctrl)
			tx := NewMocktxManager(ctrl)
			metrics := NewMocktripMetrics(ctrl)
			log := NewMockeventLogger(ctrl)
			pending := NewMockpendingRequests(ctrl)

			tt.setup(repo, tx, metrics, log)
			if tt.wantCancel {
				pending.EXPECT().Cancel(testTripID)
			}

			uc := New(repo, tx, metrics, log, pending)
			position, err := uc.Save(context.Background(), testTripID, tt.coords, tt.recordedAt)

			if tt.wantErr != nil {
				if err == nil {
					t.Fatalf("Save error = nil, want %v", tt.wantErr)
				}
				if !errors.Is(err, tt.wantErr) && err.Error() != tt.wantErr.Error() {
					t.Fatalf("Save error = %v, want %v", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Save: %v", err)
			}
			if position.ID != tt.wantID {
				t.Errorf("position ID = %d, want %d", position.ID, tt.wantID)
			}
		})
	}
}
