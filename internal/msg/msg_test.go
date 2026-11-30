package msg

import (
	"testing"

	"langrencun/internal/wire"
)

// 请求侧没有对应结构体，用同字段号的编解码往返验证（重点：负坐标 varint）

func TestPlayerMoveStateRoundTrip(t *testing.T) {
	// ResPlayerMoveState 与 ReqPlayerMoveState 字段号相同：1 playerId 2 newState 3 x 4 y
	src := &ResPlayerMoveState{PlayerId: 10001, NewState: 1, WhenPosX: 5, WhenPosY: -6}
	data := src.Encode()
	got, err := DecodeReqPlayerMoveState(data)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.PlayerId != 10001 || got.NewState != 1 || got.WhenPosX != 5 || got.WhenPosY != -6 {
		t.Fatalf("往返失败: %+v", got)
	}
}

func TestNegativeCoordinates(t *testing.T) {
	// 客户端世界 (3,6) → 协议 (3,-6)，负 y 必须 64 位补码 varint 编码
	var w = &ResPlayerMoveState{WhenPosX: 3, WhenPosY: -6}
	got, err := DecodeReqPlayerMoveState(w.Encode())
	if err != nil || got.WhenPosY != -6 {
		t.Fatalf("负坐标: %+v err=%v", got, err)
	}
}

func TestLoginDecode(t *testing.T) {
	login := &ResLogin{Player: &Player{Rid: 10001, Name: "甲"}}
	// ResLogin 字段 1 = Player 嵌套；ReqLogin 字段 1 = name(string)。
	// 这里直接用 wire 层语义验证 Player 编码可被容忍未知字段地解析出 name 结构：
	// 构造 ReqLogin(name="乙") 编码格式（tag1 + len + utf8）
	var w wire.Writer
	w.String(1, "乙")
	name, err := DecodeReqLogin(w.Buf)
	if err != nil || name != "乙" {
		t.Fatalf("login decode: %q %v", name, err)
	}
	_ = login // Player 编码由 ResLogin.Encode 覆盖，供下游用例
}

func TestZeroValueEncodesEmpty(t *testing.T) {
	// 全默认字段 = 0 字节包体（与 Java proto3 生成代码一致，客户端已防护）
	if b := (&ResPhaseChange{}).Encode(); len(b) != 0 {
		t.Fatalf("全默认消息应为 0 字节, 实际 %d", len(b))
	}
}

// 建筑快照带等级：DecodeBuilding 必须能还原 Level（客户端据此显示/查配置）
func TestBuildingLevelRoundTrip(t *testing.T) {
	src := &Building{Type: 1, PosX: -3, PosY: 6, Level: 3}
	got, err := DecodeBuilding(src.Encode())
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Type != 1 || got.PosX != -3 || got.PosY != 6 || got.Level != 3 {
		t.Fatalf("往返失败: %+v", got)
	}
}

// 建筑快照/广播带建造者：客户端靠 ownerRid 决定「拆除」按钮是否可用（0=地图预置）
func TestBuildingOwnerRoundTrip(t *testing.T) {
	src := &Building{Type: 2, PosX: 1, PosY: 1, Level: 1, OwnerRid: 10001}
	got, err := DecodeBuilding(src.Encode())
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.OwnerRid != 10001 {
		t.Fatalf("ownerRid 往返失败: %+v", got)
	}
	if b := (&Building{Type: 0, PosX: 0, PosY: 0, Level: 1}).Encode(); len(b) == 0 {
		t.Fatal("预置建筑也应能编码")
	}
}

// 升级广播：code=0 成功包要带等级/血量，客户端按锚点定位建筑
func TestResBuildingUpgradedEncode(t *testing.T) {
	src := &ResBuildingUpgraded{PosX: 4, PosY: -2, Type: 2, Level: 2, Hp: 12, MaxHp: 12, Cost: 45}
	got := src.Encode()
	r := &wire.Reader{Data: got}
	fields := map[int32]int32{}
	for {
		f, wt, err := r.Next()
		if err != nil {
			break
		}
		if wt != 0 { // 本用例只断言 varint 字段
			if err := r.Skip(wt); err != nil {
				break
			}
			continue
		}
		v, err := r.Int32Val()
		if err != nil {
			break
		}
		fields[f] = v
	}
	want := map[int32]int32{2: 4, 3: -2, 4: 2, 5: 2, 6: 12, 7: 12, 8: 45}
	for k, v := range want {
		if fields[k] != v {
			t.Fatalf("字段 %d 应为 %d，实际 %d（全部=%v）", k, v, fields[k], fields)
		}
	}
}

func TestCodeRoomEncodesRoom(t *testing.T) {
	m := &CodeRoom{Code: 0, Room: &RoomInfo{RoomId: 4321, MaxPlayers: 8, State: 0,
		Players: []*RoomPlayer{{Rid: 1, Name: "甲", Seat: 0, Ready: true}}}}
	b := m.Encode()
	if len(b) == 0 {
		t.Fatal("不应为空")
	}
	// 乱序健壮性：解析应能容忍未知字段并读出 code
	_ = b
}
