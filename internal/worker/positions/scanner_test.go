package positions

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/isOdin-l/HSE_GolangCourse.git/internal/domain/trip"
)

const (
	testCheckInterval = 30 * time.Second
	testStaleAfter    = 60 * time.Second
)

type fakeMetrics struct {
	results chan string
}

func newFakeMetrics(buffer int) *fakeMetrics {
	return &fakeMetrics{results: make(chan string, buffer)}
}

func (m *fakeMetrics) StaleCheck(_ context.Context, result string) {
	m.results <- result
}

type fakeLogger struct {
	warn chan string
	errs chan error
}

func newFakeLogger() *fakeLogger {
	return &fakeLogger{
		warn: make(chan string, 8),
		errs: make(chan error, 8),
	}
}

func (l *fakeLogger) Warn(_ context.Context, msg string, _ ...any) {
	l.warn <- msg
}

func (l *fakeLogger) Error(_ context.Context, _ string, args ...any) {
	for _, arg := range args {
		if err, ok := arg.(error); ok {
			l.errs <- err
			return
		}
	}
	l.errs <- nil
}

type manualTicker struct {
	ch chan time.Time
}

func newManualTicker() *manualTicker {
	return &manualTicker{ch: make(chan time.Time, 8)}
}

func (t *manualTicker) C() <-chan time.Time {
	return t.ch
}

func (t *manualTicker) Stop() {}

func (t *manualTicker) tick() {
	t.ch <- time.Now()
}

type manualTickerFactory struct {
	ticker   *manualTicker
	interval time.Duration
}

func (f *manualTickerFactory) New(interval time.Duration) Ticker {
	f.interval = interval
	return f.ticker
}

type fakeReader struct {
	mu      sync.Mutex
	calls   int
	fn      func(call int) ([]trip.StaleTrip, error)
	started chan int
	release chan struct{}
}

func (r *fakeReader) ListStaleTrips(ctx context.Context, _ time.Duration) ([]trip.StaleTrip, error) {
	r.mu.Lock()
	r.calls++
	call := r.calls
	fn := r.fn
	r.mu.Unlock()

	if r.started != nil {
		r.started <- call
	}
	if r.release != nil {
		select {
		case <-r.release:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}

	return fn(call)
}

func (r *fakeReader) setFn(fn func(call int) ([]trip.StaleTrip, error)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.fn = fn
}

func (r *fakeReader) callCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.calls
}

func startScanner(
	t *testing.T,
	reader staleTripsReader,
	queue *Queue,
	metrics staleMetrics,
	log eventLogger,
	ticker TickerFactory,
) {
	t.Helper()

	scanner, err := NewScanner(reader, queue, metrics, log, testCheckInterval, testStaleAfter, ticker, nil)
	if err != nil {
		t.Fatalf("NewScanner: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		scanner.Run(ctx)
	}()

	t.Cleanup(func() {
		cancel()
		<-done
	})
}

func TestScannerEnqueuesStaleTrips(t *testing.T) {
	queue, err := NewQueue(10, 0)
	if err != nil {
		t.Fatalf("NewQueue: %v", err)
	}
	t.Cleanup(queue.Close)

	stale := []trip.StaleTrip{staleTrip(), staleTrip()}
	reader := &fakeReader{fn: func(int) ([]trip.StaleTrip, error) { return stale, nil }}
	metrics := newFakeMetrics(2)
	log := newFakeLogger()
	ticker := newManualTicker()
	factory := &manualTickerFactory{ticker: ticker}

	startScanner(t, reader, queue, metrics, log, factory.New)

	ticker.tick()

	for _, want := range []string{string(EnqueueQueued), string(EnqueueQueued)} {
		if got := <-metrics.results; got != want {
			t.Fatalf("stale check result = %q, want %q", got, want)
		}
	}
	if got := queue.Size(); got != 2 {
		t.Errorf("queue size = %d, want 2", got)
	}
	if factory.interval != testCheckInterval {
		t.Errorf("ticker interval = %s, want %s", factory.interval, testCheckInterval)
	}
}

func TestScannerDeduplicates(t *testing.T) {
	queue, err := NewQueue(10, 0)
	if err != nil {
		t.Fatalf("NewQueue: %v", err)
	}
	t.Cleanup(queue.Close)

	stale := []trip.StaleTrip{staleTrip()}
	reader := &fakeReader{fn: func(int) ([]trip.StaleTrip, error) { return stale, nil }}
	metrics := newFakeMetrics(2)
	log := newFakeLogger()
	ticker := newManualTicker()

	startScanner(t, reader, queue, metrics, log, (&manualTickerFactory{ticker: ticker}).New)

	ticker.tick()
	if got := <-metrics.results; got != string(EnqueueQueued) {
		t.Fatalf("first result = %q, want %q", got, EnqueueQueued)
	}

	ticker.tick()
	if got := <-metrics.results; got != string(EnqueueDuplicate) {
		t.Fatalf("second result = %q, want %q", got, EnqueueDuplicate)
	}
}

func TestScannerDropsWhenQueueFull(t *testing.T) {
	queue, err := NewQueue(1, 0)
	if err != nil {
		t.Fatalf("NewQueue: %v", err)
	}
	t.Cleanup(queue.Close)

	stale := []trip.StaleTrip{staleTrip(), staleTrip()}
	reader := &fakeReader{fn: func(int) ([]trip.StaleTrip, error) { return stale, nil }}
	metrics := newFakeMetrics(2)
	log := newFakeLogger()
	ticker := newManualTicker()

	startScanner(t, reader, queue, metrics, log, (&manualTickerFactory{ticker: ticker}).New)

	ticker.tick()

	if got := <-metrics.results; got != string(EnqueueQueued) {
		t.Fatalf("first result = %q, want %q", got, EnqueueQueued)
	}
	if got := <-metrics.results; got != string(EnqueueDropped) {
		t.Fatalf("second result = %q, want %q", got, EnqueueDropped)
	}
	if got := <-log.warn; got == "" {
		t.Fatal("dropped trip was not logged as warning")
	}
}

func TestScannerLogsQueryErrorAndContinues(t *testing.T) {
	queue, err := NewQueue(10, 0)
	if err != nil {
		t.Fatalf("NewQueue: %v", err)
	}
	t.Cleanup(queue.Close)

	queryErr := errors.New("db is down")
	reader := &fakeReader{fn: func(int) ([]trip.StaleTrip, error) { return nil, queryErr }}
	metrics := newFakeMetrics(1)
	log := newFakeLogger()
	ticker := newManualTicker()

	startScanner(t, reader, queue, metrics, log, (&manualTickerFactory{ticker: ticker}).New)

	ticker.tick()
	if got := <-log.errs; !errors.Is(got, queryErr) {
		t.Fatalf("logged error = %v, want %v", got, queryErr)
	}

	reader.setFn(func(int) ([]trip.StaleTrip, error) { return []trip.StaleTrip{staleTrip()}, nil })
	ticker.tick()
	if got := <-metrics.results; got != string(EnqueueQueued) {
		t.Fatalf("result after error = %q, want %q", got, EnqueueQueued)
	}
}

func TestScannerDoesNotOverlapTicks(t *testing.T) {
	queue, err := NewQueue(10, 0)
	if err != nil {
		t.Fatalf("NewQueue: %v", err)
	}
	t.Cleanup(queue.Close)

	reader := &fakeReader{
		fn:      func(int) ([]trip.StaleTrip, error) { return nil, nil },
		started: make(chan int, 2),
		release: make(chan struct{}),
	}
	ticker := newManualTicker()

	startScanner(t, reader, queue, newFakeMetrics(1), newFakeLogger(), (&manualTickerFactory{ticker: ticker}).New)

	ticker.tick()
	ticker.tick()

	if got := <-reader.started; got != 1 {
		t.Fatalf("first started call = %d, want 1", got)
	}
	if got := reader.callCount(); got != 1 {
		t.Fatalf("parallel calls = %d, want 1", got)
	}

	reader.release <- struct{}{}

	if got := <-reader.started; got != 2 {
		t.Fatalf("second started call = %d, want 2", got)
	}
	reader.release <- struct{}{}
}
