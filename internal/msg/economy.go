package msg

import "langrencun/internal/wire"

// ---------------------------------------------------------------------------
// 经济（银币）。字段号与 proto/PlayerMessage.proto 一致
// ---------------------------------------------------------------------------

// ResSilverUpdate 字段号：1 playerId, 2 silver, 3 delta
// delta 为本次变化量（建造为负、矿脉产出为正、开局发放为 0），仅用于客户端飘字
type ResSilverUpdate struct {
	PlayerId int32
	Silver   int32
	Delta    int32
}

func (m *ResSilverUpdate) Encode() []byte {
	var w wire.Writer
	w.Int32(1, m.PlayerId)
	w.Int32(2, m.Silver)
	w.Int32(3, m.Delta)
	return w.Buf
}

// ResBuildRejected 字段号：1 code, 2 posX, 3 posY, 4 msg
// posX/posY 是客户端上报的建筑锚点格：客户端据此移除本地乐观建造的那座建筑
type ResBuildRejected struct {
	Code int32
	PosX int32
	PosY int32
	Msg  string
}

func (m *ResBuildRejected) Encode() []byte {
	var w wire.Writer
	w.Int32(1, m.Code)
	w.Int32(2, m.PosX)
	w.Int32(3, m.PosY)
	w.String(4, m.Msg)
	return w.Buf
}

// ResBuildingUpgraded 字段号：1 code, 2 posX, 3 posY, 4 type, 5 level, 6 hp, 7 maxHp, 8 cost, 9 msg
// code=0 表示升级成功（全房间广播）；否则只回发起者，带错误码与文案。
// 客户端按 (posX,posY) 锚点定位本地建筑，应用新等级（缩放/染色/血量上限）。
type ResBuildingUpgraded struct {
	Code  int32
	PosX  int32
	PosY  int32
	Type  int32
	Level int32
	Hp    int32
	MaxHp int32
	Cost  int32
	Msg   string
}

func (m *ResBuildingUpgraded) Encode() []byte {
	var w wire.Writer
	w.Int32(1, m.Code)
	w.Int32(2, m.PosX)
	w.Int32(3, m.PosY)
	w.Int32(4, m.Type)
	w.Int32(5, m.Level)
	w.Int32(6, m.Hp)
	w.Int32(7, m.MaxHp)
	w.Int32(8, m.Cost)
	w.String(9, m.Msg)
	return w.Buf
}

// ResBuildingDemolished 字段号：1 code, 2 posX, 3 posY, 4 type, 5 level, 6 msg
// code=0 表示拆除成功（全房间广播，客户端按锚点移除本地建筑并释放占格）；
// 否则只回发起者：8=狼人不能拆、12=建筑不存在、13=不是自己的建筑。
// 拆除不退还银币，所以没有金额字段。
type ResBuildingDemolished struct {
	Code  int32
	PosX  int32
	PosY  int32
	Type  int32
	Level int32
	Msg   string
}

func (m *ResBuildingDemolished) Encode() []byte {
	var w wire.Writer
	w.Int32(1, m.Code)
	w.Int32(2, m.PosX)
	w.Int32(3, m.PosY)
	w.Int32(4, m.Type)
	w.Int32(5, m.Level)
	w.String(6, m.Msg)
	return w.Buf
}
