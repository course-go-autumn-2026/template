package trip

import (
	"time"
	"uuid"
)

type StaleTrip struct {
	ID          uuid.UUID
	DriverID    uuid.UUID
	SilentSince time.Time
}
