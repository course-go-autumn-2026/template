//go:build integration

package trip

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
	"uuid"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/isOdin-l/HSE_GolangCourse.git/internal/config"
	"github.com/isOdin-l/HSE_GolangCourse.git/internal/domain/trip"
	"github.com/isOdin-l/HSE_GolangCourse.git/internal/infra/postgres"
	"github.com/isOdin-l/HSE_GolangCourse.git/internal/infra/postgres/transaction"
	"github.com/isOdin-l/HSE_GolangCourse.git/internal/queries"
)

func TestMain(m *testing.M) {
	os.Exit(run(m))
}

func run(m *testing.M) int {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	container, url, err := startPostgres(ctx)
	if err != nil {
		fmt.Printf("integration tests setup failed: %v (hint: %s)\n", err, integrationDBSetupHint)
		return -1
	}
	os.Setenv("DATABASE_URL", url)
	defer func() { _ = container.Terminate(context.WithoutCancel(ctx)) }()

	return m.Run()
}

func startPostgres(ctx context.Context) (testcontainers.Container, string, error) {
	container, err := tcpostgres.Run(ctx, "postgres:17-alpine",
		tcpostgres.WithDatabase("tripgo"),
		tcpostgres.WithUsername("tripgo"),
		tcpostgres.WithPassword("tripgo"),
		tcpostgres.BasicWaitStrategies(),
	)
	if err != nil {
		return nil, "", fmt.Errorf("start postgres container: %w", err)
	}

	url, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		_ = container.Terminate(context.WithoutCancel(ctx))
		return nil, "", fmt.Errorf("container connection string: %w", err)
	}

	if err := migrate(ctx, url); err != nil {
		_ = container.Terminate(context.WithoutCancel(ctx))
		return nil, "", err
	}

	return container, url, nil
}

func migrate(ctx context.Context, url string) error {
	db, err := sql.Open("pgx", url)
	if err != nil {
		return fmt.Errorf("open migrations db: %w", err)
	}
	defer db.Close()

	migrationsDir := os.DirFS(filepath.Join("..", "..", "..", "migrations"))
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrationsDir)
	if err != nil {
		return fmt.Errorf("goose provider: %w", err)
	}
	if _, err := provider.Up(ctx); err != nil {
		return fmt.Errorf("apply migrations: %w", err)
	}
	return nil
}

const integrationDBSetupHint = "integration tests need Docker (testcontainers starts a disposable postgres:17-alpine)"

const tripsCollection = "trips"

func newDatabase(t *testing.T) (*postgres.Database, *transaction.TransactionManager) {
	t.Helper()

	return newDatabaseWithOptions(t)
}

func newDatabaseWithOptions(t *testing.T, opts ...postgres.Option) (*postgres.Database, *transaction.TransactionManager) {
	t.Helper()

	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip(integrationDBSetupHint)
	}

	cfg := &config.DbConfig{
		Url:             url,
		MaxConns:        4,
		MinConns:        1,
		ConnectTimeout:  5 * time.Second,
		MaxConnLifeTime: time.Minute,
		QueryTimeout:    3 * time.Second,
	}

	database, err := postgres.New(context.Background(), cfg, opts...)
	if err != nil {
		t.Fatalf("connect to PostgreSQL: %v (hint: %s)", err, integrationDBSetupHint)
	}
	t.Cleanup(database.Close)

	return database, transaction.New(database.Pool())
}

func newRepository(t *testing.T) (*Repository, *postgres.Database, *transaction.TransactionManager) {
	t.Helper()

	database, txManager := newDatabase(t)
	sqlQueries := queries.New(database, 3*time.Second)

	return New(database, sqlQueries), database, txManager
}

func testTrip(id, userID, driverID uuid.UUID) trip.Trip {
	return trip.RestoreTrip(
		id, userID, driverID,
		trip.NewCoordinates(59.93, 30.31),
		trip.NewCoordinates(60.01, 30.26),
		1450,
		trip.StatusActive,
		time.Now().UTC().Truncate(time.Millisecond),
		nil,
		nil,
	)
}

func cleanupTrip(t *testing.T, db *postgres.Database, tripID uuid.UUID) {
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()

		_, _ = db.Exec(ctx, "DELETE FROM trip_status_history WHERE trip_id = $1", tripID)
		_, _ = db.Exec(ctx, "DELETE FROM trips WHERE id = $1", tripID)
	})
}

func countTrips(t *testing.T, db *postgres.Database, tripID uuid.UUID) int {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	var n int
	if err := db.QueryRow(ctx, "SELECT count(*) FROM trips WHERE id = $1", tripID).Scan(&n); err != nil {
		t.Fatalf("count trips: %v", err)
	}
	return n
}

func countHistory(t *testing.T, db *postgres.Database, tripID uuid.UUID) int {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	var n int
	if err := db.QueryRow(ctx,
		"SELECT count(*) FROM trip_status_history WHERE trip_id = $1", tripID,
	).Scan(&n); err != nil {
		t.Fatalf("count history: %v", err)
	}
	return n
}

func assertTripEqual(t *testing.T, want, got trip.Trip) {
	t.Helper()

	if want.ID != got.ID || want.UserID != got.UserID || want.DriverID != got.DriverID || want.StartCoordinates != got.StartCoordinates ||
		want.EndCoordinates != got.EndCoordinates || want.Price != got.Price || want.Status != got.Status {
		t.Errorf("trip = %+v, want %+v", got, want)
	}
	if !want.StartedAt.Equal(got.StartedAt) {
		t.Errorf("started_at = %v, want %v", got.StartedAt, want.StartedAt)
	}
	switch {
	case want.FinishedAt == nil && got.FinishedAt != nil:
		t.Errorf("finished_at = %v, want nil", got.FinishedAt)
	case want.FinishedAt != nil && (got.FinishedAt == nil || !got.FinishedAt.Equal(*want.FinishedAt)):
		t.Errorf("finished_at = %v, want %v", got.FinishedAt, want.FinishedAt)
	}
}

func TestRepositoryRoundTrip(t *testing.T) {
	repo, db, _ := newRepository(t)

	tripID := uuid.NewV7()
	userID := uuid.NewV7()
	driverID := uuid.NewV7()
	created := testTrip(tripID, userID, driverID)
	cleanupTrip(t, db, tripID)

	if err := repo.Save(context.Background(), created); err != nil {
		t.Fatalf("Save: %v", err)
	}

	got, err := repo.Get(context.Background(), tripID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}

	assertTripEqual(t, created, got)
}

func TestDatabaseInstrumentation(t *testing.T) {
	spanRecorder := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spanRecorder))

	metricReader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(metricReader))

	db, _ := newDatabaseWithOptions(t, postgres.WithOtel(tp, mp))

	ctx, parentSpan := tp.Tracer("test").Start(context.Background(), "request")
	defer parentSpan.End()

	var count int
	if err := db.QueryRow(ctx, "SELECT count(*) FROM trips").Scan(&count); err != nil {
		t.Fatalf("select trips: %v", err)
	}

	if _, err := db.Exec(ctx, "SELECT * FROM missing_table"); err == nil {
		t.Fatal("select missing_table error = nil, want error")
	}

	spans := spanRecorder.Ended()

	selectSpan := findSpan(t, spans, "db.collection.name", tripsCollection)
	assertSpanAttribute(t, selectSpan, "db.operation.name", "SELECT")

	errorSpan := findSpan(t, spans, "db.collection.name", "missing_table")
	if errorSpan.Status().Code != codes.Error {
		t.Errorf("error span status = %v, want Error", errorSpan.Status().Code)
	}
	if value, ok := spanAttribute(errorSpan, "error.type"); !ok || value == "" {
		t.Error("error span has no error.type")
	}

	var metrics metricdata.ResourceMetrics
	if err := metricReader.Collect(ctx, &metrics); err != nil {
		t.Fatalf("collect metrics: %v", err)
	}

	var tripsPoint, missingPoint bool
	for _, point := range dbDurationPoints(t, metrics) {
		collection, _ := point.Attributes.Value(attribute.Key("db.collection.name"))
		operation, _ := point.Attributes.Value(attribute.Key("db.operation.name"))
		errorType, _ := point.Attributes.Value(attribute.Key("error.type"))

		switch collection.AsString() {
		case tripsCollection:
			tripsPoint = true
			if operation.AsString() != "SELECT" {
				t.Errorf("trips operation = %q, want SELECT", operation.AsString())
			}
			if errorType.AsString() != "" {
				t.Errorf("trips error.type = %q, want empty", errorType.AsString())
			}
		case "missing_table":
			missingPoint = true
			if errorType.AsString() == "" {
				t.Error("missing_table error.type is empty")
			}
		}
	}

	if !tripsPoint {
		t.Error("metric point for trips not found")
	}
	if !missingPoint {
		t.Error("metric point for missing_table not found")
	}
}

func spanAttribute(span sdktrace.ReadOnlySpan, key string) (string, bool) {
	for _, attr := range span.Attributes() {
		if string(attr.Key) == key {
			return attr.Value.AsString(), true
		}
	}

	return "", false
}

func findSpan(t *testing.T, spans []sdktrace.ReadOnlySpan, key, value string) sdktrace.ReadOnlySpan {
	t.Helper()

	for _, span := range spans {
		if got, ok := spanAttribute(span, key); ok && got == value {
			return span
		}
	}

	t.Fatalf("span with %s=%q not found", key, value)

	return nil
}

func assertSpanAttribute(t *testing.T, span sdktrace.ReadOnlySpan, key, want string) {
	t.Helper()

	got, ok := spanAttribute(span, key)
	if !ok {
		t.Fatalf("span attribute %q not found", key)
	}
	if got != want {
		t.Errorf("span attribute %q = %q, want %q", key, got, want)
	}
}

func dbDurationPoints(t *testing.T, metrics metricdata.ResourceMetrics) []metricdata.HistogramDataPoint[float64] {
	t.Helper()

	for _, scope := range metrics.ScopeMetrics {
		for _, metric := range scope.Metrics {
			if metric.Name != "db.client.operation.duration" {
				continue
			}

			histogram, ok := metric.Data.(metricdata.Histogram[float64])
			if !ok {
				t.Fatalf("metric data = %T, want Histogram", metric.Data)
			}

			return histogram.DataPoints
		}
	}

	t.Fatal("db.client.operation.duration was not recorded")

	return nil
}

func TestRepositoryFinishUpdate(t *testing.T) {
	repo, db, _ := newRepository(t)

	tripID := uuid.NewV7()
	driverID := uuid.NewV7()
	created := testTrip(tripID, uuid.NewV7(), driverID)
	cleanupTrip(t, db, tripID)

	if err := repo.Save(context.Background(), created); err != nil {
		t.Fatalf("Save: %v", err)
	}

	finishTime := time.Date(2026, 11, 10, 18, 0, 0, 0, time.UTC)
	if err := created.Finish(finishTime); err != nil {
		t.Fatalf("Finish: %v", err)
	}
	if err := repo.Update(context.Background(), created); err != nil {
		t.Fatalf("Update: %v", err)
	}

	got, err := repo.Get(context.Background(), tripID)
	if err != nil {
		t.Fatalf("Get after update: %v", err)
	}

	assertTripEqual(t, created, got)
}

func TestRepositoryConcurrentFinish(t *testing.T) {
	repo, db, txManager := newRepository(t)

	tripID := uuid.NewV7()
	created := testTrip(tripID, uuid.NewV7(), uuid.NewV7())
	cleanupTrip(t, db, tripID)

	if err := repo.Save(context.Background(), created); err != nil {
		t.Fatalf("Save: %v", err)
	}

	finishTime := time.Date(2026, 11, 10, 18, 0, 0, 0, time.UTC)
	ready := make(chan struct{}, 2)
	release := make(chan struct{})
	results := make(chan error, 2)

	finish := func() {
		results <- txManager.Do(context.Background(), func(ctx context.Context) error {
			tr, err := repo.Get(ctx, tripID)
			ready <- struct{}{}
			if err != nil {
				return err
			}

			// Оба запроса должны прочитать active до того, как кто-то сделает UPDATE.
			<-release

			from := tr.Status
			if err := tr.Finish(finishTime); err != nil {
				return err
			}
			if err := repo.Update(ctx, tr); err != nil {
				return err
			}

			return repo.SaveStatusChange(ctx, trip.StatusEvent{
				TripID: tripID,
				From:   &from,
				To:     trip.StatusCompleted,
				Reason: "trip finished",
			})
		})
	}

	go finish()
	go finish()

	for range 2 {
		<-ready
	}
	close(release)

	var succeeded, completed int
	for range 2 {
		err := <-results
		switch {
		case err == nil:
			succeeded++
		case errors.Is(err, trip.ErrTripCompleted):
			completed++
		default:
			t.Fatalf("finish error = %v, want nil or ErrTripCompleted", err)
		}
	}

	if succeeded != 1 || completed != 1 {
		t.Fatalf("results = succeeded %d, completed %d; want 1 and 1", succeeded, completed)
	}

	if got := countHistory(t, db, tripID); got != 1 {
		t.Errorf("history rows = %d, want 1", got)
	}

	got, err := repo.Get(context.Background(), tripID)
	if err != nil {
		t.Fatalf("Get after finish: %v", err)
	}
	if got.Status != trip.StatusCompleted {
		t.Errorf("status = %q, want %q", got.Status, trip.StatusCompleted)
	}
}

func TestRepositoryDriverBusy(t *testing.T) {
	repo, db, _ := newRepository(t)

	driverID := uuid.NewV7()
	first := testTrip(uuid.NewV7(), uuid.NewV7(), driverID)
	cleanupTrip(t, db, first.ID)

	if err := repo.Save(context.Background(), first); err != nil {
		t.Fatalf("Save first: %v", err)
	}

	second := testTrip(uuid.NewV7(), uuid.NewV7(), driverID)
	cleanupTrip(t, db, second.ID)

	err := repo.Save(context.Background(), second)
	if !errors.Is(err, trip.ErrDriverBusy) {
		t.Fatalf("Save second for busy driver error = %v, want ErrDriverBusy", err)
	}

	if got := countTrips(t, db, second.ID); got != 0 {
		t.Errorf("busy trip inserted anyway: %d rows", got)
	}
}

func TestRepositoryTripNotFound(t *testing.T) {
	repo, _, _ := newRepository(t)

	_, err := repo.Get(context.Background(), uuid.NewV7())
	if !errors.Is(err, trip.ErrTripNotFound) {
		t.Fatalf("Get missing trip error = %v, want ErrTripNotFound", err)
	}
}

func TestRepositoryStatusHistory(t *testing.T) {
	repo, db, _ := newRepository(t)

	tripID := uuid.NewV7()
	created := testTrip(tripID, uuid.NewV7(), uuid.NewV7())
	cleanupTrip(t, db, tripID)

	if err := repo.Save(context.Background(), created); err != nil {
		t.Fatalf("Save: %v", err)
	}

	event := trip.StatusEvent{
		TripID: tripID,
		To:     trip.StatusActive,
		Reason: "trip created",
	}
	if err := repo.SaveStatusChange(context.Background(), event); err != nil {
		t.Fatalf("SaveStatusChange: %v", err)
	}

	if got := countHistory(t, db, tripID); got != 1 {
		t.Errorf("history rows = %d, want 1", got)
	}
}

func TestRepositoryReady(t *testing.T) {
	repo, _, _ := newRepository(t)

	if err := repo.Ready(context.Background()); err != nil {
		t.Fatalf("Ready: %v", err)
	}
}

func TestTransactionRollbackWholeFlow(t *testing.T) {
	repo, db, txManager := newRepository(t)

	scenarios := []struct {
		name     string
		forceErr bool
	}{
		{name: "error rolls back trip and history inserts", forceErr: true},
		{name: "success persists trip and history inserts", forceErr: false},
	}

	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) {
			tripID := uuid.NewV7()
			cleanupTrip(t, db, tripID)
			created := testTrip(tripID, uuid.NewV7(), uuid.NewV7())

			txErr := txManager.Do(context.Background(), func(ctx context.Context) error {
				if err := repo.Save(ctx, created); err != nil {
					return fmt.Errorf("save trip: %w", err)
				}
				if err := repo.SaveStatusChange(ctx, trip.StatusEvent{
					TripID: tripID,
					To:     trip.StatusActive,
					Reason: "trip created",
				}); err != nil {
					return fmt.Errorf("save status change: %w", err)
				}

				if scenario.forceErr {
					return errors.New("business failure inside transaction")
				}
				return nil
			})

			if scenario.forceErr && txErr == nil {
				t.Fatal("Do error = nil, want failure")
			}
			if !scenario.forceErr && txErr != nil {
				t.Fatalf("Do error = %v, want nil", txErr)
			}

			wantTrips, wantHistory := 1, 1
			if scenario.forceErr {
				wantTrips, wantHistory = 0, 0
			}

			if got := countTrips(t, db, tripID); got != wantTrips {
				t.Errorf("trip rows = %d, want %d", got, wantTrips)
			}
			if got := countHistory(t, db, tripID); got != wantHistory {
				t.Errorf("history rows = %d, want %d", got, wantHistory)
			}
		})
	}
}
