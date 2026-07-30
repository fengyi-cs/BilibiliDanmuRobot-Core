package handler

import (
	"testing"

	"github.com/robfig/cron/v3"
	"github.com/xbclub/BilibiliDanmuRobot-Core/config"
	"github.com/xbclub/BilibiliDanmuRobot-Core/svc"
)

func TestCronDanmuWaitsForLiveClientStart(t *testing.T) {
	cfg := config.Config{
		CronDanmu: true,
		CronDanmuList: []config.CronDanmuList{{
			Cron:  "*/1 * * * * *",
			Danmu: []string{"scheduled"},
		}},
	}
	w := &wsHandler{
		svc: svc.NewTestServiceContext(cfg),
		corndanmu: cron.New(cron.WithParser(cron.NewParser(
			cron.SecondOptional | cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow,
		))),
		mapCronDanmuSendIdx: make(map[int]int),
	}

	w.corndanmuStart()
	entries := w.corndanmu.Entries()
	if len(entries) != 1 {
		t.Fatalf("configured cron entries = %d, want 1", len(entries))
	}
	if !entries[0].Next.IsZero() {
		t.Fatalf("cron was scheduled before the live client started: next=%v", entries[0].Next)
	}

	w.corndanmu.Start()
	t.Cleanup(func() { w.corndanmu.Stop() })
	entries = w.corndanmu.Entries()
	if entries[0].Next.IsZero() {
		t.Fatal("cron was not scheduled after the live client started")
	}
}

func TestLiveCommandReschedulesCronEntries(t *testing.T) {
	cfg := config.Config{
		CronDanmu: true,
		CronDanmuList: []config.CronDanmuList{{
			Cron:  "*/1 * * * * *",
			Danmu: []string{"scheduled"},
		}},
	}
	w := &wsHandler{
		svc: svc.NewTestServiceContext(cfg),
		corndanmu: cron.New(cron.WithParser(cron.NewParser(
			cron.SecondOptional | cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow,
		))),
		mapCronDanmuSendIdx: make(map[int]int),
	}
	w.corndanmuStart()
	w.SetRuntimeConfigChanged(func(config.Config, string) error { return nil })

	w.svc.Config.CronDanmu = false
	if err := w.svc.NotifyRuntimeConfigChanged("live_danmu_command:关闭定时弹幕"); err != nil {
		t.Fatal(err)
	}
	if entries := w.corndanmu.Entries(); len(entries) != 0 {
		t.Fatalf("disabled cron still has %d entries", len(entries))
	}

	w.svc.Config.CronDanmu = true
	if err := w.svc.NotifyRuntimeConfigChanged("live_danmu_command:开启定时弹幕"); err != nil {
		t.Fatal(err)
	}
	if entries := w.corndanmu.Entries(); len(entries) != 1 {
		t.Fatalf("enabled cron has %d entries, want 1", len(entries))
	}
}
