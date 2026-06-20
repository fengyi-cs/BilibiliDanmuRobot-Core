package router

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	"github.com/xbclub/BilibiliDanmuRobot-Core/core/ai/provider"
)

// mockProvider is an inline implementation of provider.Provider for tests.
// It fails the first failUntil calls, then returns reply with usage.
type mockProvider struct {
	name     string
	reply    string
	usage    provider.TokenUsage
	failErr  error // error to return while failing
	failUntil int32 // number of initial calls that should fail
	calls    int32 // total calls made (atomic)
	// chatFn, when set, fully overrides Chat behaviour.
	chatFn func(ctx context.Context, messages []provider.Message, cfg provider.Config) (string, provider.TokenUsage, error)
}

func (m *mockProvider) Name() string { return m.name }

func (m *mockProvider) Chat(ctx context.Context, messages []provider.Message, cfg provider.Config) (string, provider.TokenUsage, error) {
	n := atomic.AddInt32(&m.calls, 1)
	if m.chatFn != nil {
		return m.chatFn(ctx, messages, cfg)
	}
	if n <= m.failUntil {
		return "", provider.TokenUsage{}, m.failErr
	}
	return m.reply, m.usage, nil
}

func (m *mockProvider) callCount() int32 { return atomic.LoadInt32(&m.calls) }

var errBoom = errors.New("boom")

func TestRouter_PrimarySucceeds(t *testing.T) {
	primary := &mockProvider{name: "primary", reply: "primary-reply", usage: provider.TokenUsage{TotalTokens: 5}}
	r := New(Config{Primary: primary, RetryCount: 1, FallbackText: "fallback-text"})

	reply, usage, err := r.Chat(context.Background(), []provider.Message{{Role: "user", Content: "hi"}}, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if reply != "primary-reply" {
		t.Fatalf("expected primary-reply, got %q", reply)
	}
	if usage.TotalTokens != 5 {
		t.Fatalf("expected usage 5, got %+v", usage)
	}
	if primary.callCount() != 1 {
		t.Fatalf("expected 1 call, got %d", primary.callCount())
	}
}

func TestRouter_PrimaryFailsOnceThenRetrySucceeds(t *testing.T) {
	primary := &mockProvider{name: "primary", reply: "primary-reply", failErr: errBoom, failUntil: 1}
	fallback := &mockProvider{name: "fallback", reply: "fallback-reply"}
	r := New(Config{Primary: primary, Fallback: fallback, RetryCount: 1, FallbackText: "fallback-text"})

	reply, _, err := r.Chat(context.Background(), nil, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if reply != "primary-reply" {
		t.Fatalf("expected primary-reply, got %q", reply)
	}
	if primary.callCount() != 2 {
		t.Fatalf("expected 2 primary calls (initial + retry), got %d", primary.callCount())
	}
	if fallback.callCount() != 0 {
		t.Fatalf("fallback should not have been called, got %d", fallback.callCount())
	}
}

func TestRouter_PrimaryFailsAllRetriesFallbackSucceeds(t *testing.T) {
	// failUntil large enough to fail every primary attempt.
	primary := &mockProvider{name: "primary", failErr: errBoom, failUntil: 100}
	fallback := &mockProvider{name: "fallback", reply: "fallback-reply", usage: provider.TokenUsage{TotalTokens: 7}}
	r := New(Config{Primary: primary, Fallback: fallback, RetryCount: 1, FallbackText: "fallback-text"})

	reply, usage, err := r.Chat(context.Background(), nil, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if reply != "fallback-reply" {
		t.Fatalf("expected fallback-reply, got %q", reply)
	}
	if usage.TotalTokens != 7 {
		t.Fatalf("expected usage 7, got %+v", usage)
	}
	// RetryCount=1 => initial + 1 retry = 2 primary attempts.
	if primary.callCount() != 2 {
		t.Fatalf("expected 2 primary calls, got %d", primary.callCount())
	}
	if fallback.callCount() != 1 {
		t.Fatalf("expected 1 fallback call, got %d", fallback.callCount())
	}
}

func TestRouter_PrimaryFailsFallbackFailsReturnsFallbackText(t *testing.T) {
	primary := &mockProvider{name: "primary", failErr: errBoom, failUntil: 100}
	fallback := &mockProvider{name: "fallback", failErr: errBoom, failUntil: 100}
	r := New(Config{Primary: primary, Fallback: fallback, RetryCount: 1, FallbackText: "fallback-text"})

	reply, usage, err := r.Chat(context.Background(), nil, nil)
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if reply != "fallback-text" {
		t.Fatalf("expected fallback-text, got %q", reply)
	}
	if (usage != provider.TokenUsage{}) {
		t.Fatalf("expected zero usage, got %+v", usage)
	}
}

func TestRouter_NilFallbackPrimaryFailsReturnsFallbackText(t *testing.T) {
	primary := &mockProvider{name: "primary", failErr: errBoom, failUntil: 100}
	r := New(Config{Primary: primary, Fallback: nil, RetryCount: 1, FallbackText: "fallback-text"})

	reply, usage, err := r.Chat(context.Background(), nil, nil)
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if reply != "fallback-text" {
		t.Fatalf("expected fallback-text, got %q", reply)
	}
	if (usage != provider.TokenUsage{}) {
		t.Fatalf("expected zero usage, got %+v", usage)
	}
}

func TestRouter_ContextCancellationPropagates(t *testing.T) {
	var seenCancelled int32
	primary := &mockProvider{
		name: "primary",
		chatFn: func(ctx context.Context, _ []provider.Message, _ provider.Config) (string, provider.TokenUsage, error) {
			if ctx.Err() != nil {
				atomic.StoreInt32(&seenCancelled, 1)
			}
			return "", provider.TokenUsage{}, ctx.Err()
		},
	}
	r := New(Config{Primary: primary, RetryCount: 1, FallbackText: "fallback-text"})

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // cancel before call

	reply, _, err := r.Chat(ctx, nil, nil)
	// Router absorbs errors and returns FallbackText.
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if reply != "fallback-text" {
		t.Fatalf("expected fallback-text, got %q", reply)
	}
	if atomic.LoadInt32(&seenCancelled) != 1 {
		t.Fatal("expected cancelled context to be observed by provider")
	}
}

func TestRouter_ZeroRetryCount(t *testing.T) {
	// RetryCount=0 => only the initial attempt, no retries.
	primary := &mockProvider{name: "primary", failErr: errBoom, failUntil: 100}
	fallback := &mockProvider{name: "fallback", reply: "fallback-reply"}
	r := New(Config{Primary: primary, Fallback: fallback, RetryCount: 0, FallbackText: "fallback-text"})

	reply, _, err := r.Chat(context.Background(), nil, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if reply != "fallback-reply" {
		t.Fatalf("expected fallback-reply, got %q", reply)
	}
	if primary.callCount() != 1 {
		t.Fatalf("expected 1 primary call with RetryCount=0, got %d", primary.callCount())
	}
}
