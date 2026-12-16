package game

import (
	"log"

	"langrencun/internal/msg"
	"langrencun/internal/session"
)

// 消息分发（等价 Java ProtoMessageAndHandlerPool + 各 Handler）。
// 心跳 1001 与 Java 一样不注册、直接丢弃。
// 同一玩家的请求天然按连接收包顺序串行进入（每连接一个读 goroutine）。
func (m *Manager) Dispatch(sess *session.Session, msgID int32, body []byte) {
	switch msgID {
	case msg.IDReqLogin:
		name, err := msg.DecodeReqLogin(body)
		if err != nil {
			log.Printf("[warn] 登录包解析失败 rid=%d: %v", sess.ID, err)
			return
		}
		m.handleLogin(sess, name)
	case msg.IDReqPlayerMoveState:
		mv, err := msg.DecodeReqPlayerMoveState(body)
		if err != nil {
			return
		}
		m.handlePlayerMove(sess.ID, mv)
	case msg.IDReqCreateRoom:
		m.handleCreateRoom(sess.ID)
	case msg.IDReqJoinRoom:
		roomId, err := msg.DecodeReqJoinRoom(body)
		if err != nil {
			return
		}
		m.handleJoinRoom(sess.ID, roomId)
	case msg.IDReqLeaveRoom:
		m.handleLeaveRoom(sess.ID)
	case msg.IDReqReady:
		m.handleSetReady(sess.ID)
	case msg.IDReqPlaceBuilding:
		typ, posX, posY, err := msg.DecodeReqPlaceBuilding(body)
		if err != nil {
			return
		}
		m.handlePlaceBuilding(sess.ID, typ, posX, posY)
	case msg.IDReqUpgradeBuilding:
		posX, posY, err := msg.DecodeReqUpgradeBuilding(body)
		if err != nil {
			return
		}
		m.handleUpgradeBuilding(sess.ID, posX, posY)
	case msg.IDReqDemolishBuilding:
		posX, posY, err := msg.DecodeReqDemolishBuilding(body)
		if err != nil {
			return
		}
		m.handleDemolishBuilding(sess.ID, posX, posY)
	case msg.IDReqAttack:
		targetRid, err := msg.DecodeReqAttack(body)
		if err != nil {
			return
		}
		m.handleWerewolfAttack(sess.ID, targetRid)
	case msg.IDReqAttackBuilding:
		posX, posY, err := msg.DecodeReqAttackBuilding(body)
		if err != nil {
			return
		}
		m.handleAttackBuilding(sess.ID, posX, posY)
	case msg.IDReqPlayerDied:
		m.handlePlayerDied(sess.ID) // Java：包内 playerId 被忽略，用会话 rid
	default:
		if !m.QuietUnknown {
			log.Printf("[warn] 未注册的消息 id=%d(%s)，丢弃", msgID, msg.Name(msgID))
		}
	}
}

// OnDisconnected 断线清理：移除玩家索引 → 从房间移除（含倒计时打断/销毁空房）→ 移除会话
func (m *Manager) OnDisconnected(rid int32) {
	m.mu.Lock()
	p := m.players[rid]
	var room *Room
	if p != nil {
		delete(m.players, rid)
		room = m.rooms[p.RoomId]
	}
	m.mu.Unlock()
	m.sessions.Remove(rid)
	if room != nil {
		// 房间可能已被其他成员的退房销毁，actWait 返回 false 直接忽略
		room.actWait(func() { m.leaveRoom(room, rid) })
	}
}
