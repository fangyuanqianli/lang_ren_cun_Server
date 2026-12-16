package game

import (
	"log"
	"math/rand"
	"sync"

	"langrencun/internal/session"
)

// Manager 全部业务入口（等价 Java GameManager + 各 Handler）。
//
// 并发模型（Go actor 风格，取代旧版全局互斥锁）：
//   - 每个房间一个 goroutine（Room.run），业务以闭包投递到 Room.queue 串行执行；
//     房间内全部状态（成员/座位/建筑/相位/狼人等）只被该 goroutine 读写，无锁。
//   - Manager.mu 只保护 players/rooms 两张索引表（短临界区）。
//   - 锁纪律：Handler 先在 Manager.mu 下做索引级校验并【释放锁】，再 act/actWait
//     进房间；房间闭包内可以短暂获取 Manager.mu，但绝不等待另一个房间。
type Manager struct {
	mu       sync.Mutex
	sessions *session.Registry
	players  map[int32]*Player // key = rid（在线玩家）
	rooms    map[int32]*Room   // key = roomId（活跃房间）
	daySec   int
	nightSec int

	// QuietUnknown 为 true 时不打印未注册消息日志（心跳 1001 客户端会周期发）
	QuietUnknown bool
}

func NewManager(reg *session.Registry, daySec, nightSec int) *Manager {
	return &Manager{
		sessions: reg,
		players:  make(map[int32]*Player),
		rooms:    make(map[int32]*Room),
		daySec:   daySec,
		nightSec: nightSec,
	}
}

// player / roomOf：索引表快捷查询（短临界区，可在任意 goroutine 调用）
func (m *Manager) player(rid int32) *Player {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.players[rid]
}

// roomOf 玩家当前所在房间（不在房返回 nil）
func (m *Manager) roomOf(rid int32) *Room {
	m.mu.Lock()
	defer m.mu.Unlock()
	p := m.players[rid]
	if p == nil {
		return nil
	}
	return m.rooms[p.RoomId]
}

// allocRoom 房间号 = 1000 + rand(990000)，撞号重试（GameManager.java L657-666）。
// 调用方必须持有 Manager.mu。
func (m *Manager) allocRoom() *Room {
	for i := 0; i < 1000000; i++ {
		id := int32(1000 + rand.Intn(990000))
		if _, taken := m.rooms[id]; !taken {
			room := newRoom(id)
			m.rooms[id] = room
			go room.run() // 启动房间 actor
			return room
		}
	}
	return newRoom(int32(rand.Intn(990000) + 1000))
}

// seatPlayer 取最小空闲座位入房（GameManager.java L641-654）。
// 注意 SeatMap 是 rid -> seat，判断座位占用要扫 value（对齐 Java containsValue）。
func (m *Manager) seatPlayer(room *Room, p *Player) {
	seat := int32(0)
	for {
		taken := false
		for _, s := range room.SeatMap {
			if s == seat {
				taken = true
				break
			}
		}
		if !taken {
			break
		}
		seat++
	}
	room.SeatMap[p.PlayerId] = seat
	room.Players = append(room.Players, p.PlayerId)
	m.mu.Lock()
	p.RoomId = room.RoomId
	m.mu.Unlock()
}

// leaveRoom 退房：移除成员、回 RoomId；倒计时被打断 → 回等待；空房销毁，否则广播 1013。
func (m *Manager) leaveRoom(room *Room, rid int32) {
	room.removeRid(rid)
	delete(room.SeatMap, rid)
	delete(room.ReadySet, rid)
	if room.State == StateCountdown {
		room.State = StateWaiting // delay 的开局任务醒来检查 state 后自动放弃
	}
	m.mu.Lock()
	if p := m.players[rid]; p != nil && p.RoomId == room.RoomId {
		p.RoomId = 0
	}
	empty := len(room.Players) == 0
	if empty {
		delete(m.rooms, room.RoomId) // 房间销毁，房间号可复用
	}
	m.mu.Unlock()
	if empty {
		room.destroy() // 取消 ctx，actor 本轮闭包结束后退出
		log.Printf("房间roomId=%d 已空,销毁", room.RoomId)
		return
	}
	m.roomUpdate(room)
}
