package ratelimit

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func newTestLimiter(perClient, global int) (*Limiter, *time.Time) {
	now := time.Unix(1000, 0)
	l := New(perClient, global)
	l.now = func() time.Time { return now }
	return l, &now
}

// allowed counts how many of n attempts get through.
func allowed(l *Limiter, client string, n int) int {
	count := 0
	for range n {
		if l.Take(client) == 0 {
			count++
		}
	}
	return count
}

func TestPerClientLimit(t *testing.T) {
	l, now := newTestLimiter(6, 0)
	if got := allowed(l, "a", 10); got != 6 {
		t.Errorf("a: %d allowed, want 6", got)
	}
	if got := allowed(l, "b", 10); got != 6 {
		t.Errorf("b must have its own limit: %d allowed, want 6", got)
	}

	// 6 per minute earns one lookup every 10 seconds.
	if got := l.Take("a"); got.Round(time.Millisecond) != 10*time.Second {
		t.Errorf("wait = %v, want 10s", got)
	}
	*now = now.Add(10*time.Second + time.Millisecond)
	if got := allowed(l, "a", 5); got != 1 {
		t.Errorf("after 10s: %d allowed, want 1", got)
	}
	*now = now.Add(time.Hour)
	if got := allowed(l, "a", 20); got != 6 {
		t.Errorf("after an hour: %d allowed, want 6", got)
	}
}

func TestGlobalLimit(t *testing.T) {
	l, now := newTestLimiter(6, 8)
	if got := allowed(l, "a", 10) + allowed(l, "b", 10); got != 8 {
		t.Errorf("%d allowed, want 8", got)
	}

	// b got 2 through; its refused attempts must not have used up its own limit.
	*now = now.Add(30 * time.Second)
	if got := allowed(l, "b", 10); got != 4 {
		t.Errorf("after 30s: %d allowed, want 4", got)
	}
}

func TestDisabledLimits(t *testing.T) {
	l, _ := newTestLimiter(0, 0)
	if got := allowed(l, "a", 1000); got != 1000 {
		t.Errorf("%d allowed, want 1000", got)
	}
}

func TestConcurrentTake(t *testing.T) {
	l, _ := newTestLimiter(50, 0)
	var count atomic.Int32
	var wg sync.WaitGroup
	for range 200 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if l.Take("a") == 0 {
				count.Add(1)
			}
		}()
	}
	wg.Wait()
	if got := count.Load(); got != 50 {
		t.Errorf("%d allowed, want 50", got)
	}
}
