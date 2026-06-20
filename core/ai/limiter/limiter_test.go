package limiter

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// withClock swaps the limiter's clock for a controllable fake.
func withClock(l *Limiter, c *fakeClock) {
	l.now = c.Now
}

type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func newFakeClock() *fakeClock {
	return &fakeClock{t: time.Unix(0, 0)}
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

func TestAllowFirstRequest(t *testing.T) {
	t.Parallel()
	l := NewLimiter(1.0, 5*time.Second)
	if !l.Allow(100, 1) {
		t.Fatal("first request should be allowed")
	}
}

func TestBlockSecondRequestWithinCooldown(t *testing.T) {
	t.Parallel()
	l := NewLimiter(100.0, 5*time.Second) // high qps so room limit is not the cause
	c := newFakeClock()
	withClock(l, c)

	if !l.Allow(100, 1) {
		t.Fatal("first request should be allowed")
	}
	c.Advance(1 * time.Second) // still within the 5s user cooldown
	if l.Allow(100, 1) {
		t.Fatal("second request within cooldown should be blocked")
	}
}

func TestAllowAfterCooldownExpires(t *testing.T) {
	t.Parallel()
	l := NewLimiter(100.0, 5*time.Second)
	c := newFakeClock()
	withClock(l, c)

	if !l.Allow(100, 1) {
		t.Fatal("first request should be allowed")
	}
	c.Advance(5 * time.Second) // cooldown elapsed
	if !l.Allow(100, 1) {
		t.Fatal("request after cooldown should be allowed")
	}
}

func TestUserCooldownIsPerUser(t *testing.T) {
	t.Parallel()
	l := NewLimiter(100.0, 5*time.Second)
	c := newFakeClock()
	withClock(l, c)

	if !l.Allow(100, 1) {
		t.Fatal("uid 1 first request should be allowed")
	}
	// A different uid must not be affected by uid 1's cooldown.
	if !l.Allow(100, 2) {
		t.Fatal("uid 2 first request should be allowed")
	}
}

func TestRoomQPSCap(t *testing.T) {
	t.Parallel()
	// 2 qps room cap, no user cooldown so only the room limit applies.
	l := NewLimiter(2.0, 0)
	c := newFakeClock()
	withClock(l, c)

	// Bucket starts full with burst == qps == 2 tokens.
	if !l.Allow(100, 1) {
		t.Fatal("request 1 should be allowed (token available)")
	}
	if !l.Allow(100, 2) {
		t.Fatal("request 2 should be allowed (token available)")
	}
	// Third request with no time elapsed: bucket empty -> blocked.
	if l.Allow(100, 3) {
		t.Fatal("request 3 should be blocked by room QPS cap")
	}

	// After half a second at 2 qps, one token replenishes.
	c.Advance(500 * time.Millisecond)
	if !l.Allow(100, 4) {
		t.Fatal("request after token replenish should be allowed")
	}
	if l.Allow(100, 5) {
		t.Fatal("next request should be blocked again")
	}
}

func TestRoomsAreIndependent(t *testing.T) {
	t.Parallel()
	l := NewLimiter(1.0, 0)
	c := newFakeClock()
	withClock(l, c)

	if !l.Allow(100, 1) {
		t.Fatal("room 100 first request should be allowed")
	}
	if l.Allow(100, 2) {
		t.Fatal("room 100 second request should be blocked")
	}
	// Different room has its own bucket.
	if !l.Allow(200, 3) {
		t.Fatal("room 200 first request should be allowed")
	}
}

func TestBlockedUserDoesNotConsumeRoomToken(t *testing.T) {
	t.Parallel()
	l := NewLimiter(1.0, 5*time.Second)
	c := newFakeClock()
	withClock(l, c)

	// uid 1 consumes the single available token.
	if !l.Allow(100, 1) {
		t.Fatal("uid 1 should be allowed")
	}
	// uid 1 again: blocked by cooldown. Must not touch the room bucket.
	if l.Allow(100, 1) {
		t.Fatal("uid 1 should be blocked by cooldown")
	}
	// Advance enough for one room token to replenish (1 qps -> 1s).
	c.Advance(1 * time.Second)
	// uid 2 should now get a token; if the blocked call had consumed one,
	// this could fail.
	if !l.Allow(100, 2) {
		t.Fatal("uid 2 should be allowed after token replenish")
	}
}

func TestConcurrentCalls(t *testing.T) {
	t.Parallel()
	// High qps and no cooldown so the limiter mostly allows; the goal is to
	// exercise the locking under -race rather than assert exact counts.
	l := NewLimiter(1000.0, 0)

	const goroutines = 50
	const perG = 200

	var allowed int64
	var wg sync.WaitGroup
	wg.Add(goroutines)
	for g := 0; g < goroutines; g++ {
		go func(g int) {
			defer wg.Done()
			for i := 0; i < perG; i++ {
				roomID := int64(g % 5)
				uid := int64(g*perG + i)
				if l.Allow(roomID, uid) {
					atomic.AddInt64(&allowed, 1)
				}
			}
		}(g)
	}
	wg.Wait()

	total := int64(goroutines * perG)
	if allowed < 0 || allowed > total {
		t.Fatalf("allowed=%d out of range [0,%d]", allowed, total)
	}
}
