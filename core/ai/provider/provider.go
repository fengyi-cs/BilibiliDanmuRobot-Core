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

// ProtocolReporter is implemented by providers that can report the concrete
// wire protocol used by their most recent successful request. It is useful to
// make an automatically detected gateway protocol visible to diagnostics and
// connection-test UIs without widening the core Provider contract.
type ProtocolReporter interface {
	Protocol() string
}

// ProtocolAttemptReporter exposes the concrete protocol used by the most
// recent request attempt, including a failed attempt. Diagnostics use it to
// name the exact endpoint that failed in automatic mode.
type ProtocolAttemptReporter interface {
	AttemptedProtocol() string
}

// Factory creates a Provider from a Config.
type Factory func(cfg Config) (Provider, error)
