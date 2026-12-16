package xlsx

import (
	"path/filepath"
	"testing"
)

// 写出的 xlsx 必须能被自己读回（配置表生成链路的最小回归）
func TestWriteReadRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sheet.xlsx")
	rows := [][]string{
		{"id", "code", "name", "level"},
		{"建筑ID", "英文标识", "显示名", "等级"},
		{"0", "wall", "木墙", "1"},
		{"1", "turret", "炮塔", "3"}, // 中间不空
		{"2", "mine", "矿脉", "2"},
	}
	if err := WriteSheet(path, "buildings", rows); err != nil {
		t.Fatalf("写失败: %v", err)
	}
	got, err := ReadSheet(path, "buildings")
	if err != nil {
		t.Fatalf("读失败: %v", err)
	}
	if len(got) != len(rows) {
		t.Fatalf("行数 %d，期望 %d: %v", len(got), len(rows), got)
	}
	for i := range rows {
		if len(got[i]) != len(rows[i]) {
			t.Fatalf("第 %d 行列数 %d，期望 %d: %v", i+1, len(got[i]), len(rows[i]), got[i])
		}
		for j := range rows[i] {
			if got[i][j] != rows[i][j] {
				t.Fatalf("第 %d 行第 %d 列 %q，期望 %q", i+1, j+1, got[i][j], rows[i][j])
			}
		}
	}
}

// 找不到工作表要报错（避免静默读错表）
func TestReadMissingSheet(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sheet.xlsx")
	if err := WriteSheet(path, "buildings", [][]string{{"a"}}); err != nil {
		t.Fatalf("写失败: %v", err)
	}
	if _, err := ReadSheet(path, "nope"); err == nil {
		t.Fatal("不存在的 sheet 应报错")
	}
}

// 空 sheet 名 = 取第一张表
func TestReadFirstSheet(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sheet.xlsx")
	if err := WriteSheet(path, "任意名字", [][]string{{"x", "y"}}); err != nil {
		t.Fatalf("写失败: %v", err)
	}
	got, err := ReadSheet(path, "")
	if err != nil {
		t.Fatalf("读失败: %v", err)
	}
	if len(got) != 1 || len(got[0]) != 2 || got[0][0] != "x" {
		t.Fatalf("首表读取错误: %v", got)
	}
}

func TestColIndex(t *testing.T) {
	cases := map[string]int{"A1": 0, "B2": 1, "Z9": 25, "AA1": 26, "AB12": 27, "": -1}
	for ref, want := range cases {
		if got := colIndex(ref); got != want {
			t.Fatalf("%q → %d，期望 %d", ref, got, want)
		}
	}
}
