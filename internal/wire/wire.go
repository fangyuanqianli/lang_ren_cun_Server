// Package wire 提供两条底层编解码：
//  1. 传输帧：[4B 大端 length(含自身 8 字节头)] + [4B 大端 msgId] + protobuf body
//     与 Java 版 MessageDecoder/MessageEncoder 完全一致（maxFrame=1MB）
//  2. protobuf 最小编解码（proto3 语义：零值/空串不写出），用于替代 protoc 生成代码
package wire

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

// FrameHeaderLen = 4B 长度 + 4B 消息号
const FrameHeaderLen = 8

// MaxFrameSize 与 Java LengthFieldBasedFrameDecoder(1048576) 一致
const MaxFrameSize = 1 << 20

// EncodeFrame 打包一条完整帧（WebSocket Binary 帧的负载）
func EncodeFrame(msgID int32, body []byte) []byte {
	out := make([]byte, FrameHeaderLen, FrameHeaderLen+len(body))
	binary.BigEndian.PutUint32(out[0:4], uint32(FrameHeaderLen+len(body)))
	binary.BigEndian.PutUint32(out[4:8], uint32(msgID))
	return append(out, body...)
}

// ParseFrame 从 WebSocket Binary 帧负载中拆出消息号与 protobuf 包体
func ParseFrame(payload []byte) (msgID int32, body []byte, err error) {
	if len(payload) < FrameHeaderLen {
		return 0, nil, fmt.Errorf("帧过短: %d 字节", len(payload))
	}
	length := binary.BigEndian.Uint32(payload[0:4])
	if int(length) != len(payload) {
		return 0, nil, fmt.Errorf("帧长度不符: 头=%d 实际=%d", length, len(payload))
	}
	return int32(binary.BigEndian.Uint32(payload[4:8])), payload[FrameHeaderLen:], nil
}

// ---------------------------------------------------------------------------
// protobuf 编码（写侧）：字段只写非零值，与 Java proto3 生成代码行为一致
// ---------------------------------------------------------------------------

type Writer struct {
	Buf []byte
}

func (w *Writer) varint(v uint64) {
	for v >= 0x80 {
		w.Buf = append(w.Buf, byte(v)|0x80)
		v >>= 7
	}
	w.Buf = append(w.Buf, byte(v))
}

func (w *Writer) tag(field int, wt byte) {
	w.varint(uint64(field)<<3 | uint64(wt))
}

// Int32 写 int32/varint 字段（int32 语义：负数按 64 位补码编码）
func (w *Writer) Int32(field int, v int32) {
	if v == 0 {
		return
	}
	w.tag(field, 0)
	w.varint(uint64(v))
}

// Bool 写 bool 字段（false 不写，读侧默认 false）
func (w *Writer) Bool(field int, v bool) {
	if !v {
		return
	}
	w.tag(field, 0)
	w.varint(1)
}

func (w *Writer) String(field int, s string) {
	if s == "" {
		return
	}
	w.tag(field, 2)
	w.varint(uint64(len(s)))
	w.Buf = append(w.Buf, s...)
}

// Bytes 写嵌套消息 / bytes 字段（空内容不写）
func (w *Writer) Bytes(field int, b []byte) {
	if len(b) == 0 {
		return
	}
	w.tag(field, 2)
	w.varint(uint64(len(b)))
	w.Buf = append(w.Buf, b...)
}

// ---------------------------------------------------------------------------
// protobuf 解码（读侧）：容忍未知字段（按 wire type 跳过）
// ---------------------------------------------------------------------------

var (
	ErrTruncated = errors.New("protobuf: 数据截断")
	ErrWireType  = errors.New("protobuf: 不支持的 wire type")
)

type Reader struct {
	Data []byte
	Pos  int
}

// Next 返回下一个字段；数据读完返回 io.EOF
func (r *Reader) Next() (field int32, wt byte, err error) {
	if r.Pos >= len(r.Data) {
		return 0, 0, io.EOF
	}
	key, err := r.varint()
	if err != nil {
		return 0, 0, err
	}
	return int32(key >> 3), byte(key & 7), nil
}

func (r *Reader) varint() (uint64, error) {
	var v uint64
	var shift uint
	for {
		if r.Pos >= len(r.Data) {
			return 0, ErrTruncated
		}
		b := r.Data[r.Pos]
		r.Pos++
		v |= uint64(b&0x7f) << shift
		if b&0x80 == 0 {
			return v, nil
		}
		shift += 7
		if shift >= 64 {
			return 0, errors.New("protobuf: varint 溢出")
		}
	}
}

// Int32Val 读取 varint 值（取低 32 位，与 Java int32 解码一致）
func (r *Reader) Int32Val() (int32, error) {
	v, err := r.varint()
	return int32(uint32(v)), err
}

func (r *Reader) BytesVal() ([]byte, error) {
	n, err := r.varint()
	if err != nil {
		return nil, err
	}
	if uint64(len(r.Data)-r.Pos) < n {
		return nil, ErrTruncated
	}
	b := r.Data[r.Pos : r.Pos+int(n)]
	r.Pos += int(n)
	return b, nil
}

func (r *Reader) StringVal() (string, error) {
	b, err := r.BytesVal()
	return string(b), err
}

// Skip 按当前 wire type 跳过一个未知字段
func (r *Reader) Skip(wt byte) error {
	switch wt {
	case 0:
		_, err := r.varint()
		return err
	case 1:
		return r.skipN(8)
	case 2:
		_, err := r.BytesVal()
		return err
	case 5:
		return r.skipN(4)
	default:
		return fmt.Errorf("%w: %d", ErrWireType, wt)
	}
}

func (r *Reader) skipN(n int) error {
	if len(r.Data)-r.Pos < n {
		return ErrTruncated
	}
	r.Pos += n
	return nil
}
