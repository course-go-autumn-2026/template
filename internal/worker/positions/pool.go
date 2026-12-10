package positions

import (
	"context"
	"errors"
	"fmt"
	"runtime/debug"
	"sync"
	"time"
	"uuid"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"
)

const (
	requestResultSuccess = "success"
	requestResultError   = "error"
)

type Pool struct {
	scanner        *Scanner
	queue          *Queue
	requester      positionRequester
	checker        staleTripChecker
	metrics        workerMetrics
	log            eventLogger
	workers        int
	requestTimeout time.Duration
	staleAfter     time.Duration
	tracer         trace.Tracer

	scanCancel   context.CancelFunc
	scanDone     chan struct{}
	workerCtx    context.Context
	workerCancel context.CancelFunc
	workersWG    sync.WaitGroup
	workersDone  chan struct{}
}

func NewPool(
	scanner *Scanner,
	queue *Queue,
	requester positionRequester,
	checker staleTripChecker,
	metrics workerMetrics,
	log eventLogger,
	workers int,
	requestTimeout time.Duration,
	staleAfter time.Duration,
	tracer trace.Tracer,
) (*Pool, error) {
	if queue == nil {
		return nil, errors.New("position queue is required")
	}
	if requester == nil {
		return nil, errors.New("position requester is required")
	}
	if checker == nil {
		return nil, errors.New("stale trip checker is required")
	}
	if workers <= 0 {
		return nil, fmt.Errorf("POSITION_WORKERS must be positive: %d", workers)
	}
	if requestTimeout <= 0 {
		return nil, fmt.Errorf("PUSH_REQUEST_TIMEOUT must be positive: %s", requestTimeout)
	}
	if staleAfter <= 0 {
		return nil, fmt.Errorf("POSITION_STALE_AFTER must be positive: %s", staleAfter)
	}
	if tracer == nil {
		tracer = noop.NewTracerProvider().Tracer("positions")
	}

	return &Pool{
		scanner:        scanner,
		queue:          queue,
		requester:      requester,
		checker:        checker,
		metrics:        metrics,
		log:            log,
		workers:        workers,
		requestTimeout: requestTimeout,
		staleAfter:     staleAfter,
		tracer:         tracer,
	}, nil
}

// Запускает воркеров и сканер
// Воркеры стартуют первыми, чтобы очередь не заполнялась до начала обработки
// Вызывается ровно один раз до Shutdown.
func (p *Pool) Start() {
	p.workerCtx, p.workerCancel = context.WithCancel(context.Background())
	p.workersDone = make(chan struct{})
	for range p.workers {
		p.workersWG.Add(1)
		go p.worker()
	}
	go func() {
		p.workersWG.Wait()
		close(p.workersDone)
	}()

	if p.scanner != nil {
		ctx, cancel := context.WithCancel(context.Background())
		p.scanCancel = cancel
		p.scanDone = make(chan struct{})
		go func() {
			defer close(p.scanDone)
			p.scanner.Run(ctx)
		}()
	}
}

// Останавливает сканер, закрывает очередь и даёт воркерам доработать
// оставшиеся задачи в пределах контекста
// Вызывается после Start
func (p *Pool) Shutdown(ctx context.Context) error {
	if p.scanCancel != nil {
		p.scanCancel()
	}

	var shutdownErr error
	if p.scanDone != nil {
		select {
		case <-p.scanDone:
		case <-ctx.Done():
			shutdownErr = ctx.Err()
		}
	}

	p.queue.Close()

	select {
	case <-p.workersDone:
	case <-ctx.Done():
		p.workerCancel()
		if shutdownErr == nil {
			shutdownErr = ctx.Err()
		}
	}

	p.workerCancel()

	return shutdownErr
}

func (p *Pool) Cancel(tripID uuid.UUID) {
	p.queue.Cancel(tripID)
}

func (p *Pool) worker() {
	defer p.workersWG.Done()

	for {
		if p.workerCtx.Err() != nil {
			return
		}

		current, ok := p.queue.Take(p.workerCtx)
		if !ok {
			return
		}
		p.process(current)
	}
}

func (p *Pool) process(current Job) {
	if !p.queue.Claim(current) {
		p.metrics.PositionRequestCancelled(context.WithoutCancel(p.workerCtx))
		return
	}
	defer p.queue.Release(current)

	started := time.Now()
	ctx, span := p.tracer.Start(
		p.workerCtx,
		"positions.request",
		trace.WithLinks(trace.Link{SpanContext: current.ScanSpan}),
		trace.WithAttributes(attribute.String("trip_id", current.Trip.ID.String())),
	)
	defer span.End()

	p.metrics.WorkersActive(context.WithoutCancel(ctx), 1)
	defer p.metrics.WorkersActive(context.WithoutCancel(ctx), -1)

	result := requestResultSuccess
	cancelled := false

	defer func() {
		if rec := recover(); rec != nil {
			result = requestResultError
			err := fmt.Errorf("request position panic: %v", rec)

			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())

			p.log.Error(ctx, "request position panic",
				"trip_id", current.Trip.ID,
				"panic", rec,
				"stack", string(debug.Stack()),
			)
		}

		metricCtx := context.WithoutCancel(ctx)
		if cancelled {
			p.metrics.PositionRequestCancelled(metricCtx)
			return
		}

		p.metrics.PositionRequest(metricCtx, result, time.Since(started))
	}()

	isStillStale, err := p.checker.IsStaleTrip(ctx, current.Trip.ID, p.staleAfter)
	if err != nil {
		result = requestResultError

		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())

		p.log.Error(ctx, "check stale trip",
			"trip_id", current.Trip.ID,
			"error", err,
		)
		return
	}
	if !isStillStale {
		cancelled = true
		return
	}

	requestCtx, cancel := context.WithTimeout(ctx, p.requestTimeout)
	defer cancel()

	if err := p.requester.RequestPosition(requestCtx, current.Trip.DriverID, current.Trip.ID); err != nil {
		result = requestResultError

		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())

		p.log.Error(requestCtx, "request position",
			"trip_id", current.Trip.ID,
			"error", err,
		)
	}
}
