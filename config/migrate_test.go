package config

import (
	"os"
	"testing"
)

func TestMigrateFromLegacy_ChatGPT(t *testing.T) {
	cfg := &Config{
		RobotMode: "ChatGPT",
		ChatGPT: struct {
			APIUrl   string `json:",default=https://api.openai.com/v1"`
			APIToken string `json:",optional"`
			Prompt   string `json:",default=你是一个非常幽默的机器人助理，可以使用emoji表情符号，可以使用颜文字"`
			Limit    bool   `json:",default=true"`
			Model    string `json:",default=gpt-4o-mini"`
		}{
			APIUrl:   "https://api.openai.com/v1",
			APIToken: "sk-test123",
			Model:    "gpt-4o-mini",
			Prompt:   "test prompt",
		},
	}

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
	cfg := &Config{
		RobotMode: "ChatGPT",
		ChatGPT: struct {
			APIUrl   string `json:",default=https://api.openai.com/v1"`
			APIToken string `json:",optional"`
			Prompt   string `json:",default=你是一个非常幽默的机器人助理，可以使用emoji表情符号，可以使用颜文字"`
			Limit    bool   `json:",default=true"`
			Model    string `json:",default=gpt-4o-mini"`
		}{APIToken: "sk-test"},
	}

	// Non-existent file path - backup will fail, migration should abort gracefully
	MigrateFromLegacy(cfg, "/nonexistent/path/cfg.yaml")

	// Migration should have been skipped (no panic, AI stays disabled)
	if cfg.AI.Enabled {
		t.Fatal("migration should have been skipped when backup fails")
	}
}
