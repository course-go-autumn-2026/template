package container

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/isOdin-l/HSE_GolangCourse.git/internal/config"
	"github.com/isOdin-l/HSE_GolangCourse.git/internal/gateway/push"
	appHttp "github.com/isOdin-l/HSE_GolangCourse.git/internal/http"
	tripCreate "github.com/isOdin-l/HSE_GolangCourse.git/internal/http/trip/create"
	tripFinish "github.com/isOdin-l/HSE_GolangCourse.git/internal/http/trip/finish"
	tripGet "github.com/isOdin-l/HSE_GolangCourse.git/internal/http/trip/get"
	positionCreate "github.com/isOdin-l/HSE_GolangCourse.git/internal/http/trip/position/create"
	positionList "github.com/isOdin-l/HSE_GolangCourse.git/internal/http/trip/position/list"
	tripReady "github.com/isOdin-l/HSE_GolangCourse.git/internal/http/trip/ready"
	"github.com/isOdin-l/HSE_GolangCourse.git/internal/infra/postgres"
	"github.com/isOdin-l/HSE_GolangCourse.git/internal/infra/postgres/transaction"
	"github.com/isOdin-l/HSE_GolangCourse.git/internal/infra/telemetry"
	"github.com/isOdin-l/HSE_GolangCourse.git/internal/queries"
	repoTrip "github.com/isOdin-l/HSE_GolangCourse.git/internal/repository/trip"
	"github.com/isOdin-l/HSE_GolangCourse.git/internal/server"
	usecaseTripCreate "github.com/isOdin-l/HSE_GolangCourse.git/internal/usecase/trip/create"
	usecaseTripFinish "github.com/isOdin-l/HSE_GolangCourse.git/internal/usecase/trip/finish"
	usecaseTripGet "github.com/isOdin-l/HSE_GolangCourse.git/internal/usecase/trip/get"
	usecasePositionList "github.com/isOdin-l/HSE_GolangCourse.git/internal/usecase/trip/position/list"
	usecasePositionSave "github.com/isOdin-l/HSE_GolangCourse.git/internal/usecase/trip/position/save"
	usecaseTripReady "github.com/isOdin-l/HSE_GolangCourse.git/internal/usecase/trip/ready"
	"github.com/isOdin-l/HSE_GolangCourse.git/internal/worker/positions"
)

const (
	meterName = "github.com/isOdin-l/HSE_GolangCourse.git/trip-service"
)

type App struct {
	Logger     *slog.Logger
	HTTPServer *http.Server

	telemetry  *telemetry.Telemetry
	database   *postgres.Database
	positions  *positions.Pool
	pushClient *push.Client
}

func New(ctx context.Context, cfg config.Config) (*App, error) {
	log, err := telemetry.NewLogger(cfg.LogLevel, cfg.ServiceName)
	if err != nil {
		return nil, fmt.Errorf("init logger: %w", err)
	}

	tel, err := telemetry.InitFromConfig(ctx, cfg.TelemetryConfig)
	if err != nil {
		return nil, err
	}

	meter := tel.MeterProvider.Meter(meterName)
	tracer := tel.TracerProvider.Tracer(meterName)

	tripMetrics, err := telemetry.NewTripMetrics(meter)
	if err != nil {
		return nil, fmt.Errorf("init trip metrics: %w", err)
	}

	httpMetrics, err := telemetry.NewHTTPMetrics(meter)
	if err != nil {
		return nil, fmt.Errorf("init http metrics: %w", err)
	}

	positionQueue, err := positions.NewQueue(cfg.QueueSize, cfg.CheckInterval)
	if err != nil {
		return nil, fmt.Errorf("init position queue: %w", err)
	}

	positionMetrics, err := telemetry.NewPositionMetrics(meter, positionQueue.Size)
	if err != nil {
		return nil, fmt.Errorf("init position metrics: %w", err)
	}

	pushClient := push.New(cfg.PushURL, cfg.PushRequestTimeout, tel.TracerProvider)

	database, err := postgres.New(ctx, &cfg.DbConfig,
		postgres.WithOtel(tel.TracerProvider, tel.MeterProvider))
	if err != nil {
		return nil, err
	}

	eventLog := telemetry.NewContextLogger(log)

	// Repositories
	txManager := transaction.New(database.Pool())
	sqlQueries := queries.New(database, cfg.QueryTimeout)
	repo := repoTrip.New(database, sqlQueries)

	scanner, err := positions.NewScanner(
		repo,
		positionQueue,
		positionMetrics,
		eventLog,
		cfg.CheckInterval,
		cfg.StaleAfter,
		nil,
		tracer,
	)
	if err != nil {
		return nil, fmt.Errorf("init position scanner: %w", err)
	}

	positionPool, err := positions.NewPool(
		scanner,
		positionQueue,
		pushClient,
		repo,
		positionMetrics,
		eventLog,
		cfg.Workers,
		cfg.PushRequestTimeout,
		cfg.StaleAfter,
		tracer,
	)
	if err != nil {
		return nil, fmt.Errorf("init position worker pool: %w", err)
	}

	// UseCases
	createTrips := usecaseTripCreate.New(repo, txManager, tripMetrics, eventLog)
	finishTrips := usecaseTripFinish.New(repo, txManager, tripMetrics, eventLog)
	getTrips := usecaseTripGet.New(repo)
	savePosition := usecasePositionSave.New(repo, txManager, tripMetrics, eventLog, positionQueue)
	listPositions := usecasePositionList.New(repo)
	readyUseCase := usecaseTripReady.New(repo)

	// Handlers
	handler := appHttp.New(
		tripCreate.New(createTrips),
		tripGet.New(getTrips),
		tripFinish.New(finishTrips),
		positionCreate.New(savePosition),
		positionList.New(listPositions),
		tripReady.New(readyUseCase, eventLog),
		log,
	)

	// HTTP Server
	httpServer := server.New(handler, cfg.ServerConfig, log,
		tel.TracerProvider, tel.MeterProvider, httpMetrics)

	return &App{
		Logger:     log,
		HTTPServer: httpServer,
		telemetry:  tel,
		database:   database,
		positions:  positionPool,
		pushClient: pushClient,
	}, nil
}

// Запуск фоновых компонентов: сканера и пула воркеров
func (a *App) Start() {
	a.positions.Start()
}

func (a *App) GracefulShutdown(ctx context.Context) error {
	errs := make([]error, 0, 3)
	errs = append(errs, a.HTTPServer.Shutdown(ctx))
	errs = append(errs, a.positions.Shutdown(ctx))

	a.pushClient.Close()
	a.database.Close()

	errs = append(errs, a.telemetry.Shutdown())

	return errors.Join(errs...)
}
