// Package router orchestrates a single AI call through a provider chain:
// primary -> retry -> fallback -> FallbackText.
//
// It deliberately depends only on the standard library and core/ai/provider.
// It MUST NOT import the logic package (that would create an import cycle).
package router

import (
	"context"

	"github.com/xbclub/BilibiliDanmuRobot-Core/core/ai/provider"
)

// Config holds routing configuration.
type Config struct {
	Primary      provider.Provider // required
	Fallback     provider.Provider // optional; nil = skip fallback
	FallbackText string            // returned when all providers fail
	RetryCount   int               // how many times to retry primary (plan says 1)
}

// Router routes a chat request through the provider chain.
type Router struct {
	cfg Config
}

// New creates a Router.
func New(cfg Config) *Router {
	return &Router{cfg: cfg}
}

// Chat sends messages through the chain:
//  1. Try Primary.
//  2. On error: retry Primary up to cfg.RetryCount times.
//  3. On all primary failures: try Fallback (if non-nil).
//  4. On fallback failure (or nil fallback): return cfg.FallbackText,
//     zero TokenUsage, and a nil error.
//
// The method NEVER returns a non-nil error to the caller — failures are
// absorbed and the FallbackText is returned instead.
func (r *Router) Chat(ctx context.Context, messages []provider.Message, cfg provider.Config) (reply string, usage provider.TokenUsage, err error) {
	// 1. Primary with retries: total attempts = 1 (initial) + RetryCount.
	if r.cfg.Primary != nil {
		attempts := r.cfg.RetryCount + 1
		if attempts < 1 {
			attempts = 1
		}
		for i := 0; i < attempts; i++ {
			reply, usage, cerr := r.cfg.Primary.Chat(ctx, messages, cfg)
			if cerr == nil {
				return reply, usage, nil
			}
		}
	}

	// 2. Fallback (single attempt) if provided.
	if r.cfg.Fallback != nil {
		reply, usage, cerr := r.cfg.Fallback.Chat(ctx, messages, cfg)
		if cerr == nil {
			return reply, usage, nil
		}
	}

	// 3. Everything failed — absorb and return the static fallback text.
	return r.cfg.FallbackText, provider.TokenUsage{}, nil
}
