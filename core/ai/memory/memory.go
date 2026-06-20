// Package memory provides a per-room conversation memory store with a
// sliding window of messages and optional auto-summary when the window fills.
package memory

import (
	"context"
	"sync"
	"time"

	"github.com/xbclub/BilibiliDanmuRobot-Core/core/ai/provider"
)

// Summarizer condenses a slice of messages into a single summary string.
type Summarizer func(ctx context.Context, msgs []provider.Message) (string, error)

// roomHistory holds one room's messages and its last-access time.
type roomHistory struct {
	msgs       []provider.Message
	lastAccess time.Time
}

// Store manages per-room conversation history. It is safe for concurrent use.
type Store struct {
	mu         sync.Mutex
	rooms      map[int64]*roomHistory
	windowSize int
	ttl        time.Duration
	summarizer Summarizer
	now        func() time.Time
}

// NewStore creates a Store.
//
//	windowSize – max messages kept (after summary, history is replaced by 1
//	             summary msg + new msgs)
//	ttl        – idle TTL; rooms not accessed within ttl are evicted
//	summarizer – called when window is full; receives current messages, returns
//	             a summary string. Pass nil to disable auto-summary (window
//	             simply drops the oldest message instead).
func NewStore(windowSize int, ttl time.Duration, summarizer Summarizer) *Store {
	if windowSize < 1 {
		windowSize = 1
	}
	return &Store{
		rooms:      make(map[int64]*roomHistory),
		windowSize: windowSize,
		ttl:        ttl,
		summarizer: summarizer,
		now:        time.Now,
	}
}

// Get returns a copy of the current message history for roomID.
// It never returns nil. Calling Get refreshes the room's last-access time.
func (s *Store) Get(roomID int64) []provider.Message {
	s.mu.Lock()
	defer s.mu.Unlock()

	rh, ok := s.rooms[roomID]
	if !ok {
		return []provider.Message{}
	}
	rh.lastAccess = s.now()
	out := make([]provider.Message, len(rh.msgs))
	copy(out, rh.msgs)
	return out
}

// Append adds a message to roomID's history.
//
// If len >= windowSize and summarizer != nil: calls summarizer, replaces the
// history with [{Role:"system", Content:"<summary text>"}], then appends the
// new message. If the summarizer returns an error, the history is left
// unchanged and the error is returned.
//
// If len >= windowSize and summarizer == nil: drops the oldest message, then
// appends the new one.
func (s *Store) Append(ctx context.Context, roomID int64, msg provider.Message) error {
	s.mu.Lock()

	rh, ok := s.rooms[roomID]
	if !ok {
		rh = &roomHistory{}
		s.rooms[roomID] = rh
	}

	if len(rh.msgs) >= s.windowSize {
		if s.summarizer != nil {
			// Snapshot the current messages and run the summarizer without
			// holding the lock, since it may perform a slow network call.
			snapshot := make([]provider.Message, len(rh.msgs))
			copy(snapshot, rh.msgs)
			s.mu.Unlock()

			summary, err := s.summarizer(ctx, snapshot)
			if err != nil {
				return err
			}

			s.mu.Lock()
			// Re-fetch: the room may have been cleared/evicted while unlocked.
			rh, ok = s.rooms[roomID]
			if !ok {
				rh = &roomHistory{}
				s.rooms[roomID] = rh
			}
			rh.msgs = []provider.Message{{Role: "system", Content: summary}}
		} else {
			// Drop the oldest message to make room.
			rh.msgs = append(rh.msgs[:0], rh.msgs[1:]...)
		}
	}

	rh.msgs = append(rh.msgs, msg)
	rh.lastAccess = s.now()
	s.mu.Unlock()
	return nil
}

// Clear removes all history for roomID.
func (s *Store) Clear(roomID int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.rooms, roomID)
}

// Evict removes rooms that haven't been accessed within ttl.
// Call periodically (e.g. from a ticker goroutine).
func (s *Store) Evict() {
	s.mu.Lock()
	defer s.mu.Unlock()

	cutoff := s.now().Add(-s.ttl)
	for id, rh := range s.rooms {
		if rh.lastAccess.Before(cutoff) {
			delete(s.rooms, id)
		}
	}
}
