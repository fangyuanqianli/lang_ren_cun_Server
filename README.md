# LangRenCun（狼人村）游戏服务器 — Go 版

Java 版（`E:\workspace_self\GhostInSchool`）的完整 Go 重写，**协议二进制兼容**，
Godot 客户端（`d:\workspace_view\ghost-in-school_-client`）无需任何改动即可连接。
Java 版本原样保留作备份参考。

**唯一第三方依赖是 `github.com/gorilla/websocket`**（WebSocket 握手与帧收发）；
传输帧与 protobuf 编解码仍是手写（`internal/wire`），保证与 Java 生成代码字节级一致。

## 运行

**双击 `LangRenCun.exe` 即可**：控制台窗口显示运行横幅（端口/昼夜参数），窗口保持开着 = 服务器运行，关窗口或 Ctrl+C = 停止。

- 双击没反应/窗口一闪而过？多半是**已经有一个实例在跑**（端口被占）——新版会停下来显示中文原因并等你按回车；旧实例可在任务管理器搜 `LangRenCun` 结束
- 日志同时写进控制台；联调时可用重定向存文件

命令行参数（可选，双击时用默认值）：

```
go build -o LangRenCun.exe ./cmd/server   # 构建入口在 cmd/server
.\LangRenCun.exe                     # 端口 8655，白天 30s / 黑夜 20s
.\LangRenCun.exe -day 5 -night 4    # 联调时缩短昼夜
.\LangRenCun.exe -quiet             # 静默"未注册消息"日志（客户端心跳 1001 会被丢弃）
```

客户端连接 `ws://127.0.0.1:8655`（WebSocket，任意路径均可握手）。

## 与 Java 版的对应关系

| Java | Go |
|---|---|
| Netty pipeline（WS + LengthFieldBasedFrameDecoder） | `internal/ws`（gorilla/websocket）+ `internal/wire`（帧编解码） |
| protobuf 生成物 PlayerMessage.java | `internal/msg`（手写编解码，字段号以 `proto/PlayerMessage.proto` 为准） |
| ProtoMessageAndHandlerPool + 各 Handler | `internal/game/dispatch.go` |
| GameManager 业务方法 | `internal/game` 其余文件（lobby/roomreq/roomready/gameloop/building） |
| SessionManager / PlayerManager | `internal/session` + `game.Manager`（players map） |
| Room / Player 模型与常量 | `internal/game/model.go` / `constants.go` |

## 并发模型（Go actor 风格，非 Java 翻译）

- **每房间一个 goroutine（actor）**：房间全部状态（成员/座位/建筑/相位/狼人）只被该 goroutine 读写，业务以闭包投递到 `Room.queue` 串行执行，房间内无锁；房间之间天然并行
- **`Manager.mu` 只保护 players/rooms 两张索引表**（短临界区）；锁纪律：Handler 在 mu 下做索引级校验并释放锁，再 `act/actWait` 进房间；闭包内可短暂取 mu，绝不等待另一个房间
- **`context` 管理生命周期**：`Room.ctx`（房间销毁即取消，连带取消全部延迟任务）、`Room.gameCtx`（每局创建，结算即取消，昼夜循环与倒计时凭它退出）——彻底取代 Java daemon 线程的 sleep+轮询和 gameEpoch 局次补丁
- 玩家请求按连接收包顺序天然串行；无回执请求（移动/攻击/建筑）异步 `act`，带回执请求（建房/加入/准备/退房）`actWait`
- 回执类闭包内可直接做房间状态校验并回错误码，语义与 Java 单线程执行器一致

## 行为要点（必须与 Java 一致的细节）

- **帧格式**：`[4B 大端 length(含自身 8 字节头)] [4B 大端 msgId] protobuf body`，单帧上限 1MB
- **rid**：会话自增号（首连 = 10001），同时是 playerId / seatMap key / werewolfRid
- **并发模型**：全部业务在全局锁下串行（对齐 Java 单线程"登录线程"）；每房间一个倒计时 goroutine + 一个昼夜循环 goroutine
- **昼夜循环退出三条件**：`state==PLAYING && gameEpoch 未变 && rooms[roomId]==room`（防上一局线程在下一局复活抢跑）
- **狼人选择**：第一个夜晚从房间成员随机选一人，先发 `ResPlayerMoveState{newState=2, (0,8)}` 传送包（**含本人**），再广播 1021；开局第一个白天不发 1021
- **移动广播**：玩家主动移动 → 除本人外全房间；狼人传送 → 含本人全房间
- **距离判定**：对**人**直接用协议坐标算（范围 3.0）；对**建筑**必须先把玩家的协议 y 取负还原成世界 z（玩家 `(x,-z)`、建筑格 `(x,z)`，符号相反），再算点到占格矩形距离（范围 3.5）
- **放置建筑**：无占格校验（客户端负责），广播 1020 给**除放置者**外全房间；狼人放置回 1029（code 8）
- **攻击类请求（1022/1024/1026）错误码静默丢弃**，客户端只能靠广播感知结果
- **经济（银币）**：开局每人发 50（随 1005 的 `silver` 字段下发，避免 1028 时序丢失）；建造/升级按**配置表**扣费；**矿脉**（type=2）每秒给建造者 +（配置表 `incomePerSec`，归属记在 `Room.BuildingOwner`，摧毁即停）；余额变化统一走 1028，建造被拒（狼人/银币不足/参数错）回 1029 带锚点，客户端据此回滚本地乐观建造并校正余额
- **建筑等级**：`Building.Level` 从 1 起，放置时为 1；升级走 1030 → 校验（建筑存在/狼人/满级/银币）→ 扣费、Level+1、**血量按新等级回满**、广播 1031（含本人）；失败只回本人 1031（code 8/10/11/12）。血量、占格、造价、炮塔攻击、矿脉产出全部查 `internal/config`（Excel 生成），代码里没有数值
- **拆除（服务器权威）**：1032 → 校验（存在/非狼人/**建造者本人**）→ 从 `Buildings/BuildingHp/BuildingOwner` 移除 → 广播 1033（含本人）让所有客户端同步移除；**拆除不退还银币**，失败只回本人（8/12/13）。建造者已不在本局时其他人可代为清理，避免幽灵建筑。建筑归属随 `BuildingBean.ownerRid`（字段 5）在 1005 快照 / 1020 广播下发，客户端据此置灰非本人建筑的「拆除」按钮
- **结算**：狼人死→村民胜「狼人已被消灭」；村民全死→狼人胜「村民全部阵亡」。顺序：置 WAITING → 广播 1027 → 重置（建筑/血量/阵亡/准备/狼人/相位/玩家损血）→ 广播 1013
- **断线**：退出房间（倒计时被打断回等待）、空房销毁、移除玩家与会话；游戏中断线不触发死亡结算（与 Java 一致）
- **心跳 1001**：不注册、直接丢弃（Java 行为一致）；无空闲超时踢人

## 目录结构

```
cmd/server/main.go       入口：flag 解析、accept 循环、每连接一个 goroutine
cmd/configgen/           配置表导出工具：config/buildings.xlsx → Go 常量 + 客户端 JSON
config/buildings.xlsx    建筑数值表（策划/开发维护的唯一数值来源）
proto/PlayerMessage.proto  协议契约（与客户端 GDScript 代码生成同源）
internal/config/         建筑数值查询层（Table 由 configgen 生成，config.go 只放查询 API）
internal/xlsx/           极简 xlsx 读写（archive/zip + encoding/xml，无第三方依赖）+ 往返测试
internal/wire/           传输帧 + protobuf 最小编解码（proto3 语义，未知字段跳过）+ 表驱动测试
internal/ws/             WebSocket 连接层（gorilla/websocket）：任意路径握手、1MB 读上限、
                         服务器 Ping 探活（发现半开连接）、每连接写队列（慢客户端不拖住房间 actor）
internal/session/        会话注册表（rid 分配、按 rid 下发）
internal/msg/            消息号 + 全部消息编解码 + 测试
internal/game/           业务：actor.go（房间 goroutine 机制）/ manager.go（索引表）
                         dispatch.go（消息分发）/ lobby.go roomreq.go roomready.go（大厅）
                         gameloop.go（开局/昼夜/爪击）/ building.go（建筑/升级/结算）
                         economy.go（银币：开局发放/矿脉每秒产出）+ 测试
```

## 数值配置（Excel）

建筑的所有数值（造价、各等级血量、占格、炮塔伤害/射程/间隔、矿脉每秒产出、客户端缩放与染色）
都在 **`config/buildings.xlsx`**，代码里没有硬编码数值。表结构：

| 列 | 含义 |
|---|---|
| `id` | 建筑类型，与协议 `type` 一致（0 木墙 / 1 炮塔 / 2 矿脉） |
| `code` / `name` | 英文标识 / 显示名 |
| `level` | 等级，从 1 连续递增；**有几行就有几级**（加一行 = 加一级，代码不用改） |
| `maxHp` | 该等级血量上限 |
| `upgradeCost` | 升到该等级的花费；`level=1` 即建造造价 |
| `footprintX` / `footprintZ` | 占格（1 格 = 1 米） |
| `attackDamage` / `attackRange` / `attackInterval` | 炮塔伤害 / 射程 / 射击间隔（0 = 不攻击） |
| `incomePerSec` | 矿脉每秒产出银币 |
| `visualScale` / `tintHex` | 客户端视觉缩放 / 染色（升级表现） |
| `note` | 备注，仅注释 |

改完 Excel 后执行（一条命令同时更新服务端与客户端）：

```powershell
go run ./cmd/configgen -json "D:\workspace_view\ghost-in-school_-client\config\buildings.json"
```

- 服务端：生成 `internal/config/buildings_gen.go`（编译期常量，exe 无需带表）
- 客户端：生成 `config/buildings.json`（`BuildingConfig` autoload 启动时读取）
- 首次没有表时：`go run ./cmd/configgen -template` 生成模板
- 工具会校验：等级必须从 1 连续、code/name 各等级一致、造价/血量/占格合法、染色格式 `#RRGGBB`

## 测试

`go test ./...`：wire 帧编解码与 varint 负数、msg 往返与负坐标、game 建筑矩形距离（含 y=-z 换算防回归用例）。
注：`-race` 需要本机 C 编译器（CGO），当前环境无 gcc 跑不了；并发正确性靠房间 actor 串行保证 + 端到端回归验证。

依赖拉取（国内网络默认代理不通时）：`go env -w GOPROXY=https://goproxy.cn,direct`，然后 `go mod download`。

## 验证

用 Godot 客户端真实协议栈做过端到端联调（22 项全过）：
登录/建房/加入/准备/倒计时/开局快照（座位出生点 seat0=(0,10) seat1=(0,8)）/
移动广播（本人无回显）/村民建墙（放置者无回显）/入夜选狼+传送包/狼人贴墙啃建筑（含 z 轴换算）/
狼人爪击村民/村民全灭结算 1027/房间重置 1013/再次准备开新局（epoch 隔离生效）。
