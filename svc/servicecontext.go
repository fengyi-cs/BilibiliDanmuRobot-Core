package svc

import (
	"fmt"

	"github.com/glebarez/sqlite"
	"github.com/xbclub/BilibiliDanmuRobot-Core/config"
	"github.com/xbclub/BilibiliDanmuRobot-Core/model"
	"gorm.io/gorm"
)

type ServiceContext struct {
	Config            *config.Config
	OtherSideUid      map[int64]bool
	SignInModel       model.SignInModel
	DanmuCntModel     model.DanmuCntModel
	BlindBoxStatModel model.BlindBoxStatModel
	UserID            int64 //主播id
	Autointerract     struct {
		EntryEffect        bool
		WelcomeHighWealthy bool
		InteractWord       bool
	}
	RobotID string //机器人uid

	runtimeConfigChanged func(config.Config, string)
}

// SetRuntimeConfigChanged registers an observer for temporary runtime config
// changes (for example, an anchor command received from the live room). The
// observer is deliberately runtime-only; persistence remains the control
// plane's responsibility.
func (s *ServiceContext) SetRuntimeConfigChanged(observer func(config.Config, string)) {
	if s == nil {
		return
	}
	s.runtimeConfigChanged = observer
}

// NotifyRuntimeConfigChanged publishes a snapshot after a runtime-only config
// mutation. Callers should mutate Config completely before invoking it.
func (s *ServiceContext) NotifyRuntimeConfigChanged(source string) {
	if s == nil || s.Config == nil {
		return
	}
	observer := s.runtimeConfigChanged
	if observer != nil {
		observer(*s.Config, source)
	}
}

func NewServiceContext(c config.Config) *ServiceContext {
	dbFile := fmt.Sprintf("%s/%s?_pragma=busy_timeout(5000)", c.DBPath, c.DBName)
	db, err := gorm.Open(sqlite.Open(dbFile), &gorm.Config{})
	if err != nil {
		panic(err)
	}

	// 构建基础 ServiceContext
	svcCtx := &ServiceContext{
		OtherSideUid:      make(map[int64]bool),
		SignInModel:       model.NewSignInModel(db, int64(c.RoomId)),
		DanmuCntModel:     model.NewDanmuCntModel(db, int64(c.RoomId)),
		BlindBoxStatModel: model.NewBlindBoxStatModel(db, int64(c.RoomId)),
		Config:            &c,
		UserID:            0,
	}

	// 记录启动时的原始欢迎弹幕配置，供天选开始后使用
	svcCtx.Autointerract.EntryEffect = c.EntryEffect
	svcCtx.Autointerract.WelcomeHighWealthy = c.WelcomeHighWealthy
	svcCtx.Autointerract.InteractWord = c.InteractWord

	return svcCtx
}
