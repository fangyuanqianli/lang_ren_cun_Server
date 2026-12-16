// Package ws 是会话连接层，基于 gorilla/websocket 实现（RFC 6455 完整实现）。
//
// 对外只保留本项目需要的语义：任意路径握手 → Binary 帧收发，这与 Java 版
// Netty pipeline（WebSocketServerProtocolHandler("/", true)）的行为一致。
//
// 相比早期的手写实现，这一层额外获得了几个关键健壮性能力：
//   - SetReadLimit(1MB)：对齐 Java LengthFieldBasedFrameDecoder(1048576)
//   - 服务器主动 Ping + Pong 续期读截止时间：能发现半开连接
//     （客户端进程被杀但不发 FIN 时，旧实现会永久挂在 ReadFull 上占住 goroutine）
//   - 每连接独立写队列 + 单写 goroutine：广播不再由房间 actor 同步写 socket，
//     一个慢客户端不会拖住整个房间的事件队列
//   - 文本帧忽略、分片消息自动重组、Close 握手由库负责
package ws

import (
	"errors"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

const (
	// maxMessageSize 单条消息上限，与 wire.MaxFrameSize 一致（1MB）
	maxMessageSize = 1 << 20
	// writeTimeout 单次写操作的超时
	writeTimeout = 15 * time.Second
	// pongTimeout 超过该时长没收到任何帧（含 Pong）即判定连接已死
	pongTimeout = 60 * time.Second
	// pingInterval 服务器主动探活间隔，必须明显小于 pongTimeout
	pingInterval = 25 * time.Second
	// sendQueue 每连接写队列长度；满了说明客户端消费不过来，主动断开
	sendQueue = 256
)

// ErrClosed 连接已正常关闭（收到 Close 帧或对端断开）
var ErrClosed = errors.New("websocket: closed")

// ErrSendQueueFull 写队列已满（慢客户端），连接已被主动关闭
var ErrSendQueueFull = errors.New("websocket: 发送队列已满")

// upgrader 握手器。CheckOrigin 恒真：与 Java 版一样宽容，允许任意来源/任意路径
// （Godot 客户端默认不带 Origin，若按库默认行为会被拒绝）。
var upgrader = websocket.Upgrader{
	ReadBufferSize:  4096,
	WriteBufferSize: 4096,
	CheckOrigin:     func(*http.Request) bool { return true },
}

// Conn 一条已完成 WebSocket 握手的连接。
// 并发约定：Serve 由每连接唯一读 goroutine 调用；WriteBinary/Close 可被任意
// goroutine 并发调用（内部走队列 + once）。
type Conn struct {
	c    *websocket.Conn
	out  chan []byte   // 待发送的完整帧（已含 8 字节头）
	done chan struct{} // 关闭信号
	once sync.Once
}

// Accept 完成 HTTP Upgrade 握手（接受任意路径）。
// 握手成功后立即启动写 goroutine。
func Accept(w http.ResponseWriter, r *http.Request) (*Conn, error) {
	c, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return nil, err // Upgrade 内部已回写 400，调用方无需再处理
	}
	c.SetReadLimit(maxMessageSize)
	conn := &Conn{
		c:    c,
		out:  make(chan []byte, sendQueue),
		done: make(chan struct{}),
	}
	go conn.writeLoop()
	return conn, nil
}

// Serve 收包主循环：Binary 帧回调 onBinary，直到连接出错或被关闭。
// 正常关闭返回 ErrClosed。
func (c *Conn) Serve(onBinary func([]byte)) error {
	// 读截止时间由客户端/Pong 续期；服务器每 pingInterval 发一次 Ping
	c.c.SetPongHandler(func(string) error {
		return c.c.SetReadDeadline(time.Now().Add(pongTimeout))
	})
	_ = c.c.SetReadDeadline(time.Now().Add(pongTimeout))

	for {
		typ, data, err := c.c.ReadMessage() // 分片消息由库自动拼齐
		if err != nil {
			if websocket.IsCloseError(err,
				websocket.CloseNormalClosure,
				websocket.CloseGoingAway,
				websocket.CloseNoStatusReceived,
			) {
				return ErrClosed
			}
			return err
		}
		if typ != websocket.BinaryMessage {
			continue // 协议约定 Binary，文本帧忽略（与 Java 版一致）
		}
		onBinary(data)
	}
}

// writeLoop 唯一的写 goroutine：串行发队列里的帧，并定期 Ping 探活。
func (c *Conn) writeLoop() {
	ticker := time.NewTicker(pingInterval)
	defer ticker.Stop()
	for {
		select {
		case b := <-c.out:
			_ = c.c.SetWriteDeadline(time.Now().Add(writeTimeout))
			if err := c.c.WriteMessage(websocket.BinaryMessage, b); err != nil {
				c.Close()
				return
			}
		case <-ticker.C:
			// WriteControl 可与其它写方法并发，安全
			if err := c.c.WriteControl(websocket.PingMessage, nil,
				time.Now().Add(writeTimeout)); err != nil {
				c.Close()
				return
			}
		case <-c.done:
			return
		}
	}
}

// WriteBinary 把一帧放入发送队列（非阻塞）。队列满 → 主动断开慢客户端，
// 避免拖住调用方（可能是房间 actor）。
func (c *Conn) WriteBinary(b []byte) error {
	select {
	case <-c.done:
		return ErrClosed
	default:
	}
	select {
	case c.out <- b:
		return nil
	case <-c.done:
		return ErrClosed
	default:
		log.Printf("[warn] 发送队列已满(%d)，主动断开慢客户端", sendQueue)
		c.Close()
		return ErrSendQueueFull
	}
}

// Close 发送 Close 帧并关闭底层连接（幂等，可并发调用）。
func (c *Conn) Close() {
	c.once.Do(func() {
		close(c.done)
		_ = c.c.WriteControl(
			websocket.CloseMessage,
			websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""),
			time.Now().Add(2*time.Second),
		)
		_ = c.c.Close()
	})
}
