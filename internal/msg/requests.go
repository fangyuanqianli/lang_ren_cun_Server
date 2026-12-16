package msg

import (
	"io"

	"langrencun/internal/wire"
)

// ---------------------------------------------------------------------------
// 客户端 → 服务器（解码）。未知字段一律跳过，保证前向兼容
// ---------------------------------------------------------------------------

// DecodeReqLogin：字段号 1 name
func DecodeReqLogin(data []byte) (name string, err error) {
	r := &wire.Reader{Data: data}
	for {
		f, wt, e := r.Next()
		if e == io.EOF {
			return name, nil
		}
		if e != nil {
			return name, e
		}
		switch f {
		case 1:
			name, e = r.StringVal()
		default:
			e = r.Skip(wt)
		}
		if e != nil {
			return name, e
		}
	}
}

// DecodeReqPlayerMoveState：字段号 1 playerId, 2 newState, 3 whenPosX, 4 whenPosY
func DecodeReqPlayerMoveState(data []byte) (m ResPlayerMoveState, err error) {
	r := &wire.Reader{Data: data}
	for {
		f, wt, e := r.Next()
		if e == io.EOF {
			return m, nil
		}
		if e != nil {
			return m, e
		}
		switch f {
		case 1:
			m.PlayerId, e = r.Int32Val()
		case 2:
			m.NewState, e = r.Int32Val()
		case 3:
			m.WhenPosX, e = r.Int32Val()
		case 4:
			m.WhenPosY, e = r.Int32Val()
		default:
			e = r.Skip(wt)
		}
		if e != nil {
			return m, e
		}
	}
}

// DecodeReqJoinRoom：字段号 1 playerId, 2 roomId（playerId 用会话 rid，忽略包内值）
func DecodeReqJoinRoom(data []byte) (roomId int32, err error) {
	r := &wire.Reader{Data: data}
	for {
		f, wt, e := r.Next()
		if e == io.EOF {
			return roomId, nil
		}
		if e != nil {
			return roomId, e
		}
		switch f {
		case 2:
			roomId, e = r.Int32Val()
		default:
			e = r.Skip(wt)
		}
		if e != nil {
			return roomId, e
		}
	}
}

// DecodeReqPlaceBuilding：字段号 1 type, 2 posX, 3 posY
func DecodeReqPlaceBuilding(data []byte) (typ, posX, posY int32, err error) {
	r := &wire.Reader{Data: data}
	for {
		f, wt, e := r.Next()
		if e == io.EOF {
			return typ, posX, posY, nil
		}
		if e != nil {
			return typ, posX, posY, e
		}
		switch f {
		case 1:
			typ, e = r.Int32Val()
		case 2:
			posX, e = r.Int32Val()
		case 3:
			posY, e = r.Int32Val()
		default:
			e = r.Skip(wt)
		}
		if e != nil {
			return typ, posX, posY, e
		}
	}
}

// DecodeReqAttack：字段号 1 targetRid
func DecodeReqAttack(data []byte) (targetRid int32, err error) {
	r := &wire.Reader{Data: data}
	for {
		f, wt, e := r.Next()
		if e == io.EOF {
			return targetRid, nil
		}
		if e != nil {
			return targetRid, e
		}
		switch f {
		case 1:
			targetRid, e = r.Int32Val()
		default:
			e = r.Skip(wt)
		}
		if e != nil {
			return targetRid, e
		}
	}
}

// decodeAnchor 解析「建筑锚点格」请求体：字段号 1 posX, 2 posY。
// 升级（1030）与拆除（1032）同构，共用这一份实现。
func decodeAnchor(data []byte) (posX, posY int32, err error) {
	r := &wire.Reader{Data: data}
	for {
		f, wt, e := r.Next()
		if e == io.EOF {
			return posX, posY, nil
		}
		if e != nil {
			return posX, posY, e
		}
		switch f {
		case 1:
			posX, e = r.Int32Val()
		case 2:
			posY, e = r.Int32Val()
		default:
			e = r.Skip(wt)
		}
		if e != nil {
			return posX, posY, e
		}
	}
}

// DecodeReqUpgradeBuilding：升级建筑（字段号 1 posX, 2 posY）
func DecodeReqUpgradeBuilding(data []byte) (posX, posY int32, err error) {
	return decodeAnchor(data)
}

// DecodeReqDemolishBuilding：拆除建筑（字段号 1 posX, 2 posY）
func DecodeReqDemolishBuilding(data []byte) (posX, posY int32, err error) {
	return decodeAnchor(data)
}

// DecodeReqAttackBuilding：字段号 1 posX, 2 posY
func DecodeReqAttackBuilding(data []byte) (posX, posY int32, err error) {
	r := &wire.Reader{Data: data}
	for {
		f, wt, e := r.Next()
		if e == io.EOF {
			return posX, posY, nil
		}
		if e != nil {
			return posX, posY, e
		}
		switch f {
		case 1:
			posX, e = r.Int32Val()
		case 2:
			posY, e = r.Int32Val()
		default:
			e = r.Skip(wt)
		}
		if e != nil {
			return posX, posY, e
		}
	}
}
