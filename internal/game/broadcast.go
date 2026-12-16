package game

import (
	"log"
	"sort"

	"langrencun/internal/msg"
)

// 房间快照与下发辅助。这些方法读取房间状态，应在房间 actor 内调用；
// 下发本身线程安全（ws.Conn 写侧自带锁）。

// buildRoomInfo 房间快照：players 按 seat 升序，离线玩家跳过（GameManager.java L606-638）
func (m *Manager) buildRoomInfo(room *Room) *msg.RoomInfo {
	type entry struct {
		rid  int32
		seat int32
	}
	list := make([]entry, 0, len(room.Players))
	for _, rid := range room.Players {
		p := m.player(rid)
		if p == nil {
			continue
		}
		seat, ok := room.SeatMap[rid]
		if !ok {
			seat = 0
		}
		list = append(list, entry{rid, seat})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].seat < list[j].seat })
	info := &msg.RoomInfo{RoomId: room.RoomId, MaxPlayers: MaxPlayers, State: room.State}
	for _, e := range list {
		p := m.player(e.rid)
		info.Players = append(info.Players, &msg.RoomPlayer{
			Rid: e.rid, Name: p.Name, Seat: e.seat, Ready: room.ReadySet[e.rid],
		})
	}
	return info
}

// roomUpdate 全房间广播 1013
func (m *Manager) roomUpdate(room *Room) {
	m.broadcast(room, msg.IDResRoomUpdate, (&msg.ResRoomUpdate{Room: m.buildRoomInfo(room)}).Encode(), 0)
}

// broadcast 房间广播；excludeRid != 0 时跳过该玩家（玩家主动移动 = 除本人）
func (m *Manager) broadcast(room *Room, msgID int32, body []byte, excludeRid int32) {
	for _, rid := range room.Players {
		if rid == excludeRid {
			continue
		}
		m.sendTo(rid, msgID, body)
	}
}

// sendTo 按 rid 下发；不在线则丢（等价 Java SessionManager.sendMessage）
func (m *Manager) sendTo(rid int32, msgID int32, body []byte) {
	sess, ok := m.sessions.Get(rid)
	if !ok {
		log.Printf("[warn] 玩家rid=%d 不在线，丢弃 id=%d(%s)", rid, msgID, msg.Name(msgID))
		return
	}
	sess.Send(msgID, body)
}

// sendError 发 code+msg 错误响应（ResCreateRoom/ResJoinRoom/ResReady 同构）
func (m *Manager) sendError(rid int32, msgID int32, code int32) {
	m.sendTo(rid, msgID, (&msg.CodeRoom{Code: code, Msg: ErrorText(code)}).Encode())
}

// sendSilver 下发玩家最新银币余额；delta 为本次变化量（仅用于客户端飘字，可为 0）
func (m *Manager) sendSilver(rid int32, delta int32) {
	p := m.player(rid)
	if p == nil {
		return
	}
	m.sendTo(rid, msg.IDResSilverUpdate, (&msg.ResSilverUpdate{
		PlayerId: rid,
		Silver:   p.Silver,
		Delta:    delta,
	}).Encode())
}

// rejectBuild 建造被拒绝：带锚点回给客户端，客户端据此移除本地乐观建造的那座建筑。
// 同时补发一次余额，校正客户端本地乐观扣费（拒绝时余额并未变化）。
func (m *Manager) rejectBuild(rid int32, posX, posY int32, code int32) {
	m.sendTo(rid, msg.IDResBuildRejected, (&msg.ResBuildRejected{
		Code: code,
		PosX: posX,
		PosY: posY,
		Msg:  ErrorText(code),
	}).Encode())
	m.sendSilver(rid, 0)
}

// rejectUpgrade 升级被拒绝（满级/银币不足/建筑不存在/狼人）：只回发起者，客户端提示原因。
func (m *Manager) rejectUpgrade(rid int32, posX, posY int32, code int32) {
	m.sendTo(rid, msg.IDResBuildingUpgraded, (&msg.ResBuildingUpgraded{
		Code: code,
		PosX: posX,
		PosY: posY,
		Msg:  ErrorText(code),
	}).Encode())
	m.sendSilver(rid, 0)
}

// rejectDemolish 拆除被拒绝（建筑不存在/狼人/不是自己的建筑）：只回发起者。
func (m *Manager) rejectDemolish(rid int32, posX, posY int32, code int32) {
	m.sendTo(rid, msg.IDResBuildingDemolished, (&msg.ResBuildingDemolished{
		Code: code,
		PosX: posX,
		PosY: posY,
		Msg:  ErrorText(code),
	}).Encode())
	m.sendSilver(rid, 0)
}
