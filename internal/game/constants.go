package game

import (
	"math"

	"langrencun/internal/config"
)

// 常量与 Java 版 Room.java / GameManager.java / Player.java 一一对应

// 错误码（GameManager.java L23-32）
const (
	CodeOK           = 0 // 成功
	CodeRoomNotExist = 1 // 房间不存在（werewolfAttack 也复用为"目标不在房内"）
	CodeRoomFull     = 2 // 房间已满
	CodeInOtherRoom  = 3 // 已在其他房间中
	CodeNotLogin     = 4 // 登录状态失效
	CodeParam        = 5 // 请求参数错误
	CodeGameStarted  = 6 // 游戏已开始，无法加入 / 状态不符
	CodeNotWerewolf  = 7 // 你不是狼人
	CodeIsWerewolf   = 8 // 狼人不能建造
	CodeTooFar       = 9  // 目标太远
	CodeNoSilver     = 10 // 银币不足
	CodeMaxLevel     = 11 // 建筑已满级
	CodeNoBuilding   = 12 // 建筑不存在
	CodeNotOwner     = 13 // 只能拆除自己建造的建筑
)

// ErrorText 错误码文案（GameManager.java L668-681）
func ErrorText(code int32) string {
	switch code {
	case CodeRoomNotExist:
		return "房间不存在,请检查房间号"
	case CodeRoomFull:
		return "房间已满(8人)"
	case CodeInOtherRoom:
		return "你已在其他房间中"
	case CodeNotLogin:
		return "登录状态失效,请重新进入"
	case CodeParam:
		return "请求参数错误"
	case CodeGameStarted:
		return "游戏已开始,无法加入"
	case CodeNotWerewolf:
		return "你不是狼人"
	case CodeIsWerewolf:
		return "狼人不能建造或改造建筑"
	case CodeTooFar:
		return "目标太远"
	case CodeNoSilver:
		return "银币不足"
	case CodeMaxLevel:
		return "建筑已达最高等级"
	case CodeNoBuilding:
		return "建筑不存在"
	case CodeNotOwner:
		return "只能拆除自己建造的建筑"
	default:
		return "未知错误"
	}
}

// 房间状态机（Room.java L24-26）
const (
	StateWaiting   = 0 // 等待准备
	StateCountdown = 1 // 开局倒计时
	StatePlaying   = 2 // 游戏中
)

const (
	MaxPlayers            = 8   // Room.MAX_PLAYERS
	StartCountdownSeconds = 3   // Room.START_COUNTDOWN_SECONDS
	MaxHP                 = 5   // Player.MAX_HP
	Map01                 = 1   // GameManager.MAP01
	AttackDamage          = 1   // Room.ATTACK_DAMAGE（狼人爪击对人）
	AttackRange           = 3.0 // Room.ATTACK_RANGE（协议坐标直接算距离）
	CampVillager          = 0   // Room.CAMP_VILLAGER
	CampWerewolf          = 1   // Room.CAMP_WEREWOLF
	BuildingDamage        = 2   // Room.BUILDING_DAMAGE
	BuildingAttackRange   = 3.5 // Room.BUILDING_ATTACK_RANGE
)

// 建筑类型（与客户端 Player3D.BUILD_* 一致）
const (
	BuildingWall   = 0 // 木墙
	BuildingTurret = 1 // 炮塔
	BuildingMine   = 2 // 矿脉：每秒给建造者 +MineIncome 银币
)

// StartSilver 每局开始时每人发放的银币（经济系统唯一保留在代码里的数值）
const StartSilver = 50

// 建筑数值（造价 / 血量 / 占格 / 炮塔攻击 / 矿脉产出 / 客户端表现）
// 全部来自 Excel 配置表：config/buildings.xlsx → internal/config.Table。
// 改数值请编辑 Excel 后执行 go run ./cmd/configgen（会同时生成服务端 Go 与客户端 JSON）。
// 这里只保留跨等级通用的规则参数。

func buildingMaxHP(typ, level int32) int32 {
	return config.MaxHp(typ, level)
}

func buildingCells(typ, level int32) [2]int32 {
	x, z := config.Footprint(typ, level)
	return [2]int32{x, z}
}

// SpawnPoints 出生点表：下标 = 座位 0~7，协议 2D 坐标（客户端映射为世界 (x, 地面, -y)）
// GameManager.java L40-42
var SpawnPoints = [8][2]int32{
	{0, 10}, // seat 0
	{0, 8},  // seat 1
	{0, 6},  // seat 2
	{2, 10}, // seat 3
	{2, 8},  // seat 4
	{2, 6},  // seat 5
	{-2, 8}, // seat 6
	{-1, 7}, // seat 7
}

// WolfSpawn 第一次入夜狼人传送点（SpawnPoint9），GameManager.java L44
var WolfSpawn = [2]int32{0, 8}

// MoveStateTeleport 服务器产生的 newState=2 = 传送
const MoveStateTeleport = 2

// distanceToBuilding 玩家世界坐标 (x, z) 到建筑占格矩形的距离（0 = 贴着/站在建筑上）。
// 建筑锚点格覆盖 x∈[posX, posX+w]、z∈[posY, posY+h]，1 格 = 1 米。
// 注意坐标约定：建筑用格坐标 (x, z)，玩家上报用 (x, -z)，调用方必须先把玩家的 y 还原成 z。
func distanceToBuilding(worldX, worldZ float64, posX, posY, typ, level int32) float64 {
	size := buildingCells(typ, level)
	minX, maxX := float64(posX), float64(posX)+float64(size[0])
	minZ, maxZ := float64(posY), float64(posY)+float64(size[1])
	dx := maxF(0, maxF(minX-worldX, worldX-maxX))
	dz := maxF(0, maxF(minZ-worldZ, worldZ-maxZ))
	return sqrt(dx*dx + dz*dz)
}

func maxF(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

func sqrt(v float64) float64 {
	return math.Sqrt(v)
}
