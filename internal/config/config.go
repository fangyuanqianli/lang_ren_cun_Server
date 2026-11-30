// Package config 是建筑数值配置的查询层。
//
// 数据来源：config/buildings.xlsx（Excel 维护）→ cmd/configgen 生成 buildings_gen.go 的 Table。
// 本文件只提供查询 API，不含任何数值，改数值不要改这里。
//
// 设计要点：所有查询对非法输入都返回「合理兜底」（未知类型按第一条配置、越界等级按 1 级），
// 这样协议被塞脏数据也不会让服务器 panic。
package config

// Level 一条「建筑 × 等级」配置
type Level struct {
	ID             int32   // 建筑类型，与协议 type 一致
	Code           string  // 英文标识（wall / turret / mine）
	Name           string  // 显示名
	Level          int32   // 等级，从 1 开始
	MaxHp          int32   // 该等级血量上限
	UpgradeCost    int32   // 升到该等级花费；Level 1 即建造造价
	FootprintX     int32   // 占格 x（1 格 = 1 米）
	FootprintZ     int32   // 占格 z
	AttackDamage   int32   // 炮塔单发伤害（0 = 该建筑不攻击）
	AttackRange    float64 // 炮塔射程（米）
	AttackInterval float64 // 炮塔射击间隔（秒）
	IncomePerSec   int32   // 矿脉每秒产出银币
	VisualScale    float64 // 客户端视觉缩放
	TintHex        string  // 客户端染色（#RRGGBB）
	Note           string  // 备注
}

type index struct {
	byID map[int32][]Level
	at   map[[2]int32]Level
	ids  []int32
}

var idx = buildIndex(Table)

func buildIndex(table []Level) index {
	in := index{
		byID: make(map[int32][]Level, 8),
		at:   make(map[[2]int32]Level, len(table)),
	}
	for _, lv := range table {
		if _, ok := in.byID[lv.ID]; !ok {
			in.ids = append(in.ids, lv.ID)
		}
		in.byID[lv.ID] = append(in.byID[lv.ID], lv)
		in.at[[2]int32{lv.ID, lv.Level}] = lv
	}
	return in
}

// Types 全部建筑类型 id（升序，来自配置表）
func Types() []int32 {
	out := make([]int32, len(idx.ids))
	copy(out, idx.ids)
	return out
}

// Levels 某建筑的全部等级配置（升序）；未知类型返回 nil
func Levels(id int32) []Level {
	return idx.byID[id]
}

// At 精确取某建筑某等级
func At(id, level int32) (Level, bool) {
	lv, ok := idx.at[[2]int32{id, level}]
	return lv, ok
}

// MaxLevel 某建筑的最高等级；未知类型返回 0
func MaxLevel(id int32) int32 {
	list := idx.byID[id]
	if len(list) == 0 {
		return 0
	}
	return list[len(list)-1].Level
}

// BuildCost 建造（1 级）造价
func BuildCost(id int32) int32 {
	return levelOrDefault(id, 1).UpgradeCost
}

// NextUpgradeCost 从 curLevel 升到下一级的花费；已满级/未知类型返回 false
func NextUpgradeCost(id, curLevel int32) (int32, bool) {
	next, ok := At(id, curLevel+1)
	if !ok {
		return 0, false
	}
	return next.UpgradeCost, true
}

// MaxHp 血量上限（越界等级回退到 1 级）
func MaxHp(id, level int32) int32 {
	return levelOrDefault(id, level).MaxHp
}

// Footprint 占格（x, z）
func Footprint(id, level int32) (int32, int32) {
	lv := levelOrDefault(id, level)
	return lv.FootprintX, lv.FootprintZ
}

// Income 矿脉每秒产出
func Income(id, level int32) int32 {
	return levelOrDefault(id, level).IncomePerSec
}

// Attack 炮塔攻击参数（伤害, 射程, 间隔）；伤害为 0 表示该建筑不攻击
func Attack(id, level int32) (int32, float64, float64) {
	lv := levelOrDefault(id, level)
	return lv.AttackDamage, lv.AttackRange, lv.AttackInterval
}

// VisualScale 客户端视觉缩放
func VisualScale(id, level int32) float64 {
	if s := levelOrDefault(id, level).VisualScale; s > 0 {
		return s
	}
	return 1
}

// TintHex 客户端染色
func TintHex(id, level int32) string {
	if s := levelOrDefault(id, level).TintHex; s != "" {
		return s
	}
	return "#FFFFFF"
}

// Name 建筑显示名
func Name(id int32) string {
	return levelOrDefault(id, 1).Name
}

// Code 建筑英文标识
func Code(id int32) string {
	return levelOrDefault(id, 1).Code
}

// Count 配置表总行数（测试/日志用）
func Count() int { return len(Table) }

// levelOrDefault 精确取等级；越界或未知类型逐级回退，最终退到配置表首行
func levelOrDefault(id, level int32) Level {
	if lv, ok := At(id, level); ok {
		return lv
	}
	if list := idx.byID[id]; len(list) > 0 {
		if level < list[0].Level {
			return list[0]
		}
		return list[len(list)-1]
	}
	if len(Table) > 0 {
		return Table[0]
	}
	return Level{Level: 1, MaxHp: 1, FootprintX: 1, FootprintZ: 1, VisualScale: 1, TintHex: "#FFFFFF"}
}
