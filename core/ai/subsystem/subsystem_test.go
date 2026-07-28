package subsystem

import (
	"context"
	"testing"

	"github.com/xbclub/BilibiliDanmuRobot-Core/config"
	"github.com/xbclub/BilibiliDanmuRobot-Core/core/ai/provider"
)

type configCaptureProvider struct{}

func (configCaptureProvider) Name() string { return "config-capture" }

func (configCaptureProvider) Chat(context.Context, []provider.Message, provider.Config) (string, provider.TokenUsage, error) {
	return "ok", provider.TokenUsage{}, nil
}

func TestNewPassesFallbackCredentialsAndModel(t *testing.T) {
	var fallbackConfig provider.Config
	provider.Register("test-primary-config-capture", func(provider.Config) (provider.Provider, error) {
		return configCaptureProvider{}, nil
	})
	provider.Register("test-fallback-config-capture", func(cfg provider.Config) (provider.Provider, error) {
		fallbackConfig = cfg
		return configCaptureProvider{}, nil
	})

	var cfg config.Config
	cfg.DBPath = t.TempDir()
	cfg.AI.Enabled = true
	cfg.AI.PrimaryProvider = "test-primary-config-capture"
	cfg.AI.FallbackProvider = "test-fallback-config-capture"
	cfg.AI.FallbackConfig.APIUrl = "https://fallback.example/v1"
	cfg.AI.FallbackConfig.APIToken = "fallback-secret"
	cfg.AI.FallbackConfig.Model = "fallback-model"

	subsystem, err := New(Config{RoomID: 123, AIConfig: cfg})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	t.Cleanup(func() { _ = subsystem.Close() })

	want := provider.Config{
		"api_url":   "https://fallback.example/v1",
		"api_token": "fallback-secret",
		"model":     "fallback-model",
	}
	for key, value := range want {
		if got := fallbackConfig[key]; got != value {
			t.Errorf("fallback config %q = %q, want %q", key, got, value)
		}
	}
}
