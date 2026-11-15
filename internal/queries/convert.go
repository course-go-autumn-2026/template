package queries

import (
	"time"
	"uuid"

	domain "github.com/isOdin-l/HSE_GolangCourse.git/internal/domain/trip"
)

type dbTrip struct {
	ID             uuid.UUID
	UserID         uuid.UUID
	DriverID       uuid.UUID
	StartLatitude  float64
	StartLongitude float64
	EndLatitude    float64
	EndLongitude   float64
	Price          int64
	Status         string
	StartedAt      time.Time
	FinishedAt     *time.Time
}

func (t dbTrip) toDomain() domain.Trip {
	return domain.NewDomainTrip(
		t.ID, t.UserID, t.DriverID,
		t.StartLatitude, t.StartLongitude, t.EndLatitude, t.EndLongitude,
		t.Price,
		domain.Status(t.Status),
		t.StartedAt,
		t.FinishedAt,
	)
}
