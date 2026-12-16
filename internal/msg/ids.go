// Package msg 消息号与协议消息编解码。
// 字段号以 proto/PlayerMessage.proto 为准，与 Java 版生成物保持二进制兼容。
package msg

// 消息 ID（与 Java MessageId.java 一致；加 ID 前缀避免与消息结构体同名冲突）
const (
	IDReqHeart               = 1001
	IDResHeart               = 1002
	IDReqLogin               = 1003
	IDResLogin               = 1004
	IDResJoinGame            = 1005
	IDResOtherPlayerEnterMap = 1006
	IDReqPlayerMoveState     = 1007
	IDResPlayerMoveState     = 1008
	IDReqCreateRoom          = 1009
	IDResCreateRoom          = 1010
	IDReqJoinRoom            = 1011
	IDResJoinRoom            = 1012
	IDResRoomUpdate          = 1013
	IDReqLeaveRoom           = 1014
	IDResLeaveRoom           = 1015
	IDReqReady               = 1016
	IDResReady               = 1017
	IDResGameStartCountdown  = 1018
	IDReqPlaceBuilding       = 1019
	IDResBuildingPlaced      = 1020
	IDResPhaseChange         = 1021
	IDReqAttack              = 1022
	IDResPlayerAttacked      = 1023
	IDReqAttackBuilding      = 1024
	IDResBuildingDamaged     = 1025
	IDReqPlayerDied          = 1026
	IDResGameOver            = 1027
	IDResSilverUpdate        = 1028 // 银币余额同步（建造扣费 / 矿脉产出 / 开局发放）
	IDResBuildRejected       = 1029 // 建造被拒绝（银币不足等），带锚点供客户端回滚
	IDReqUpgradeBuilding     = 1030 // 升级建筑（选中面板「升级」）
	IDResBuildingUpgraded    = 1031 // 升级结果：code=0 全房间广播新等级；失败仅回本人
	IDReqDemolishBuilding    = 1032 // 拆除建筑（选中面板「拆除」，带退款）
	IDResBuildingDemolished  = 1033 // 拆除结果：code=0 全房间广播；失败仅回本人
)

// Name 消息号 -> 可读名（日志用）
func Name(id int32) string {
	switch id {
	case IDReqHeart:
		return "ReqHeart"
	case IDResHeart:
		return "ResHeart"
	case IDReqLogin:
		return "ReqLogin"
	case IDResLogin:
		return "ResLogin"
	case IDResJoinGame:
		return "ResJoinGame"
	case IDResOtherPlayerEnterMap:
		return "ResOtherPlayerEnterMap"
	case IDReqPlayerMoveState:
		return "ReqPlayerMoveState"
	case IDResPlayerMoveState:
		return "ResPlayerMoveState"
	case IDReqCreateRoom:
		return "ReqCreateRoom"
	case IDResCreateRoom:
		return "ResCreateRoom"
	case IDReqJoinRoom:
		return "ReqJoinRoom"
	case IDResJoinRoom:
		return "ResJoinRoom"
	case IDResRoomUpdate:
		return "ResRoomUpdate"
	case IDReqLeaveRoom:
		return "ReqLeaveRoom"
	case IDResLeaveRoom:
		return "ResLeaveRoom"
	case IDReqReady:
		return "ReqReady"
	case IDResReady:
		return "ResReady"
	case IDResGameStartCountdown:
		return "ResGameStartCountdown"
	case IDReqPlaceBuilding:
		return "ReqPlaceBuilding"
	case IDResBuildingPlaced:
		return "ResBuildingPlaced"
	case IDResPhaseChange:
		return "ResPhaseChange"
	case IDReqAttack:
		return "ReqAttack"
	case IDResPlayerAttacked:
		return "ResPlayerAttacked"
	case IDReqAttackBuilding:
		return "ReqAttackBuilding"
	case IDResBuildingDamaged:
		return "ResBuildingDamaged"
	case IDReqPlayerDied:
		return "ReqPlayerDied"
	case IDResGameOver:
		return "ResGameOver"
	case IDResSilverUpdate:
		return "ResSilverUpdate"
	case IDResBuildRejected:
		return "ResBuildRejected"
	case IDReqUpgradeBuilding:
		return "ReqUpgradeBuilding"
	case IDResBuildingUpgraded:
		return "ResBuildingUpgraded"
	case IDReqDemolishBuilding:
		return "ReqDemolishBuilding"
	case IDResBuildingDemolished:
		return "ResBuildingDemolished"
	default:
		return "Unknown"
	}
}
