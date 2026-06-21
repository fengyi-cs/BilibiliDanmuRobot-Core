package memory

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/xbclub/BilibiliDanmuRobot-Core/core/ai/provider"
	"github.com/xbclub/BilibiliDanmuRobot-Core/core/ai/store"
)

func msg(role, content string) provider.Message {
	return provider.Message{Role: role, Content: content}
}

// newTestDB opens a fresh per-test SQLite database under a temp dir.
func newTestDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "ai.db"))
	if err != nil {
		t.Fatalf("store.Open failed: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

// newStore builds a Store bound to roomID 100 on a fresh db.
func newStore(t *testing.T, window int, ttl time.Duration, sum Summarizer) *Store {
	t.Helper()
	s, err := NewStore(newTestDB(t), 100, window, ttl, sum)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	return s
}

func mustGet(t *testing.T, s *Store, userID int64) []provider.Message {
	t.Helper()
	got, err := s.Get(userID)
	if err != nil {
		t.Fatalf("Get failed: %v", err)
	}
	return got
}

func TestNilDBRejected(t *testing.T) {
	t.Parallel()
	if _, err := NewStore(nil, 1, 20, time.Hour, nil); err == nil {
		t.Fatal("NewStore(nil db) should return an error")
	}
}

func TestGetEmptyNeverNil(t *testing.T) {
	t.Parallel()
	s := newStore(t, 20, time.Hour, nil)
	got, err := s.Get(42)
	if err != nil {
		t.Fatalf("Get failed: %v", err)
	}
	if got == nil {
		t.Fatal("Get on unknown user returned nil, want non-nil empty slice")
	}
	if len(got) != 0 {
		t.Fatalf("Get on unknown user returned %d messages, want 0", len(got))
	}
}

func TestAppendBasic(t *testing.T) {
	t.Parallel()
	s := newStore(t, 20, time.Hour, nil)
	ctx := context.Background()
	for i := 0; i < 5; i++ {
		if err := s.Append(ctx, 1, msg("user", fmt.Sprintf("m%d", i))); err != nil {
			t.Fatalf("Append failed: %v", err)
		}
	}
	got := mustGet(t, s, 1)
	if len(got) != 5 {
		t.Fatalf("got %d messages, want 5", len(got))
	}
	for i := 0; i < 5; i++ {
		want := fmt.Sprintf("m%d", i)
		if got[i].Content != want {
			t.Errorf("msg %d = %q, want %q", i, got[i].Content, want)
		}
	}
}

func TestGetReturnsCopy(t *testing.T) {
	t.Parallel()
	s := newStore(t, 20, time.Hour, nil)
	ctx := context.Background()
	_ = s.Append(ctx, 1, msg("user", "original"))
	got := mustGet(t, s, 1)
	got[0].Content = "mutated"
	again := mustGet(t, s, 1)
	if again[0].Content != "original" {
		t.Fatalf("mutating Get result affected store: got %q", again[0].Content)
	}
}

// TestUserIsolation verifies different users in the same room never share
// context (the core Q5 guarantee).
func TestUserIsolation(t *testing.T) {
	t.Parallel()
	s := newStore(t, 20, time.Hour, nil)
	ctx := context.Background()
	if err := s.Append(ctx, 1, msg("user", "alice-secret")); err != nil {
		t.Fatalf("Append failed: %v", err)
	}
	if err := s.Append(ctx, 2, msg("user", "bob-secret")); err != nil {
		t.Fatalf("Append failed: %v", err)
	}
	a := mustGet(t, s, 1)
	b := mustGet(t, s, 2)
	if len(a) != 1 || a[0].Content != "alice-secret" {
		t.Errorf("user 1 history leaked/wrong: %+v", a)
	}
	if len(b) != 1 || b[0].Content != "bob-secret" {
		t.Errorf("user 2 history leaked/wrong: %+v", b)
	}
}

// TestRoomIsolation verifies two stores on the same db but different rooms do
// not see each other's rows.
func TestRoomIsolation(t *testing.T) {
	t.Parallel()
	db := newTestDB(t)
	s1, err := NewStore(db, 100, 20, time.Hour, nil)
	if err != nil {
		t.Fatalf("NewStore room 100: %v", err)
	}
	s2, err := NewStore(db, 200, 20, time.Hour, nil)
	if err != nil {
		t.Fatalf("NewStore room 200: %v", err)
	}
	ctx := context.Background()
	_ = s1.Append(ctx, 1, msg("user", "room100"))
	_ = s2.Append(ctx, 1, msg("user", "room200"))

	g1, _ := s1.Get(1)
	g2, _ := s2.Get(1)
	if len(g1) != 1 || g1[0].Content != "room100" {
		t.Errorf("room 100 history wrong: %+v", g1)
	}
	if len(g2) != 1 || g2[0].Content != "room200" {
		t.Errorf("room 200 history wrong: %+v", g2)
	}
}

func TestWindowFullWithoutSummarizer(t *testing.T) {
	t.Parallel()
	const window = 5
	s := newStore(t, window, time.Hour, nil)
	ctx := context.Background()
	// Append more than window; oldest should be dropped.
	for i := 0; i < window+3; i++ {
		if err := s.Append(ctx, 1, msg("user", fmt.Sprintf("m%d", i))); err != nil {
			t.Fatalf("Append failed: %v", err)
		}
	}
	got := mustGet(t, s, 1)
	if len(got) != window {
		t.Fatalf("got %d messages, want window=%d", len(got), window)
	}
	// After dropping oldest, the first kept message is m3 (m0,m1,m2 dropped).
	if got[0].Content != "m3" {
		t.Errorf("first message = %q, want m3", got[0].Content)
	}
	if got[window-1].Content != "m7" {
		t.Errorf("last message = %q, want m7", got[window-1].Content)
	}
}

// TestWindowFullWithSummarizer exercises the new compaction strategy: when the
// window fills, only the oldest half (windowSize/2) is summarized into one
// system message; the recent half is kept verbatim.
func TestWindowFullWithSummarizer(t *testing.T) {
	t.Parallel()
	const window = 5
	var calls int
	var seenLen int
	summarizer := func(ctx context.Context, msgs []provider.Message) (string, error) {
		calls++
		seenLen = len(msgs)
		return "SUMMARY", nil
	}
	s := newStore(t, window, time.Hour, summarizer)
	ctx := context.Background()
	// Fill exactly to window.
	for i := 0; i < window; i++ {
		if err := s.Append(ctx, 1, msg("user", fmt.Sprintf("m%d", i))); err != nil {
			t.Fatalf("Append failed: %v", err)
		}
	}
	if calls != 0 {
		t.Fatalf("summarizer called %d times before window full, want 0", calls)
	}
	// This append triggers compaction (count >= windowSize).
	if err := s.Append(ctx, 1, msg("user", "trigger")); err != nil {
		t.Fatalf("Append failed: %v", err)
	}
	if calls != 1 {
		t.Fatalf("summarizer called %d times, want 1", calls)
	}
	// Oldest half = window/2 = 2 messages are summarized.
	if seenLen != window/2 {
		t.Errorf("summarizer saw %d messages, want %d", seenLen, window/2)
	}
	got := mustGet(t, s, 1)
	// Expect [system:SUMMARY, m2, m3, m4, trigger]: 1 summary + 3 recent + trigger.
	if len(got) != 5 {
		t.Fatalf("got %d messages, want 5: %+v", len(got), got)
	}
	if got[0].Role != "system" || got[0].Content != "SUMMARY" {
		t.Errorf("first message = %+v, want {system SUMMARY}", got[0])
	}
	wantTail := []string{"m2", "m3", "m4", "trigger"}
	for i, w := range wantTail {
		if got[i+1].Content != w {
			t.Errorf("message %d = %q, want %q", i+1, got[i+1].Content, w)
		}
	}
}

func TestSummarizerError(t *testing.T) {
	t.Parallel()
	const window = 3
	summarizer := func(ctx context.Context, msgs []provider.Message) (string, error) {
		return "", fmt.Errorf("boom")
	}
	s := newStore(t, window, time.Hour, summarizer)
	ctx := context.Background()
	for i := 0; i < window; i++ {
		if err := s.Append(ctx, 1, msg("user", fmt.Sprintf("m%d", i))); err != nil {
			t.Fatalf("Append failed: %v", err)
		}
	}
	// Triggering append should surface the summarizer error and leave history intact.
	if err := s.Append(ctx, 1, msg("user", "trigger")); err == nil {
		t.Fatal("expected error from failing summarizer, got nil")
	}
	got := mustGet(t, s, 1)
	if len(got) != window {
		t.Fatalf("history changed after summarizer error: got %d, want %d", len(got), window)
	}
}

func TestClear(t *testing.T) {
	t.Parallel()
	s := newStore(t, 20, time.Hour, nil)
	ctx := context.Background()
	_ = s.Append(ctx, 1, msg("user", "a"))
	_ = s.Append(ctx, 1, msg("user", "b"))
	if err := s.Clear(1); err != nil {
		t.Fatalf("Clear failed: %v", err)
	}
	got := mustGet(t, s, 1)
	if len(got) != 0 {
		t.Fatalf("after Clear got %d messages, want 0", len(got))
	}
}

// TestEvict uses an injected clock so eviction is deterministic (no sleeps).
func TestEvict(t *testing.T) {
	t.Parallel()
	s := newStore(t, 20, time.Hour, nil)
	base := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return base }
	ctx := context.Background()
	_ = s.Append(ctx, 1, msg("user", "old"))

	// Still within TTL: nothing evicted.
	s.now = func() time.Time { return base.Add(30 * time.Minute) }
	if err := s.Evict(); err != nil {
		t.Fatalf("Evict failed: %v", err)
	}
	if len(mustGet(t, s, 1)) != 1 {
		t.Fatal("row within TTL was evicted unexpectedly")
	}

	// Past TTL: row removed.
	s.now = func() time.Time { return base.Add(2 * time.Hour) }
	if err := s.Evict(); err != nil {
		t.Fatalf("Evict failed: %v", err)
	}
	if len(mustGet(t, s, 1)) != 0 {
		t.Fatal("stale row was not evicted")
	}
}

func TestEvictDisabledWhenTTLNonPositive(t *testing.T) {
	t.Parallel()
	s := newStore(t, 20, 0, nil)
	ctx := context.Background()
	_ = s.Append(ctx, 1, msg("user", "a"))
	if err := s.Evict(); err != nil {
		t.Fatalf("Evict failed: %v", err)
	}
	if len(mustGet(t, s, 1)) != 1 {
		t.Fatal("Evict with non-positive TTL should be a no-op")
	}
}

func TestConcurrentAccess(t *testing.T) {
	t.Parallel()
	s := newStore(t, 20, time.Hour, func(ctx context.Context, msgs []provider.Message) (string, error) {
		return "S", nil
	})
	ctx := context.Background()
	var wg sync.WaitGroup
	const users = 8
	const iters = 200
	for u := 0; u < users; u++ {
		userID := int64(u)
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < iters; i++ {
				_ = s.Append(ctx, userID, msg("user", fmt.Sprintf("m%d", i)))
				_, _ = s.Get(userID)
				if i%50 == 0 {
					_ = s.Evict()
				}
				if i%97 == 0 {
					_ = s.Clear(userID)
				}
			}
		}()
	}
	wg.Wait()
}
