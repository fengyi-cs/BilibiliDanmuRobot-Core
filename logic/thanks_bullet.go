package logic

import (
	"bytes"
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"text/template"
	"time"

	"github.com/xbclub/BilibiliDanmuRobot-Core/entity"
	"github.com/xbclub/BilibiliDanmuRobot-Core/svc"
	"github.com/zeromicro/go-zero/core/logx"
)

// 检测到礼物，push [uname]->[giftName]->[cost]，number+1
// 每3s统计一次礼物，并进行感谢，礼物价值高于x元加一句大气

var thanksGiver *GiftThanksGiver

type GiftThanksGiver struct {
	giftNameUidTable     map[string]int
	giftNotBlindBoxTable map[string]map[string]map[string]int
	giftBlindBoxTable    map[string]map[string]map[string]int
	giftBlindBoxTimer    map[int]*time.Timer
	locked               *sync.Mutex
	tableMu              sync.RWMutex
	giftChan             chan *entity.SendGiftText
	templates            *giftThanksTemplates
}

type giftThanksTemplates struct {
	summary *template.Template
	at      *template.Template
	boss    *template.Template
}

type giftThanksTemplateData struct {
	Username    string
	GiftSummary string
	TotalCost   int
}

func PushToGiftChan(g *entity.SendGiftText) {
	thanksGiver.giftChan <- g
}

func PushToGuardChan(g *entity.GuardBuyText, reply ...*entity.DanmuMsgTextReplyInfo) {
	if reply != nil {
		msg := "感谢" + g.Data.GiftName
		PushToBulletSender(msg, reply...)
	} else {
		msg := "感谢 " + g.Data.Username + " 的 " + g.Data.GiftName
		PushToBulletSender(msg)
	}
}

func ThanksGift(ctx context.Context, svcCtx *svc.ServiceContext) {
	templates := initGiftThanksTemplates(svcCtx)

	thanksGiver = &GiftThanksGiver{
		giftNameUidTable:     make(map[string]int),
		giftNotBlindBoxTable: make(map[string]map[string]map[string]int),
		giftBlindBoxTable:    make(map[string]map[string]map[string]int),
		giftBlindBoxTimer:    make(map[int]*time.Timer),
		locked:               new(sync.Mutex),
		tableMu:              sync.RWMutex{},
		giftChan:             make(chan *entity.SendGiftText, 1000),
		templates:            templates,
	}

	var g *entity.SendGiftText
	var w = time.Duration(svcCtx.Config.ThanksGiftTimeout) * time.Second
	var t = time.NewTimer(w)
	defer t.Stop()

	for {
		select {
		case <-ctx.Done():
			goto END
		case <-t.C:
			thanksGiver.locked.Lock()
			summarizeGift(svcCtx.Config.DanmuLen, svcCtx.Config.ThanksMinCost, svcCtx)
			thanksGiver.locked.Unlock()
			t.Reset(w)
		case g = <-thanksGiver.giftChan:
			thanksGiver.locked.Lock()

			if svcCtx.Config.ThanksGiftUseAt {
				thanksGiver.giftNameUidTable[g.Data.Uname] = g.Data.UID
			}

			giftName := g.Data.GiftName
			if g.Data.BlindGift.OriginalGiftName != "" {
				giftName = giftName + "(" + strings.ReplaceAll(g.Data.BlindGift.OriginalGiftName, "盲盒", "") + ")"
			}
			if _, ok := thanksGiver.giftNotBlindBoxTable[g.Data.Uname]; !ok {
				thanksGiver.giftNotBlindBoxTable[g.Data.Uname] = make(map[string]map[string]int)
			}
			if _, ok := thanksGiver.giftNotBlindBoxTable[g.Data.Uname][giftName]; !ok {
				thanksGiver.giftNotBlindBoxTable[g.Data.Uname][giftName] = make(map[string]int)
			}
			thanksGiver.giftNotBlindBoxTable[g.Data.Uname][giftName]["cost"] += g.Data.Price
			thanksGiver.giftNotBlindBoxTable[g.Data.Uname][giftName]["count"] += g.Data.Num

			t.Reset(w)

			if svcCtx.Config.BlindBoxProfitLossStat && g.Data.BlindGift.OriginalGiftName != "" {
				//fmt.Printf("盲盒: ")
				if t, ok := thanksGiver.giftBlindBoxTimer[g.Data.UID]; !ok || t == nil {
					uid := g.Data.UID
					timer := time.NewTimer(time.Duration(svcCtx.Config.ThanksGiftTimeout) * time.Second)
					thanksGiver.giftBlindBoxTimer[uid] = timer
					go func(uid int, t *time.Timer) {
						select {
						case <-t.C:
							thanksGiver.locked.Lock()
							if thanksGiver.giftBlindBoxTimer[uid] == t {
								thanksGiver.giftBlindBoxTimer[uid] = nil
							}
							summarizeBlindGift(svcCtx.Config.DanmuLen, svcCtx)
							thanksGiver.locked.Unlock()
						case <-ctx.Done():
							thanksGiver.locked.Lock()
							if thanksGiver.giftBlindBoxTimer[uid] == t {
								thanksGiver.giftBlindBoxTimer[uid] = nil
							}
							thanksGiver.locked.Unlock()
						}
						t.Stop()
					}(uid, timer)
				}

				if thanksGiver.giftBlindBoxTimer[g.Data.UID] != nil {
					thanksGiver.giftBlindBoxTimer[g.Data.UID].Reset(time.Duration(svcCtx.Config.ThanksGiftTimeout) * time.Second)
				}

				if _, ok := thanksGiver.giftBlindBoxTable[g.Data.Uname]; !ok {
					thanksGiver.giftBlindBoxTable[g.Data.Uname] = make(map[string]map[string]int)
				}
				if _, ok := thanksGiver.giftBlindBoxTable[g.Data.Uname][g.Data.BlindGift.OriginalGiftName]; !ok {
					thanksGiver.giftBlindBoxTable[g.Data.Uname][g.Data.BlindGift.OriginalGiftName] = make(map[string]int)
				}
				thanksGiver.giftBlindBoxTable[g.Data.Uname][g.Data.BlindGift.OriginalGiftName]["count"] += g.Data.Num
				thanksGiver.giftBlindBoxTable[g.Data.Uname][g.Data.BlindGift.OriginalGiftName]["profit_and_loss"] += (g.Data.Price - g.Data.BlindGift.OriginalGiftPrice) * g.Data.Num
			}
			thanksGiver.locked.Unlock()
		}
	}
END:
}

func summarizeBlindGift(danmuLen int, svcCtx *svc.ServiceContext) {
	// 盲盒礼物
	for name, m := range thanksGiver.giftBlindBoxTable {
		giftstring := []string{}
		msg := ""
		for blindBoxName, blindBoxMap := range m {
			//giftstring = append(giftstring, fmt.Sprintf("%d个%s盈亏%+.2f元", blindBoxMap["count"], blindBoxName, float64(blindBoxMap["profit_and_loss"])/1000))
			if blindBoxMap["profit_and_loss"] > 0 {
				giftstring = append(giftstring, fmt.Sprintf("%d个%s赚了＋%.2f元", blindBoxMap["count"], blindBoxName, float64(blindBoxMap["profit_and_loss"])/1000))
			} else {
				giftstring = append(giftstring, fmt.Sprintf("%d个%s亏了－%.2f元", blindBoxMap["count"], blindBoxName, math.Abs(float64(blindBoxMap["profit_and_loss"])/1000)))
			}
			// 计算打赏金额
			// 感谢完后立刻清空map
			delete(m, blindBoxName)
		}

		msgShort := ""

		if !svcCtx.Config.ThanksGiftUseAt {
			msg = name + "的"
		}
		for k, v := range giftstring {
			if k == 0 {
				msg += v
				msgShort = v
			} else {
				msg += "，" + v
				msgShort += "，" + v
			}
		}

		ms := []rune(msg)

		if len(ms) > danmuLen {
			if !svcCtx.Config.ThanksGiftUseAt {
				PushToBulletSender(name + "的")
				PushToBulletSender(msgShort)
			} else {
				PushToBulletSender(msgShort, &entity.DanmuMsgTextReplyInfo{
					ReplyUid:   strconv.Itoa(thanksGiver.giftNameUidTable[name]),
					ReplyMsgId: "",
				})
			}
		} else {
			if !svcCtx.Config.ThanksGiftUseAt {
				PushToBulletSender(msg)
			} else {
				PushToBulletSender(msg, &entity.DanmuMsgTextReplyInfo{
					ReplyUid:   strconv.Itoa(thanksGiver.giftNameUidTable[name]),
					ReplyMsgId: "",
				})
			}
		}
		delete(thanksGiver.giftBlindBoxTable, name)
	}
}

func summarizeGift(danmuLen int, minCost int, svcCtx *svc.ServiceContext) {
	for name, m := range thanksGiver.giftNotBlindBoxTable {
		sumCost := 0
		giftstring := []string{}
		msg := ""
		for gift, cost := range m {
			giftstring = append(giftstring, fmt.Sprintf("%d个%s", cost["count"], gift))
			// 计算打赏金额
			sumCost += cost["cost"]

			// 感谢完后立刻清空map
			delete(m, gift)
		}

		msgShort := ""
		for k, v := range giftstring {
			if k == 0 {
				msgShort = v
			} else {
				msgShort += "，" + v
			}
		}
		msg = buildGiftThanksMessage(svcCtx.Config.ThanksGiftUseAt, name, msgShort, sumCost, thanksGiver.templates)

		ms := []rune(msg)
		if sumCost < minCost {
			// discard
		} else if len(ms) > danmuLen {
			if !svcCtx.Config.ThanksGiftUseAt {
				PushToBulletSender("感谢 " + name + " 的")
				PushToBulletSender(msgShort)
			} else {
				PushToBulletSender(msgShort, &entity.DanmuMsgTextReplyInfo{
					ReplyUid:   strconv.Itoa(thanksGiver.giftNameUidTable[name]),
					ReplyMsgId: "",
				})
			}
		} else {
			if !svcCtx.Config.ThanksGiftUseAt {
				PushToBulletSender(msg)
			} else {
				PushToBulletSender(msg, &entity.DanmuMsgTextReplyInfo{
					ReplyUid:   strconv.Itoa(thanksGiver.giftNameUidTable[name]),
					ReplyMsgId: "",
				})
			}
		}

		//fmt.Println("礼物-----", name, giftstring)
		// 总打赏高于x元，加一句大气
		if sumCost >= 50000 { // 50元
			bossMsg := buildGiftBossMessage(name, msgShort, sumCost, thanksGiver.templates)
			PushToBulletSender(bossMsg)
		}
		delete(thanksGiver.giftNotBlindBoxTable, name)
	}
}

func initGiftThanksTemplates(svcCtx *svc.ServiceContext) *giftThanksTemplates {
	if svcCtx == nil || svcCtx.Config == nil {
		return &giftThanksTemplates{}
	}

	templates := &giftThanksTemplates{}
	if svcCtx.Config.ThanksGiftTemplate != "" {
		if tmpl, err := template.New("thanks_gift_summary").Parse(svcCtx.Config.ThanksGiftTemplate); err != nil {
			logx.Errorf("礼物感谢模板解析失败(非@): %v", err)
		} else {
			templates.summary = tmpl
		}
	}
	if svcCtx.Config.ThanksGiftAtTemplate != "" {
		if tmpl, err := template.New("thanks_gift_at").Parse(svcCtx.Config.ThanksGiftAtTemplate); err != nil {
			logx.Errorf("礼物感谢模板解析失败(@): %v", err)
		} else {
			templates.at = tmpl
		}
	}
	if svcCtx.Config.ThanksGiftBossTemplate != "" {
		if tmpl, err := template.New("thanks_gift_boss").Parse(svcCtx.Config.ThanksGiftBossTemplate); err != nil {
			logx.Errorf("礼物感谢模板解析失败(大气): %v", err)
		} else {
			templates.boss = tmpl
		}
	}

	return templates
}

func buildGiftThanksMessage(useAt bool, username string, giftSummary string, totalCost int, templates *giftThanksTemplates) string {
	data := giftThanksTemplateData{
		Username:    username,
		GiftSummary: giftSummary,
		TotalCost:   totalCost,
	}
	if useAt {
		if templates != nil && templates.at != nil {
			if msg, err := renderGiftThanksTemplate(templates.at, data); err != nil {
				logx.Errorf("礼物感谢模板执行失败(@): %v", err)
			} else {
				return msg
			}
		}
		return "感谢" + giftSummary
	}
	if templates != nil && templates.summary != nil {
		if msg, err := renderGiftThanksTemplate(templates.summary, data); err != nil {
			logx.Errorf("礼物感谢模板执行失败(非@): %v", err)
		} else {
			return msg
		}
	}
	return "感谢" + username + "的" + giftSummary
}

func buildGiftBossMessage(username string, giftSummary string, totalCost int, templates *giftThanksTemplates) string {
	data := giftThanksTemplateData{
		Username:    username,
		GiftSummary: giftSummary,
		TotalCost:   totalCost,
	}
	if templates != nil && templates.boss != nil {
		if msg, err := renderGiftThanksTemplate(templates.boss, data); err != nil {
			logx.Errorf("礼物感谢模板执行失败(大气): %v", err)
		} else {
			return msg
		}
	}
	return username + "老板大气大气"
}

func renderGiftThanksTemplate(tmpl *template.Template, data giftThanksTemplateData) (string, error) {
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return "", err
	}
	return buf.String(), nil
}
