package logic

import (
	"context"
	"time"

	"github.com/xbclub/BilibiliDanmuRobot-Core/core/ai/reply"
	"github.com/xbclub/BilibiliDanmuRobot-Core/core/ai/subsystem"
	"github.com/xbclub/BilibiliDanmuRobot-Core/entity"
	"github.com/xbclub/BilibiliDanmuRobot-Core/http"
	"github.com/xbclub/BilibiliDanmuRobot-Core/svc"
	"github.com/zeromicro/go-zero/core/logx"
)

var robot *BulletRobot

type BulletRobot struct {
	bulletRobotChan chan entity.Bullet
	ai              *subsystem.Subsystem // may be nil if AI v2 is disabled (legacy mode)
}

// PushToBulletRobot enqueues a robot reply request. uid is the sender's user id
// used for per-user rate limiting (pass 0 for non-user-triggered pushes).
func PushToBulletRobot(content string, uid int64, reply ...*entity.DanmuMsgTextReplyInfo) {
	logx.Infof("PushToBulletRobot成功：%s", content)
	buttle := entity.Bullet{
		Msg:   content,
		UID:   uid,
		Reply: reply,
	}
	robot.bulletRobotChan <- buttle
}

func StartBulletRobot(ctx context.Context, svcCtx *svc.ServiceContext) {
	ai, err := subsystem.New(subsystem.Config{
		RoomID:    int64(svcCtx.Config.RoomId),
		AIConfig:  *svcCtx.Config,
		RobotName: svcCtx.Config.RobotName,
	})
	if err != nil {
		logx.Errorf("初始化AI子系统失败，回退到传统模式：%v", err)
		ai = nil
	}

	robot = &BulletRobot{
		bulletRobotChan: make(chan entity.Bullet, 1000),
		ai:              ai,
	}

	// Start the memory eviction ticker only when the AI subsystem is active.
	if robot.ai != nil {
		defer robot.ai.Close()
		go func() {
			ticker := time.NewTicker(time.Hour)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					robot.ai.Evict()
				}
			}
		}()
	}

	var content entity.Bullet

	for {
		select {
		case <-ctx.Done():
			goto END
		case content = <-robot.bulletRobotChan:
			handleRobotBullet(ctx, content, svcCtx)
		}
	}
END:
}

func handleRobotBullet(ctx context.Context, content entity.Bullet, svcCtx *svc.ServiceContext) {
	// AI v2 path: use the wired subsystem when enabled.
	if robot.ai != nil {
		reply, _ := robot.ai.Chat(ctx, content.UID, content.Msg)
		if reply == "" {
			// Rate-limited (or empty reply); drop silently.
			return
		}
		for _, v := range splitRobotReply(reply, svcCtx) {
			PushToBulletSender(v, content.Reply...)
		}
		logx.Infof("机器人回复：%s", reply)
		return
	}

	// Legacy path: AI disabled — preserve the original ChatGPT/QingYunKe branching.
	var err error
	var reply string
	if svcCtx.Config.RobotMode == "ChatGPT" {
		if reply, err = http.RequestChatgptRobot(content.Msg, svcCtx); err != nil {
			logx.Errorf("请求机器人失败：%v", err)
			PushToBulletSender("猴屁股要被玩坏啦(｡•́︿•̀｡) ♥", content.Reply...)
			return
		}
	} else {
		if reply, err = http.RequestQingyunkeRobot(content.Msg); err != nil {
			logx.Errorf("请求机器人失败：%v", err)
			PushToBulletSender("猴屁股要被玩坏啦(｡•́︿•̀｡) ♥", content.Reply...)
			return
		}
		bulltes := splitRobotReply(reply, svcCtx)
		for _, v := range bulltes {
			PushToBulletSender(v, content.Reply...)
		}
		return
	}
	PushToBulletSender(reply, content.Reply...)
	logx.Infof("机器人回复：%s", reply)

}

// 将机器人回复语句中的 {br} 进行分割并清洗（菲菲替换、{face:} 清除）。
// 实际的 b 站弹幕长度切分由 send_bullet.go 按 DanmuLen 处理，这里不再截断。
func splitRobotReply(content string, svcCtx *svc.ServiceContext) []string {
	return reply.Split(content, svcCtx.Config.RobotName)
}
