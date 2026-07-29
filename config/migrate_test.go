package config

import (
	"os"
	"testing"
)

func TestMigrateFromLegacy_ChatGPT(t *testing.T) {
	cfg := &Config{RobotMode: "ChatGPT"}
	cfg.ChatGPT.APIUrl = "https://api.openai.com/v1"
	cfg.ChatGPT.APIToken = "sk-test123"
	cfg.ChatGPT.Model = "gpt-4o-mini"
	cfg.ChatGPT.Prompt = "test prompt"

	// Write a temp config file for backup test
	f, _ := os.CreateTemp("", "cfg*.yaml")
	f.WriteString("RobotMode: ChatGPT\n")
	f.Close()
	defer os.Remove(f.Name())
	defer os.Remove(f.Name() + ".bak")

	MigrateFromLegacy(cfg, f.Name())

	if !cfg.AI.Enabled {
		t.Fatal("expected AI.Enabled=true after migration")
	}
	if cfg.AI.PrimaryProvider != "openai" {
		t.Fatalf("expected PrimaryProvider=openai, got %s", cfg.AI.PrimaryProvider)
	}
	if cfg.AI.PrimaryConfig.APIToken != "sk-test123" {
		t.Fatalf("expected token migrated, got %s", cfg.AI.PrimaryConfig.APIToken)
	}
	if cfg.AI.Prompt != "test prompt" {
		t.Fatalf("expected prompt migrated, got %s", cfg.AI.Prompt)
	}
	// backup should exist
	if _, err := os.Stat(f.Name() + ".bak"); os.IsNotExist(err) {
		t.Fatal("expected .bak file to exist")
	}
}

func TestMigrateFromLegacy_AlreadyMigrated(t *testing.T) {
	cfg := &Config{}
	cfg.AI.Enabled = true
	cfg.AI.PrimaryProvider = "openai"

	MigrateFromLegacy(cfg, "")

	// Should not change anything
	if cfg.AI.PrimaryConfig.APIToken != "" {
		t.Fatal("should not have touched already-migrated config")
	}
}

func TestMigrateFromLegacy_CorruptBackupPath(t *testing.T) {
	cfg := &Config{RobotMode: "ChatGPT"}
	cfg.ChatGPT.APIToken = "sk-test"

	// Non-existent file path - backup will fail, migration should abort gracefully
	MigrateFromLegacy(cfg, "/nonexistent/path/cfg.yaml")

	// Migration should have been skipped (no panic, AI stays disabled)
	if cfg.AI.Enabled {
		t.Fatal("migration should have been skipped when backup fails")
	}
}

func TestMigrateFromLegacy_QingYunKeBecomesPrimary(t *testing.T) {
	cfg := &Config{RobotMode: "qingyunke"}

	MigrateFromLegacy(cfg, "")

	if !cfg.AI.Enabled {
		t.Fatal("expected AI.Enabled=true after migration")
	}
	if cfg.AI.PrimaryProvider != "qingyunke" {
		t.Fatalf("expected qingyunke primary provider, got %q", cfg.AI.PrimaryProvider)
	}
	if cfg.AI.FallbackProvider != "" {
		t.Fatalf("expected no implicit fallback provider, got %q", cfg.AI.FallbackProvider)
	}
}

func TestMigrateFromLegacy_UnknownModeStaysDisabled(t *testing.T) {
	cfg := &Config{RobotMode: "custom-provider"}

	MigrateFromLegacy(cfg, "")

	if cfg.AI.Enabled {
		t.Fatal("unknown legacy mode must not enable AI")
	}
}
