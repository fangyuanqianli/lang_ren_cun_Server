package wire

import (
	"bytes"
	"io"
	"testing"
)

func TestFrameRoundTrip(t *testing.T) {
	body := []byte{0x08, 0x64, 0x10, 0x02}
	frame := EncodeFrame(1003, body)
	if len(frame) != 8+len(body) {
		t.Fatalf("帧长=%d 期望=%d", len(frame), 8+len(body))
	}
	id, got, err := ParseFrame(frame)
	if err != nil {
		t.Fatalf("ParseFrame: %v", err)
	}
	if id != 1003 {
		t.Fatalf("msgId=%d", id)
	}
	if !bytes.Equal(got, body) {
		t.Fatalf("body 不一致")
	}
}

func TestParseFrameErrors(t *testing.T) {
	if _, _, err := ParseFrame([]byte{1, 2, 3}); err == nil {
		t.Fatal("短帧应报错")
	}
	frame := EncodeFrame(1, []byte{0x01})
	frame[0] = 99 // 长度头与实际不符
	if _, _, err := ParseFrame(frame); err == nil {
		t.Fatal("长度不符应报错")
	}
}

func TestVarintNegativeInt32(t *testing.T) {
	// proto3 语义：int32 负数按 64 位补码 varint 编码（客户端坐标 y=-z 常为负）
	for _, v := range []int32{-1, -6, -2147483648, 0, 1, 300} {
		var w Writer
		w.Int32(1, v)
		if v != 0 && len(w.Buf) == 0 {
			t.Fatalf("v=%d 未写出", v)
		}
		if v == 0 && len(w.Buf) != 0 {
			t.Fatal("零值不应写出（proto3）")
		}
		r := &Reader{Data: w.Buf}
		f, wt, err := r.Next()
		if v == 0 {
			if err != io.EOF {
				t.Fatalf("v=0 应读空: %v", err)
			}
			continue
		}
		if err != nil || f != 1 || wt != 0 {
			t.Fatalf("字段头错误: %v %d %d", err, f, wt)
		}
		got, err := r.Int32Val()
		if err != nil || got != v {
			t.Fatalf("int32 往返失败: 期望 %d 实际 %d err %v", v, got, err)
		}
	}
}

func TestSkipUnknownFields(t *testing.T) {
	// 手工构造：未知 varint 字段 + 已知字段 + 未知 bytes 字段 + 已知字段
	var w Writer
	w.tag(15, 0)
	w.varint(7)
	w.Int32(2, -8)
	w.tag(20, 2)
	w.varint(3)
	w.Buf = append(w.Buf, 'a', 'b', 'c')
	w.Int32(4, 9)

	r := &Reader{Data: w.Buf}
	seen := map[int32]int32{}
	for {
		f, wt, err := r.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("Next: %v", err)
		}
		switch f {
		case 2, 4:
			seen[f], err = r.Int32Val()
		default:
			err = r.Skip(wt)
		}
		if err != nil {
			t.Fatalf("字段 %d 解码: %v", f, err)
		}
	}
	if seen[2] != -8 || seen[4] != 9 {
		t.Fatalf("跳过未知字段后已知字段错乱: %v", seen)
	}
}

func TestStringAndBoolRoundTrip(t *testing.T) {
	var w Writer
	w.String(1, "狼人")
	w.Bool(2, true)
	w.Bool(3, false) // false 不写出
	w.String(4, "")
	r := &Reader{Data: w.Buf}
	f1, _, _ := r.Next()
	s, _ := r.StringVal()
	if f1 != 1 || s != "狼人" {
		t.Fatalf("string 往返失败: %q", s)
	}
	f2, _, _ := r.Next()
	b, _ := r.Int32Val()
	if f2 != 2 || b != 1 {
		t.Fatalf("bool 往返失败")
	}
	if _, _, err := r.Next(); err != io.EOF {
		t.Fatal("false/空串不应写出")
	}
}
