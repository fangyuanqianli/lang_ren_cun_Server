package main

// 默认配置表内容：仅在 -template 生成模板时使用。
// 真正生效的数值永远来自 config/buildings.xlsx（Excel 由策划/开发者维护）。

// headerRow Excel 表头（第 1 行）：解析时按这里的 key 定位列，顺序可以随意调整
var headerRow = []string{
	"id", "code", "name", "level", "maxHp", "upgradeCost",
	"footprintX", "footprintZ",
	"attackDamage", "attackRange", "attackInterval", "incomePerSec",
	"visualScale", "tintHex", "note",
}

// requiredCols 必填列（当前与表头一致，保留独立定义以便将来加可选列）
var requiredCols = []string{
	"id", "code", "name", "level", "maxHp", "upgradeCost",
	"footprintX", "footprintZ",
	"attackDamage", "attackRange", "attackInterval", "incomePerSec",
	"visualScale", "tintHex", "note",
}

// descRow 表头下方的中文说明行（第 2 行，解析时自动跳过）
var descRow = []string{
	"建筑ID:0墙/1炮塔/2矿脉", "英文标识", "显示名", "等级(从1开始)",
	"该等级血量上限", "升到该等级的花费(首次=建造花费)",
	"占格X(格)", "占格Z(格)",
	"炮塔单发伤害(0=不攻击)", "炮塔射程(米)", "炮塔射击间隔(秒)", "矿脉每秒产出银币",
	"视觉缩放(1.0=原大)", "染色(#RRGGBB)", "备注(可留空)",
}

// defaultDataRows 默认 9 行：木墙/炮塔/矿脉 各 3 级。
// 想加第 4 级：复制一行把 level 改成 4，改数值即可，代码无需改动。
var defaultDataRows = [][]string{
	{"0", "wall", "木墙", "1", "6", "10", "2", "2", "0", "0", "0", "0", "1.0", "#FFFFFF", "开局即可建造，挡路用"},
	{"0", "wall", "木墙", "2", "12", "20", "2", "2", "0", "0", "0", "0", "1.12", "#CFE9FF", ""},
	{"0", "wall", "木墙", "3", "20", "35", "2", "2", "0", "0", "0", "0", "1.24", "#A8D4FF", "满级"},

	{"1", "turret", "炮塔", "1", "4", "20", "1", "1", "1", "7.0", "1.2", "0", "1.0", "#FFFFFF", "自动索敌最近的狼人"},
	{"1", "turret", "炮塔", "2", "8", "40", "1", "1", "2", "8.0", "1.0", "0", "1.12", "#FFE2B0", ""},
	{"1", "turret", "炮塔", "3", "14", "70", "1", "1", "3", "9.0", "0.85", "0", "1.24", "#FFC46B", "满级"},

	{"2", "mine", "矿脉", "1", "8", "30", "1", "1", "0", "0", "0", "1", "1.0", "#FFFFFF", "每秒给建造者产银币"},
	{"2", "mine", "矿脉", "2", "12", "45", "1", "1", "0", "0", "0", "2", "1.12", "#D8FFD8", ""},
	{"2", "mine", "矿脉", "3", "18", "70", "1", "1", "0", "0", "0", "4", "1.24", "#9BFF9B", "满级"},
}

// templateRows 生成 xlsx 模板用的完整行（表头 + 说明 + 数据）
func templateRows() [][]string {
	rows := make([][]string, 0, len(defaultDataRows)+2)
	rows = append(rows, headerRow, descRow)
	rows = append(rows, defaultDataRows...)
	return rows
}
