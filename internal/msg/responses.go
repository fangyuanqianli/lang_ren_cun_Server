package msg

import "langrencun/internal/wire"

// ---------------------------------------------------------------------------
// 服务器 → 客户端（编码）。与 Java 版字段号一致，零值不写出（proto3 语义）
// ---------------------------------------------------------------------------

// ResPlayerMoveState 字段号：1 playerId, 2 newState, 3 whenPosX, 4 whenPosY
// newState：0/1 客户端透传；2 = 服务器传送（狼人入夜）
type ResPlayerMoveState struct {
	PlayerId int32
	NewState int32
	WhenPosX int32
	WhenPosY int32
}

func (m *ResPlayerMoveState) Encode() []byte {
	var w wire.Writer
	w.Int32(1, m.PlayerId)
	w.Int32(2, m.NewState)
	w.Int32(3, m.WhenPosX)
	w.Int32(4, m.WhenPosY)
	return w.Buf
}

// ResLogin 字段号：1 player
type ResLogin struct {
	Player *Player
}

func (m *ResLogin) Encode() []byte {
	var w wire.Writer
	w.Bytes(1, m.Player.Encode())
	return w.Buf
}

// ResJoinGame 字段号：1 player, 2 players(repeated), 3 mapId, 4 buildings(repeated), 5 silver
// silver 为本人的开局银币（客户端进图时 HUD 直接取，避免 1028 早于场景就绪而丢失）
type ResJoinGame struct {
	Player    *Player
	Players   []*Player
	MapId     int32
	Buildings []*Building
	Silver    int32
}

func (m *ResJoinGame) Encode() []byte {
	var w wire.Writer
	w.Bytes(1, m.Player.Encode())
	for _, p := range m.Players {
		w.Bytes(2, p.Encode())
	}
	w.Int32(3, m.MapId)
	for _, b := range m.Buildings {
		w.Bytes(4, b.Encode())
	}
	w.Int32(5, m.Silver)
	return w.Buf
}

// CodeRoom 是 ResCreateRoom / ResJoinRoom / ResReady 的同构消息：1 code, 2 msg, 3 room
type CodeRoom struct {
	Code int32
	Msg  string
	Room *RoomInfo
}

func (m *CodeRoom) Encode() []byte {
	var w wire.Writer
	w.Int32(1, m.Code)
	w.String(2, m.Msg)
	if m.Room != nil {
		w.Bytes(3, m.Room.Encode())
	}
	return w.Buf
}

// ResRoomUpdate 字段号：1 room
type ResRoomUpdate struct {
	Room *RoomInfo
}

func (m *ResRoomUpdate) Encode() []byte {
	var w wire.Writer
	w.Bytes(1, m.Room.Encode())
	return w.Buf
}

// ResLeaveRoom 字段号：1 code, 2 msg
type ResLeaveRoom struct {
	Code int32
	Msg  string
}

func (m *ResLeaveRoom) Encode() []byte {
	var w wire.Writer
	w.Int32(1, m.Code)
	w.String(2, m.Msg)
	return w.Buf
}

// ResGameStartCountdown 字段号：1 seconds, 2 room
type ResGameStartCountdown struct {
	Seconds int32
	Room    *RoomInfo
}

func (m *ResGameStartCountdown) Encode() []byte {
	var w wire.Writer
	w.Int32(1, m.Seconds)
	w.Bytes(2, m.Room.Encode())
	return w.Buf
}

// ResBuildingPlaced 字段号：1 building
type ResBuildingPlaced struct {
	Building *Building
}

func (m *ResBuildingPlaced) Encode() []byte {
	var w wire.Writer
	w.Bytes(1, m.Building.Encode())
	return w.Buf
}

// ResPhaseChange 字段号：1 phase, 2 werewolfRid
type ResPhaseChange struct {
	Phase       int32
	WerewolfRid int32
}

func (m *ResPhaseChange) Encode() []byte {
	var w wire.Writer
	w.Int32(1, m.Phase)
	w.Int32(2, m.WerewolfRid)
	return w.Buf
}

// ResPlayerAttacked 字段号：1 attackerRid, 2 targetRid, 3 damage, 4 hp
type ResPlayerAttacked struct {
	AttackerRid int32
	TargetRid   int32
	Damage      int32
	Hp          int32
}

func (m *ResPlayerAttacked) Encode() []byte {
	var w wire.Writer
	w.Int32(1, m.AttackerRid)
	w.Int32(2, m.TargetRid)
	w.Int32(3, m.Damage)
	w.Int32(4, m.Hp)
	return w.Buf
}

// ResBuildingDamaged 字段号：1 posX, 2 posY, 3 hp, 4 destroyed
type ResBuildingDamaged struct {
	PosX      int32
	PosY      int32
	Hp        int32
	Destroyed bool
}

func (m *ResBuildingDamaged) Encode() []byte {
	var w wire.Writer
	w.Int32(1, m.PosX)
	w.Int32(2, m.PosY)
	w.Int32(3, m.Hp)
	w.Bool(4, m.Destroyed)
	return w.Buf
}

// ResGameOver 字段号：1 winCamp, 2 werewolfRid, 3 reason
type ResGameOver struct {
	WinCamp     int32
	WerewolfRid int32
	Reason      string
}

func (m *ResGameOver) Encode() []byte {
	var w wire.Writer
	w.Int32(1, m.WinCamp)
	w.Int32(2, m.WerewolfRid)
	w.String(3, m.Reason)
	return w.Buf
}
