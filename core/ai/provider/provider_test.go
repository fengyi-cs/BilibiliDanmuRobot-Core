package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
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

func TestRegistry_UnknownProvider(t *testing.T) {
	_, err := Get("nonexistent", nil)
	if err == nil {
		t.Fatal("expected error for unknown provider")
	}
}
