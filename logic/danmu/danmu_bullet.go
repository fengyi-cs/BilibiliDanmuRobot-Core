package danmu

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/xbclub/BilibiliDanmuRobot-Core/entity"
	"github.com/xbclub/BilibiliDanmuRobot-Core/svc"
	"github.com/zeromicro/go-zero/core/logx"
	"regexp"
	"strings"
	"sync/atomic"
)

const (
	danmuQueueSize   = 1000
	danmuWorkerCount = 8
	danmuOverloadCut = 900
)

var danmuHandler *DanmuLogic

var droppedDanmu uint64

type DanmuLogic struct {
	danmuChan chan string
}

func PushToBDanmuLogic(bullet string) {
	if danmuHandler == nil {
		return
	}
	select {
	case danmuHandler.danmuChan <- bullet:
		return
	default:
		n := atomic.AddUint64(&droppedDanmu, 1)
		// avoid log spam: report occasionally
		if n%100 == 1 {
			logx.Errorf("danmu queue full; dropped=%d", n)
		}
		return
	}
}

func StartDanmuLogic(ctx context.Context, svcCtx *svc.ServiceContext) {
	if svcCtx == nil || svcCtx.Config == nil {
		logx.Error("StartDanmuLogic: svcCtx/config is nil")
		return
	}

	re := regexp.MustCompile("\\[(.*?)\\]")

	danmuHandler = &DanmuLogic{
		danmuChan: make(chan string, danmuQueueSize),
	}

	for i := 0; i < danmuWorkerCount; i++ {
		go danmuWorker(ctx, svcCtx, re)
	}

	<-ctx.Done()
}

func danmuWorker(ctx context.Context, svcCtx *svc.ServiceContext, re *regexp.Regexp) {
	for {
		select {
		case <-ctx.Done():
			return
		case msg := <-danmuHandler.danmuChan:
			func() {
				defer func() {
					if r := recover(); r != nil {
						logx.Errorf("danmu parse panic: %v", r)
					}
				}()

				handleDanmuMessage(msg, svcCtx, re)
			}()
		}
	}
}

func handleDanmuMessage(msg string, svcCtx *svc.ServiceContext, re *regexp.Regexp) {
	danmu := &entity.DanmuMsgText{}
	if err := json.Unmarshal([]byte(msg), danmu); err != nil {
		logx.Error(err)
		return
	}
	if danmu.Info == nil || len(danmu.Info) < 3 {
		return
	}

	danmumsg, ok := danmu.Info[1].(string)
	if !ok {
		return
	}
	from, ok := danmu.Info[2].([]interface{})
	if !ok || len(from) < 2 {
		return
	}
	uid := ""
	switch v := from[0].(type) {
	case float64:
		uid = fmt.Sprintf("%.0f", v)
	case string:
		uid = v
	case json.Number:
		uid = v.String()
	default:
		uid = fmt.Sprintf("%v", v)
	}
	username, _ := from[1].(string)
	danmumsg = re.ReplaceAllString(danmumsg, "")

	// 解析Info[0]（可选）
	tagExtra := &entity.DanmuMsgTextInfo0Extra{}
	if extras, ok := danmu.Info[0].([]interface{}); ok && len(extras) > 15 {
		if extra, ok := extras[15].(map[string]interface{}); ok {
			if raw, ok := extra["extra"].(string); ok {
				jsonExtra := strings.ReplaceAll(raw, `\"`, `"`)
				if e := json.Unmarshal([]byte(jsonExtra), tagExtra); e != nil {
					logx.Alert(e.Error())
				}
			}
		}
	}

	reply := &entity.DanmuMsgTextReplyInfo{ReplyUid: uid, ReplyMsgId: tagExtra.IdStr}

	cardLv := "0"
	card := "无信仰"
	if len(danmu.Info) > 3 {
		if cardInfo, ok := danmu.Info[3].([]interface{}); ok && len(cardInfo) > 1 {
			if lv, ok := cardInfo[0].(float64); ok {
				cardLv = fmt.Sprintf("%.0f", lv)
			}
			if name, ok := cardInfo[1].(string); ok {
				card = name
			}
		}
	}

	overloaded := len(danmuHandler.danmuChan) > danmuOverloadCut
	commandHandled := false
	if len(danmumsg) > 0 {
		commandHandled = DoCMDProcess(danmumsg, uid, svcCtx)
	}
	if len(danmumsg) > 0 && uid != svcCtx.RobotID && !commandHandled {
		if !overloaded {
			DoDanmuProcess(danmumsg, svcCtx, reply)
			if svcCtx.Config.DanmuCntEnable {
				BadgeActiveCheckProcess(danmumsg, uid, username, svcCtx, reply)
			}
		}
		if svcCtx.Config.KeywordReply {
			KeywordReply(danmumsg, svcCtx, reply)
		}
	}
	if !overloaded {
		if svcCtx.Config.SignInEnable {
			DosignInProcess(danmumsg, uid, username, svcCtx, reply)
		}
		if svcCtx.Config.DrawByLot {
			DodrawByLotProcess(danmumsg, username, svcCtx, reply)
		}
		if svcCtx.Config.BlindBoxStat {
			DoBlindBoxStat(danmumsg, uid, username, svcCtx, reply)
		}
	}
	if tagExtra.ReplyMid > 0 {
		danmumsg = fmt.Sprintf("@%s %s", tagExtra.ReplyUname, danmumsg)
	}
	logx.Infof("%v 「%s %s」%s:%s", uid, cardLv, card, username, danmumsg)
}
