package game

import (
	"context"
	"time"

	"langrencun/internal/config"
)

// 经济系统（银币）：开局发放、建造扣费、矿脉每秒产出。
//
// 并发：矿脉产出循环只负责时间推进，真正的结算闭包投递进房间 actor 执行，
// 与昼夜循环同一套 ctx 生命周期（结算 finishGame 时 gameCancel 一起停）。

// mineTickInterval 矿脉产出结算间隔（每秒一次）
const mineTickInterval = time.Second

// mineLoop 矿脉产出循环：每 tick 把结算闭包投递进房间 actor。
// ctx 取消（结算/房间销毁）即退出。
func (m *Manager) mineLoop(room *Room, ctx context.Context) {
	t := time.NewTicker(mineTickInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if !room.act(func() { m.settleMines(room) }) {
				return
			}
		}
	}
}

// settleMines 结算一次矿脉产出（房间 actor 内）：每座完好矿脉给建造者 +MineIncome。
func (m *Manager) settleMines(room *Room) {
	if room.State != StatePlaying {
		return
	}
	// 同一玩家可能有多座矿脉，先按玩家汇总再一次下发
	income := make(map[int32]int32, len(room.Players))
	for _, b := range room.Buildings {
		if b.Type != BuildingMine {
			continue
		}
		key := buildingKey(b.PosX, b.PosY)
		if _, alive := room.BuildingHp[key]; !alive {
			continue // 已被摧毁（保险：摧毁时已从 Buildings 移出）
		}
		owner := room.BuildingOwner[key]
		if owner == 0 {
			continue
		}
		income[owner] += config.Income(b.Type, b.Level) // 产出按等级查配置表
	}
	for rid, amount := range income {
		p := m.player(rid)
		if p == nil {
			continue // 已离线，本 tick 产出作废
		}
		p.Silver += amount
		m.sendSilver(rid, amount)
	}
}

// grantStartSilver 开局发放（房间 actor 内）：每人 StartSilver 并同步给客户端
func (m *Manager) grantStartSilver(room *Room) {
	for _, rid := range room.Players {
		p := m.player(rid)
		if p == nil {
			continue
		}
		p.Silver = StartSilver
		m.sendSilver(rid, 0)
	}
}
