//go:build integration

package trip

import (
	"context"
	"testing"
	"time"
	"uuid"

	domain "github.com/isOdin-l/HSE_GolangCourse.git/internal/domain/trip"
)

func TestRepositoryListStaleTripsIntegration(t *testing.T) {
	repo, db, _ := newRepository(t)
	ctx := context.Background()
	now := time.Now().UTC()
	staleAfter := time.Minute

	makeTrip := func(startedAt time.Time) domain.Trip {
		tr := testTrip(uuid.NewV7(), uuid.NewV7(), uuid.NewV7())
		tr.StartedAt = startedAt
		cleanupTrip(t, db, tr.ID)
		if err := repo.Save(ctx, tr); err != nil {
			t.Fatalf("Save trip %s: %v", tr.ID, err)
		}
		return tr
	}

	lonely := makeTrip(now.Add(-3 * time.Hour))

	oldPosition := makeTrip(now.Add(-5 * time.Hour))
	if err := repo.TouchLastPosition(ctx, oldPosition.ID, now.Add(-4*time.Hour)); err != nil {
		t.Fatalf("TouchLastPosition old trip: %v", err)
	}

	fresh := makeTrip(now.Add(-3 * time.Hour))
	if err := repo.TouchLastPosition(ctx, fresh.ID, now.Add(-10*time.Second)); err != nil {
		t.Fatalf("TouchLastPosition fresh trip: %v", err)
	}

	completed := makeTrip(now.Add(-3 * time.Hour))
	if err := completed.Finish(now); err != nil {
		t.Fatalf("Finish completed trip: %v", err)
	}
	if err := repo.Update(ctx, completed); err != nil {
		t.Fatalf("Update completed trip: %v", err)
	}

	candidates, err := repo.ListStaleTrips(ctx, staleAfter)
	if err != nil {
		t.Fatalf("ListStaleTrips: %v", err)
	}

	byID := make(map[uuid.UUID]domain.StaleTrip, len(candidates))
	for _, candidate := range candidates {
		byID[candidate.ID] = candidate
	}

	if _, ok := byID[lonely.ID]; !ok {
		t.Errorf("lonely active trip %s is missing from stale candidates", lonely.ID)
	}
	if _, ok := byID[oldPosition.ID]; !ok {
		t.Errorf("trip with old position %s is missing from stale candidates", oldPosition.ID)
	}
	if _, ok := byID[fresh.ID]; ok {
		t.Errorf("fresh trip %s should not be stale", fresh.ID)
	}
	if _, ok := byID[completed.ID]; ok {
		t.Errorf("completed trip %s should not be stale", completed.ID)
	}

	for _, tt := range []struct {
		name string
		id   uuid.UUID
		want bool
	}{
		{name: "lonely active trip", id: lonely.ID, want: true},
		{name: "trip with old position", id: oldPosition.ID, want: true},
		{name: "fresh trip", id: fresh.ID, want: false},
		{name: "completed trip", id: completed.ID, want: false},
	} {
		got, err := repo.IsStaleTrip(ctx, tt.id, staleAfter)
		if err != nil {
			t.Fatalf("IsStaleTrip(%s): %v", tt.name, err)
		}
		if got != tt.want {
			t.Errorf("IsStaleTrip(%s) = %t, want %t", tt.name, got, tt.want)
		}
	}

	oldIndex, oldFound := indexOf(candidates, oldPosition.ID)
	lonelyIndex, lonelyFound := indexOf(candidates, lonely.ID)
	if oldFound && lonelyFound && oldIndex > lonelyIndex {
		t.Errorf("trips order is wrong: old position index = %d, lonely index = %d", oldIndex, lonelyIndex)
	}
}

func indexOf(candidates []domain.StaleTrip, id uuid.UUID) (int, bool) {
	for i, candidate := range candidates {
		if candidate.ID == id {
			return i, true
		}
	}

	return 0, false
}
