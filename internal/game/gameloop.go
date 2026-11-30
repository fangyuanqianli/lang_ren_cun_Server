package game

import (
	"context"
	"log"
	"math"
	"math/rand"
	"time"

	"langrencun/internal/msg"
)

// 开局 / 昼夜循环 / 狼人爪击玩家（等价 Java GameManager 游戏内逻辑）。
// 昼夜循环与倒计时全部用 context 取消 + timer/select，取代 Java daemon 线程的
// "sleep + 轮询 state/epoch" 写法；房间闭包内改状态，循环只负责时间推进。

func maxInt32(a, b int32) int32 {
	if a > b {
		return a
	}
	return b
}

func min(a, b int32) int32 {
	if a < b {
		return a
	}
	return b
}

// startGame 在房间 actor 内调用：置游戏中、清标记、按座位定出生点、逐人发 1005、启昼夜循环
func (m *Manager) startGame(room *Room) {
	room.State = StatePlaying
	room.ReadySet = make(map[int32]bool)
	room.DeadSet = make(map[int32]bool)
	log.Printf("房间roomId=%d 进入游戏,人数=%d", room.RoomId, len(room.Players))

	for _, rid := range room.Players {
		if p := m.player(rid); p != nil {
			seat, ok := room.SeatMap[rid]
			if !ok {
				seat = 0
			}
			sp := SpawnPoints[min(seat, int32(len(SpawnPoints)-1))]
			p.PoxX, p.PoxY, p.HasPox = sp[0], sp[1], true
			p.Silver = StartSilver // 开局发放：必须早于 1005（快照里带 silver）
		}
	}
	for _, rid := range room.Players {
		if p := m.player(rid); p != nil {
			m.sendTo(rid, msg.IDResJoinGame, m.buildJoinGame(room, p).Encode())
		}
	}
	// 启动新的对局生命周期；上一局的 ctx 理论上已由结算取消，这里兜底
	if room.gameCancel != nil {
		room.gameCancel()
	}
	room.gameCtx, room.gameCancel = context.WithCancel(room.ctx)
	// 经济：开局每人发 StartSilver 并同步余额，随后启动矿脉每秒产出循环
	m.grantStartSilver(room)
	go m.mineLoop(room, room.gameCtx)
	go m.dayNightLoop(room, room.gameCtx)
}

// buildJoinGame 开局快照（本人视角）
func (m *Manager) buildJoinGame(room *Room, self *Player) *msg.ResJoinGame {
	out := &msg.ResJoinGame{MapId: Map01, Silver: self.Silver}
	selfSeat, ok := room.SeatMap[self.PlayerId]
	if !ok {
		selfSeat = 0
	}
	sp := SpawnPoints[min(selfSeat, int32(len(SpawnPoints)-1))]
	out.Player = &msg.Player{Rid: self.PlayerId, Name: self.Name, InitPosX: sp[0], InitPosY: sp[1]}
	for _, rid := range room.Players {
		p2 := m.player(rid)
		if p2 == nil {
			continue
		}
		s2, ok := room.SeatMap[rid]
		if !ok {
			s2 = 0
		}
		sp2 := SpawnPoints[min(s2, int32(len(SpawnPoints)-1))]
		out.Players = append(out.Players, &msg.Player{Rid: rid, Name: p2.Name, InitPosX: sp2[0], InitPosY: sp2[1]})
	}
	for _, b := range room.Buildings {
		out.Buildings = append(out.Buildings, &msg.Building{
			Type: b.Type, PosX: b.PosX, PosY: b.PosY, Level: b.Level,
			OwnerRid: room.BuildingOwner[buildingKey(b.PosX, b.PosY)],
		})
	}
	return out
}

// dayNightLoop 昼夜循环：白天 N 秒（不发消息）→ 入夜（选狼/传送/1021）→ 夜 N 秒 → 天亮（1021）→ 循环。
// ctx 取消（结算/销毁）即退出——不再需要 Java 版的 gameEpoch 轮询。
func (m *Manager) dayNightLoop(room *Room, ctx context.Context) {
	log.Printf("房间roomId=%d 游戏主循环启动 day=%ds night=%ds", room.RoomId, m.daySec, m.nightSec)
	if !waitTimer(ctx, time.Duration(m.daySec)*time.Second) {
		return
	}
	for {
		if !room.act(func() { m.enterNight(room) }) {
			return
		}
		if !waitTimer(ctx, time.Duration(m.nightSec)*time.Second) {
			return
		}
		if !room.act(func() { m.enterDay(room) }) {
			return
		}
		if !waitTimer(ctx, time.Duration(m.daySec)*time.Second) {
			return
		}
	}
}

// enterNight 入夜（房间 actor 内）：第一夜选狼人并传送，后续夜晚仅广播 1021 相位。
// 传送只在狼人第一次出现时发生——狼人此后自由移动，每晚被拉回出生点是错误行为。
func (m *Manager) enterNight(room *Room) {
	if room.State != StatePlaying {
		return // 对局已结束，相位广播作废
	}
	room.Phase = 1
	wolfRid := room.WerewolfRid
	if wolfRid == 0 && len(room.Players) > 0 {
		wolfRid = room.Players[rand.Intn(len(room.Players))]
		room.WerewolfRid = wolfRid
		if p := m.player(wolfRid); p != nil {
			p.PoxX, p.PoxY, p.HasPox = WolfSpawn[0], WolfSpawn[1], true
		}
		log.Printf("房间roomId=%d 第一个夜晚:玩家rid=%d 成为狼人,传送回出生点(%d, %d)",
			room.RoomId, wolfRid, WolfSpawn[0], WolfSpawn[1])
		m.broadcast(room, msg.IDResPlayerMoveState, (&msg.ResPlayerMoveState{
			PlayerId: wolfRid,
			NewState: MoveStateTeleport,
			WhenPosX: WolfSpawn[0],
			WhenPosY: WolfSpawn[1],
		}).Encode(), 0)
	}
	m.broadcast(room, msg.IDResPhaseChange, (&msg.ResPhaseChange{Phase: 1, WerewolfRid: wolfRid}).Encode(), 0)
}

// enterDay 天亮（房间 actor 内）
func (m *Manager) enterDay(room *Room) {
	if room.State != StatePlaying {
		return
	}
	room.Phase = 0
	m.broadcast(room, msg.IDResPhaseChange, (&msg.ResPhaseChange{Phase: 0}).Encode(), 0)
}

// handleWerewolfAttack 等价 werewolfAttack：协议坐标直接算距离（对人不做 y=-z 换算）
func (m *Manager) handleWerewolfAttack(rid, targetRid int32) {
	attacker := m.player(rid)
	room := m.roomOf(rid)
	if attacker == nil || room == nil {
		return
	}
	room.act(func() {
		if room.State != StatePlaying {
			return
		}
		if room.WerewolfRid != rid {
			return // code 7：你不是狼人（静默丢弃）
		}
		target := m.player(targetRid)
		if target == nil || !room.containsRid(targetRid) {
			return // code 1（借用房间不存在码）
		}
		distance := 1.0e9
		if attacker.HasPox && target.HasPox {
			dx := float64(attacker.PoxX - target.PoxX)
			dy := float64(attacker.PoxY - target.PoxY)
			distance = math.Sqrt(dx*dx + dy*dy)
		}
		if distance > AttackRange {
			return // code 9：目标太远（静默丢弃）
		}
		remainHp := maxInt32(0, MaxHP-target.LostHp-AttackDamage)
		target.LostHp += AttackDamage
		m.broadcast(room, msg.IDResPlayerAttacked, (&msg.ResPlayerAttacked{
			AttackerRid: rid,
			TargetRid:   targetRid,
			Damage:      AttackDamage,
			Hp:          remainHp,
		}).Encode(), 0)
		log.Printf("房间roomId=%d 狼人rid=%d 爪击rid=%d，剩余血量=%d", room.RoomId, rid, targetRid, remainHp)
		if remainHp <= 0 {
			m.handleDeath(room, targetRid)
		}
	})
}
