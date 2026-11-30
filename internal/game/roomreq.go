package game

import (
	"log"

	"langrencun/internal/msg"
)

// ---------------------------------------------------------------------------
// 建房 / 加入（等价 Java createRoom / joinRoom）
// ---------------------------------------------------------------------------

// handleCreateRoom 等价 createRoom：仅本人回 1010（房间只有自己，无需广播）
func (m *Manager) handleCreateRoom(rid int32) {
	// 索引级校验（短临界区，不进房间）
	m.mu.Lock()
	p := m.players[rid]
	inRoom := p != nil && p.RoomId != 0
	m.mu.Unlock()
	if p == nil {
		m.sendError(rid, msg.IDResCreateRoom, CodeNotLogin)
		return
	}
	if inRoom {
		m.sendError(rid, msg.IDResCreateRoom, CodeInOtherRoom)
		return
	}
	m.mu.Lock()
	room := m.allocRoom()
	m.mu.Unlock()
	log.Printf("房间创建成功 roomId=%d 房主rid=%d", room.RoomId, rid)
	room.actWait(func() {
		m.seatPlayer(room, p)
		m.sendTo(rid, msg.IDResCreateRoom, (&msg.CodeRoom{Code: CodeOK, Room: m.buildRoomInfo(room)}).Encode())
	})
}

// handleJoinRoom 等价 joinRoom：成功后广播 1013（含新人）并给本人回 1012。
// 房间状态/人数校验在房间 actor 内做（那是 actor 持有的状态）。
func (m *Manager) handleJoinRoom(rid int32, roomId int32) {
	// 索引级校验
	m.mu.Lock()
	p := m.players[rid]
	curRoom := int32(0)
	if p != nil {
		curRoom = p.RoomId
	}
	var target *Room
	if roomId > 0 {
		target = m.rooms[roomId]
	}
	m.mu.Unlock()

	if p == nil {
		m.sendError(rid, msg.IDResJoinRoom, CodeNotLogin)
		return
	}
	if roomId <= 0 {
		m.sendError(rid, msg.IDResJoinRoom, CodeParam)
		return
	}
	if curRoom == roomId {
		// 幂等：已在目标房间，返回快照但不广播（GameManager.java L74-77）
		if target != nil {
			room := target
			room.actWait(func() {
				m.sendTo(rid, msg.IDResJoinRoom, (&msg.CodeRoom{Code: CodeOK, Room: m.buildRoomInfo(room)}).Encode())
			})
		} else {
			m.sendTo(rid, msg.IDResJoinRoom, (&msg.CodeRoom{Code: CodeOK}).Encode())
		}
		return
	}
	if curRoom != 0 {
		m.sendError(rid, msg.IDResJoinRoom, CodeInOtherRoom)
		return
	}
	if target == nil {
		m.sendError(rid, msg.IDResJoinRoom, CodeRoomNotExist)
		return
	}
	// 成员/状态校验与入座在目标房间 actor 内完成
	room := target
	room.actWait(func() {
		if room.State != StateWaiting {
			m.sendError(rid, msg.IDResJoinRoom, CodeGameStarted)
			return
		}
		if len(room.Players) >= MaxPlayers {
			m.sendError(rid, msg.IDResJoinRoom, CodeRoomFull)
			return
		}
		m.seatPlayer(room, p)
		log.Printf("玩家rid=%d 加入房间roomId=%d seat=%d", rid, room.RoomId, room.SeatMap[rid])
		m.roomUpdate(room) // 先广播（含新人）
		m.sendTo(rid, msg.IDResJoinRoom, (&msg.CodeRoom{Code: CodeOK, Room: m.buildRoomInfo(room)}).Encode())
	})
}
