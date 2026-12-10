package create

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"go.uber.org/mock/gomock"

	domain "github.com/isOdin-l/HSE_GolangCourse.git/internal/domain/trip"
)

func TestUseCaseCreate(t *testing.T) {
	delegateInTx := func(ctx context.Context, fn func(ctx context.Context) error) error {
		return fn(ctx)
	}

	storageErr := errors.New("storage failed")
	historyErr := errors.New("history failed")

	input := domain.RestoreTrip(
		uuid.NewV7(), uuid.NewV7(), uuid.NewV7(),
		domain.Coordinates{Latitude: 59.93, Longitude: 30.31},
		domain.Coordinates{Latitude: 60.01, Longitude: 30.26},
		1500,
		domain.StatusActive,
		time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC),
		nil,
		nil,
	)

	tests := []struct {
		name    string
		setup   func(t *testing.T, repo *Mockrepository, tx *MocktxManager)
		wantErr error
	}{
		{
			name: "success persists trip and status event inside transaction",
			setup: func(t *testing.T, repo *Mockrepository, tx *MocktxManager) {
				tx.EXPECT().Do(gomock.Any(), gomock.Any()).DoAndReturn(delegateInTx)

				callOrder := make([]string, 0, 2)

				repo.EXPECT().Save(gomock.Any(), input).DoAndReturn(
					func(_ context.Context, trip domain.Trip) error {
						callOrder = append(callOrder, "save")
						return nil
					},
				).Times(1)
				repo.EXPECT().SaveStatusChange(gomock.Any(), gomock.Any()).DoAndReturn(
					func(_ context.Context, event domain.StatusEvent) error {
						if event.TripID != input.ID {
							t.Errorf("SaveStatusChange trip_id = %v, want %v", event.TripID, input.ID)
						}
						if event.From != nil {
							t.Errorf("SaveStatusChange from = %v, want nil for initial transition", event.From)
						}
						if event.To != input.Status {
							t.Errorf("SaveStatusChange to = %q, want %q", event.To, input.Status)
						}
						if event.Reason == "" {
							t.Error("SaveStatusChange reason is empty")
						}
						callOrder = append(callOrder, "status_event")
						return nil
					},
				).Times(1)

				t.Cleanup(func() {
					if len(callOrder) != 2 || callOrder[0] != "save" || callOrder[1] != "status_event" {
						t.Errorf("call order = %v, want [save status_event]", callOrder)
					}
				})
			},
		},
		{
			name: "driver busy stops status event and propagates",
			setup: func(t *testing.T, repo *Mockrepository, tx *MocktxManager) {
				tx.EXPECT().Do(gomock.Any(), gomock.Any()).DoAndReturn(delegateInTx)
				repo.EXPECT().Save(gomock.Any(), input).Return(domain.ErrDriverBusy)
			},
			wantErr: domain.ErrDriverBusy,
		},
		{
			name: "repository error propagates",
			setup: func(t *testing.T, repo *Mockrepository, tx *MocktxManager) {
				tx.EXPECT().Do(gomock.Any(), gomock.Any()).DoAndReturn(delegateInTx)
				repo.EXPECT().Save(gomock.Any(), input).Return(storageErr)
			},
			wantErr: storageErr,
		},
		{
			name: "status event error propagates",
			setup: func(t *testing.T, repo *Mockrepository, tx *MocktxManager) {
				tx.EXPECT().Do(gomock.Any(), gomock.Any()).DoAndReturn(delegateInTx)
				repo.EXPECT().Save(gomock.Any(), input).Return(nil)
				repo.EXPECT().SaveStatusChange(gomock.Any(), gomock.Any()).Return(historyErr)
			},
			wantErr: historyErr,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			repo := NewMockrepository(ctrl)
			tx := NewMocktxManager(ctrl)
			metrics := NewMocktripMetrics(ctrl)
			logger := NewMockeventLogger(ctrl)
			tt.setup(t, repo, tx)

			if tt.wantErr == nil {
				metrics.EXPECT().TripCreated(gomock.Any()).Times(1)
				logger.EXPECT().Info(gomock.Any(), "trip created", gomock.Any()).Times(1)
			}

			uc := New(repo, tx, metrics, logger)

			got, err := uc.Create(context.Background(), input)

			if tt.wantErr == nil {
				if err != nil {
					t.Fatalf("Create error = %v, want nil", err)
				}
				if got != input {
					t.Errorf("Create returned = %+v, want %+v", got, input)
				}
			} else if !errors.Is(err, tt.wantErr) {
				t.Fatalf("Create error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}
