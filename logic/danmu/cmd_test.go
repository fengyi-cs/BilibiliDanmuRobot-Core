package danmu

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/xbclub/BilibiliDanmuRobot-Core/config"
	"github.com/xbclub/BilibiliDanmuRobot-Core/logic"
	"github.com/xbclub/BilibiliDanmuRobot-Core/svc"
)

func TestAnchorCommandPublishesRuntimeConfigChange(t *testing.T) {
	ctx := svc.NewTestServiceContext(config.Config{ThanksGift: true, DanmuLen: 40})
	ctx.UserID = 42
	senderCtx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go logic.StartSendBullet(senderCtx, ctx)
	time.Sleep(10 * time.Millisecond)
	called := 0
	ctx.SetRuntimeConfigChanged(func(got config.Config, source string) error {
		called++
		if got.ThanksGift {
			t.Fatal("runtime snapshot did not include the command mutation")
		}
		if source != "live_danmu_command:关闭礼物感谢" {
			t.Fatalf("source = %q", source)
		}
		return nil
	})

	DoCMDProcess("关闭礼物感谢", "42", ctx)
	if called != 1 {
		t.Fatalf("observer called %d times, want 1", called)
	}
}

func TestConfiguredControllerCanRunCommand(t *testing.T) {
	ctx := svc.NewTestServiceContext(config.Config{
		ThanksGift:         true,
		CommandAllowedUIDs: []int64{84},
	})
	ctx.UserID = 42
	called := 0
	ctx.SetRuntimeConfigChanged(func(got config.Config, source string) error {
		called++
		if got.ThanksGift {
			t.Fatal("authorized command did not mutate runtime config")
		}
		return nil
	})

	DoCMDProcess("关闭礼物感谢", "84", ctx)
	if called != 1 {
		t.Fatalf("observer called %d times, want 1", called)
	}
}

func TestUnauthorizedUserCannotRunCommand(t *testing.T) {
	ctx := svc.NewTestServiceContext(config.Config{
		ThanksGift:         true,
		CommandAllowedUIDs: []int64{84},
	})
	ctx.UserID = 42
	called := 0
	ctx.SetRuntimeConfigChanged(func(config.Config, string) error { called++; return nil })

	DoCMDProcess("关闭礼物感谢", "85", ctx)
	if !ctx.Config.ThanksGift {
		t.Fatal("unauthorized command mutated runtime config")
	}
	if called != 0 {
		t.Fatalf("observer called %d times, want 0", called)
	}
}

func TestRuntimeControlCommandsUpdateAllSupportedSwitches(t *testing.T) {
	tests := []struct {
		command string
		assert  func(*testing.T, config.Config)
	}{
		{"关闭欢迎弹幕", func(t *testing.T, got config.Config) {
			if got.InteractWord || got.EntryEffect || got.WelcomeHighWealthy {
				t.Fatalf("welcome switches still enabled: %+v", got)
			}
		}},
		{"开启欢迎弹幕", func(t *testing.T, got config.Config) {
			if !got.InteractWord || !got.EntryEffect || !got.WelcomeHighWealthy {
				t.Fatalf("welcome switches not enabled: %+v", got)
			}
		}},
		{"关闭礼物感谢", func(t *testing.T, got config.Config) {
			if got.ThanksGift {
				t.Fatal("gift thanks still enabled")
			}
		}},
		{"开启礼物感谢", func(t *testing.T, got config.Config) {
			if !got.ThanksGift {
				t.Fatal("gift thanks not enabled")
			}
		}},
		{"关闭关键词回复", func(t *testing.T, got config.Config) {
			if got.KeywordReply {
				t.Fatal("keyword reply still enabled")
			}
		}},
		{"开启关键词回复", func(t *testing.T, got config.Config) {
			if !got.KeywordReply {
				t.Fatal("keyword reply not enabled")
			}
		}},
		{"关闭定时弹幕", func(t *testing.T, got config.Config) {
			if got.CronDanmu {
				t.Fatal("scheduled danmu still enabled")
			}
		}},
		{"开启定时弹幕", func(t *testing.T, got config.Config) {
			if !got.CronDanmu {
				t.Fatal("scheduled danmu not enabled")
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.command, func(t *testing.T) {
			ctx := svc.NewTestServiceContext(config.Config{DanmuLen: 40})
			ctx.UserID = 42
			ctx.SetRuntimeConfigChanged(func(config.Config, string) error { return nil })
			DoCMDProcess(tt.command, "42", ctx)
			tt.assert(t, *ctx.Config)
		})
	}
}

func TestPersistenceFailureRollsBackRuntimeCommand(t *testing.T) {
	ctx := svc.NewTestServiceContext(config.Config{ThanksGift: true, DanmuLen: 40})
	ctx.UserID = 42
	ctx.SetRuntimeConfigChanged(func(config.Config, string) error { return errors.New("persist failed") })

	DoCMDProcess("关闭礼物感谢", "42", ctx)
	if !ctx.Config.ThanksGift {
		t.Fatal("failed persistence did not roll back runtime config")
	}
}

func TestAnchorRuntimeConfigCheckUsesRobotNameAndCurrentSwitches(t *testing.T) {
	cfg := config.Config{
		RobotName:    "猴屁股",
		InteractWord: true,
		ThanksGift:   false,
		KeywordReply: true,
		CronDanmu:    false,
	}
	if got := runtimeConfigCheckCommand(cfg); got != "查看猴屁股配置" {
		t.Fatalf("check command = %q", got)
	}
	if got := runtimeConfigSummary(cfg); got != "猴屁股配置：欢迎开 礼物感谢关 关键词回复开 定时弹幕关" {
		t.Fatalf("summary = %q", got)
	}
}

func TestUnauthorizedConfigCheckCommandSkipsAIInteraction(t *testing.T) {
	ctx := svc.NewTestServiceContext(config.Config{
		RobotName:          "猴屁股",
		TalkRobotCmd:       "猴屁股",
		FuzzyMatchCmd:      true,
		CommandAllowedUIDs: []int64{84},
	})
	ctx.UserID = 42
	called := 0
	ctx.SetRuntimeConfigChanged(func(config.Config, string) error {
		called++
		return nil
	})

	if !DoCMDProcess("查看猴屁股配置", "85", ctx) {
		t.Fatal("config check command was not reserved from normal AI interaction")
	}
	if called != 0 {
		t.Fatalf("config inspection unexpectedly changed runtime config %d times", called)
	}
}

func TestRuntimeConfigCheckResponseAllowsConfiguredController(t *testing.T) {
	ctx := svc.NewTestServiceContext(config.Config{
		RobotName:          "猴屁股",
		InteractWord:       true,
		ThanksGift:         true,
		KeywordReply:       true,
		CronDanmu:          true,
		CommandAllowedUIDs: []int64{84},
	})
	ctx.UserID = 42

	response, handled := runtimeConfigCheckResponse("查看猴屁股配置", "84", ctx)
	if !handled {
		t.Fatal("configured controller's config check command was not handled")
	}
	if want := "猴屁股配置：欢迎开 礼物感谢开 关键词回复开 定时弹幕开"; response != want {
		t.Fatalf("response = %q, want %q", response, want)
	}

	response, handled = runtimeConfigCheckResponse("查看猴屁股配置", "85", ctx)
	if !handled || response != "" {
		t.Fatalf("unauthorized response = %q, handled = %v; want empty reserved command", response, handled)
	}
}

func TestRuntimeCommandControllerIncludesAnchorAndConfiguredUIDs(t *testing.T) {
	ctx := svc.NewTestServiceContext(config.Config{CommandAllowedUIDs: []int64{84}})
	ctx.UserID = 42
	for _, uid := range []string{"42", "84"} {
		if !IsRuntimeCommandController(uid, ctx) {
			t.Fatalf("uid %s should be authorized", uid)
		}
	}
	for _, uid := range []string{"", "invalid", "0", "85"} {
		if IsRuntimeCommandController(uid, ctx) {
			t.Fatalf("uid %q should not be authorized", uid)
		}
	}
}
