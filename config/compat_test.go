package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/zeromicro/go-zero/core/conf"
)

func TestLoadAllowsDisabledAIWithEmptyProviders(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.yaml")
	data := []byte(`RoomId: 517861
RobotMode: ""
AI:
  Enabled: false
  PrimaryProvider: ""
  FallbackProvider: ""
DBPath: ./db
`)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}

	var cfg Config
	if err := conf.Load(path, &cfg); err != nil {
		t.Fatalf("disabled AI compatibility config must load: %v", err)
	}
	if cfg.AI.Enabled {
		t.Fatal("AI should remain disabled")
	}
}

func TestLoadAllowsFutureProviderNames(t *testing.T) {
	path := filepath.Join(t.TempDir(), "future.yaml")
	data := []byte(`RoomId: 517861
AI:
  Enabled: true
  PrimaryProvider: openai-compatible-gateway
DBPath: ./db
`)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}

	var cfg Config
	if err := conf.Load(path, &cfg); err != nil {
		t.Fatalf("provider registry names must not be rejected by config loading: %v", err)
	}
	if cfg.AI.PrimaryProvider != "openai-compatible-gateway" {
		t.Fatalf("provider name changed during load: %q", cfg.AI.PrimaryProvider)
	}
}
