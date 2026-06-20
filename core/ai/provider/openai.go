package provider

import (
	"context"
	"fmt"
	"strconv"

	gogpt "github.com/sashabaranov/go-openai"
)

func init() {
	Register("openai", func(cfg Config) (Provider, error) {
		return &openAIProvider{cfg: cfg}, nil
	})
}

type openAIProvider struct {
	cfg Config
}

func (p *openAIProvider) Name() string { return "openai" }

func (p *openAIProvider) Chat(ctx context.Context, messages []Message, cfg Config) (string, TokenUsage, error) {
	// cfg overrides p.cfg if provided
	effective := make(Config)
	for k, v := range p.cfg {
		effective[k] = v
	}
	for k, v := range cfg {
		effective[k] = v
	}

	apiToken := effective["api_token"]
	apiURL := effective["api_url"]
	if apiURL == "" {
		apiURL = "https://api.openai.com/v1"
	}
	model := effective["model"]
	if model == "" {
		model = "gpt-4o-mini"
	}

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
