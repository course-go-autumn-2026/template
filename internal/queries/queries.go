package queries

//go:generate go tool mockgen -source ${GOFILE} -destination mocks_test.go -package ${GOPACKAGE}

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	sq "github.com/Masterminds/squirrel"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	domain "github.com/isOdin-l/HSE_GolangCourse.git/internal/domain/trip"
)

var qb = sq.StatementBuilder.PlaceholderFormat(sq.Dollar)

type DBTX interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

const (
	tripColumns            = "id, user_id, driver_id, start_latitude, start_longitude, end_latitude, end_longitude, price, status, started_at, finished_at, last_position_at"
	tripTable              = "trips"
	tripStatusHistoryTable = "trip_status_history"

	tripStatusField = "status"
)

type Queries struct {
	db           DBTX
	queryTimeout time.Duration
}

func New(db DBTX, queryTimeout time.Duration) *Queries {
	return &Queries{db: db, queryTimeout: queryTimeout}
}

func (q *Queries) queryCtx(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, q.queryTimeout)
}

func (q *Queries) GetTrip(ctx context.Context, id uuid.UUID) (domain.Trip, error) {
	return q.getTrip(ctx, id, false)
}

func (q *Queries) GetTripForUpdate(ctx context.Context, id uuid.UUID) (domain.Trip, error) {
	return q.getTrip(ctx, id, true)
}

func (q *Queries) getTrip(ctx context.Context, id uuid.UUID, forUpdate bool) (domain.Trip, error) {
	qctx, cancel := q.queryCtx(ctx)
	defer cancel()

	builder := qb.Select(tripColumns).
		From(tripTable).
		Where(sq.Eq{"id": id.String()})
	if forUpdate {
		builder = builder.Suffix("FOR UPDATE")
	}

	sql, args, err := builder.ToSql()
	if err != nil {
		return domain.Trip{}, fmt.Errorf("build select trip: %w", err)
	}

	var trip dbTrip
	err = q.db.QueryRow(qctx, sql, args...).Scan(
		&trip.ID,
		&trip.UserID,
		&trip.DriverID,
		&trip.StartLatitude,
		&trip.StartLongitude,
		&trip.EndLatitude,
		&trip.EndLongitude,
		&trip.Price,
		&trip.Status,
		&trip.StartedAt,
		&trip.FinishedAt,
		&trip.LastPositionAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Trip{}, domain.ErrTripNotFound
		}
		return domain.Trip{}, fmt.Errorf("get trip: %w", err)
	}

	return trip.toDomain(), nil
}

func (q *Queries) InsertTripPosition(ctx context.Context, position domain.Position) (domain.Position, error) {
	qctx, cancel := q.queryCtx(ctx)
	defer cancel()

	sql, args, err := qb.Insert("trip_positions").
		Columns("trip_id", "latitude", "longitude", "recorded_at").
		Values(
			position.TripID,
			position.Coordinates.Latitude,
			position.Coordinates.Longitude,
			position.RecordedAt,
		).
		Suffix("RETURNING id").
		ToSql()
	if err != nil {
		return domain.Position{}, fmt.Errorf("build insert trip position: %w", err)
	}

	if err := q.db.QueryRow(qctx, sql, args...).Scan(&position.ID); err != nil {
		return domain.Position{}, fmt.Errorf("insert trip position: %w", err)
	}

	return position, nil
}

func (q *Queries) UpdateTripLastPosition(ctx context.Context, id uuid.UUID, recordedAt time.Time) error {
	qctx, cancel := q.queryCtx(ctx)
	defer cancel()

	sql, args, err := qb.Update(tripTable).
		Set("last_position_at", sq.Expr("GREATEST(last_position_at, ?)", recordedAt)).
		Set("updated_at", time.Now()).
		Where(sq.Eq{"id": id.String()}).
		ToSql()
	if err != nil {
		return fmt.Errorf("build update trip last position: %w", err)
	}

	tag, err := q.db.Exec(qctx, sql, args...)
	if err != nil {
		return fmt.Errorf("update trip last position: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrTripNotFound
	}

	return nil
}

func (q *Queries) ListTripPositions(ctx context.Context, id uuid.UUID) ([]domain.Position, error) {
	qctx, cancel := q.queryCtx(ctx)
	defer cancel()

	sql, args, err := qb.Select("id", "trip_id", "latitude", "longitude", "recorded_at").
		From("trip_positions").
		Where(sq.Eq{"trip_id": id.String()}).
		OrderBy("recorded_at", "id").
		ToSql()
	if err != nil {
		return nil, fmt.Errorf("build list trip positions: %w", err)
	}

	rows, err := q.db.Query(qctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("list trip positions: %w", err)
	}
	defer rows.Close()

	positions := make([]domain.Position, 0)
	for rows.Next() {
		var position domain.Position
		if err := rows.Scan(
			&position.ID,
			&position.TripID,
			&position.Coordinates.Latitude,
			&position.Coordinates.Longitude,
			&position.RecordedAt,
		); err != nil {
			return nil, fmt.Errorf("scan trip position: %w", err)
		}
		positions = append(positions, position)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate trip positions: %w", err)
	}

	return positions, nil
}

func (q *Queries) IsStaleTrip(ctx context.Context, id uuid.UUID, staleAfter time.Duration) (bool, error) {
	qctx, cancel := q.queryCtx(ctx)
	defer cancel()

	sql, args, err := qb.Select("TRUE").
		From(tripTable).
		Where(sq.Eq{"id": id.String(), tripStatusField: string(domain.StatusActive)}).
		Where(sq.Expr(
			"COALESCE(last_position_at, started_at) < now() - make_interval(secs => ?)",
			staleAfter.Seconds(),
		)).
		ToSql()
	if err != nil {
		return false, fmt.Errorf("build check stale trip: %w", err)
	}

	var stale bool
	if err := q.db.QueryRow(qctx, sql, args...).Scan(&stale); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, fmt.Errorf("check stale trip: %w", err)
	}

	return stale, nil
}

func (q *Queries) ListStaleTrips(ctx context.Context, staleAfter time.Duration) ([]domain.StaleTrip, error) {
	qctx, cancel := q.queryCtx(ctx)
	defer cancel()

	sql, args, err := qb.Select(
		"id",
		"driver_id",
		"COALESCE(last_position_at, started_at) AS silent_since",
	).
		From(tripTable).
		Where(sq.Eq{tripStatusField: string(domain.StatusActive)}).
		Where(sq.Expr(
			"COALESCE(last_position_at, started_at) < now() - make_interval(secs => ?)",
			staleAfter.Seconds(),
		)).
		OrderBy("COALESCE(last_position_at, started_at)", "id").
		ToSql()
	if err != nil {
		return nil, fmt.Errorf("build list stale trips: %w", err)
	}

	rows, err := q.db.Query(qctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("list stale trips: %w", err)
	}
	defer rows.Close()

	trips := make([]domain.StaleTrip, 0)
	for rows.Next() {
		var stale domain.StaleTrip
		if err := rows.Scan(&stale.ID, &stale.DriverID, &stale.SilentSince); err != nil {
			return nil, fmt.Errorf("scan stale trip: %w", err)
		}
		trips = append(trips, stale)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate stale trips: %w", err)
	}

	return trips, nil
}

func (q *Queries) InsertTrip(ctx context.Context, trip domain.Trip) error {
	qctx, cancel := q.queryCtx(ctx)
	defer cancel()

	sql, args, err := qb.Insert(tripTable).
		Columns(
			"id",
			"user_id",
			"driver_id",
			"start_latitude",
			"start_longitude",
			"end_latitude",
			"end_longitude",
			"price",
			"status",
			"started_at",
		).
		Values(
			trip.ID,
			trip.UserID,
			trip.DriverID,
			trip.StartCoordinates.Latitude,
			trip.StartCoordinates.Longitude,
			trip.EndCoordinates.Latitude,
			trip.EndCoordinates.Longitude,
			trip.Price,
			string(trip.Status),
			trip.StartedAt,
		).ToSql()
	if err != nil {
		return fmt.Errorf("build insert trip: %w", err)
	}

	if _, err := q.db.Exec(qctx, sql, args...); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return domain.ErrDriverBusy
		}
		return fmt.Errorf("insert trip: %w", err)
	}

	return nil
}

func (q *Queries) InsertTripStatusChange(ctx context.Context, event domain.StatusEvent) error {
	qctx, cancel := q.queryCtx(ctx)
	defer cancel()

	sql, args, err := qb.Insert(tripStatusHistoryTable).
		Columns("trip_id", "from_status", "to_status", "reason").
		Values(event.TripID, event.From, string(event.To), event.Reason).
		ToSql()
	if err != nil {
		return fmt.Errorf("build insert trip status history: %w", err)
	}

	if _, err := q.db.Exec(qctx, sql, args...); err != nil {
		return fmt.Errorf("insert trip status history: %w", err)
	}

	return nil
}

func (q *Queries) UpdateTrip(ctx context.Context, trip domain.Trip) error {
	qctx, cancel := q.queryCtx(ctx)
	defer cancel()

	sql, args, err := qb.Update(tripTable).
		Set(tripStatusField, string(trip.Status)).
		Set("finished_at", trip.FinishedAt).
		Set("updated_at", time.Now()).
		Where(sq.Eq{
			"id":            trip.ID.String(),
			tripStatusField: string(domain.StatusActive),
		}).
		ToSql()
	if err != nil {
		return fmt.Errorf("build update trip: %w", err)
	}

	tag, err := q.db.Exec(qctx, sql, args...)
	if err != nil {
		return fmt.Errorf("update trip: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrTripCompleted
	}

	return nil
}
