package danmu

import (
	"github.com/xbclub/BilibiliDanmuRobot-Core/logic"
	"github.com/xbclub/BilibiliDanmuRobot-Core/svc"
	"strconv"
)

func DoCMDProcess(msg, uid string, svcCtx *svc.ServiceContext) {
	if uid == strconv.FormatInt(svcCtx.UserID, 10) {
		changed := false
		switch msg {
		case "关闭欢迎弹幕":
			svcCtx.Config.InteractWord = false
			svcCtx.Config.EntryEffect = false
			svcCtx.Config.WelcomeHighWealthy = false
			svcCtx.Autointerract.InteractWord = false
			svcCtx.Autointerract.EntryEffect = false
			svcCtx.Autointerract.WelcomeHighWealthy = false
			logic.PushToBulletSender("已临时关闭欢迎弹幕")
			changed = true
		case "开启欢迎弹幕":
			svcCtx.Config.InteractWord = true
			svcCtx.Config.EntryEffect = true
			svcCtx.Config.WelcomeHighWealthy = true
			svcCtx.Autointerract.InteractWord = true
			svcCtx.Autointerract.EntryEffect = true
			svcCtx.Autointerract.WelcomeHighWealthy = true
			logic.PushToBulletSender("已临时开启欢迎弹幕")
			changed = true
		case "关闭礼物感谢":
			svcCtx.Config.ThanksGift = false
			logic.PushToBulletSender("已临时关闭礼物感谢")
			changed = true
		case "开启礼物感谢":
			svcCtx.Config.ThanksGift = true
			logic.PushToBulletSender("已临时开启礼物感谢")
			changed = true
		case "关闭关键词回复":
			svcCtx.Config.KeywordReply = false
			logic.PushToBulletSender("已临时关闭关键词回复")
			changed = true
		case "开启关键词回复":
			svcCtx.Config.KeywordReply = true
			logic.PushToBulletSender("已临时开启关键词回复")
			changed = true
		}
		if changed {
			svcCtx.NotifyRuntimeConfigChanged("anchor_danmu_command")
		}
	}
}
