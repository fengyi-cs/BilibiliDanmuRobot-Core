package memory

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/xbclub/BilibiliDanmuRobot-Core/core/ai/provider"
)

func msg(role, content string) provider.Message {
	return provider.Message{Role: role, Content: content}
}

func TestGetEmptyNeverNil(t *testing.T) {
	t.Parallel()
	s := NewStore(20, time.Hour, nil)
	got := s.Get(42)
	if got == nil {
		t.Fatal("Get on unknown room returned nil, want non-nil empty slice")
	}
	if len(got) != 0 {
		t.Fatalf("Get on unknown room returned %d messages, want 0", len(got))
	}
}

func TestAppendBasic(t *testing.T) {
	t.Parallel()
	s := NewStore(20, time.Hour, nil)
	ctx := context.Background()
	for i := 0; i < 5; i++ {
		if err := s.Append(ctx, 1, msg("user", fmt.Sprintf("m%d", i))); err != nil {
			t.Fatalf("Append failed: %v", err)
		}
	}
	got := s.Get(1)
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
	s := NewStore(20, time.Hour, nil)
	ctx := context.Background()
	_ = s.Append(ctx, 1, msg("user", "original"))
	got := s.Get(1)
	got[0].Content = "mutated"
	again := s.Get(1)
	if again[0].Content != "original" {
		t.Fatalf("mutating Get result affected store: got %q", again[0].Content)
	}
}

func TestWindowFullWithoutSummarizer(t *testing.T) {
	t.Parallel()
	const window = 5
	s := NewStore(window, time.Hour, nil)
	ctx := context.Background()
	// Append more than window; oldest should be dropped.
	for i := 0; i < window+3; i++ {
		if err := s.Append(ctx, 1, msg("user", fmt.Sprintf("m%d", i))); err != nil {
			t.Fatalf("Append failed: %v", err)
		}
	}
	got := s.Get(1)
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
	s := NewStore(window, time.Hour, summarizer)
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
	// This append triggers summary (len >= windowSize).
	if err := s.Append(ctx, 1, msg("user", "trigger")); err != nil {
		t.Fatalf("Append failed: %v", err)
	}
	if calls != 1 {
		t.Fatalf("summarizer called %d times, want 1", calls)
	}
	if seenLen != window {
		t.Errorf("summarizer saw %d messages, want %d", seenLen, window)
	}
	got := s.Get(1)
	// Expect [system:SUMMARY, user:trigger]
	if len(got) != 2 {
		t.Fatalf("got %d messages, want 2", len(got))
	}
	if got[0].Role != "system" || got[0].Content != "SUMMARY" {
		t.Errorf("first message = %+v, want {system SUMMARY}", got[0])
	}
	if got[1].Role != "user" || got[1].Content != "trigger" {
		t.Errorf("second message = %+v, want {user trigger}", got[1])
	}
}

func TestSummarizerError(t *testing.T) {
	t.Parallel()
	const window = 3
	summarizer := func(ctx context.Context, msgs []provider.Message) (string, error) {
		return "", fmt.Errorf("boom")
	}
	s := NewStore(window, time.Hour, summarizer)
	ctx := context.Background()
	for i := 0; i < window; i++ {
		if err := s.Append(ctx, 1, msg("user", fmt.Sprintf("m%d", i))); err != nil {
			t.Fatalf("Append failed: %v", err)
		}
	}
	// Triggering append should surface the summarizer error.
	err := s.Append(ctx, 1, msg("user", "trigger"))
	if err == nil {
		t.Fatal("expected error from failing summarizer, got nil")
	}
}

func TestClear(t *testing.T) {
	t.Parallel()
	s := NewStore(20, time.Hour, nil)
	ctx := context.Background()
	_ = s.Append(ctx, 1, msg("user", "a"))
	_ = s.Append(ctx, 1, msg("user", "b"))
	s.Clear(1)
	got := s.Get(1)
	if len(got) != 0 {
		t.Fatalf("after Clear got %d messages, want 0", len(got))
	}
}

func TestEvict(t *testing.T) {
	t.Parallel()
	s := NewStore(20, 50*time.Millisecond, nil)
	ctx := context.Background()
	_ = s.Append(ctx, 1, msg("user", "a"))
	// Room 1 is fresh; evict should keep it.
	s.Evict()
	if len(s.Get(1)) != 1 {
		t.Fatal("fresh room was evicted unexpectedly")
	}
	// Wait past TTL, then evict.
	time.Sleep(80 * time.Millisecond)
	s.Evict()
	if len(s.Get(1)) != 0 {
		t.Fatal("stale room was not evicted")
	}
}

func TestEvictResetsOnAccess(t *testing.T) {
	t.Parallel()
	s := NewStore(20, 80*time.Millisecond, nil)
	ctx := context.Background()
	_ = s.Append(ctx, 1, msg("user", "a"))
	time.Sleep(50 * time.Millisecond)
	// Access via Get refreshes last-access time.
	_ = s.Get(1)
	time.Sleep(50 * time.Millisecond)
	s.Evict()
	if len(s.Get(1)) != 1 {
		t.Fatal("room evicted despite recent Get access")
	}
}

func TestConcurrentAccess(t *testing.T) {
	t.Parallel()
	s := NewStore(20, time.Hour, func(ctx context.Context, msgs []provider.Message) (string, error) {
		return "S", nil
	})
	ctx := context.Background()
	var wg sync.WaitGroup
	const rooms = 8
	const iters = 200
	for r := 0; r < rooms; r++ {
		roomID := int64(r)
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < iters; i++ {
				_ = s.Append(ctx, roomID, msg("user", fmt.Sprintf("m%d", i)))
				_ = s.Get(roomID)
				if i%50 == 0 {
					s.Evict()
				}
				if i%97 == 0 {
					s.Clear(roomID)
				}
			}
		}()
	}
	wg.Wait()
}
