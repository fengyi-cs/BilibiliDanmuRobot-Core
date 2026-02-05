package handler

import (
	"github.com/xbclub/BilibiliDanmuRobot-Core/logic/danmu"
)

// 弹幕处理
func (w *wsHandler) receiveDanmu() {
	w.client.RegisterCustomEventHandler("DANMU_MSG", func(s string) {
		danmu.PushToBDanmuLogic(s)
	})
}
