package game

import (
	"testing"

	"langrencun/internal/config"
	"langrencun/internal/session"
)

// 纯函数行为测试（坐标约定：建筑格 (x,z)，玩家协议 y = -世界 z）

func TestDistanceToBuilding(t *testing.T) {
	// 木墙占 4 格正方形（占格取自配置表）：锚点 (2,6)，Lv.1 覆盖 x∈[2,4] z∈[6,8]
	fx, fz := config.Footprint(BuildingWall, 1)
	if fx != 2 || fz != 2 {
		t.Fatalf("配置表木墙 Lv.1 应占 2x2，实际 %dx%d", fx, fz)
	}
	cases := []struct {
		x, z    float64
		want    float64 // 允许误差
		wantMax bool    // true: 断言 <= want; false: 断言 == want(±0.01)
	}{
		{2.5, 6.5, 0, false},   // 站在墙格内 → 0
		{3.0, 6.4, 0, false},   // 贴着墙面（z=6 与墙边重合，x 在占格内）→ 0
		{1.6, 6.5, 0.4, false}, // 贴墙左缘 0.4m
		{3.5, 7.5, 0, false},   // 2×2 后半格内 → 0（占格若退回 2×1 这里会变 0.5）
		{4.0, 7.0, 0, false},   // 右边界上 → 0
		{4.1, 7.0, 0.1, false}, // 右缘外侧 0.1m
		{2.5, 8.2, 0.2, false}, // 墙背面 0.2m（2×1 时 z 边界在 7）
		{2.5, 30, 22, false},   // 远处（联调里判"太远"的场景）
		{-5, -8, 0, true},      // 任意位置不 panic
	}
	for _, c := range cases {
		d := distanceToBuilding(c.x, c.z, 2, 6, BuildingWall, 1)
		if c.wantMax {
			if d < 0 {
				t.Fatalf("(%v,%v) 距离为负: %v", c.x, c.z, d)
			}
			continue
		}
		if diff := d - c.want; diff > 0.01 || diff < -0.01 {
			t.Fatalf("(%v,%v) 距离=%v 期望≈%v", c.x, c.z, d, c.want)
		}
	}
}

// 再现当年联调 bug：狼人协议 y 未取负 → 世界 z 符号相反 → 恒判太远。
// 狼人协议坐标 (3,-6) = 世界 (3,6)；墙 (2,6)。换算后应贴墙 0 距离，不换算则是 12。
func TestWolfProtocolYConversion(t *testing.T) {
	d := distanceToBuilding(3, -float64(-6), 2, 6, BuildingWall, 1) // 世界 z=6
	if d > BuildingAttackRange {
		t.Fatalf("换算后应贴墙: %v", d)
	}
	wrong := distanceToBuilding(3, float64(-6), 2, 6, BuildingWall, 1) // 错误用法：直接拿协议 y
	if wrong <= BuildingAttackRange {
		t.Fatalf("不换算应判太远: %v", wrong)
	}
}

// 配置表兜底：未知类型/越界等级也要给出可用数值（协议被塞脏数据不能让服务器崩）
func TestBuildingTables(t *testing.T) {
	if buildingMaxHP(BuildingWall, 1) <= 0 {
		t.Fatal("木墙 Lv.1 血量应 > 0")
	}
	if buildingMaxHP(99, 1) <= 0 || buildingMaxHP(99, 77) <= 0 {
		t.Fatal("未知类型应回退到配置表首行")
	}
	if buildingMaxHP(BuildingWall, 99) <= 0 {
		t.Fatal("越界等级应回退到该建筑最高级")
	}
	c := buildingCells(BuildingWall, 1)
	if c[0] != 2 || c[1] != 2 {
		t.Fatal("木墙占格应 2x2（4 格正方形）")
	}
	if c[0]*c[1] != 4 {
		t.Fatal("木墙应占 4 格")
	}
	if c := buildingCells(BuildingTurret, 1); c[0] != 1 || c[1] != 1 {
		t.Fatal("炮塔占格应 1x1")
	}
}

func TestBuildingKey(t *testing.T) {
	if buildingKey(2, 6) != "2,6" {
		t.Fatal("key 格式错误")
	}
}

// 配置表契约：三种建筑的等级必须从 1 连续、造价与血量递增、开局银币够造最便宜的
func TestConfigTable(t *testing.T) {
	for _, id := range []int32{BuildingWall, BuildingTurret, BuildingMine} {
		list := config.Levels(id)
		if len(list) < 1 {
			t.Fatalf("建筑 id=%d 无配置", id)
		}
		if config.MaxLevel(id) != int32(len(list)) {
			t.Fatalf("建筑 id=%d 等级不连续", id)
		}
		for i, lv := range list {
			if lv.Level != int32(i+1) {
				t.Fatalf("建筑 id=%d 第 %d 行等级=%d", id, i+1, lv.Level)
			}
			if lv.MaxHp <= 0 || lv.UpgradeCost <= 0 {
				t.Fatalf("建筑 id=%d level=%d 数值非法", id, lv.Level)
			}
			if lv.FootprintX < 1 || lv.FootprintZ < 1 {
				t.Fatalf("建筑 id=%d level=%d 占格非法", id, lv.Level)
			}
		}
	}
	if StartSilver < config.BuildCost(BuildingWall) {
		t.Fatal("开局银币应至少能造一座木墙")
	}
	if config.BuildCost(BuildingMine) <= 0 || config.MaxHp(BuildingMine, 1) <= 0 {
		t.Fatal("矿脉造价/血量必须为正")
	}
	// 矿脉产出随等级递增，否则升级毫无意义
	mineLevels := config.Levels(BuildingMine)
	for i := 1; i < len(mineLevels); i++ {
		if mineLevels[i].IncomePerSec < mineLevels[i-1].IncomePerSec {
			t.Fatalf("矿脉 Lv.%d 产出低于上一级", mineLevels[i].Level)
		}
	}
	// 炮塔要有攻击参数
	dmg, rng, interval := config.Attack(BuildingTurret, 1)
	if dmg <= 0 || rng <= 0 || interval <= 0 {
		t.Fatalf("炮塔 Lv.1 攻击参数非法: dmg=%d rng=%v interval=%v", dmg, rng, interval)
	}
}

// 矿脉每秒产出：按建造者归属入账，墙/炮塔不产出，被摧毁的矿脉不再产出
func TestSettleMines(t *testing.T) {
	reg := session.NewRegistry()
	m := NewManager(reg, 30, 20)
	room := newRoom(1234)
	room.State = StatePlaying

	owner := &Player{PlayerId: 7}
	m.players[7] = owner

	place := func(typ, x, y, level int32) {
		room.Buildings = append(room.Buildings, Building{Type: typ, PosX: x, PosY: y, Level: level})
		key := buildingKey(x, y)
		room.BuildingHp[key] = config.MaxHp(typ, level)
		room.BuildingOwner[key] = 7
	}
	place(BuildingMine, 1, 1, 1)
	place(BuildingMine, 3, 3, 2)
	place(BuildingWall, 5, 5, 1)
	place(BuildingTurret, 7, 7, 1)

	want := config.Income(BuildingMine, 1) + config.Income(BuildingMine, 2)
	m.settleMines(room)
	if owner.Silver != want {
		t.Fatalf("两座矿脉（Lv.1+Lv.2）一 tick 应 +%d，实际 %d", want, owner.Silver)
	}

	// 摧毁 Lv.1 那座 → 只剩 Lv.2 产出
	key := buildingKey(1, 1)
	delete(room.BuildingHp, key)
	delete(room.BuildingOwner, key)
	room.Buildings = room.Buildings[1:]
	owner.Silver = 0
	m.settleMines(room)
	if owner.Silver != config.Income(BuildingMine, 2) {
		t.Fatalf("摧毁一座后应 +%d，实际 %d", config.Income(BuildingMine, 2), owner.Silver)
	}

	// 非游戏中不产出
	room.State = StateWaiting
	owner.Silver = 0
	m.settleMines(room)
	if owner.Silver != 0 {
		t.Fatalf("非游戏中不应产出，实际 %d", owner.Silver)
	}
}

// 升级：扣费、等级 +1、血量按配置回满；满级/银币不足/建筑不存在均拒绝且不改状态
func TestApplyUpgrade(t *testing.T) {
	reg := session.NewRegistry()
	m := NewManager(reg, 30, 20)
	room := newRoom(4321)
	room.State = StatePlaying

	p := &Player{PlayerId: 9, Silver: 1000}
	m.players[9] = p
	room.Players = []int32{9}

	room.Buildings = append(room.Buildings, Building{Type: BuildingWall, PosX: 2, PosY: 2, Level: 1})
	room.BuildingHp[buildingKey(2, 2)] = config.MaxHp(BuildingWall, 1)

	cost1, ok := config.NextUpgradeCost(BuildingWall, 1)
	if !ok {
		t.Fatal("木墙应有 2 级")
	}
	if msg := m.applyUpgrade(room, 9, 2, 2); msg != "" {
		t.Fatalf("升级应成功，实际: %s", msg)
	}
	if room.Buildings[0].Level != 2 {
		t.Fatalf("等级应升到 2，实际 %d", room.Buildings[0].Level)
	}
	if p.Silver != 1000-cost1 {
		t.Fatalf("余额应为 %d，实际 %d", 1000-cost1, p.Silver)
	}
	if hp := room.BuildingHp[buildingKey(2, 2)]; hp != config.MaxHp(BuildingWall, 2) {
		t.Fatalf("升级后血量应回满为 %d，实际 %d", config.MaxHp(BuildingWall, 2), hp)
	}

	// 升到满级后再升 → 拒绝
	for room.Buildings[0].Level < config.MaxLevel(BuildingWall) {
		if msg := m.applyUpgrade(room, 9, 2, 2); msg != "" {
			t.Fatalf("继续升级应成功，实际: %s", msg)
		}
	}
	silverBefore := p.Silver
	levelBefore := room.Buildings[0].Level
	if msg := m.applyUpgrade(room, 9, 2, 2); msg != ErrorText(CodeMaxLevel) {
		t.Fatalf("满级应被拒，实际: %q", msg)
	}
	if p.Silver != silverBefore || room.Buildings[0].Level != levelBefore {
		t.Fatal("满级拒绝后不应改余额/等级")
	}

	// 银币不足 → 拒绝
	room.Buildings = append(room.Buildings, Building{Type: BuildingTurret, PosX: 5, PosY: 5, Level: 1})
	room.BuildingHp[buildingKey(5, 5)] = config.MaxHp(BuildingTurret, 1)
	p.Silver = 0
	if msg := m.applyUpgrade(room, 9, 5, 5); msg != ErrorText(CodeNoSilver) {
		t.Fatalf("银币不足应被拒，实际: %q", msg)
	}
	if room.Buildings[1].Level != 1 {
		t.Fatal("银币不足不应升级")
	}

	// 建筑不存在 → 拒绝
	if msg := m.applyUpgrade(room, 9, 99, 99); msg != ErrorText(CodeNoBuilding) {
		t.Fatalf("不存在的建筑应被拒，实际: %q", msg)
	}
}

// 开局快照的建筑要带建造者：客户端据此判断「拆除」是否可用
func TestJoinGameSnapshotCarriesOwner(t *testing.T) {
	m := NewManager(session.NewRegistry(), 30, 20)
	m.players = map[int32]*Player{}
	room := newRoom(888)
	room.State = StatePlaying
	room.Players = []int32{9}

	m.players[9] = &Player{PlayerId: 9, Name: "甲"}
	room.Buildings = append(room.Buildings, Building{Type: BuildingWall, PosX: 4, PosY: 4, Level: 2})
	room.BuildingHp[buildingKey(4, 4)] = config.MaxHp(BuildingWall, 2)
	room.BuildingOwner[buildingKey(4, 4)] = 9
	// 地图预置建筑（无主）也要能进快照
	room.Buildings = append(room.Buildings, Building{Type: BuildingMine, PosX: 8, PosY: 8, Level: 1})

	out := m.buildJoinGame(room, m.players[9])
	if len(out.Buildings) != 2 {
		t.Fatalf("快照建筑数应为 2，实际 %d", len(out.Buildings))
	}
	if out.Buildings[0].OwnerRid != 9 {
		t.Fatalf("玩家建筑应带 ownerRid=9，实际 %d", out.Buildings[0].OwnerRid)
	}
	if out.Buildings[1].OwnerRid != 0 {
		t.Fatalf("预置建筑 ownerRid 应为 0，实际 %d", out.Buildings[1].OwnerRid)
	}
}

// 拆除：纯销毁不退款；建筑从房间移除（后来进局的人不会看到幽灵建筑）
func TestApplyDemolish(t *testing.T) {
	m := NewManager(session.NewRegistry(), 30, 20)
	m.players = map[int32]*Player{}
	room := newRoom(777)
	room.State = StatePlaying
	room.Players = []int32{9, 10}

	owner := &Player{PlayerId: 9}
	other := &Player{PlayerId: 10}
	m.players[9] = owner
	m.players[10] = other

	room.Buildings = append(room.Buildings, Building{Type: BuildingWall, PosX: 2, PosY: 2, Level: 1})
	key := buildingKey(2, 2)
	room.BuildingHp[key] = config.MaxHp(BuildingWall, 1)
	room.BuildingOwner[key] = 9

	// 不是自己的建筑 → 拒绝且不删除
	if msg := m.applyDemolish(room, 10, 2, 2); msg != ErrorText(CodeNotOwner) {
		t.Fatalf("非建造者拆除应被拒，实际: %q", msg)
	}
	if len(room.Buildings) != 1 || room.BuildingHp[key] == 0 {
		t.Fatal("被拒后建筑不应消失")
	}

	// 本人拆除：拆除是纯销毁，不退还任何银币
	owner.Silver = 20
	if msg := m.applyDemolish(room, 9, 2, 2); msg != "" {
		t.Fatalf("拆除应成功，实际: %q", msg)
	}
	if owner.Silver != 20 {
		t.Fatalf("拆除不应退款，余额应仍为 20，实际 %d", owner.Silver)
	}
	if len(room.Buildings) != 0 {
		t.Fatal("拆除后建筑应从房间移除")
	}
	if _, ok := room.BuildingHp[key]; ok {
		t.Fatal("拆除后血量记录应删除")
	}
	if _, ok := room.BuildingOwner[key]; ok {
		t.Fatal("拆除后归属记录应删除")
	}
	if other.Silver != 0 {
		t.Fatal("旁观者余额不应变化")
	}

	// 重复拆除同一锚点 → 建筑不存在
	if msg := m.applyDemolish(room, 9, 2, 2); msg != ErrorText(CodeNoBuilding) {
		t.Fatalf("重复拆除应被拒，实际: %q", msg)
	}

	// 建造者已离开本局 → 其他人可清理（避免留下无人可拆的幽灵建筑）
	room.Buildings = append(room.Buildings, Building{Type: BuildingTurret, PosX: 5, PosY: 5, Level: 1})
	key5 := buildingKey(5, 5)
	room.BuildingHp[key5] = config.MaxHp(BuildingTurret, 1)
	room.BuildingOwner[key5] = 99 // 99 不在 room.Players 里
	if msg := m.applyDemolish(room, 10, 5, 5); msg != "" {
		t.Fatalf("建造者离开后应允许他人拆除，实际: %q", msg)
	}

	// 狼人不能拆除
	room.WerewolfRid = 10
	room.Buildings = append(room.Buildings, Building{Type: BuildingMine, PosX: 7, PosY: 7, Level: 1})
	room.BuildingHp[buildingKey(7, 7)] = config.MaxHp(BuildingMine, 1)
	if msg := m.applyDemolish(room, 10, 7, 7); msg != ErrorText(CodeIsWerewolf) {
		t.Fatalf("狼人拆除应被拒，实际: %q", msg)
	}
}
