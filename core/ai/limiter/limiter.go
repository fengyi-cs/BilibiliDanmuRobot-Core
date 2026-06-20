package limiter

import (
	"sync"
	"time"
)

// Limiter enforces two independent limits that must BOTH pass:
//   - Per-room: at most qps requests per second, modeled as a token bucket
//     that replenishes continuously at the configured rate.
//   - Per-user: after a request for a uid is allowed, the same uid is blocked
//     until userCooldown has elapsed.
//
// Allow returns true only when both checks pass. Dropped requests are silent;
// the caller simply skips the AI call.
//
// Limiter is safe for concurrent use.
type Limiter struct {
	qps          float64
	burst        float64
	userCooldown time.Duration

	now func() time.Time // injectable clock for testing

	mu       sync.Mutex
	rooms    map[int64]*bucket
	lastUser map[int64]time.Time
}

// bucket is a continuously-replenishing token bucket for a single room.
type bucket struct {
	tokens float64
	last   time.Time
}

// NewLimiter creates a Limiter.
//
//	qps          – room-level requests per second (e.g. 1.0)
//	userCooldown – how long a uid is blocked after being allowed (e.g. 5*time.Second)
//
// If qps <= 0 the room-level limit is effectively disabled (always passes).
// If userCooldown <= 0 the per-user cooldown is effectively disabled.
func NewLimiter(qps float64, userCooldown time.Duration) *Limiter {
	// Allow a burst of at least one token so the first request passes
	// immediately even with fractional qps.
	burst := qps
	if burst < 1 {
		burst = 1
	}
	return &Limiter{
		qps:          qps,
		burst:        burst,
		userCooldown: userCooldown,
		now:          time.Now,
		rooms:        make(map[int64]*bucket),
		lastUser:     make(map[int64]time.Time),
	}
}

// Allow reports whether the request for (roomID, uid) should proceed.
// It updates internal state as a side effect: it consumes a room token and,
// when allowed, records the uid cooldown start time. State is only mutated
// when the request is allowed (a blocked request consumes nothing).
func (l *Limiter) Allow(roomID int64, uid int64) bool {
	now := l.now()

	l.mu.Lock()
	defer l.mu.Unlock()

	// Per-user cooldown check first; a blocked user must not consume a token.
	if l.userCooldown > 0 {
		if last, ok := l.lastUser[uid]; ok && now.Sub(last) < l.userCooldown {
			return false
		}
	}

	// Per-room token bucket check.
	if !l.takeRoomToken(roomID, now) {
		return false
	}

	// Both checks passed: record the user's cooldown start.
	if l.userCooldown > 0 {
		l.lastUser[uid] = now
	}
	return true
}

// takeRoomToken replenishes the room bucket based on elapsed time and consumes
// a single token if one is available. Caller must hold l.mu.
func (l *Limiter) takeRoomToken(roomID int64, now time.Time) bool {
	if l.qps <= 0 {
		return true // room limit disabled
	}

	b, ok := l.rooms[roomID]
	if !ok {
		// Start full so the first request for a room is always allowed.
		l.rooms[roomID] = &bucket{tokens: l.burst - 1, last: now}
		return true
	}

	elapsed := now.Sub(b.last).Seconds()
	if elapsed > 0 {
		b.tokens += elapsed * l.qps
		if b.tokens > l.burst {
			b.tokens = l.burst
		}
		b.last = now
	}

	if b.tokens >= 1 {
		b.tokens--
		return true
	}
	return false
}
