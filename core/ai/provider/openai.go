package provider

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"

	gogpt "github.com/sashabaranov/go-openai"
)

func init() {
	Register("openai", func(cfg Config) (Provider, error) {
		return &openAIProvider{cfg: cfg}, nil
	})
}

type openAIProvider struct {
	cfg Config
	mu  sync.RWMutex
	// protocol caches the first successful gateway API surface. Some routing
	// gateways expose multiple protocol pools without converting between them.
	protocol     string
	lastProtocol string
}

func (p *openAIProvider) Name() string { return "openai" }

func (p *openAIProvider) Protocol() string { return p.cachedProtocol() }

func (p *openAIProvider) AttemptedProtocol() string {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.lastProtocol
}

func (p *openAIProvider) Chat(ctx context.Context, messages []Message, cfg Config) (string, TokenUsage, error) {
	// cfg overrides p.cfg if provided
	effective := make(Config)
	for k, v := range p.cfg {
		effective[k] = v
	}
	for k, v := range cfg {
		effective[k] = v
	}

	requestedProtocol, err := normalizeAPIProtocol(effective["api_mode"])
	if err != nil {
		return "", TokenUsage{}, err
	}
	if requestedProtocol != "auto" {
		reply, usage, err := p.chatUsingProtocol(ctx, requestedProtocol, messages, effective)
		if err == nil {
			p.cacheProtocol(requestedProtocol)
		}
		return reply, usage, err
	}

	protocols := []string{"chat_completions", "responses", "anthropic_messages", "gemini_generate_content"}
	if cached := p.cachedProtocol(); cached != "" {
		protocols = append([]string{cached}, withoutProtocol(protocols, cached)...)
	}
	errorsByProtocol := make([]string, 0, len(protocols))
	for _, protocol := range protocols {
		reply, usage, protocolErr := p.chatUsingProtocol(ctx, protocol, messages, effective)
		if protocolErr == nil {
			p.cacheProtocol(protocol)
			return reply, usage, nil
		}
		errorsByProtocol = append(errorsByProtocol, protocolErr.Error())
		if !shouldTryNextProtocol(protocolErr) {
			return "", usage, protocolErr
		}
	}
	return "", TokenUsage{}, fmt.Errorf("automatic API protocol detection failed: %s", strings.Join(errorsByProtocol, "; "))
}

func normalizeAPIProtocol(value string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "auto":
		return "auto", nil
	case "openai", "openai-compatible", "openai_compatible", "chat", "chat_completions":
		return "chat_completions", nil
	case "codex", "response", "responses":
		return "responses", nil
	case "claude", "anthropic", "anthropic_messages":
		return "anthropic_messages", nil
	case "google", "gemini", "gemini_generate_content":
		return "gemini_generate_content", nil
	default:
		return "", fmt.Errorf("unsupported API protocol %q", value)
	}
}

func withoutProtocol(protocols []string, excluded string) []string {
	out := make([]string, 0, len(protocols)-1)
	for _, protocol := range protocols {
		if protocol != excluded {
			out = append(out, protocol)
		}
	}
	return out
}

func (p *openAIProvider) chatUsingProtocol(ctx context.Context, protocol string, messages []Message, effective Config) (string, TokenUsage, error) {
	p.mu.Lock()
	p.lastProtocol = protocol
	p.mu.Unlock()
	switch protocol {
	case "chat_completions":
		return p.chatCompletions(ctx, messages, effective)
	case "responses":
		return p.chatResponses(ctx, messages, effective)
	case "anthropic_messages":
		return p.chatAnthropic(ctx, messages, effective)
	case "gemini_generate_content":
		return p.chatGemini(ctx, messages, effective)
	default:
		return "", TokenUsage{}, fmt.Errorf("unsupported API protocol %q", protocol)
	}
}

func (p *openAIProvider) chatCompletions(ctx context.Context, messages []Message, effective Config) (string, TokenUsage, error) {
	apiToken, apiURL, model := openAIConnection(effective)

	ocfg := gogpt.DefaultConfig(apiToken)
	ocfg.BaseURL = apiURL
	client := gogpt.NewClientWithConfig(ocfg)

	var gptMsgs []gogpt.ChatCompletionMessage
	for _, m := range messages {
		role := m.Role
		// map "assistant" system role properly
		gptMsgs = append(gptMsgs, gogpt.ChatCompletionMessage{
			Role:    role,
			Content: m.Content,
		})
	}

	req := gogpt.ChatCompletionRequest{
		Model:    model,
		Messages: gptMsgs,
	}

	// Optional temperature
	if t, ok := effective["temperature"]; ok && t != "" {
		if f, err := strconv.ParseFloat(t, 64); err == nil {
			req.Temperature = float32(f)
		}
	}
	// Optional max_tokens
	if mt, ok := effective["max_tokens"]; ok && mt != "" {
		if n, err := strconv.Atoi(mt); err == nil && n > 0 {
			req.MaxTokens = n
		}
	}

	resp, err := client.CreateChatCompletion(ctx, req)
	if err != nil {
		return "", TokenUsage{}, fmt.Errorf("openai chat: %w", err)
	}

	usage := TokenUsage{
		PromptTokens:     resp.Usage.PromptTokens,
		CompletionTokens: resp.Usage.CompletionTokens,
		TotalTokens:      resp.Usage.TotalTokens,
	}

	if len(resp.Choices) == 0 {
		return "", usage, fmt.Errorf("openai chat: no choices returned")
	}
	return resp.Choices[0].Message.Content, usage, nil
}

func (p *openAIProvider) cachedProtocol() string {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.protocol
}

func (p *openAIProvider) cacheProtocol(protocol string) {
	p.mu.Lock()
	p.protocol = protocol
	p.mu.Unlock()
}

func openAIConnection(cfg Config) (apiToken, apiURL, model string) {
	apiToken = cfg["api_token"]
	apiURL = cfg["api_url"]
	if apiURL == "" {
		apiURL = "https://api.openai.com/v1"
	}
	model = cfg["model"]
	if model == "" {
		model = "gpt-4o-mini"
	}
	return apiToken, apiURL, model
}

func shouldTryNextProtocol(err error) bool {
	var apiErr *gogpt.APIError
	if errors.As(err, &apiErr) {
		status := apiErr.HTTPStatusCode
		return status == 400 || status == 404 || status == 405 || status == 410 || status == 422 || status >= 500
	}
	var requestErr *gogpt.RequestError
	if errors.As(err, &requestErr) {
		status := requestErr.HTTPStatusCode
		return status == 400 || status == 404 || status == 405 || status == 410 || status == 422 || status >= 500
	}
	var protocolErr *protocolHTTPError
	if errors.As(err, &protocolErr) {
		status := protocolErr.StatusCode
		return status == 400 || status == 404 || status == 405 || status == 410 || status == 422 || status >= 500
	}
	return false
}
