package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	gogpt "github.com/sashabaranov/go-openai"
)

func TestOpenAIProvider_Chat(t *testing.T) {
	// Mock OpenAI server
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := gogpt.ChatCompletionResponse{
			Choices: []gogpt.ChatCompletionChoice{
				{Message: gogpt.ChatCompletionMessage{Content: "hello from mock"}},
			},
			Usage: gogpt.Usage{TotalTokens: 10},
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	p, err := Get("openai", Config{
		"api_url":   srv.URL,
		"api_token": "test-token",
		"model":     "gpt-4o-mini",
	})
	if err != nil {
		t.Fatalf("Get openai: %v", err)
	}

	reply, usage, err := p.Chat(context.Background(), []Message{
		{Role: "user", Content: "hi"},
	}, nil)
	if err != nil {
		t.Fatalf("Chat error: %v", err)
	}
	if reply != "hello from mock" {
		t.Fatalf("unexpected reply: %s", reply)
	}
	if usage.TotalTokens != 10 {
		t.Fatalf("unexpected usage: %+v", usage)
	}
}

func TestOpenAIProvider_CtxCancel(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(2 * time.Second) // slow response
	}))
	defer srv.Close()

	p, _ := Get("openai", Config{
		"api_url":   srv.URL,
		"api_token": "test",
	})

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	_, _, err := p.Chat(ctx, []Message{{Role: "user", Content: "hi"}}, nil)
	if err == nil {
		t.Fatal("expected error from cancelled context")
	}
}

func TestOpenAIProvider_FallsBackToResponsesAndCachesProtocol(t *testing.T) {
	var chatCalls atomic.Int32
	var responsesCalls atomic.Int32
	var captured openAIResponsesRequest

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if got := r.Header.Get("Authorization"); got != "Bearer test-token" {
			t.Errorf("Authorization = %q", got)
		}
		switch r.URL.Path {
		case "/v1/chat/completions":
			chatCalls.Add(1)
			w.WriteHeader(http.StatusServiceUnavailable)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"error": map[string]string{"message": "No available providers"},
			})
		case "/v1/responses":
			responsesCalls.Add(1)
			if err := json.NewDecoder(r.Body).Decode(&captured); err != nil {
				t.Errorf("decode responses request: %v", err)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": "completed",
				"usage":  map[string]int{"input_tokens": 11, "output_tokens": 4, "total_tokens": 15},
				"output": []map[string]any{{
					"type":    "message",
					"content": []map[string]string{{"type": "output_text", "text": "response fallback worked"}},
				}},
			})
		default:
			t.Errorf("unexpected path: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	p, err := Get("openai", Config{
		"api_url":     srv.URL + "/v1",
		"api_token":   "test-token",
		"model":       "gpt-5-nano",
		"temperature": "0.7",
		"max_tokens":  "512",
	})
	if err != nil {
		t.Fatalf("Get openai: %v", err)
	}
	messages := []Message{
		{Role: "system", Content: "Keep it short."},
		{Role: "user", Content: "first question"},
		{Role: "assistant", Content: "first answer"},
		{Role: "user", Content: "follow-up"},
	}

	for i := 0; i < 2; i++ {
		reply, usage, err := p.Chat(context.Background(), messages, nil)
		if err != nil {
			t.Fatalf("Chat attempt %d: %v", i+1, err)
		}
		if reply != "response fallback worked" || usage.TotalTokens != 15 {
			t.Fatalf("attempt %d: reply=%q usage=%+v", i+1, reply, usage)
		}
	}

	if got := chatCalls.Load(); got != 1 {
		t.Fatalf("chat completions calls = %d, want 1 capability probe", got)
	}
	if got := responsesCalls.Load(); got != 2 {
		t.Fatalf("responses calls = %d, want 2", got)
	}
	if captured.Model != "gpt-5-nano" || captured.Instructions != "Keep it short." || captured.MaxOutputTokens != 512 {
		t.Fatalf("unexpected responses request: %+v", captured)
	}
	if captured.Temperature == nil || *captured.Temperature != 0.7 {
		t.Fatalf("temperature = %v", captured.Temperature)
	}
	if len(captured.Input) != 3 || captured.Input[0].Role != "user" || captured.Input[1].Role != "assistant" || captured.Input[2].Content != "follow-up" {
		t.Fatalf("input history was not preserved: %+v", captured.Input)
	}
}

func TestOpenAIProvider_DoesNotFallbackToResponsesOnAuthFailure(t *testing.T) {
	var responsesCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/responses") {
			responsesCalls.Add(1)
		}
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"error": map[string]string{"message": "invalid token"},
		})
	}))
	defer srv.Close()

	p, err := Get("openai", Config{"api_url": srv.URL + "/v1", "model": "test-model"})
	if err != nil {
		t.Fatalf("Get openai: %v", err)
	}
	_, _, err = p.Chat(context.Background(), []Message{{Role: "user", Content: "hi"}}, nil)
	if err == nil || !strings.Contains(err.Error(), "invalid token") {
		t.Fatalf("expected auth error, got %v", err)
	}
	if got := responsesCalls.Load(); got != 0 {
		t.Fatalf("responses calls = %d, want 0", got)
	}
}

func TestOpenAIProvider_ExplicitProtocolDoesNotFallback(t *testing.T) {
	var responsesCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/responses") {
			responsesCalls.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]any{"output_text": "must not be used"})
			return
		}
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"message": "No available providers"}})
	}))
	defer srv.Close()

	p, err := Get("openai", Config{"api_url": srv.URL + "/v1", "model": "test-model", "api_mode": "openai"})
	if err != nil {
		t.Fatalf("Get openai: %v", err)
	}
	_, _, err = p.Chat(context.Background(), []Message{{Role: "user", Content: "hi"}}, nil)
	if err == nil || !strings.Contains(err.Error(), "No available providers") {
		t.Fatalf("expected explicit chat error, got %v", err)
	}
	if got := responsesCalls.Load(); got != 0 {
		t.Fatalf("responses calls = %d, want 0", got)
	}
}

func TestOpenAIProvider_ExplicitAnthropicMessages(t *testing.T) {
	var captured anthropicRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/messages" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if r.Header.Get("x-api-key") != "test-token" || r.Header.Get("anthropic-version") == "" {
			t.Errorf("missing Anthropic headers: %+v", r.Header)
		}
		if err := json.NewDecoder(r.Body).Decode(&captured); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"content": []map[string]string{{"type": "text", "text": "claude reply"}},
			"usage":   map[string]int{"input_tokens": 8, "output_tokens": 2},
		})
	}))
	defer srv.Close()

	p, err := Get("openai", Config{"api_url": srv.URL + "/v1", "api_token": "test-token", "model": "claude-test", "api_mode": "claude"})
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	reply, usage, err := p.Chat(context.Background(), []Message{{Role: "system", Content: "short"}, {Role: "user", Content: "hello"}}, nil)
	if err != nil || reply != "claude reply" || usage.TotalTokens != 10 {
		t.Fatalf("reply=%q usage=%+v err=%v", reply, usage, err)
	}
	if captured.System != "short" || len(captured.Messages) != 1 || captured.Messages[0].Role != "user" {
		t.Fatalf("unexpected request: %+v", captured)
	}
}

func TestOpenAIProvider_ExplicitGeminiGenerateContent(t *testing.T) {
	var captured geminiRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1beta/models/gemini-test:generateContent" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if r.Header.Get("x-goog-api-key") != "test-token" {
			t.Errorf("x-goog-api-key = %q", r.Header.Get("x-goog-api-key"))
		}
		if err := json.NewDecoder(r.Body).Decode(&captured); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"candidates":    []map[string]any{{"content": map[string]any{"role": "model", "parts": []map[string]string{{"text": "gemini reply"}}}}},
			"usageMetadata": map[string]int{"promptTokenCount": 7, "candidatesTokenCount": 3, "totalTokenCount": 10},
		})
	}))
	defer srv.Close()

	p, err := Get("openai", Config{"api_url": srv.URL + "/v1", "api_token": "test-token", "model": "gemini-test", "api_mode": "gemini"})
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	reply, usage, err := p.Chat(context.Background(), []Message{{Role: "system", Content: "short"}, {Role: "user", Content: "hello"}}, nil)
	if err != nil || reply != "gemini reply" || usage.TotalTokens != 10 {
		t.Fatalf("reply=%q usage=%+v err=%v", reply, usage, err)
	}
	if captured.SystemInstruction == nil || len(captured.Contents) != 1 || captured.Contents[0].Role != "user" {
		t.Fatalf("unexpected request: %+v", captured)
	}
}

func TestRegistry_UnknownProvider(t *testing.T) {
	_, err := Get("nonexistent", nil)
	if err == nil {
		t.Fatal("expected error for unknown provider")
	}
}
