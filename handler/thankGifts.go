package handler

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"

	"github.com/xbclub/BilibiliDanmuRobot-Core/entity"
	"github.com/xbclub/BilibiliDanmuRobot-Core/logic"
	"github.com/xbclub/BilibiliDanmuRobot-Core/logic/danmu"
)

func asMap(v interface{}) map[string]interface{} {
	m, _ := v.(map[string]interface{})
	return m
}

func asString(v interface{}) string {
	s, _ := v.(string)
	return s
}

func asInt(v interface{}) int {
	switch n := v.(type) {
	case int:
		return n
	case int32:
		return int(n)
	case int64:
		return int(n)
	case float64:
		return int(math.Round(n))
	default:
		return 0
	}
}

// 礼物感谢
func (w *wsHandler) thankGifts() {
	w.client.RegisterCustomEventHandler("SEND_GIFT", func(s string) {
		send := &entity.SendGiftText{}
		_ = json.Unmarshal([]byte(s), send)
		if w.svc.Config.ThanksGift {
			logic.PushToGiftChan(send)
		}
		danmu.SaveBlindBoxStat(send, w.svc)
	})

	// 连击礼物（尽量避免重复感谢：仅在 combo 结束时感谢；若缺少 total_num，则仅感谢第一次）
	w.client.RegisterCustomEventHandler("COMBO_SEND", func(s string) {
		if !w.svc.Config.ThanksGift {
			return
		}
		var payload map[string]interface{}
		if err := json.Unmarshal([]byte(s), &payload); err != nil {
			return
		}
		data := asMap(payload["data"])
		if data == nil {
			return
		}
		uname := asString(data["uname"])
		uid := asInt(data["uid"])
		giftName := asString(data["gift_name"])
		if giftName == "" {
			giftName = asString(data["giftName"])
		}
		comboNum := asInt(data["combo_num"])
		totalNum := asInt(data["total_num"])
		giftNum := asInt(data["gift_num"])

		// decide when to thank
		if totalNum > 0 && comboNum > 0 {
			if comboNum != totalNum {
				return
			}
		} else if comboNum > 1 {
			return
		}

		num := totalNum
		if num <= 0 {
			num = giftNum
		}
		if num <= 0 {
			num = comboNum
		}
		if num <= 0 {
			num = 1
		}

		price := asInt(data["combo_total_coin"])
		if price <= 0 {
			price = asInt(data["total_coin"])
		}
		if price <= 0 {
			price = asInt(data["price"]) * num
		}

		send := &entity.SendGiftText{}
		send.Data.Uname = uname
		send.Data.UID = uid
		send.Data.GiftName = giftName
		send.Data.Num = num
		send.Data.Price = price
		logic.PushToGiftChan(send)
	})

	// 醒目留言（SUPER_CHAT_MESSAGE）作为“礼物感谢”的一种
	w.client.RegisterCustomEventHandler("SUPER_CHAT_MESSAGE", func(s string) {
		if !w.svc.Config.ThanksGift {
			return
		}
		var payload map[string]interface{}
		if err := json.Unmarshal([]byte(s), &payload); err != nil {
			return
		}
		data := asMap(payload["data"])
		if data == nil {
			return
		}
		userInfo := asMap(data["user_info"])
		uname := asString(userInfo["uname"])
		uid := asInt(data["uid"])
		price := asInt(data["price"])
		if price > 0 && price < 1000 {
			price = price * 1000
		}
		if uname == "" {
			uname = asString(data["uname"])
		}

		send := &entity.SendGiftText{}
		send.Data.Uname = uname
		send.Data.UID = uid
		send.Data.GiftName = "醒目留言"
		send.Data.Num = 1
		send.Data.Price = price
		logic.PushToGiftChan(send)
	})
	w.client.RegisterCustomEventHandler("GUARD_BUY", func(s string) {
		if w.svc.Config.ThanksGift {
			send := &entity.GuardBuyText{}
			_ = json.Unmarshal([]byte(s), send)
			if w.svc.Config.ThanksGiftUseAt {
				logic.PushToGuardChan(send, &entity.DanmuMsgTextReplyInfo{
					ReplyUid: strconv.Itoa(send.Data.Uid),
				})
			} else {
				logic.PushToGuardChan(send)
			}
		}
	})

	w.client.RegisterCustomEventHandler("COMMON_NOTICE_DANMAKU", func(s string) {
		if w.svc.Config.ThanksGift {
			data := &entity.CommonNoticeDanmaku{}
			_ = json.Unmarshal([]byte(s), data)
			if len(data.Data.ContentSegments) == 5 &&
				data.Data.ContentSegments[1].Text == "投喂" &&
				data.Data.ContentSegments[2].Text == "大航海盲盒" {

				logic.PushToBulletSender(fmt.Sprintf("感谢 %s 的 %s", data.Data.ContentSegments[0].Text, data.Data.ContentSegments[4].Text))
			} else if len(data.Data.ContentSegments) == 6 &&
				data.Data.ContentSegments[2].Text == "投喂" &&
				data.Data.ContentSegments[3].Text == "大航海盲盒" {

				logic.PushToBulletSender(fmt.Sprintf("感谢 %s 的 %s", data.Data.ContentSegments[1].Text, data.Data.ContentSegments[5].Text))
			}
		}
	})
}
