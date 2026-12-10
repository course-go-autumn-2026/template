package postgres

import (
	"context"
	"errors"
	"regexp"
	"time"

	"github.com/exaring/otelpgx"
	"github.com/jackc/pgx/v5"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/metric/noop"
	semconv "go.opentelemetry.io/otel/semconv/v1.37.0"
	"go.opentelemetry.io/otel/trace"
)

type dbTracer struct {
	*otelpgx.Tracer

	duration metric.Float64Histogram
}

type queryState struct {
	sql        string
	collection string
	startedAt  time.Time
}

type queryStateKey struct{}

func newTracer(tp trace.TracerProvider, mp metric.MeterProvider) (*dbTracer, error) {
	duration, err := newOperationDuration(mp)
	if err != nil {
		return nil, err
	}

	return &dbTracer{
		Tracer: otelpgx.NewTracer(
			otelpgx.WithTracerProvider(tp),
			otelpgx.WithMeterProvider(noop.NewMeterProvider()),
		),
		duration: duration,
	}, nil
}

func (t *dbTracer) TraceQueryStart(ctx context.Context, conn *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	ctx = t.Tracer.TraceQueryStart(ctx, conn, data)

	return context.WithValue(ctx, queryStateKey{}, queryState{
		sql:        data.SQL,
		collection: collectionFromSQL(data.SQL),
		startedAt:  time.Now(),
	})
}

func (t *dbTracer) TraceQueryEnd(ctx context.Context, conn *pgx.Conn, data pgx.TraceQueryEndData) {
	state, _ := ctx.Value(queryStateKey{}).(queryState)
	recordOperationDuration(ctx, t.duration, state.sql, data.Err, time.Since(state.startedAt))

	span := trace.SpanFromContext(ctx)
	if span.IsRecording() {
		if state.collection != "" {
			span.SetAttributes(semconv.DBCollectionName(state.collection))
		}
		if data.Err != nil && !errors.Is(data.Err, pgx.ErrNoRows) {
			span.SetAttributes(semconv.ErrorType(data.Err))
		}
	}

	t.Tracer.TraceQueryEnd(ctx, conn, data)
}

var collectionPattern = regexp.MustCompile(`(?i)\b(?:from|into|update|join)\s+"?([a-z_][a-z0-9_]*)"?`)

func collectionFromSQL(sql string) string {
	match := collectionPattern.FindStringSubmatch(sql)
	if len(match) < 2 {
		return ""
	}

	return match[1]
}
