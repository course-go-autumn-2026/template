package positions

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"

	"github.com/isOdin-l/HSE_GolangCourse.git/internal/domain/trip"
)

type fakeWorkerMetrics struct {
	active    atomic.Int64
	maxActive atomic.Int64
	requests  chan string
}

func newFakeWorkerMetrics(buffer int) *fakeWorkerMetrics {
	return &fakeWorkerMetrics{requests: make(chan string, buffer)}
}

func (m *fakeWorkerMetrics) WorkersActive(_ context.Context, delta int64) {
	active := m.active.Add(delta)
	for {
		maxActive := m.maxActive.Load()
		if active <= maxActive || m.maxActive.CompareAndSwap(maxActive, active) {
			return
		}
	}
}

func (m *fakeWorkerMetrics) PositionRequest(_ context.Context, result string, _ time.Duration) {
	m.requests <- result
}

func (m *fakeWorkerMetrics) PositionRequestCancelled(_ context.Context) {
	m.requests <- "cancelled"
}

type fakeRequester struct {
	mu        sync.Mutex
	calls     []uuid.UUID
	started   chan uuid.UUID
	release   chan struct{}
	blockTrip uuid.UUID
	blockAll  bool
	ignoreCtx bool
	errByTrip map[uuid.UUID]error
	panicTrip uuid.UUID
	panicked  bool
}

func (r *fakeRequester) RequestPosition(ctx context.Context, _, tripID uuid.UUID) error {
	r.mu.Lock()
	r.calls = append(r.calls, tripID)
	block := r.blockTrip == tripID || r.blockAll
	err := r.errByTrip[tripID]
	panicNow := r.panicTrip == tripID && !r.panicked
	if panicNow {
		r.panicked = true
	}
	r.mu.Unlock()

	if r.started != nil {
		r.started <- tripID
	}
	if panicNow {
		panic("request position panic")
	}
	if block && r.release != nil {
		if r.ignoreCtx {
			<-r.release
		} else {
			select {
			case <-r.release:
			case <-ctx.Done():
				return ctx.Err()
			}
		}
	}

	return err
}

func (r *fakeRequester) callCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.calls)
}

func (r *fakeRequester) calledTrips() []uuid.UUID {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]uuid.UUID(nil), r.calls...)
}

type fakeStaleChecker struct {
	mu          sync.Mutex
	calls       []uuid.UUID
	staleByTrip map[uuid.UUID]bool
	errByTrip   map[uuid.UUID]error
}

func (c *fakeStaleChecker) IsStaleTrip(_ context.Context, tripID uuid.UUID, _ time.Duration) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.calls = append(c.calls, tripID)
	if err := c.errByTrip[tripID]; err != nil {
		return false, err
	}
	if stale, ok := c.staleByTrip[tripID]; ok {
		return stale, nil
	}

	return true, nil
}

func newTestPool(t *testing.T, requester positionRequester, metrics workerMetrics, queue *Queue, workers int) *Pool {
	t.Helper()

	return newTestPoolWithChecker(t, requester, &fakeStaleChecker{}, metrics, queue, workers)
}

func newTestPoolWithChecker(
	t *testing.T,
	requester positionRequester,
	checker staleTripChecker,
	metrics workerMetrics,
	queue *Queue,
	workers int,
) *Pool {
	t.Helper()

	pool, err := NewPool(nil, queue, requester, checker, metrics, newFakeLogger(), workers, time.Second, time.Minute, nil)
	if err != nil {
		t.Fatalf("NewPool: %v", err)
	}
	pool.Start()
	t.Cleanup(func() {
		if err := pool.Shutdown(context.Background()); err != nil {
			t.Errorf("Shutdown: %v", err)
		}
	})

	return pool
}

func TestPoolProcessesWithFixedWorkers(t *testing.T) {
	queue, err := NewQueue(10, 0)
	if err != nil {
		t.Fatalf("NewQueue: %v", err)
	}

	metrics := newFakeWorkerMetrics(10)
	requester := &fakeRequester{
		started:  make(chan uuid.UUID, 3),
		release:  make(chan struct{}),
		blockAll: true,
	}
	stale := []trip.StaleTrip{staleTrip(), staleTrip(), staleTrip(), staleTrip()}
	for _, item := range stale {
		if got := queue.Enqueue(item); got != EnqueueQueued {
			t.Fatalf("Enqueue = %q, want %q", got, EnqueueQueued)
		}
	}

	newTestPool(t, requester, metrics, queue, 3)

	for range 3 {
		<-requester.started
	}
	if got := metrics.maxActive.Load(); got != 3 {
		t.Fatalf("max active workers = %d, want 3", got)
	}

	close(requester.release)
	for range stale {
		if got := <-metrics.requests; got != requestResultSuccess {
			t.Fatalf("request result = %q, want success", got)
		}
	}
}

func TestPoolContinuesAfterRequestError(t *testing.T) {
	queue, err := NewQueue(10, 0)
	if err != nil {
		t.Fatalf("NewQueue: %v", err)
	}

	first := staleTrip()
	second := staleTrip()
	metrics := newFakeWorkerMetrics(2)
	requester := &fakeRequester{
		errByTrip: map[uuid.UUID]error{first.ID: errors.New("push failed")},
	}

	if got := queue.Enqueue(first); got != EnqueueQueued {
		t.Fatalf("Enqueue first = %q, want %q", got, EnqueueQueued)
	}
	if got := queue.Enqueue(second); got != EnqueueQueued {
		t.Fatalf("Enqueue second = %q, want %q", got, EnqueueQueued)
	}

	newTestPool(t, requester, metrics, queue, 1)

	if got := <-metrics.requests; got != "error" {
		t.Fatalf("first result = %q, want error", got)
	}
	if got := <-metrics.requests; got != requestResultSuccess {
		t.Fatalf("second result = %q, want success", got)
	}
}

func TestPoolRechecksStaleTripBeforeRequest(t *testing.T) {
	queue, err := NewQueue(10, 0)
	if err != nil {
		t.Fatalf("NewQueue: %v", err)
	}

	first := staleTrip()
	second := staleTrip()
	if got := queue.Enqueue(first); got != EnqueueQueued {
		t.Fatalf("Enqueue first = %q, want %q", got, EnqueueQueued)
	}
	if got := queue.Enqueue(second); got != EnqueueQueued {
		t.Fatalf("Enqueue second = %q, want %q", got, EnqueueQueued)
	}

	metrics := newFakeWorkerMetrics(10)
	requester := &fakeRequester{}
	checker := &fakeStaleChecker{staleByTrip: map[uuid.UUID]bool{first.ID: false}}

	newTestPoolWithChecker(t, requester, checker, metrics, queue, 1)

	if got := <-metrics.requests; got != "cancelled" {
		t.Fatalf("first result = %q, want cancelled", got)
	}
	if got := <-metrics.requests; got != requestResultSuccess {
		t.Fatalf("second result = %q, want success", got)
	}

	calls := requester.calledTrips()
	if len(calls) != 1 || calls[0] != second.ID {
		t.Fatalf("requested trips = %v, want [%s]", calls, second.ID)
	}
}

func TestPoolSkipsRequestWhenStaleCheckFails(t *testing.T) {
	queue, err := NewQueue(10, 0)
	if err != nil {
		t.Fatalf("NewQueue: %v", err)
	}

	stale := staleTrip()
	if got := queue.Enqueue(stale); got != EnqueueQueued {
		t.Fatalf("Enqueue = %q, want %q", got, EnqueueQueued)
	}

	metrics := newFakeWorkerMetrics(10)
	requester := &fakeRequester{}
	checker := &fakeStaleChecker{errByTrip: map[uuid.UUID]error{stale.ID: errors.New("db failed")}}

	newTestPoolWithChecker(t, requester, checker, metrics, queue, 1)

	if got := <-metrics.requests; got != requestResultError {
		t.Fatalf("request result = %q, want error", got)
	}
	if got := requester.callCount(); got != 0 {
		t.Fatalf("request count = %d, want 0", got)
	}
}

func TestPoolRecoversFromRequestPanic(t *testing.T) {
	queue, err := NewQueue(10, 0)
	if err != nil {
		t.Fatalf("NewQueue: %v", err)
	}

	first := staleTrip()
	second := staleTrip()
	metrics := newFakeWorkerMetrics(10)
	requester := &fakeRequester{panicTrip: first.ID}

	if got := queue.Enqueue(first); got != EnqueueQueued {
		t.Fatalf("Enqueue first = %q, want %q", got, EnqueueQueued)
	}
	if got := queue.Enqueue(second); got != EnqueueQueued {
		t.Fatalf("Enqueue second = %q, want %q", got, EnqueueQueued)
	}

	newTestPool(t, requester, metrics, queue, 1)

	if got := <-metrics.requests; got != requestResultError {
		t.Fatalf("first result = %q, want error", got)
	}
	if got := <-metrics.requests; got != requestResultSuccess {
		t.Fatalf("second result = %q, want success", got)
	}
	if got := requester.callCount(); got != 2 {
		t.Fatalf("request count = %d, want 2", got)
	}

	if got := queue.Enqueue(first); got != EnqueueQueued {
		t.Fatalf("re-enqueue first after panic = %q, want %q", got, EnqueueQueued)
	}
	if got := <-metrics.requests; got != requestResultSuccess {
		t.Fatalf("reprocessed first result = %q, want success", got)
	}
}

func TestPoolCancellationSkipsRequest(t *testing.T) {
	queue, err := NewQueue(10, 0)
	if err != nil {
		t.Fatalf("NewQueue: %v", err)
	}

	first := staleTrip()
	second := staleTrip()
	metrics := newFakeWorkerMetrics(2)
	requester := &fakeRequester{
		started:   make(chan uuid.UUID, 2),
		release:   make(chan struct{}),
		blockTrip: first.ID,
	}

	if got := queue.Enqueue(first); got != EnqueueQueued {
		t.Fatalf("Enqueue first = %q, want %q", got, EnqueueQueued)
	}

	pool := newTestPool(t, requester, metrics, queue, 1)

	if got := <-requester.started; got != first.ID {
		t.Fatalf("started trip = %s, want %s", got, first.ID)
	}

	if got := queue.Enqueue(second); got != EnqueueQueued {
		t.Fatalf("Enqueue second = %q, want %q", got, EnqueueQueued)
	}
	pool.Cancel(second.ID)

	requester.release <- struct{}{}

	if got := <-metrics.requests; got != requestResultSuccess {
		t.Fatalf("first result = %q, want success", got)
	}
	if got := <-metrics.requests; got != "cancelled" {
		t.Fatalf("second result = %q, want cancelled", got)
	}

	if err := pool.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	if got := requester.callCount(); got != 1 {
		t.Fatalf("request count = %d, want 1", got)
	}
}

func TestPoolShutdownDrainsQueue(t *testing.T) {
	queue, err := NewQueue(10, 0)
	if err != nil {
		t.Fatalf("NewQueue: %v", err)
	}

	stale := []trip.StaleTrip{staleTrip(), staleTrip()}
	first := stale[0]
	for _, item := range stale {
		if got := queue.Enqueue(item); got != EnqueueQueued {
			t.Fatalf("Enqueue = %q, want %q", got, EnqueueQueued)
		}
	}

	metrics := newFakeWorkerMetrics(10)
	requester := &fakeRequester{
		started:  make(chan uuid.UUID, 2),
		release:  make(chan struct{}),
		blockAll: true,
	}
	scanner, err := NewScanner(
		&fakeReader{fn: func(int) ([]trip.StaleTrip, error) { return nil, nil }},
		queue,
		newFakeMetrics(1),
		newFakeLogger(),
		testCheckInterval,
		testStaleAfter,
		(&manualTickerFactory{ticker: newManualTicker()}).New,
		nil,
	)
	if err != nil {
		t.Fatalf("NewScanner: %v", err)
	}
	pool, err := NewPool(scanner, queue, requester, &fakeStaleChecker{}, metrics, newFakeLogger(), 1, time.Second, time.Minute, nil)
	if err != nil {
		t.Fatalf("NewPool: %v", err)
	}
	pool.Start()

	var releaseOnce sync.Once
	releaseWorker := func() {
		releaseOnce.Do(func() { close(requester.release) })
	}
	t.Cleanup(func() {
		releaseWorker()
		if err := pool.Shutdown(context.Background()); err != nil {
			t.Errorf("Shutdown cleanup: %v", err)
		}
	})

	select {
	case got := <-requester.started:
		if got != first.ID {
			t.Fatalf("started trip = %s, want %s", got, first.ID)
		}
	case <-time.After(time.Second):
		t.Fatal("worker did not start the first request")
	}
	if got := queue.Size(); got != len(stale)-1 {
		t.Fatalf("queue size before shutdown = %d, want %d", got, len(stale)-1)
	}

	shutdownDone := make(chan error, 1)
	go func() {
		shutdownDone <- pool.Shutdown(context.Background())
	}()

	deadline := time.Now().Add(time.Second)
	for {
		queue.mu.Lock()
		closed := queue.closed
		queue.mu.Unlock()
		if closed {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("Shutdown did not close the queue")
		}
		time.Sleep(time.Millisecond)
	}

	releaseWorker()

	for range stale {
		select {
		case got := <-metrics.requests:
			if got != requestResultSuccess {
				t.Fatalf("request result = %q, want %q", got, requestResultSuccess)
			}
		case <-time.After(time.Second):
			t.Fatal("worker did not drain the queued request")
		}
	}

	select {
	case err := <-shutdownDone:
		if err != nil {
			t.Fatalf("Shutdown: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Shutdown did not finish after the worker was released")
	}
	if got := requester.callCount(); got != len(stale) {
		t.Fatalf("request count = %d, want %d", got, len(stale))
	}
}

func TestPoolShutdownReturnsAfterDeadlineWithBusyWorker(t *testing.T) {
	queue, err := NewQueue(10, 0)
	if err != nil {
		t.Fatalf("NewQueue: %v", err)
	}

	metrics := newFakeWorkerMetrics(10)
	requester := &fakeRequester{
		started:   make(chan uuid.UUID, 1),
		release:   make(chan struct{}),
		blockAll:  true,
		ignoreCtx: true,
	}

	pool, err := NewPool(nil, queue, requester, &fakeStaleChecker{}, metrics, newFakeLogger(), 1, time.Second, time.Minute, nil)
	if err != nil {
		t.Fatalf("NewPool: %v", err)
	}
	pool.Start()

	if got := queue.Enqueue(staleTrip()); got != EnqueueQueued {
		t.Fatalf("Enqueue = %q, want %q", got, EnqueueQueued)
	}

	select {
	case <-requester.started:
	case <-time.After(time.Second):
		t.Fatal("worker did not start the request")
	}

	t.Cleanup(func() {
		close(requester.release)
		<-pool.workersDone
	})

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()

	done := make(chan error, 1)
	go func() {
		done <- pool.Shutdown(ctx)
	}()

	select {
	case err := <-done:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("Shutdown error = %v, want %v", err, context.DeadlineExceeded)
		}
	case <-time.After(time.Second):
		t.Fatal("Shutdown did not return within the deadline")
	}
}

func TestPoolLinksWorkerSpanToScanSpan(t *testing.T) {
	queue, err := NewQueue(10, 0)
	if err != nil {
		t.Fatalf("NewQueue: %v", err)
	}

	scanSpan := trace.NewSpanContext(trace.SpanContextConfig{
		TraceID:    trace.TraceID{1},
		SpanID:     trace.SpanID{2},
		TraceFlags: trace.FlagsSampled,
	})
	if got := queue.EnqueueWithSpan(staleTrip(), scanSpan); got != EnqueueQueued {
		t.Fatalf("EnqueueWithSpan = %q, want %q", got, EnqueueQueued)
	}

	recorder := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	metrics := newFakeWorkerMetrics(1)

	pool, err := NewPool(nil, queue, &fakeRequester{}, &fakeStaleChecker{}, metrics, newFakeLogger(), 1, time.Second, time.Minute, tp.Tracer("test"))
	if err != nil {
		t.Fatalf("NewPool: %v", err)
	}
	pool.Start()
	t.Cleanup(func() {
		if err := pool.Shutdown(context.Background()); err != nil {
			t.Errorf("Shutdown: %v", err)
		}
	})

	if got := <-metrics.requests; got != requestResultSuccess {
		t.Fatalf("request result = %q, want %q", got, requestResultSuccess)
	}
	if err := pool.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}

	spans := recorder.Ended()
	if len(spans) != 1 {
		t.Fatalf("ended spans = %d, want 1", len(spans))
	}
	span := spans[0]
	if span.Name() != "positions.request" {
		t.Errorf("span name = %q, want positions.request", span.Name())
	}
	if span.Parent().IsValid() {
		t.Errorf("span parent = %v, want invalid parent", span.Parent())
	}
	links := span.Links()
	if len(links) != 1 {
		t.Fatalf("span links = %d, want 1", len(links))
	}
	if links[0].SpanContext.SpanID() != scanSpan.SpanID() {
		t.Errorf("link span ID = %s, want %s", links[0].SpanContext.SpanID(), scanSpan.SpanID())
	}
}
