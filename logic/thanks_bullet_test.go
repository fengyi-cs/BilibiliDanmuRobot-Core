package logic

import (
	"testing"

	"github.com/xbclub/BilibiliDanmuRobot-Core/config"
	"github.com/xbclub/BilibiliDanmuRobot-Core/entity"
	"github.com/xbclub/BilibiliDanmuRobot-Core/svc"
)

func TestSummarizeGiftDefaultMessages(t *testing.T) {
	sender = &BulletSender{bulletChan: make(chan entity.Bullet, 10)}

	name := "小明"
	gift := "小电视"

	cfg := config.Config{
		DanmuLen:        100,
		ThanksMinCost:   0,
		ThanksGiftUseAt: false,
	}
	svcCtx := svc.NewTestServiceContext(cfg)
	thanksGiver = &GiftThanksGiver{
		giftNameUidTable:     make(map[string]int),
		giftNotBlindBoxTable: buildGiftTable(name, gift, 1, 100),
		templates:            initGiftThanksTemplates(svcCtx),
	}

	summarizeGift(cfg.DanmuLen, cfg.ThanksMinCost, svcCtx)
	bullet := readBullet(t, sender.bulletChan)
	if bullet.Msg != "感谢"+name+"的1个"+gift {
		t.Fatalf("unexpected message: %s", bullet.Msg)
	}

	cfg.ThanksGiftUseAt = true
	svcCtx = svc.NewTestServiceContext(cfg)
	thanksGiver = &GiftThanksGiver{
		giftNameUidTable:     map[string]int{name: 1},
		giftNotBlindBoxTable: buildGiftTable(name, gift, 1, 100),
		templates:            initGiftThanksTemplates(svcCtx),
	}

	summarizeGift(cfg.DanmuLen, cfg.ThanksMinCost, svcCtx)
	bullet = readBullet(t, sender.bulletChan)
	if bullet.Msg != "感谢1个"+gift {
		t.Fatalf("unexpected @ message: %s", bullet.Msg)
	}
}

func TestSummarizeGiftCustomTemplate(t *testing.T) {
	sender = &BulletSender{bulletChan: make(chan entity.Bullet, 10)}

	name := "阿紫"
	gift := "大航海"

	cfg := config.Config{
		DanmuLen:             100,
		ThanksMinCost:        0,
		ThanksGiftUseAt:      false,
		ThanksGiftTemplate:   "谢谢{{.Username}}的{{.GiftSummary}}(共{{.TotalCost}})",
		ThanksGiftAtTemplate: "@{{.Username}} {{.GiftSummary}}",
	}
	svcCtx := svc.NewTestServiceContext(cfg)
	thanksGiver = &GiftThanksGiver{
		giftNameUidTable:     make(map[string]int),
		giftNotBlindBoxTable: buildGiftTable(name, gift, 2, 300),
		templates:            initGiftThanksTemplates(svcCtx),
	}

	summarizeGift(cfg.DanmuLen, cfg.ThanksMinCost, svcCtx)
	bullet := readBullet(t, sender.bulletChan)
	if bullet.Msg != "谢谢"+name+"的2个"+gift+"(共300)" {
		t.Fatalf("unexpected message: %s", bullet.Msg)
	}

	cfg.ThanksGiftUseAt = true
	svcCtx = svc.NewTestServiceContext(cfg)
	thanksGiver = &GiftThanksGiver{
		giftNameUidTable:     map[string]int{name: 1},
		giftNotBlindBoxTable: buildGiftTable(name, gift, 2, 300),
		templates:            initGiftThanksTemplates(svcCtx),
	}

	summarizeGift(cfg.DanmuLen, cfg.ThanksMinCost, svcCtx)
	bullet = readBullet(t, sender.bulletChan)
	if bullet.Msg != "@"+name+" 2个"+gift {
		t.Fatalf("unexpected @ message: %s", bullet.Msg)
	}
}

func TestSummarizeGiftInvalidTemplateFallback(t *testing.T) {
	sender = &BulletSender{bulletChan: make(chan entity.Bullet, 10)}

	name := "小白"
	gift := "辣条"

	cfg := config.Config{
		DanmuLen:           100,
		ThanksMinCost:      0,
		ThanksGiftUseAt:    false,
		ThanksGiftTemplate: "{{.Username",
	}
	svcCtx := svc.NewTestServiceContext(cfg)
	thanksGiver = &GiftThanksGiver{
		giftNameUidTable:     make(map[string]int),
		giftNotBlindBoxTable: buildGiftTable(name, gift, 1, 10),
		templates:            initGiftThanksTemplates(svcCtx),
	}

	summarizeGift(cfg.DanmuLen, cfg.ThanksMinCost, svcCtx)
	bullet := readBullet(t, sender.bulletChan)
	if bullet.Msg != "感谢"+name+"的1个"+gift {
		t.Fatalf("unexpected fallback message: %s", bullet.Msg)
	}
}

func buildGiftTable(username string, gift string, count int, cost int) map[string]map[string]map[string]int {
	return map[string]map[string]map[string]int{
		username: {
			gift: {
				"count": count,
				"cost":  cost,
			},
		},
	}
}

func readBullet(t *testing.T, ch <-chan entity.Bullet) entity.Bullet {
	t.Helper()
	select {
	case bullet := <-ch:
		return bullet
	default:
		t.Fatal("expected bullet message, got none")
		return entity.Bullet{}
	}
}
