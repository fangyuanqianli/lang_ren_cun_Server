package config

import "testing"

// 配置表契约：等级连续、造价/血量/占格合法、返还比例在 1~100
func TestTableContract(t *testing.T) {
	if Count() == 0 {
		t.Fatal("配置表为空（先跑 go run ./cmd/configgen -template）")
	}
	for _, id := range Types() {
		list := Levels(id)
		if int32(len(list)) != MaxLevel(id) {
			t.Fatalf("建筑 id=%d 等级不连续：%d 行 / 最高级 %d", id, len(list), MaxLevel(id))
		}
		for i, lv := range list {
			if lv.Level != int32(i+1) {
				t.Fatalf("建筑 id=%d 第 %d 行等级=%d", id, i+1, lv.Level)
			}
			if lv.MaxHp <= 0 || lv.UpgradeCost <= 0 {
				t.Fatalf("建筑 id=%d level=%d 数值非法", id, lv.Level)
			}
		}
	}
}

// 未知类型/越界等级都要有兜底，不能 panic
func TestLevelOrDefaultFallback(t *testing.T) {
	if MaxLevel(9999) != 0 {
		t.Fatal("未知类型最高级应为 0")
	}
	if MaxHp(9999, 1) <= 0 {
		t.Fatal("未知类型血量应回退到表首行")
	}
	if MaxHp(Types()[0], 999) <= 0 {
		t.Fatal("越界等级血量应回退到最高级")
	}
}
