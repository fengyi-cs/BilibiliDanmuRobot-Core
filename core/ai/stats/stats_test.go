package stats

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/xbclub/BilibiliDanmuRobot-Core/core/ai/store"
)

func newTestDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "ai.db"))
	if err != nil {
		t.Fatalf("store.Open failed: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func newRecorder(t *testing.T, roomID int64) *Recorder {
	t.Helper()
	r, err := NewRecorder(newTestDB(t), roomID)
	if err != nil {
		t.Fatalf("NewRecorder failed: %v", err)
	}
	return r
}

func TestNilDBRejected(t *testing.T) {
	t.Parallel()
	if _, err := NewRecorder(nil, 1); err == nil {
		t.Fatal("NewRecorder(nil db) should return an error")
	}
}

func TestSnapEmpty(t *testing.T) {
	t.Parallel()
	r := newRecorder(t, 100)
	got, err := r.Snap()
	if err != nil {
		t.Fatalf("Snap failed: %v", err)
	}
	if got != (Snapshot{}) {
		t.Fatalf("expected zero snapshot, got %+v", got)
	}
}

func TestRecordAndSnap(t *testing.T) {
	t.Parallel()
	r := newRecorder(t, 100)
	calls := []Call{
		{Success: true, LatencyMs: 100, Tokens: 10, Provider: "openai", Model: "gpt-4o-mini"},
		{Success: true, LatencyMs: 300, Tokens: 20, Provider: "openai", Model: "gpt-4o-mini"},
		{Success: false, LatencyMs: 200, Tokens: 0, Provider: "qingyunke"},
	}
	for _, c := range calls {
		if err := r.Record(c); err != nil {
			t.Fatalf("Record failed: %v", err)
		}
	}
	got, err := r.Snap()
	if err != nil {
		t.Fatalf("Snap failed: %v", err)
	}
	want := Snapshot{Total: 3, Success: 2, Errors: 1, Tokens: 30, AvgLatency: 200}
	if got != want {
		t.Fatalf("snapshot mismatch: got %+v want %+v", got, want)
	}
}

// TestRoomScoped verifies Snap only aggregates the recorder's own room, even
// when two recorders share a db file.
func TestRoomScoped(t *testing.T) {
	t.Parallel()
	db := newTestDB(t)
	r1, err := NewRecorder(db, 100)
	if err != nil {
		t.Fatalf("NewRecorder room 100: %v", err)
	}
	r2, err := NewRecorder(db, 200)
	if err != nil {
		t.Fatalf("NewRecorder room 200: %v", err)
	}
	_ = r1.Record(Call{Success: true, LatencyMs: 50, Tokens: 5})
	_ = r2.Record(Call{Success: true, LatencyMs: 70, Tokens: 7})
	_ = r2.Record(Call{Success: false, LatencyMs: 90})

	s1, _ := r1.Snap()
	if s1.Total != 1 || s1.Tokens != 5 {
		t.Errorf("room 100 snapshot = %+v, want Total=1 Tokens=5", s1)
	}
	s2, _ := r2.Snap()
	if s2.Total != 2 || s2.Success != 1 || s2.Errors != 1 || s2.Tokens != 7 {
		t.Errorf("room 200 snapshot = %+v, want Total=2 Success=1 Errors=1 Tokens=7", s2)
	}
}

func TestCleanup(t *testing.T) {
	t.Parallel()
	r := newRecorder(t, 100)
	base := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	r.now = func() time.Time { return base }
	_ = r.Record(Call{Success: true, LatencyMs: 10})

	// Within retention: kept.
	r.now = func() time.Time { return base.Add(30 * time.Minute) }
	if err := r.Cleanup(time.Hour); err != nil {
		t.Fatalf("Cleanup failed: %v", err)
	}
	if got, _ := r.Snap(); got.Total != 1 {
		t.Fatalf("row within retention removed: %+v", got)
	}

	// Past retention: removed.
	r.now = func() time.Time { return base.Add(2 * time.Hour) }
	if err := r.Cleanup(time.Hour); err != nil {
		t.Fatalf("Cleanup failed: %v", err)
	}
	if got, _ := r.Snap(); got.Total != 0 {
		t.Fatalf("stale row not cleaned up: %+v", got)
	}
}

func TestCleanupDisabledWhenNonPositive(t *testing.T) {
	t.Parallel()
	r := newRecorder(t, 100)
	_ = r.Record(Call{Success: true, LatencyMs: 10})
	if err := r.Cleanup(0); err != nil {
		t.Fatalf("Cleanup failed: %v", err)
	}
	if got, _ := r.Snap(); got.Total != 1 {
		t.Fatal("Cleanup with non-positive retention should be a no-op")
	}
}
