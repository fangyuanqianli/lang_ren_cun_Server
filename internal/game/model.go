package game

import "context"

// Player 对应 Java com.fy.player.Player
// 并发约定：RoomId 由 Manager.mu 保护；其余字段只允许所在房间的 actor goroutine 读写
type Player struct {
	PlayerId int32  // rid
	RoomId   int32  // 0 = 不在房间（Manager.mu 保护）
	Name     string // 登录时写入，之后只读
	PoxX     int32  // 权威坐标 x（协议坐标）
	PoxY     int32  // 权威坐标 y（协议坐标 y = 客户端世界 -z）
	HasPox   bool   // Java 里 pox 为对象，null 表示从未上报
	LostHp   int32  // 已损失血量；剩余 = MaxHP - LostHp
	Silver   int32  // 银币余额：开局 StartSilver，建造扣费，矿脉每秒产出
}

// Building 对应 PlayerMessage.BuildingBean
type Building struct {
	Type  int32
	PosX  int32 // 锚点格 x
	PosY  int32 // 锚点格 y（格坐标 = 客户端世界 z）
	Level int32 // 等级：放置时为 1，升级在配置表范围内递增
}

// Room 对应 Java com.fy.room.Room。
// 并发约定：除 RoomId 索引外，全部对局/成员字段只允许房间 actor goroutine
// （Room.run 执行的业务闭包）读写——actor 保证串行，所以这些字段都无需加锁。
type Room struct {
	RoomId      int32
	Players     []int32          // rid 列表（加入顺序）
	SeatMap     map[int32]int32  // rid -> seat(0~7)
	ReadySet    map[int32]bool   // 已点击准备
	State       int32            // StateWaiting / StateCountdown / StatePlaying
	Buildings   []Building       // 开局快照 + 游戏内放置
	BuildingHp  map[string]int32 // key = "posX,posY" -> 剩余血量
	// BuildingOwner 建造者归属：key = "posX,posY" -> rid。矿脉每秒产出按它入账
	BuildingOwner map[string]int32
	DeadSet     map[int32]bool   // 本局已阵亡
	Phase       int32            // 0=白天 1=黑夜
	WerewolfRid int32            // 0 = 尚未选出

	// —— actor 机制（见 actor.go）——
	queue chan func() // 业务事件队列：所有房间状态的修改都排到这里串行执行

	ctx    context.Context // 房间生命周期：空房销毁时取消
	cancel context.CancelFunc

	gameCtx    context.Context    // 当前对局生命周期：startGame 创建
	gameCancel context.CancelFunc // 结算时取消，昼夜循环凭它退出（取代 Java gameEpoch 轮询）

	destroyed bool // 仅 actor goroutine 读写
}

func newRoom(roomId int32) *Room {
	ctx, cancel := context.WithCancel(context.Background())
	return &Room{
		RoomId:     roomId,
		SeatMap:    make(map[int32]int32),
		ReadySet:   make(map[int32]bool),
		BuildingHp:    make(map[string]int32),
		BuildingOwner: make(map[string]int32),
		DeadSet:       make(map[int32]bool),
		State:      StateWaiting,
		queue:      make(chan func(), roomQueueBuffer),
		ctx:        ctx,
		cancel:     cancel,
	}
}

// containsRid 房间成员判断（actor 内）
func (r *Room) containsRid(rid int32) bool {
	for _, v := range r.Players {
		if v == rid {
			return true
		}
	}
	return false
}

// removeRid 从成员表移除（actor 内）
func (r *Room) removeRid(rid int32) {
	for i, v := range r.Players {
		if v == rid {
			r.Players = append(r.Players[:i], r.Players[i+1:]...)
			return
		}
	}
}
