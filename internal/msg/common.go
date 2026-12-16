package msg

import (
	"io"

	"langrencun/internal/wire"
)

// ---------------------------------------------------------------------------
// 通用结构（编码/解码两用）
// ---------------------------------------------------------------------------

// Player 字段号：1 rid, 2 name, 3 initPosX, 4 initPosY
type Player struct {
	Rid      int32
	Name     string
	InitPosX int32
	InitPosY int32
}

func (p *Player) Encode() []byte {
	var w wire.Writer
	w.Int32(1, p.Rid)
	w.String(2, p.Name)
	w.Int32(3, p.InitPosX)
	w.Int32(4, p.InitPosY)
	return w.Buf
}

// Building 字段号：1 type, 2 posX, 3 posY, 4 level, 5 ownerRid
type Building struct {
	Type     int32
	PosX     int32
	PosY     int32
	Level    int32 // 建筑等级（1 起）；0 视为 1，兼容旧客户端/旧快照
	OwnerRid int32 // 建造者 rid（0 = 地图预置建筑，无主）；客户端据此置灰「拆除」按钮
}

func (b *Building) Encode() []byte {
	lv := b.Level
	if lv < 1 {
		lv = 1 // 协议保证等级从 1 开始，客户端可放心查配置表
	}
	var w wire.Writer
	w.Int32(1, b.Type)
	w.Int32(2, b.PosX)
	w.Int32(3, b.PosY)
	w.Int32(4, lv)
	w.Int32(5, b.OwnerRid)
	return w.Buf
}

func DecodeBuilding(data []byte) (Building, error) {
	var b Building
	r := &wire.Reader{Data: data}
	for {
		f, wt, err := r.Next()
		if err == io.EOF {
			return b, nil
		}
		if err != nil {
			return b, err
		}
		switch f {
		case 1:
			b.Type, err = r.Int32Val()
		case 2:
			b.PosX, err = r.Int32Val()
		case 3:
			b.PosY, err = r.Int32Val()
		case 4:
			b.Level, err = r.Int32Val()
		case 5:
			b.OwnerRid, err = r.Int32Val()
		default:
			err = r.Skip(wt)
		}
		if err != nil {
			return b, err
		}
	}
}

// RoomPlayer 字段号：1 rid, 2 name, 3 seat, 4 ready
type RoomPlayer struct {
	Rid   int32
	Name  string
	Seat  int32
	Ready bool
}

func (p *RoomPlayer) Encode() []byte {
	var w wire.Writer
	w.Int32(1, p.Rid)
	w.String(2, p.Name)
	w.Int32(3, p.Seat)
	w.Bool(4, p.Ready)
	return w.Buf
}

// RoomInfo 字段号：1 roomId, 2 maxPlayers, 3 players(repeated), 4 state
type RoomInfo struct {
	RoomId     int32
	MaxPlayers int32
	Players    []*RoomPlayer
	State      int32
}

func (r *RoomInfo) Encode() []byte {
	var w wire.Writer
	w.Int32(1, r.RoomId)
	w.Int32(2, r.MaxPlayers)
	for _, p := range r.Players {
		w.Bytes(3, p.Encode())
	}
	w.Int32(4, r.State)
	return w.Buf
}
