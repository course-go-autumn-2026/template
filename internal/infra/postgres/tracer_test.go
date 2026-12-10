package postgres

import "testing"

const tripsTable = "trips"

func TestCollectionFromSQL(t *testing.T) {
	tests := []struct {
		name string
		sql  string
		want string
	}{
		{name: "select", sql: "SELECT id FROM trips WHERE id = $1", want: tripsTable},
		{name: "insert", sql: "INSERT INTO trip_status_history (trip_id) VALUES ($1)", want: "trip_status_history"},
		{name: "update", sql: "UPDATE trips SET status = $1 WHERE id = $2", want: tripsTable},
		{name: "delete", sql: "DELETE FROM trips WHERE id = $1", want: tripsTable},
		{name: "quoted", sql: `SELECT * FROM "trips"`, want: tripsTable},
		{name: "no table", sql: "SELECT 1", want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := collectionFromSQL(tt.sql); got != tt.want {
				t.Errorf("collectionFromSQL(%q) = %q, want %q", tt.sql, got, tt.want)
			}
		})
	}
}
