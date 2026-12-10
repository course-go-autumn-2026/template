package telemetry

import (
	"context"
	"fmt"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

type PositionMetrics struct {
	staleChecks     metric.Int64Counter
	requests        metric.Int64Counter
	requestDuration metric.Float64Histogram
	activeWorkers   atomic.Int64
}

func NewPositionMetrics(meter metric.Meter, queueSize func() int) (*PositionMetrics, error) {
	metrics := &PositionMetrics{}

	staleChecks, err := meter.Int64Counter("tripgo.stale_checks",
		metric.WithDescription("Results of enqueueing stale trips"),
		metric.WithUnit("{trip}"))
	if err != nil {
		return nil, fmt.Errorf("create counter tripgo.stale_checks: %w", err)
	}
	metrics.staleChecks = staleChecks

	if _, err := meter.Int64ObservableGauge("tripgo.position_requests.queue.size",
		metric.WithDescription("Trips waiting in the position request queue"),
		metric.WithUnit("{trip}"),
		metric.WithInt64Callback(func(_ context.Context, observer metric.Int64Observer) error {
			observer.Observe(int64(queueSize()))
			return nil
		}),
	); err != nil {
		return nil, fmt.Errorf("create gauge tripgo.position_requests.queue.size: %w", err)
	}

	if _, err := meter.Int64ObservableGauge("tripgo.position_requests.workers.active",
		metric.WithDescription("Workers currently processing position requests"),
		metric.WithUnit("{worker}"),
		metric.WithInt64Callback(func(_ context.Context, observer metric.Int64Observer) error {
			observer.Observe(metrics.activeWorkers.Load())
			return nil
		}),
	); err != nil {
		return nil, fmt.Errorf("create gauge tripgo.position_requests.workers.active: %w", err)
	}

	requests, err := meter.Int64Counter("tripgo.position_requests",
		metric.WithDescription("Position requests to Push Service"),
		metric.WithUnit("{request}"))
	if err != nil {
		return nil, fmt.Errorf("create counter tripgo.position_requests: %w", err)
	}
	metrics.requests = requests

	requestDuration, err := meter.Float64Histogram("tripgo.position_requests.duration",
		metric.WithDescription("Position request duration"),
		metric.WithUnit("s"))
	if err != nil {
		return nil, fmt.Errorf("create histogram tripgo.position_requests.duration: %w", err)
	}
	metrics.requestDuration = requestDuration

	return metrics, nil
}

func (m *PositionMetrics) StaleCheck(ctx context.Context, result string) {
	m.staleChecks.Add(ctx, 1, metric.WithAttributes(attribute.String("result", result)))
}

func (m *PositionMetrics) WorkersActive(_ context.Context, delta int64) {
	m.activeWorkers.Add(delta)
}

func (m *PositionMetrics) PositionRequest(ctx context.Context, result string, duration time.Duration) {
	attrs := metric.WithAttributes(attribute.String("result", result))
	m.requests.Add(ctx, 1, attrs)
	m.requestDuration.Record(ctx, duration.Seconds(), attrs)
}

func (m *PositionMetrics) PositionRequestCancelled(ctx context.Context) {
	m.requests.Add(ctx, 1, metric.WithAttributes(attribute.String("result", "cancelled")))
}
