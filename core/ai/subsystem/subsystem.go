// Package subsystem wires together the AI provider router, conversation memory,
// rate limiter, and outcome stats into a single entry point for the logic layer.
//
// It depends only on core/ai/* and core/config. It MUST NOT import the logic
// package (that would create an import cycle).
package subsystem

import (
	"context"
	"strconv"
	"time"

	"github.com/xbclub/BilibiliDanmuRobot-Core/config"
	"github.com/xbclub/BilibiliDanmuRobot-Core/core/ai/limiter"
	"github.com/xbclub/BilibiliDanmuRobot-Core/core/ai/memory"
	"github.com/xbclub/BilibiliDanmuRobot-Core/core/ai/provider"
	"github.com/xbclub/BilibiliDanmuRobot-Core/core/ai/router"
	"github.com/xbclub/BilibiliDanmuRobot-Core/core/ai/stats"
)

const (
	memoryWindowSize = 20
	memoryTTL        = 48 * time.Hour
)

// Subsystem is the wired-up AI system for a single room worker.
// It holds a Router, Memory Store, Limiter, and Stats Counter.
type Subsystem struct {
	router  *router.Router
	memory  *memory.Store
	limiter *limiter.Limiter
	stats   *stats.Counter
	prompt  string
	roomID  int64

	fallbackText string
}

// Config carries everything needed to build a Subsystem from config.AI.
type Config struct {
	RoomID    int64
	AIConfig  config.Config // the full Config (we read .AI subtree)
	RobotName string
}

// New builds a Subsystem from Config.
// Returns nil, nil if cfg.AIConfig.AI.Enabled == false.
func New(cfg Config) (*Subsystem, error) {
	ai := cfg.AIConfig.AI
	if !ai.Enabled {
		return nil, nil
	}

	// Build primary provider from the configured PrimaryConfig fields.
	primaryCfg := provider.Config{
		"api_url":   ai.PrimaryConfig.APIUrl,
		"api_token": ai.PrimaryConfig.APIToken,
		"model":     ai.PrimaryConfig.Model,
	}
	primaryCfg["temperature"] = strconv.FormatFloat(ai.PrimaryConfig.Temperature, 'f', -1, 64)
	if ai.PrimaryConfig.MaxTokens > 0 {
		primaryCfg["max_tokens"] = strconv.Itoa(ai.PrimaryConfig.MaxTokens)
	}

	primaryName := ai.PrimaryProvider
	if primaryName == "" {
		primaryName = "openai"
	}
	primary, err := provider.Get(primaryName, primaryCfg)
	if err != nil {
		return nil, err
	}

	// Build optional fallback provider.
	var fallback provider.Provider
	if ai.FallbackProvider != "" {
		fallbackCfg := provider.Config{
			"api_url": ai.FallbackConfig.APIUrl,
		}
		fallback, err = provider.Get(ai.FallbackProvider, fallbackCfg)
		if err != nil {
			return nil, err
		}
	}

	r := router.New(router.Config{
		Primary:      primary,
		Fallback:     fallback,
		FallbackText: ai.FallbackText,
		RetryCount:   ai.RetryCount,
	})

	// No summarizer yet — auto-summary via AI is a future task.
	store := memory.NewStore(memoryWindowSize, memoryTTL, nil)

	lim := limiter.NewLimiter(ai.QPSLimit, time.Duration(ai.UserCooldownSec)*time.Second)

	return &Subsystem{
		router:       r,
		memory:       store,
		limiter:      lim,
		stats:        &stats.Counter{},
		prompt:       ai.Prompt,
		roomID:       cfg.RoomID,
		fallbackText: ai.FallbackText,
	}, nil
}

// Chat processes a user message and returns the reply.
// Returns ("", nil) silently if rate-limited.
// Never returns error (errors are absorbed into FallbackText).
func (s *Subsystem) Chat(ctx context.Context, uid int64, userMsg string) (string, error) {
	// 1. Rate limit per-room + per-user; drop silently when blocked.
	if !s.limiter.Allow(s.roomID, uid) {
		return "", nil
	}

	// 2. Build messages: system prompt + memory history + new user message.
	var messages []provider.Message
	if s.prompt != "" {
		messages = append(messages, provider.Message{Role: "system", Content: s.prompt})
	}
	messages = append(messages, s.memory.Get(s.roomID)...)
	userMessage := provider.Message{Role: "user", Content: userMsg}
	messages = append(messages, userMessage)

	// 3. Route the request (never errors).
	reply, _, _ := s.router.Chat(ctx, messages, nil)

	// 4. Update stats.
	s.stats.Total.Add(1)
	if reply == s.fallbackText {
		s.stats.Fallback.Add(1)
	} else {
		s.stats.Success.Add(1)
	}

	// 5. Persist conversation turn to memory.
	_ = s.memory.Append(ctx, s.roomID, userMessage)
	_ = s.memory.Append(ctx, s.roomID, provider.Message{Role: "assistant", Content: reply})

	// 6. Return reply with no error (router.Chat never errors).
	return reply, nil
}

// Stats returns a snapshot of AI call outcomes.
func (s *Subsystem) Stats() stats.Snapshot {
	return s.stats.Snap()
}

// Evict removes idle rooms from the conversation memory store.
// Call periodically (e.g. from an hourly ticker).
func (s *Subsystem) Evict() {
	s.memory.Evict()
}
