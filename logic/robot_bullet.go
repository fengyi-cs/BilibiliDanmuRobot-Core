package logic

import (
	"context"
	"regexp"
	"strings"
	"time"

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

// 将机器人回复语句中的 {br} 进行分割
// b站弹幕一次只能发20个字符，需要切分
func splitRobotReply(content string, svcCtx *svc.ServiceContext) []string {

	// 将机器人回复中的菲菲替换为橘子
	content = strings.ReplaceAll(content, "菲菲", svcCtx.Config.RobotName)
	re, _ := regexp.Compile(`\{face\:.*\}`)
	content = re.ReplaceAllString(content, "")

	//var res []string
	reply := strings.Split(content, "{br}")

	//for _, r := range reply {
	//	// 长度大于20再分割
	//	zh := []rune(r)
	//	if len(zh) > 20 {
	//		i := 0
	//		for i < len(zh) {
	//			if i+20 > len(zh) {
	//				res = append(res, string(zh[i:]))
	//			} else {
	//				res = append(res, string(zh[i:i+20]))
	//			}
	//			i += 20
	//		}
	//	} else {
	//		res = append(res, string(zh))
	//	}
	//}
	return reply
}
