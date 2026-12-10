package positions

import (
	"context"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/isOdin-l/HSE_GolangCourse.git/internal/domain/trip"
)

type manualClock struct {
	mu  sync.Mutex
	now time.Time
}

func newManualClock(now time.Time) *manualClock {
	return &manualClock{now: now}
}

func (c *manualClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *manualClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

func staleTrip() trip.StaleTrip {
	return trip.StaleTrip{
		ID:          uuid.NewV7(),
		DriverID:    uuid.NewV7(),
		SilentSince: time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC),
	}
}

func TestQueueEnqueue(t *testing.T) {
	queue, err := NewQueue(2, 0)
	if err != nil {
		t.Fatalf("NewQueue: %v", err)
	}
	t.Cleanup(queue.Close)

	first := staleTrip()
	second := staleTrip()

	if got := queue.Enqueue(first); got != EnqueueQueued {
		t.Fatalf("first enqueue = %q, want %q", got, EnqueueQueued)
	}
	if got := queue.Enqueue(first); got != EnqueueDuplicate {
		t.Fatalf("duplicate enqueue = %q, want %q", got, EnqueueDuplicate)
	}
	if got := queue.Enqueue(second); got != EnqueueQueued {
		t.Fatalf("second enqueue = %q, want %q", got, EnqueueQueued)
	}
	if got := queue.Size(); got != 2 {
		t.Errorf("queue size = %d, want 2", got)
	}
}

func TestQueuePausesRepeatedPushAfterDelayedJob(t *testing.T) {
	const pause = 30 * time.Second

	clock := newManualClock(time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC))
	queue, err := NewQueue(10, pause)
	if err != nil {
		t.Fatalf("NewQueue: %v", err)
	}
	queue.now = clock.Now
	t.Cleanup(queue.Close)

	stale := staleTrip()
	if got := queue.Enqueue(stale); got != EnqueueQueued {
		t.Fatalf("enqueue = %q, want %q", got, EnqueueQueued)
	}

	// Задача долго ждала в очереди и попала на пуш почти перед следующим тиком.
	clock.Advance(pause - time.Second)
	current, ok := queue.Take(context.Background())
	if !ok {
		t.Fatal("Take returned closed queue")
	}
	if !queue.Claim(current) {
		t.Fatal("job is not claimable")
	}

	clock.Advance(time.Second)
	queue.Release(current)

	// Следующий тик наступает сразу после пуша, но пауза ещё не истекла.
	if got := queue.Enqueue(stale); got != EnqueueDuplicate {
		t.Fatalf("enqueue right after push = %q, want %q", got, EnqueueDuplicate)
	}

	clock.Advance(pause - time.Second)
	if got := queue.Enqueue(stale); got != EnqueueDuplicate {
		t.Fatalf("enqueue before pause end = %q, want %q", got, EnqueueDuplicate)
	}

	clock.Advance(time.Second)
	if got := queue.Enqueue(stale); got != EnqueueQueued {
		t.Fatalf("enqueue after pause = %q, want %q", got, EnqueueQueued)
	}
}

func TestQueueOverflowDoesNotBlock(t *testing.T) {
	queue, err := NewQueue(1, 0)
	if err != nil {
		t.Fatalf("NewQueue: %v", err)
	}
	t.Cleanup(queue.Close)

	first := staleTrip()
	second := staleTrip()

	if got := queue.Enqueue(first); got != EnqueueQueued {
		t.Fatalf("first enqueue = %q, want %q", got, EnqueueQueued)
	}
	if got := queue.Enqueue(second); got != EnqueueDropped {
		t.Fatalf("overflow enqueue = %q, want %q", got, EnqueueDropped)
	}
	if got := queue.Size(); got != 1 {
		t.Errorf("queue size = %d, want 1", got)
	}
}

func TestQueueCancelAllowsReenqueue(t *testing.T) {
	queue, err := NewQueue(2, 0)
	if err != nil {
		t.Fatalf("NewQueue: %v", err)
	}
	t.Cleanup(queue.Close)

	stale := staleTrip()
	if got := queue.Enqueue(stale); got != EnqueueQueued {
		t.Fatalf("enqueue = %q, want %q", got, EnqueueQueued)
	}

	queue.Cancel(stale.ID)

	if got := queue.Enqueue(stale); got != EnqueueQueued {
		t.Fatalf("enqueue after cancel = %q, want %q", got, EnqueueQueued)
	}
}

func TestQueueCancelRejectsQueuedJob(t *testing.T) {
	queue, err := NewQueue(2, 0)
	if err != nil {
		t.Fatalf("NewQueue: %v", err)
	}
	t.Cleanup(queue.Close)

	stale := staleTrip()
	if got := queue.Enqueue(stale); got != EnqueueQueued {
		t.Fatalf("enqueue = %q, want %q", got, EnqueueQueued)
	}

	current, ok := queue.Take(context.Background())
	if !ok {
		t.Fatal("Take returned closed queue")
	}
	queue.Cancel(stale.ID)
	if queue.Claim(current) {
		t.Fatal("cancelled job is still claimable")
	}
	queue.Release(current)

	if got := queue.Enqueue(stale); got != EnqueueQueued {
		t.Fatalf("enqueue after cancel = %q, want %q", got, EnqueueQueued)
	}
}

func TestQueueClaimAndRelease(t *testing.T) {
	queue, err := NewQueue(2, 0)
	if err != nil {
		t.Fatalf("NewQueue: %v", err)
	}
	t.Cleanup(queue.Close)

	stale := staleTrip()
	if got := queue.Enqueue(stale); got != EnqueueQueued {
		t.Fatalf("enqueue = %q, want %q", got, EnqueueQueued)
	}

	current, ok := queue.Take(context.Background())
	if !ok {
		t.Fatal("Take returned closed queue")
	}
	if !queue.Claim(current) {
		t.Fatal("job is not claimable")
	}
	queue.Release(current)
	if queue.Claim(current) {
		t.Fatal("released job is still claimable")
	}
}

func TestNewQueueRejectsInvalidSize(t *testing.T) {
	if _, err := NewQueue(0, 0); err == nil {
		t.Fatal("NewQueue(0, 0) error = nil, want error")
	}
}

func TestNewQueueRejectsNegativeRepeatPause(t *testing.T) {
	if _, err := NewQueue(1, -time.Second); err == nil {
		t.Fatal("NewQueue with negative repeat pause error = nil, want error")
	}
}
