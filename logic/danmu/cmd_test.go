package danmu

import (
	"context"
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
	ctx.SetRuntimeConfigChanged(func(got config.Config, source string) {
		called++
		if got.ThanksGift {
			t.Fatal("runtime snapshot did not include the command mutation")
		}
		if source != "anchor_danmu_command" {
			t.Fatalf("source = %q", source)
		}
	})

	DoCMDProcess("关闭礼物感谢", "42", ctx)
	if called != 1 {
		t.Fatalf("observer called %d times, want 1", called)
	}
}
