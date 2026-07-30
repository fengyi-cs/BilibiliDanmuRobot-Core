package danmu

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/xbclub/BilibiliDanmuRobot-Core/config"
	"github.com/xbclub/BilibiliDanmuRobot-Core/logic"
	"github.com/xbclub/BilibiliDanmuRobot-Core/svc"
)

const liveCommandSourcePrefix = "live_danmu_command:"

// IsRuntimeCommandController reports whether uid may use live-room controls
// and inspect the current runtime configuration.
func IsRuntimeCommandController(uid string, svcCtx *svc.ServiceContext) bool {
	parsedUID, ok := parsePositiveUID(uid, svcCtx)
	if !ok {
		return false
	}
	if parsedUID == svcCtx.UserID {
		return true
	}
	for _, allowedUID := range svcCtx.Config.CommandAllowedUIDs {
		if parsedUID == allowedUID {
			return true
		}
	}
	return false
}

func parsePositiveUID(uid string, svcCtx *svc.ServiceContext) (int64, bool) {
	if svcCtx == nil || svcCtx.Config == nil {
		return 0, false
	}
	parsedUID, err := strconv.ParseInt(uid, 10, 64)
	return parsedUID, err == nil && parsedUID > 0
}

// DoCMDProcess handles a recognized management or configuration inspection command.
// The return value lets the caller skip normal keyword/AI interactions so a
// management command produces only its dedicated response.
func DoCMDProcess(msg, uid string, svcCtx *svc.ServiceContext) bool {
	if svcCtx == nil || svcCtx.Config == nil {
		return false
	}
	if response, handled := runtimeConfigCheckResponse(msg, uid, svcCtx); handled {
		if response != "" {
			logic.PushToBulletSender(response)
		}
		return true
	}
	if !IsRuntimeCommandController(uid, svcCtx) {
		return false
	}

	before := *svcCtx.Config
	beforeAutoInteract := svcCtx.Autointerract
	successMessage, changed := applyRuntimeControlCommand(msg, svcCtx)
	if !changed {
		return false
	}
	if err := svcCtx.NotifyRuntimeConfigChanged(liveCommandSourcePrefix + msg); err != nil {
		*svcCtx.Config = before
		svcCtx.Autointerract = beforeAutoInteract
		logic.PushToBulletSender("指令执行失败，后台话术档案未更新")
		return true
	}
	logic.PushToBulletSender(successMessage)
	return true
}

// runtimeConfigCheckResponse claims the exact inspection command for every
// sender, preventing it from falling through to fuzzy AI matching. Only the
// anchor and explicitly authorized controllers receive the configuration.
func runtimeConfigCheckResponse(msg, uid string, svcCtx *svc.ServiceContext) (string, bool) {
	if msg != runtimeConfigCheckCommand(*svcCtx.Config) {
		return "", false
	}
	if !IsRuntimeCommandController(uid, svcCtx) {
		return "", true
	}
	return runtimeConfigSummary(*svcCtx.Config), true
}

func applyRuntimeControlCommand(msg string, svcCtx *svc.ServiceContext) (string, bool) {
	switch msg {
	case "关闭欢迎弹幕":
		svcCtx.Config.InteractWord = false
		svcCtx.Config.EntryEffect = false
		svcCtx.Config.WelcomeHighWealthy = false
		svcCtx.Autointerract.InteractWord = false
		svcCtx.Autointerract.EntryEffect = false
		svcCtx.Autointerract.WelcomeHighWealthy = false
		return "已关闭欢迎弹幕", true
	case "开启欢迎弹幕":
		svcCtx.Config.InteractWord = true
		svcCtx.Config.EntryEffect = true
		svcCtx.Config.WelcomeHighWealthy = true
		svcCtx.Autointerract.InteractWord = true
		svcCtx.Autointerract.EntryEffect = true
		svcCtx.Autointerract.WelcomeHighWealthy = true
		return "已开启欢迎弹幕", true
	case "关闭礼物感谢":
		svcCtx.Config.ThanksGift = false
		return "已关闭礼物感谢", true
	case "开启礼物感谢":
		svcCtx.Config.ThanksGift = true
		return "已开启礼物感谢", true
	case "关闭关键词回复":
		svcCtx.Config.KeywordReply = false
		return "已关闭关键词回复", true
	case "开启关键词回复":
		svcCtx.Config.KeywordReply = true
		return "已开启关键词回复", true
	case "关闭定时弹幕":
		svcCtx.Config.CronDanmu = false
		return "已关闭定时弹幕", true
	case "开启定时弹幕":
		svcCtx.Config.CronDanmu = true
		return "已开启定时弹幕", true
	default:
		return "", false
	}
}

func runtimeConfigCheckCommand(cfg config.Config) string {
	return "查看" + runtimeRobotName(cfg) + "配置"
}

func runtimeConfigSummary(cfg config.Config) string {
	welcomeEnabled := cfg.InteractWord || cfg.EntryEffect || cfg.WelcomeHighWealthy
	return fmt.Sprintf("%s配置：欢迎%s 礼物感谢%s 关键词回复%s 定时弹幕%s",
		runtimeRobotName(cfg), onOff(welcomeEnabled), onOff(cfg.ThanksGift),
		onOff(cfg.KeywordReply), onOff(cfg.CronDanmu))
}

func runtimeRobotName(cfg config.Config) string {
	if name := strings.TrimSpace(cfg.RobotName); name != "" {
		return name
	}
	return "机器人"
}

func onOff(enabled bool) string {
	if enabled {
		return "开"
	}
	return "关"
}
