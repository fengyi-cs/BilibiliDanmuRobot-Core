// Package stats records AI call outcomes into a per-room SQLite database so the
// control plane can aggregate today's call volume, failure rate, latency and
// cumulative token usage across rooms.
//
// One Recorder is bound to a single room and shares the per-room *sql.DB handle
// with the memory store (see store.Open). Each completed AI call appends one row
// to ai_call_stats; the control plane opens these databases read-only and
// aggregates them (see internal/api/ai_stats.go in the app module).
package stats

import (
	"database/sql"
	"errors"
	"sync"
	"time"
)

// Recorder persists AI call outcomes for a single room. It is safe for
// concurrent use.
type Recorder struct {
	db     *sql.DB
	roomID int64
	now    func() time.Time

	mu sync.Mutex
}

// Call describes a single completed AI call outcome to be recorded.
type Call struct {
	Success   bool   // true when a real provider reply was returned (not fallback text)
	LatencyMs int64  // wall-clock latency of the router call in milliseconds
	Tokens    int    // total tokens reported by the provider (0 when unknown)
	Provider  string // provider name that produced the reply (or attempted)
	Model     string // model name when applicable
}

// Snapshot is a point-in-time aggregate of recorded calls for a room.
type Snapshot struct {
	Total     int64
	Success   int64
	Errors    int64 // Total - Success (fallback/failed calls)
	Tokens    int64
	AvgLatency float64
}

// NewRecorder creates a Recorder bound to roomID, persisting into db, and
// ensures the ai_call_stats table exists. The db handle is typically shared
// with the memory store for the same room.
func NewRecorder(db *sql.DB, roomID int64) (*Recorder, error) {
	if db == nil {
		return nil, errors.New("stats: nil db")
	}
	r := &Recorder{
		db:     db,
		roomID: roomID,
		now:    time.Now,
	}
	if err := r.migrate(); err != nil {
		return nil, err
	}
	return r, nil
}

func (r *Recorder) migrate() error {
	tx, err := r.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	stmts := []string{
		// success is stored as INTEGER (1/0) and latency_ms as a numeric column
		// because the control plane aggregates them with
		// SUM(CASE WHEN success=1 ...) and AVG(latency_ms).
		`CREATE TABLE IF NOT EXISTS ai_call_stats (
			id           INTEGER PRIMARY KEY AUTOINCREMENT,
			room_id      INTEGER NOT NULL,
			success      INTEGER NOT NULL,
			latency_ms   INTEGER NOT NULL,
			total_tokens INTEGER NOT NULL DEFAULT 0,
			provider     TEXT    NOT NULL DEFAULT '',
			model        TEXT    NOT NULL DEFAULT '',
			created_at   INTEGER NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_ai_call_stats_created_at
			ON ai_call_stats (created_at)`,
	}
	for _, q := range stmts {
		if _, err := tx.Exec(q); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Record appends one call outcome row.
func (r *Recorder) Record(c Call) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	success := 0
	if c.Success {
		success = 1
	}
	_, err := r.db.Exec(
		`INSERT INTO ai_call_stats
			(room_id, success, latency_ms, total_tokens, provider, model, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		r.roomID, success, c.LatencyMs, c.Tokens, c.Provider, c.Model, r.now().UnixNano(),
	)
	return err
}

// Snap aggregates all recorded calls for this room.
func (r *Recorder) Snap() (Snapshot, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	var s Snapshot
	err := r.db.QueryRow(
		`SELECT
			COUNT(*),
			COALESCE(SUM(CASE WHEN success = 1 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(total_tokens), 0),
			COALESCE(AVG(latency_ms), 0)
		 FROM ai_call_stats WHERE room_id = ?`,
		r.roomID,
	).Scan(&s.Total, &s.Success, &s.Tokens, &s.AvgLatency)
	if err != nil {
		return Snapshot{}, err
	}
	s.Errors = s.Total - s.Success
	return s, nil
}

// Cleanup removes rows older than the retention window for this room. A
// non-positive retention disables it.
func (r *Recorder) Cleanup(retention time.Duration) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if retention <= 0 {
		return nil
	}
	cutoff := r.now().Add(-retention).UnixNano()
	_, err := r.db.Exec(
		`DELETE FROM ai_call_stats WHERE room_id = ? AND created_at < ?`,
		r.roomID, cutoff,
	)
	return err
}
