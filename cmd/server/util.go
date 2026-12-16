package main

import (
	"strings"

	"langrencun/internal/wire"
)

// 辅助函数

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

// parseFrame 拆帧：[4B 大端 length(含自身)] [4B 大端 msgId] + protobuf body
func parseFrame(payload []byte) (msgID int32, body []byte, err error) {
	return wire.ParseFrame(payload)
}

// isAddrInUse 端口已被占用的常见错误判断（Windows: WSAEADDRINUSE / 通用: "address already in use"）
func isAddrInUse(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "address already in use") ||
		strings.Contains(msg, "only one usage of each socket address") ||
		strings.Contains(msg, "wsaeaddrinuse")
}
