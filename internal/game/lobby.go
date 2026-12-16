package game

import (
	"log"

	"langrencun/internal/msg"
	"langrencun/internal/session"
)

// ---------------------------------------------------------------------------
// 登录 / 移动（等价 Java ReqLoginMessageHandler / ReqPlayerMoveStateMessageHandler）
// ---------------------------------------------------------------------------

// handleLogin 等价 ReqLoginMessageHandler + PlayerManager.registerPlayer：
// 建 Player（rid = 会话号），仅给本人回 1004
func (m *Manager) handleLogin(sess *session.Session, name string) {
	m.mu.Lock()
	m.players[sess.ID] = &Player{PlayerId: sess.ID, Name: name}
	m.mu.Unlock()
	m.sendTo(sess.ID, msg.IDResLogin, (&msg.ResLogin{
		Player: &msg.Player{Rid: sess.ID, Name: name},
	}).Encode())
	log.Printf("玩家rid=%d 登录 name=%s", sess.ID, name)
}

// handlePlayerMove 等价 playerMove：更新权威坐标，广播 1008 给除本人外的全房间。
// 房间不存在 / 非游戏中 → 静默返回（大厅里移动不广播）。
// 无回执请求，异步投递进房间 actor 即可。
func (m *Manager) handlePlayerMove(rid int32, mv msg.ResPlayerMoveState) {
	room := m.roomOf(rid)
	if room == nil {
		return
	}
	room.act(func() {
		if room.State != StatePlaying {
			return
		}
		if p := m.player(rid); p != nil {
			p.PoxX, p.PoxY, p.HasPox = mv.WhenPosX, mv.WhenPosY, true
		}
		body := (&msg.ResPlayerMoveState{
			PlayerId: rid,
			NewState: mv.NewState,
			WhenPosX: mv.WhenPosX,
			WhenPosY: mv.WhenPosY,
		}).Encode()
		m.broadcast(room, msg.IDResPlayerMoveState, body, rid)
	})
}
