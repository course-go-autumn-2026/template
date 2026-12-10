package positions

import (
	"context"
	"fmt"
	"time"

	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"
)

type Scanner struct {
	reader        staleTripsReader
	queue         *Queue
	metrics       staleMetrics
	log           eventLogger
	checkInterval time.Duration
	staleAfter    time.Duration
	newTicker     TickerFactory
	tracer        trace.Tracer
}

func NewScanner(
	reader staleTripsReader,
	queue *Queue,
	metrics staleMetrics,
	log eventLogger,
	checkInterval time.Duration,
	staleAfter time.Duration,
	newTicker TickerFactory,
	tracer trace.Tracer,
) (*Scanner, error) {
	if checkInterval <= 0 {
		return nil, fmt.Errorf("POSITION_CHECK_INTERVAL must be positive: %s", checkInterval)
	}
	if staleAfter <= 0 {
		return nil, fmt.Errorf("POSITION_STALE_AFTER must be positive: %s", staleAfter)
	}
	if newTicker == nil {
		newTicker = NewTicker
	}
	if tracer == nil {
		tracer = noop.NewTracerProvider().Tracer("positions")
	}

	return &Scanner{
		reader:        reader,
		queue:         queue,
		metrics:       metrics,
		log:           log,
		checkInterval: checkInterval,
		staleAfter:    staleAfter,
		newTicker:     newTicker,
		tracer:        tracer,
	}, nil
}

func (s *Scanner) Run(ctx context.Context) {
	ticker := s.newTicker(s.checkInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C():
			s.scan(ctx)
		}
	}
}

func (s *Scanner) scan(ctx context.Context) {
	ctx, span := s.tracer.Start(ctx, "positions.scan")
	defer span.End()

	trips, err := s.reader.ListStaleTrips(ctx, s.staleAfter)
	if err != nil {
		if ctx.Err() != nil {
			return
		}
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		s.log.Error(ctx, "list stale trips", "error", err)
		return
	}

	for _, stale := range trips {
		result := s.queue.EnqueueWithSpan(stale, span.SpanContext())
		s.metrics.StaleCheck(ctx, string(result))

		if result == EnqueueDropped {
			s.log.Warn(ctx, "position queue is full, stale trip dropped", "trip_id", stale.ID)
		}
	}
}
