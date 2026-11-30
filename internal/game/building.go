package game

import (
	"log"
	"strconv"

	"langrencun/internal/config"
	"langrencun/internal/msg"
)

// 建筑（1019 放置 → 1020；1024 爪击 → 1025）与阵亡结算（1026 → 1027 + 房间重置）。
// 全部在房间 actor 内执行。

// handlePlaceBuilding 等价 placeBuilding：村民放置，扣银币后广播 1020 给除本人外全房间。
// 服务器权威：银币不足 / 狼人 / 类型非法都回 1029，客户端据此回滚本地已放置的建筑。
func (m *Manager) handlePlaceBuilding(rid int32, typ, posX, posY int32) {
	room := m.roomOf(rid)
	if room == nil {
		return
	}
	room.act(func() {
		if room.State != StatePlaying {
			return
		}
		if _, ok := config.At(typ, 1); !ok {
			m.rejectBuild(rid, posX, posY, CodeParam)
			return
		}
		if room.WerewolfRid == rid {
			log.Printf("房间roomId=%d 狼人rid=%d 尝试建造,已拒绝", room.RoomId, rid)
			m.rejectBuild(rid, posX, posY, CodeIsWerewolf) // code 8：狼人不能建造（防作弊兜底）
			return
		}
		p := m.player(rid)
		if p == nil {
			return
		}
		cost := config.BuildCost(typ)
		if p.Silver < cost {
			log.Printf("房间roomId=%d 玩家rid=%d 建造 type=%d 银币不足: %d < %d",
				room.RoomId, rid, typ, p.Silver, cost)
			m.rejectBuild(rid, posX, posY, CodeNoSilver) // code 10
			return
		}
		p.Silver -= cost
		key := buildingKey(posX, posY)
		room.Buildings = append(room.Buildings, Building{Type: typ, PosX: posX, PosY: posY, Level: 1})
		room.BuildingHp[key] = config.MaxHp(typ, 1)
		room.BuildingOwner[key] = rid // 矿脉产出归属（墙/炮塔也记，便于扩展）
		m.broadcast(room, msg.IDResBuildingPlaced, (&msg.ResBuildingPlaced{
			Building: &msg.Building{Type: typ, PosX: posX, PosY: posY, Level: 1, OwnerRid: rid},
		}).Encode(), rid)
		m.sendSilver(rid, -cost) // 本人余额（建造者不回 1020，靠这条同步）
		log.Printf("房间roomId=%d 玩家rid=%d 放置建筑 type=%d 花费=%d 余额=%d",
			room.RoomId, rid, typ, cost, p.Silver)
	})
}

// handleUpgradeBuilding 升级建筑（1030 → 1031）：房间 actor 内校验后扣银币、等级 +1、血量回满，
// 广播全房间（含本人）让所有人的表现一致。失败只回本人（code 8/10/11/12）。
// 数值（造价/血量/占格/攻击/产出）全部取自 Excel 配置表，代码不含数值。
func (m *Manager) handleUpgradeBuilding(rid, posX, posY int32) {
	room := m.roomOf(rid)
	if room == nil {
		return
	}
	room.act(func() { m.applyUpgrade(room, rid, posX, posY) })
}

// applyUpgrade 升级的纯业务逻辑（必须由房间 actor 调用）：抽出来便于单测。
// 返回空字符串表示成功，否则是拒绝原因对应的错误码文案。
func (m *Manager) applyUpgrade(room *Room, rid, posX, posY int32) string {
	if room.State != StatePlaying {
		return "not playing"
	}
	p := m.player(rid)
	if p == nil {
		return "no player"
	}
	idx := findBuildingIndex(room, posX, posY)
	if idx < 0 {
		m.rejectUpgrade(rid, posX, posY, CodeNoBuilding)
		return ErrorText(CodeNoBuilding)
	}
	if room.WerewolfRid == rid {
		m.rejectUpgrade(rid, posX, posY, CodeIsWerewolf)
		return ErrorText(CodeIsWerewolf)
	}
	b := &room.Buildings[idx]
	cost, hasNext := config.NextUpgradeCost(b.Type, b.Level)
	if !hasNext {
		m.rejectUpgrade(rid, posX, posY, CodeMaxLevel)
		return ErrorText(CodeMaxLevel)
	}
	if p.Silver < cost {
		log.Printf("房间roomId=%d 玩家rid=%d 升级(%d, %d)银币不足: %d < %d",
			room.RoomId, rid, posX, posY, p.Silver, cost)
		m.rejectUpgrade(rid, posX, posY, CodeNoSilver)
		return ErrorText(CodeNoSilver)
	}
	p.Silver -= cost
	b.Level++
	maxHp := config.MaxHp(b.Type, b.Level)
	room.BuildingHp[buildingKey(posX, posY)] = maxHp // 升级即回满血
	m.broadcast(room, msg.IDResBuildingUpgraded, (&msg.ResBuildingUpgraded{
		PosX: posX, PosY: posY, Type: b.Type, Level: b.Level, Hp: maxHp, MaxHp: maxHp, Cost: cost,
	}).Encode(), 0)
	m.sendSilver(rid, -cost)
	log.Printf("房间roomId=%d 玩家rid=%d 升级建筑 type=%d (%d, %d) → Lv.%d 花费=%d 余额=%d",
		room.RoomId, rid, b.Type, posX, posY, b.Level, cost, p.Silver)
	return ""
}

// handleDemolishBuilding 拆除建筑（1032 → 1033）：房间 actor 内校验后移除建筑、按配置表退还银币，
// 广播全房间（含本人）让所有客户端同步移除（否则后来进局的人会看到幽灵建筑）。
// 只有建造者本人能拆（合作 PvE 防破坏）；建造者已离开本局时其他人可代为清理。
func (m *Manager) handleDemolishBuilding(rid, posX, posY int32) {
	room := m.roomOf(rid)
	if room == nil {
		return
	}
	room.act(func() { m.applyDemolish(room, rid, posX, posY) })
}

// applyDemolish 拆除的纯业务逻辑（必须由房间 actor 调用）：抽出来便于单测。
// 拆除是纯销毁——不退还任何银币（建造/升级花掉的钱就是沉没成本）。
// 返回空字符串表示成功，否则是拒绝原因对应的错误码文案。
func (m *Manager) applyDemolish(room *Room, rid, posX, posY int32) string {
	if room.State != StatePlaying {
		return "not playing"
	}
	if m.player(rid) == nil {
		return "no player"
	}
	idx := findBuildingIndex(room, posX, posY)
	if idx < 0 {
		m.rejectDemolish(rid, posX, posY, CodeNoBuilding)
		return ErrorText(CodeNoBuilding)
	}
	if room.WerewolfRid == rid {
		m.rejectDemolish(rid, posX, posY, CodeIsWerewolf)
		return ErrorText(CodeIsWerewolf)
	}
	b := room.Buildings[idx]
	key := buildingKey(posX, posY)
	if owner := room.BuildingOwner[key]; owner != 0 && owner != rid && roomHasPlayer(room, owner) {
		m.rejectDemolish(rid, posX, posY, CodeNotOwner)
		return ErrorText(CodeNotOwner)
	}
	delete(room.BuildingHp, key)
	delete(room.BuildingOwner, key)
	room.Buildings = append(room.Buildings[:idx], room.Buildings[idx+1:]...)
	m.broadcast(room, msg.IDResBuildingDemolished, (&msg.ResBuildingDemolished{
		PosX: posX, PosY: posY, Type: b.Type, Level: b.Level,
	}).Encode(), 0)
	log.Printf("房间roomId=%d 玩家rid=%d 拆除建筑 type=%d (%d, %d) Lv.%d（不退款）",
		room.RoomId, rid, b.Type, posX, posY, b.Level)
	return ""
}

// findBuildingIndex 按锚点格查建筑下标（不存在返回 -1）
func findBuildingIndex(room *Room, posX, posY int32) int {
	for i := range room.Buildings {
		if room.Buildings[i].PosX == posX && room.Buildings[i].PosY == posY {
			return i
		}
	}
	return -1
}

// roomHasPlayer 玩家是否仍在本局（用于判断建造者是否还能自己拆）
func roomHasPlayer(room *Room, rid int32) bool {
	for _, p := range room.Players {
		if p == rid {
			return true
		}
	}
	return false
}

// handleAttackBuilding 等价 attackBuilding。
// 坐标约定：建筑用格坐标 (x, z)，玩家上报用 (x, -z)，距离必须先把玩家的 y 还原成 z，
// 否则两边 z 正负相反，狼人只要不在 z≈0 附近就会被判"太远"（Java 版修过的坑，必须保留）
func (m *Manager) handleAttackBuilding(rid int32, posX, posY int32) {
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
			return // code 7
		}
		idx := -1
		for i := range room.Buildings {
			if room.Buildings[i].PosX == posX && room.Buildings[i].PosY == posY {
				idx = i
				break
			}
		}
		if idx < 0 {
			return // code 5：建筑不存在
		}
		target := room.Buildings[idx]
		if attacker.HasPox {
			wolfX := float64(attacker.PoxX)
			wolfZ := -float64(attacker.PoxY) // 关键换算：协议 y = -世界 z
			distance := distanceToBuilding(wolfX, wolfZ, posX, posY, target.Type, target.Level)
			if distance > BuildingAttackRange {
				log.Printf("房间roomId=%d 狼人rid=%d 爪击建筑(%d, %d)距离过远:%.2f > %.1f",
					room.RoomId, rid, posX, posY, distance, BuildingAttackRange)
				return // code 9
			}
		}
		key := buildingKey(posX, posY)
		hp, ok := room.BuildingHp[key]
		if !ok {
			hp = buildingMaxHP(target.Type, target.Level)
		}
		hp = maxInt32(0, hp-BuildingDamage)
		destroyed := hp <= 0
		if destroyed {
			delete(room.BuildingHp, key)
			delete(room.BuildingOwner, key)
			room.Buildings = append(room.Buildings[:idx], room.Buildings[idx+1:]...)
		} else {
			room.BuildingHp[key] = hp
		}
		m.broadcast(room, msg.IDResBuildingDamaged, (&msg.ResBuildingDamaged{
			PosX: posX, PosY: posY, Hp: hp, Destroyed: destroyed,
		}).Encode(), 0)
		log.Printf("房间roomId=%d 狼人rid=%d 爪击建筑(%d, %d)，剩余血量=%d destroyed=%v",
			room.RoomId, rid, posX, posY, hp, destroyed)
	})
}

func buildingKey(posX, posY int32) string {
	return strconv.FormatInt(int64(posX), 10) + "," + strconv.FormatInt(int64(posY), 10)
}

// handlePlayerDied 等价 playerDied：客户端上报自己阵亡（狼人被炮塔打死等）
func (m *Manager) handlePlayerDied(rid int32) {
	room := m.roomOf(rid)
	if room == nil {
		return
	}
	room.act(func() { m.handleDeath(room, rid) })
}

// handleDeath 登记阵亡并判定胜负：狼人死 → 村民胜；村民全死 → 狼人胜
func (m *Manager) handleDeath(room *Room, rid int32) {
	if room.State != StatePlaying {
		return
	}
	if room.DeadSet[rid] {
		return // 重复上报（服务器判死 + 客户端补报）幂等
	}
	room.DeadSet[rid] = true
	wolfRid := room.WerewolfRid
	log.Printf("房间roomId=%d 玩家rid=%d 阵亡，当前狼人rid=%d，已阵亡=%d个",
		room.RoomId, rid, wolfRid, len(room.DeadSet))
	if wolfRid != 0 && rid == wolfRid {
		m.finishGame(room, CampVillager, "狼人已被消灭")
		return
	}
	if wolfRid == 0 {
		return // 还没选出狼人时不做结算
	}
	for _, member := range room.Players {
		if member == wolfRid {
			continue
		}
		if !room.DeadSet[member] {
			return // 还有村民活着
		}
	}
	m.finishGame(room, CampWerewolf, "村民全部阵亡")
}

// finishGame 对局结束：广播 1027 → 重置房间 → 广播 1013（等待准备态，可开新局）
func (m *Manager) finishGame(room *Room, winCamp int32, reason string) {
	if room.State != StatePlaying {
		return // 已结算过（幂等）
	}
	room.State = StateWaiting
	if room.gameCancel != nil {
		room.gameCancel() // 停昼夜循环（ctx 取消，取代旧版 epoch 轮询）
	}
	m.broadcast(room, msg.IDResGameOver, (&msg.ResGameOver{
		WinCamp:     winCamp,
		WerewolfRid: room.WerewolfRid,
		Reason:      reason,
	}).Encode(), 0)
	log.Printf("房间roomId=%d 对局结束：%s（winCamp=%d），房间回到等待准备", room.RoomId, reason, winCamp)
	m.resetRoomAfterGame(room)
	m.roomUpdate(room)
}

// resetRoomAfterGame 结算后清空本局状态（roomId/players/seatMap 不动）
func (m *Manager) resetRoomAfterGame(room *Room) {
	room.Buildings = room.Buildings[:0]
	room.BuildingHp = make(map[string]int32)
	room.BuildingOwner = make(map[string]int32)
	room.DeadSet = make(map[int32]bool)
	room.ReadySet = make(map[int32]bool)
	room.WerewolfRid = 0
	room.Phase = 0
	for _, rid := range room.Players {
		if p := m.player(rid); p != nil {
			p.LostHp = 0
		}
	}
}
