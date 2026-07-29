package config

import (
	"io"
	"os"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
)

// MigrateFromLegacy checks if the Config has old RobotMode/ChatGPT fields set
// and populates the AI struct from them. It backs up the config file first.
// On failure it logs and returns without modifying AI (worker starts with AI disabled).
func MigrateFromLegacy(cfg *Config, configFilePath string) {
	// Only migrate if AI is not already configured (Enabled check) and old fields exist
	if cfg.AI.Enabled {
		return // already migrated
	}
	legacyMode := strings.TrimSpace(cfg.RobotMode)
	if !strings.EqualFold(legacyMode, "ChatGPT") && !strings.EqualFold(legacyMode, "QingYunKe") {
		return // nothing to migrate
	}

	// Backup the config file
	if configFilePath != "" {
		if err := backupFile(configFilePath); err != nil {
			logx.Errorf("config migration: failed to backup %s: %v", configFilePath, err)
			return
		}
	}

	// Perform migration. Legacy QingYunKe is a primary provider, not an
	// implicit fallback attached to an otherwise unconfigured OpenAI client.
	cfg.AI.Enabled = true
	if strings.EqualFold(legacyMode, "QingYunKe") {
		cfg.AI.PrimaryProvider = "qingyunke"
		cfg.AI.PrimaryConfig.APIUrl = "http://api.qingyunke.com"
		cfg.AI.FallbackProvider = ""
		logx.Infof("config migration: migrated RobotMode=%s to AI provider qingyunke", cfg.RobotMode)
		return
	}

	cfg.AI.PrimaryProvider = "openai"
	cfg.AI.PrimaryConfig.APIUrl = cfg.ChatGPT.APIUrl
	if cfg.AI.PrimaryConfig.APIUrl == "" {
		cfg.AI.PrimaryConfig.APIUrl = "https://api.openai.com/v1"
	}
	cfg.AI.PrimaryConfig.APIToken = cfg.ChatGPT.APIToken
	cfg.AI.PrimaryConfig.Model = cfg.ChatGPT.Model
	if cfg.AI.PrimaryConfig.Model == "" {
		cfg.AI.PrimaryConfig.Model = "gpt-4o-mini"
	}
	if cfg.ChatGPT.Prompt != "" {
		cfg.AI.Prompt = cfg.ChatGPT.Prompt
	}

	logx.Infof("config migration: migrated RobotMode=%s ChatGPT config to AI subtree", cfg.RobotMode)
}

func backupFile(path string) error {
	src, err := os.Open(path)
	if err != nil {
		return err
	}
	defer src.Close()

	dst, err := os.Create(path + ".bak")
	if err != nil {
		return err
	}
	defer dst.Close()

	_, err = io.Copy(dst, src)
	return err
}
