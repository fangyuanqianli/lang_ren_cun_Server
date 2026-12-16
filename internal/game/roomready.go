package game

import (
	"log"
	"time"

	"langrencun/internal/msg"
)

// ---------------------------------------------------------------------------
// 退房 / 准备（等价 Java ReqLeaveRoomMessageHandler / ReqReadyMessageHandler）
// ---------------------------------------------------------------------------

// handleLeaveRoom 等价 ReqLeaveRoomMessageHandler：未在房 = code 0 幂等成功
func (m *Manager) handleLeaveRoom(rid int32) {
	m.mu.Lock()
	p := m.players[rid]
	var room *Room
	inRoom := false
	if p != nil {
		inRoom = p.RoomId != 0
		room = m.rooms[p.RoomId]
	}
	m.mu.Unlock()

	if p == nil {
		m.sendTo(rid, msg.IDResLeaveRoom, (&msg.ResLeaveRoom{Code: CodeNotLogin, Msg: ErrorText(CodeNotLogin)}).Encode())
		return
	}
	if inRoom && room != nil {
		room.actWait(func() { m.leaveRoom(room, rid) })
	}
	// Java 语义：退出流程完成后一律回 code 0
	m.sendTo(rid, msg.IDResLeaveRoom, (&msg.ResLeaveRoom{Code: CodeOK}).Encode())
}

// handleSetReady 等价 setReady + startCountdown：成功后广播 1013（含本人），
// 本人另收 1017（双包与 Java 一致）；全员就绪 → 置倒计时态、广播 1018、投递延迟开局任务
func (m *Manager) handleSetReady(rid int32) {
	m.mu.Lock()
	p := m.players[rid]
	var room *Room
	inRoom := false
	if p != nil {
		inRoom = p.RoomId != 0
		room = m.rooms[p.RoomId]
	}
	m.mu.Unlock()

	if p == nil {
		m.sendError(rid, msg.IDResReady, CodeNotLogin)
		return
	}
	if !inRoom || room == nil {
		m.sendError(rid, msg.IDResReady, CodeRoomNotExist)
		return
	}
	room.actWait(func() {
		if room.State != StateWaiting {
			m.sendError(rid, msg.IDResReady, CodeGameStarted)
			return
		}
		room.ReadySet[rid] = true
		log.Printf("玩家rid=%d 准备,房间roomId=%d %d/%d",
			rid, room.RoomId, len(room.ReadySet), len(room.Players))
		m.roomUpdate(room) // state 仍为 WAITING 时的快照
		if m.readyAll(room) {
			room.State = StateCountdown
			m.broadcast(room, msg.IDResGameStartCountdown, (&msg.ResGameStartCountdown{
				Seconds: StartCountdownSeconds,
				Room:    m.buildRoomInfo(room),
			}).Encode(), 0)
			log.Printf("房间roomId=%d 全员就绪,%d秒后开始游戏", room.RoomId, StartCountdownSeconds)
			room.delay(StartCountdownSeconds*time.Second, func() { m.startIfCountdown(room) })
		}
		// 与 Java 一致：1017 快照在 startCountdown 之后构建（可能 state=1）
		m.sendTo(rid, msg.IDResReady, (&msg.CodeRoom{Code: CodeOK, Room: m.buildRoomInfo(room)}).Encode())
	})
}

// readyAll readySet ⊇ players
func (m *Manager) readyAll(room *Room) bool {
	for _, rid := range room.Players {
		if !room.ReadySet[rid] {
			return false
		}
	}
	return len(room.Players) > 0
}

// startIfCountdown 延迟任务：3 秒后仍未被打断（有人退出会把状态回退到等待）才开局
func (m *Manager) startIfCountdown(room *Room) {
	if room.State != StateCountdown {
		return
	}
	m.startGame(room)
}
