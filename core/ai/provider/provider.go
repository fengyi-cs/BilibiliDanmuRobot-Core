package provider

import "context"

// Message represents a single chat message.
type Message struct {
	Role    string // "system", "user", "assistant"
	Content string
}

// TokenUsage tracks token consumption for a single call.
type TokenUsage struct {
	PromptTokens     int
	CompletionTokens int
	TotalTokens      int
}

// Config holds provider-specific configuration as a generic map.
// Each provider validates the keys it needs.
type Config map[string]string

// Provider is the interface every AI backend must implement.
type Provider interface {
	// Name returns the canonical provider name (e.g. "openai", "qingyunke").
	Name() string
	// Chat sends a conversation and returns the reply text, token usage, and any error.
	// The ctx controls timeout — providers must honour it.
	Chat(ctx context.Context, messages []Message, cfg Config) (reply string, usage TokenUsage, err error)
}

// Factory creates a Provider from a Config.
type Factory func(cfg Config) (Provider, error)
