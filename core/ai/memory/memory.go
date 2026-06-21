// Package memory provides per-(room,user) conversation memory backed by a
// SQLite database. Each worker owns one room database file; within it, history
// is isolated per user so different viewers never share context.
//
// History is a sliding window of messages. When a user's window fills, the
// oldest half is compacted into a single "system" summary message (via the
// injected Summarizer) while the recent half is kept verbatim. When no
// summarizer is provided, the oldest messages are simply dropped.
//
// Idle history is reclaimed by Evict, which deletes rows older than the TTL.
package memory

import (
	"context"
	"database/sql"
	"errors"
	"sync"
	"time"

	"github.com/xbclub/BilibiliDanmuRobot-Core/core/ai/provider"
)

// Summarizer condenses a slice of messages into a single summary string.
// It is called with the oldest portion of a user's history when the window is
// full. It may perform a slow network call; the store serializes around it.
type Summarizer func(ctx context.Context, msgs []provider.Message) (string, error)

// Store manages per-user conversation history for a single room, persisted in
// the provided SQLite database. It is safe for concurrent use.
type Store struct {
	db         *sql.DB
	roomID     int64
	windowSize int
	ttl        time.Duration
	summarizer Summarizer
	now        func() time.Time

	mu sync.Mutex
}

// NewStore creates a Store bound to roomID, persisting into db, and ensures the
// ai_memory table exists.
//
//	db         – shared per-room handle (see store.Open); also used by stats
//	roomID     – the room this store serves; written to every row
//	windowSize – max messages kept per user before compaction kicks in
//	ttl        – idle TTL; rows older than ttl are removed by Evict
//	summarizer – called with the oldest half when a user's window is full. Pass
//	             nil to disable auto-summary (oldest messages are dropped).
func NewStore(db *sql.DB, roomID int64, windowSize int, ttl time.Duration, summarizer Summarizer) (*Store, error) {
	if db == nil {
		return nil, errors.New("memory: nil db")
	}
	if windowSize < 1 {
		windowSize = 1
	}
	s := &Store{
		db:         db,
		roomID:     roomID,
		windowSize: windowSize,
		ttl:        ttl,
		summarizer: summarizer,
		now:        time.Now,
	}
	if err := s.migrate(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) migrate() error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	stmts := []string{
		`CREATE TABLE IF NOT EXISTS ai_memory (
			id         INTEGER PRIMARY KEY AUTOINCREMENT,
			room_id    INTEGER NOT NULL,
			user_id    INTEGER NOT NULL,
			role       TEXT    NOT NULL,
			content    TEXT    NOT NULL,
			created_at INTEGER NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_ai_memory_room_user
			ON ai_memory (room_id, user_id, id)`,
		`CREATE INDEX IF NOT EXISTS idx_ai_memory_created_at
			ON ai_memory (created_at)`,
	}
	for _, q := range stmts {
		if _, err := tx.Exec(q); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Get returns a copy of the current message history for userID in this room,
// oldest first. It never returns a nil slice.
func (s *Store) Get(userID int64) ([]provider.Message, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.fetch(userID)
}

// fetch reads a user's history ordered oldest-first. Caller holds s.mu.
func (s *Store) fetch(userID int64) ([]provider.Message, error) {
	rows, err := s.db.Query(
		`SELECT role, content FROM ai_memory
		 WHERE room_id = ? AND user_id = ?
		 ORDER BY id ASC`,
		s.roomID, userID,
	)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := []provider.Message{}
	for rows.Next() {
		var m provider.Message
		if err := rows.Scan(&m.Role, &m.Content); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// Append adds a message to userID's history in this room.
//
// If the user's stored count is at/over the window size, the store first makes
// room: with a summarizer it compacts the oldest half into one system summary
// message and keeps the recent half; without one it drops the oldest messages.
// The new message is then inserted. If the summarizer returns an error, the
// history is left unchanged and the error is propagated.
func (s *Store) Append(ctx context.Context, userID int64, msg provider.Message) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	count, err := s.count(userID)
	if err != nil {
		return err
	}

	if count >= s.windowSize {
		if s.summarizer != nil {
			if err := s.compact(ctx, userID); err != nil {
				return err
			}
		} else if err := s.trim(userID, s.windowSize-1); err != nil {
			return err
		}
	}

	return s.insert(userID, msg.Role, msg.Content, s.now().UnixNano())
}

// compact summarizes the oldest half of a user's history into a single system
// message and rewrites the row set as [summary, ...recent]. Caller holds s.mu.
func (s *Store) compact(ctx context.Context, userID int64) error {
	msgs, err := s.fetch(userID)
	if err != nil {
		return err
	}
	if len(msgs) == 0 {
		return nil
	}

	summarizeN := s.windowSize / 2
	if summarizeN < 1 {
		summarizeN = 1
	}
	if summarizeN > len(msgs) {
		summarizeN = len(msgs)
	}
	oldest := msgs[:summarizeN]
	recent := msgs[summarizeN:]

	// Run the summarizer before touching the DB so a failure leaves history
	// intact. The store lock is held throughout; within a worker the danmu
	// consumer is single-threaded, so this only blocks the hourly Evict.
	summary, err := s.summarizer(ctx, oldest)
	if err != nil {
		return err
	}

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.Exec(
		`DELETE FROM ai_memory WHERE room_id = ? AND user_id = ?`,
		s.roomID, userID,
	); err != nil {
		return err
	}

	base := s.now().UnixNano()
	if _, err := tx.Exec(
		`INSERT INTO ai_memory (room_id, user_id, role, content, created_at)
		 VALUES (?, ?, 'system', ?, ?)`,
		s.roomID, userID, summary, base,
	); err != nil {
		return err
	}
	for i, m := range recent {
		if _, err := tx.Exec(
			`INSERT INTO ai_memory (room_id, user_id, role, content, created_at)
			 VALUES (?, ?, ?, ?, ?)`,
			s.roomID, userID, m.Role, m.Content, base+int64(i)+1,
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// trim drops the oldest rows for a user, keeping at most keep most-recent rows.
// Caller holds s.mu.
func (s *Store) trim(userID int64, keep int) error {
	if keep < 0 {
		keep = 0
	}
	_, err := s.db.Exec(
		`DELETE FROM ai_memory
		 WHERE room_id = ? AND user_id = ? AND id NOT IN (
			SELECT id FROM ai_memory
			WHERE room_id = ? AND user_id = ?
			ORDER BY id DESC LIMIT ?
		 )`,
		s.roomID, userID, s.roomID, userID, keep,
	)
	return err
}

// insert appends one row. Caller holds s.mu.
func (s *Store) insert(userID int64, role, content string, createdAt int64) error {
	_, err := s.db.Exec(
		`INSERT INTO ai_memory (room_id, user_id, role, content, created_at)
		 VALUES (?, ?, ?, ?, ?)`,
		s.roomID, userID, role, content, createdAt,
	)
	return err
}

// count returns the number of stored messages for a user. Caller holds s.mu.
func (s *Store) count(userID int64) (int, error) {
	var n int
	err := s.db.QueryRow(
		`SELECT COUNT(*) FROM ai_memory WHERE room_id = ? AND user_id = ?`,
		s.roomID, userID,
	).Scan(&n)
	return n, err
}

// Clear removes all history for userID in this room.
func (s *Store) Clear(userID int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(
		`DELETE FROM ai_memory WHERE room_id = ? AND user_id = ?`,
		s.roomID, userID,
	)
	return err
}

// Evict removes rows older than the TTL across all users in this room. Call
// periodically (e.g. from a ticker goroutine). A non-positive TTL disables it.
func (s *Store) Evict() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ttl <= 0 {
		return nil
	}
	cutoff := s.now().Add(-s.ttl).UnixNano()
	_, err := s.db.Exec(
		`DELETE FROM ai_memory WHERE room_id = ? AND created_at < ?`,
		s.roomID, cutoff,
	)
	return err
}
