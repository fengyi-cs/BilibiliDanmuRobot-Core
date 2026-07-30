// Package subsystem wires together the AI provider router, conversation memory,
// rate limiter, and outcome stats into a single entry point for the logic layer.
//
// It depends only on core/ai/* and core/config. It MUST NOT import the logic
// package (that would create an import cycle).
package subsystem

import (
	"context"
	"database/sql"
	"path/filepath"
	"strconv"
	"time"

	"github.com/xbclub/BilibiliDanmuRobot-Core/config"
	"github.com/xbclub/BilibiliDanmuRobot-Core/core/ai/limiter"
	"github.com/xbclub/BilibiliDanmuRobot-Core/core/ai/memory"
	"github.com/xbclub/BilibiliDanmuRobot-Core/core/ai/provider"
	"github.com/xbclub/BilibiliDanmuRobot-Core/core/ai/router"
	"github.com/xbclub/BilibiliDanmuRobot-Core/core/ai/stats"
	"github.com/xbclub/BilibiliDanmuRobot-Core/core/ai/store"
)

const (
	// memoryWindowSize is the number of stored messages kept per user.
	// 20 conversation rounds = user + assistant each round = 40 messages.
	memoryWindowSize = 40
	memoryTTL        = 48 * time.Hour
	// statsRetention bounds how long call-stat rows are kept before Cleanup.
	statsRetention = 30 * 24 * time.Hour
)

// Subsystem is the wired-up AI system for a single room worker.
// It owns a per-room SQLite database shared by memory and stats.
type Subsystem struct {
	router  *router.Router
	memory  *memory.Store
	limiter *limiter.Limiter
	stats   *stats.Recorder
	db      *sql.DB
	prompt  string
	roomID  int64

	memoryEnabled bool
	primaryName   string
	model         string
	fallbackText  string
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
		"api_mode":  ai.PrimaryConfig.APIProtocol,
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
			"api_url":   ai.FallbackConfig.APIUrl,
			"api_token": ai.FallbackConfig.APIToken,
			"model":     ai.FallbackConfig.Model,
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

	// Open the per-room SQLite database shared by memory and stats.
	dbDir := cfg.AIConfig.DBPath
	if dbDir == "" {
		dbDir = "./db"
	}
	dbPath := filepath.Join(dbDir, "ai", strconv.FormatInt(cfg.RoomID, 10)+".db")
	db, err := store.Open(dbPath)
	if err != nil {
		return nil, err
	}

	// Real summarizer: compress the oldest history directly via the primary
	// provider, bypassing both the limiter and the router (summaries are not
	// user-triggered and must not consume the rate budget or fall back).
	summarizer := newSummarizer(primary, primaryCfg)

	mem, err := memory.NewStore(db, cfg.RoomID, memoryWindowSize, memoryTTL, summarizer)
	if err != nil {
		_ = db.Close()
		return nil, err
	}

	rec, err := stats.NewRecorder(db, cfg.RoomID)
	if err != nil {
		_ = db.Close()
		return nil, err
	}

	lim := limiter.NewLimiter(ai.QPSLimit, time.Duration(ai.UserCooldownSec)*time.Second)

	return &Subsystem{
		router:        r,
		memory:        mem,
		limiter:       lim,
		stats:         rec,
		db:            db,
		prompt:        ai.Prompt,
		roomID:        cfg.RoomID,
		memoryEnabled: ai.MemoryEnabled,
		primaryName:   primaryName,
		model:         ai.PrimaryConfig.Model,
		fallbackText:  ai.FallbackText,
	}, nil
}

// newSummarizer returns a memory.Summarizer that compresses a slice of messages
// into a short (<=200 char) summary using the primary provider directly.
func newSummarizer(primary provider.Provider, cfg provider.Config) memory.Summarizer {
	return func(ctx context.Context, msgs []provider.Message) (string, error) {
		prompt := make([]provider.Message, 0, len(msgs)+1)
		prompt = append(prompt, provider.Message{
			Role:    "system",
			Content: "请把下面的对话压缩成一段不超过200字的简短摘要，保留关键信息和用户偏好，只输出摘要本身。",
		})
		prompt = append(prompt, msgs...)
		summary, _, err := primary.Chat(ctx, prompt, cfg)
		if err != nil {
			return "", err
		}
		return summary, nil
	}
}

// Chat processes a user message and returns the reply.
// Returns ("", nil) silently if rate-limited.
// Never returns error (errors are absorbed into FallbackText).
func (s *Subsystem) Chat(ctx context.Context, uid int64, userMsg string) (string, error) {
	// 1. Rate limit per-room + per-user; drop silently when blocked.
	if !s.limiter.Allow(s.roomID, uid) {
		return "", nil
	}

	// 2. Build messages: system prompt + per-user memory history + new message.
	var messages []provider.Message
	if s.prompt != "" {
		messages = append(messages, provider.Message{Role: "system", Content: s.prompt})
	}
	if s.memoryEnabled {
		if history, err := s.memory.Get(uid); err == nil {
			messages = append(messages, history...)
		}
	}
	userMessage := provider.Message{Role: "user", Content: userMsg}
	messages = append(messages, userMessage)

	// 3. Route the request (never errors) and measure latency + tokens.
	start := time.Now()
	reply, usage, _ := s.router.Chat(ctx, messages, nil)
	latencyMs := time.Since(start).Milliseconds()

	// 4. Record the call outcome. A reply equal to the fallback text means no
	//    real provider answered, so it counts as a non-success call.
	success := reply != s.fallbackText
	_ = s.stats.Record(stats.Call{
		Success:   success,
		LatencyMs: latencyMs,
		Tokens:    usage.TotalTokens,
		Provider:  s.primaryName,
		Model:     s.model,
	})

	// 5. Persist the conversation turn only when a real reply was produced.
	if s.memoryEnabled && success {
		_ = s.memory.Append(ctx, uid, userMessage)
		_ = s.memory.Append(ctx, uid, provider.Message{Role: "assistant", Content: reply})
	}

	return reply, nil
}

// Stats returns a snapshot of AI call outcomes for this room.
func (s *Subsystem) Stats() (stats.Snapshot, error) {
	return s.stats.Snap()
}

// Evict trims idle conversation history and prunes old call-stat rows.
// Call periodically (e.g. from an hourly ticker).
func (s *Subsystem) Evict() {
	if s.memoryEnabled {
		_ = s.memory.Evict()
	}
	_ = s.stats.Cleanup(statsRetention)
}

// Close releases the per-room database. Safe to call on a nil Subsystem.
func (s *Subsystem) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}
