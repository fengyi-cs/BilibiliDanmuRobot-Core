package handler

import (
	"errors"
	"strings"
	"testing"

	"github.com/xbclub/BilibiliDanmuRobot-Core/entity"
)

func TestResolveRoomUserIDReturnsRoomInitError(t *testing.T) {
	wantErr := errors.New("房间号不存在")
	_, err := resolveRoomUserID(517861, func(roomID int) (*entity.RoomInitInfo, error) {
		if roomID != 517861 {
			t.Fatalf("unexpected room id: %d", roomID)
		}
		return nil, wantErr
	})
	if err == nil {
		t.Fatal("expected room initialization error")
	}
	if !errors.Is(err, wantErr) || !strings.Contains(err.Error(), "517861") {
		t.Fatalf("error lost room context: %v", err)
	}
}

func TestResolveRoomUserIDRejectsNilResponse(t *testing.T) {
	_, err := resolveRoomUserID(517861, func(int) (*entity.RoomInitInfo, error) {
		return nil, nil
	})
	if err == nil || !strings.Contains(err.Error(), "返回数据为空") {
		t.Fatalf("expected empty response error, got %v", err)
	}
}

func TestResolveRoomUserIDReturnsUID(t *testing.T) {
	roomInfo := &entity.RoomInitInfo{}
	roomInfo.Data.Uid = 30891576

	uid, err := resolveRoomUserID(517861, func(int) (*entity.RoomInitInfo, error) {
		return roomInfo, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if uid != 30891576 {
		t.Fatalf("unexpected uid: %d", uid)
	}
}
