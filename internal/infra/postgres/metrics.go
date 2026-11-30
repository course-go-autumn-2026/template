package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/exaring/otelpgx"
	"github.com/jackc/pgx/v5"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	semconv "go.opentelemetry.io/otel/semconv/v1.37.0"
)

const (
	instrumentationName = "github.com/isOdin-l/HSE_GolangCourse.git/internal/infra/postgres"
	dbOperationDuration = "db.client.operation.duration"
)

func newOperationDuration(mp metric.MeterProvider) (metric.Float64Histogram, error) {
	return mp.Meter(instrumentationName).Float64Histogram(
		dbOperationDuration,
		metric.WithDescription("Database operation duration"),
		metric.WithUnit("s"),
	)
}

func recordOperationDuration(
	ctx context.Context,
	histogram metric.Float64Histogram,
	sql string,
	err error,
	duration time.Duration,
) {
	if histogram == nil {
		return
	}

	histogram.Record(ctx, duration.Seconds(), metric.WithAttributes(
		semconv.DBOperationName(otelpgx.SQLOperationName(ctx, sql)),
		semconv.DBCollectionName(collectionFromSQL(sql)),
		errorTypeAttr(err),
	))
}

func errorTypeAttr(err error) attribute.KeyValue {
	if err == nil || errors.Is(err, pgx.ErrNoRows) {
		return semconv.ErrorTypeKey.String("")
	}

	return semconv.ErrorType(err)
}
