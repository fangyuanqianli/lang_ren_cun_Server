// Package session 管理连接会话：rid 分配（从 10001 自增，与 Java 一致）与按 rid 下发。
package session

import (
	"log"
	"sync"

	"langrencun/internal/wire"
)

// Conn 会话依赖的最小连接能力，由 internal/ws 提供实现。
// 用接口而不是具体类型：连接库可替换（手写实现 ↔ gorilla），本包与 game 层零改动。
type Conn interface {
	Serve(onBinary func([]byte)) error
	WriteBinary(b []byte) error
	Close()
}

// Session 一条已完成 WebSocket 握手的连接
type Session struct {
	ID   int32 // rid：会话自增号，同时是 Player.playerId
	conn Conn
}

// Send 按帧格式下发一条消息（线程安全）
func (s *Session) Send(msgID int32, body []byte) {
	if err := s.conn.WriteBinary(wire.EncodeFrame(msgID, body)); err != nil {
		log.Printf("[warn] 会话rid=%d 发送 id=%d 失败: %v", s.ID, msgID, err)
	}
}

// Registry 全部活跃会话
type Registry struct {
	mu       sync.Mutex
	next     int32
	sessions map[int32]*Session
}

func NewRegistry() *Registry {
	return &Registry{next: 10000, sessions: make(map[int32]*Session)}
}

// Register 注册会话并分配 rid（第一个连接 = 10001，与 Java SESSION_ID_GEN 一致）
func (r *Registry) Register(conn Conn) *Session {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.next++
	s := &Session{ID: r.next, conn: conn}
	r.sessions[s.ID] = s
	return s
}

// Remove 移除会话（断线时调用）
func (r *Registry) Remove(id int32) {
	r.mu.Lock()
	delete(r.sessions, id)
	r.mu.Unlock()
}

// Get 按 rid 查会话（查不到=玩家不在线）
func (r *Registry) Get(id int32) (*Session, bool) {
	r.mu.Lock()
	s, ok := r.sessions[id]
	r.mu.Unlock()
	return s, ok
}
