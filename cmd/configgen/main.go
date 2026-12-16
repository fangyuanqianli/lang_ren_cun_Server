// configgen 是建筑配置表导出工具：config/buildings.xlsx → 服务端 Go 常量 + 客户端 JSON。
//
// 用法（在服务端仓库根目录执行）：
//
//	go run ./cmd/configgen -template      # 首次：生成配置表模板 config/buildings.xlsx
//	go run ./cmd/configgen                # 读表并生成 internal/config/buildings_gen.go
//	go run ./cmd/configgen -json "D:\workspace_view\ghost-in-school_-client\config\buildings.json"
//
// 改数值只需编辑 Excel（新增等级 = 新增一行），然后重跑第二条命令。两端代码都不用动。
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"go/format"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"langrencun/internal/xlsx"
)

// Level 与 internal/config.Level 一一对应（生成代码里按字段名书写）
type Level struct {
	ID             int32
	Code           string
	Name           string
	Level          int32
	MaxHp          int32
	UpgradeCost    int32
	FootprintX     int32
	FootprintZ     int32
	AttackDamage   int32
	AttackRange    float64
	AttackInterval float64
	IncomePerSec   int32
	VisualScale    float64
	TintHex        string
	Note           string
}

func main() {
	xlsxPath := flag.String("xlsx", "config/buildings.xlsx", "Excel 配置表路径")
	goPath := flag.String("go", "internal/config/buildings_gen.go", "生成的 Go 配置代码路径")
	jsonPath := flag.String("json", "", "生成的客户端 JSON 路径（留空则不生成）")
	sheet := flag.String("sheet", "buildings", "工作表名")
	mkTemplate := flag.Bool("template", false, "仅生成配置表模板（已存在则不覆盖）")
	flag.Parse()

	if *mkTemplate {
		if _, err := os.Stat(*xlsxPath); err == nil {
			log.Fatalf("%s 已存在，未覆盖（如需重建请先删除）", *xlsxPath)
		}
		if err := os.MkdirAll(filepath.Dir(*xlsxPath), 0o755); err != nil {
			log.Fatalf("创建目录失败: %v", err)
		}
		if err := xlsx.WriteSheet(*xlsxPath, *sheet, templateRows()); err != nil {
			log.Fatalf("生成模板失败: %v", err)
		}
		fmt.Printf("已生成配置表模板: %s（用 Excel 打开编辑，改完运行 go run ./cmd/configgen）\n", *xlsxPath)
		return
	}

	rows, err := xlsx.ReadSheet(*xlsxPath, *sheet)
	if err != nil {
		log.Fatalf("读取配置表失败: %v（首次使用请先跑 -template 生成模板）", err)
	}
	levels, err := parseRows(rows)
	if err != nil {
		log.Fatalf("解析配置表失败: %v", err)
	}
	if err := validate(levels); err != nil {
		log.Fatalf("配置表校验失败: %v", err)
	}
	if err := writeGo(*goPath, levels); err != nil {
		log.Fatalf("生成 Go 配置失败: %v", err)
	}
	fmt.Printf("已生成 %s（%d 行配置）\n", *goPath, len(levels))
	if *jsonPath != "" {
		if err := writeJSON(*jsonPath, levels); err != nil {
			log.Fatalf("生成客户端 JSON 失败: %v", err)
		}
		fmt.Printf("已生成 %s\n", *jsonPath)
	}
	printSummary(levels)
}

// parseRows 按表头 key 定位列，跳过中文说明行与空行
func parseRows(rows [][]string) ([]Level, error) {
	headIdx := -1
	cols := map[string]int{}
	for i, row := range rows {
		if i >= 5 {
			break
		}
		candidate := map[string]int{}
		for j, cell := range row {
			candidate[strings.TrimSpace(strings.ToLower(cell))] = j
		}
		if _, ok := candidate["id"]; ok {
			if _, ok := candidate["level"]; ok {
				headIdx, cols = i, candidate
				break
			}
		}
	}
	if headIdx < 0 {
		return nil, fmt.Errorf("找不到表头行（需包含 id 与 level 列）")
	}
	for _, key := range requiredCols {
		if _, ok := cols[strings.ToLower(key)]; !ok {
			return nil, fmt.Errorf("缺少列 %q", key)
		}
	}

	get := func(row []string, key string) string {
		c, ok := cols[strings.ToLower(key)]
		if !ok || c < 0 || c >= len(row) {
			return ""
		}
		return strings.TrimSpace(row[c])
	}

	var out []Level
	for i := headIdx + 1; i < len(rows); i++ {
		row := rows[i]
		idText := get(row, "id")
		if idText == "" {
			continue
		}
		id, err := strconv.ParseInt(idText, 10, 32)
		if err != nil {
			continue // 中文说明行 / 注释行：id 列不是数字就跳过
		}
		var lv Level
		lv.ID = int32(id)
		lv.Code = get(row, "code")
		lv.Name = get(row, "name")
		lv.Note = get(row, "note")
		lv.TintHex = strings.ToUpper(get(row, "tintHex"))
		nums := []struct {
			key string
			dst *int32
		}{
			{"level", &lv.Level}, {"maxHp", &lv.MaxHp}, {"upgradeCost", &lv.UpgradeCost},
			{"footprintX", &lv.FootprintX}, {"footprintZ", &lv.FootprintZ},
			{"attackDamage", &lv.AttackDamage}, {"incomePerSec", &lv.IncomePerSec},
		}
		for _, n := range nums {
			v, err := parseInt(get(row, n.key))
			if err != nil {
				return nil, fmt.Errorf("第 %d 行 %s=%q 不是整数", i+1, n.key, get(row, n.key))
			}
			*n.dst = v
		}
		var err2 error
		if lv.AttackRange, err2 = parseFloat(get(row, "attackRange")); err2 != nil {
			return nil, fmt.Errorf("第 %d 行 attackRange 不是数字", i+1)
		}
		if lv.AttackInterval, err2 = parseFloat(get(row, "attackInterval")); err2 != nil {
			return nil, fmt.Errorf("第 %d 行 attackInterval 不是数字", i+1)
		}
		scaleText := get(row, "visualScale")
		if scaleText == "" {
			lv.VisualScale = 1
		} else if lv.VisualScale, err2 = parseFloat(scaleText); err2 != nil {
			return nil, fmt.Errorf("第 %d 行 visualScale 不是数字", i+1)
		}
		if lv.VisualScale <= 0 {
			lv.VisualScale = 1
		}
		if lv.TintHex == "" {
			lv.TintHex = "#FFFFFF"
		}
		out = append(out, lv)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("没有任何数据行")
	}
	sort.SliceStable(out, func(a, b int) bool {
		if out[a].ID != out[b].ID {
			return out[a].ID < out[b].ID
		}
		return out[a].Level < out[b].Level
	})
	return out, nil
}

var tintPattern = regexp.MustCompile(`^#[0-9A-F]{6}$`)

func validate(levels []Level) error {
	byID := map[int32][]Level{}
	order := []int32{}
	for _, lv := range levels {
		if _, ok := byID[lv.ID]; !ok {
			order = append(order, lv.ID)
		}
		byID[lv.ID] = append(byID[lv.ID], lv)
	}
	for _, id := range order {
		list := byID[id]
		first := list[0]
		if first.Code == "" || first.Name == "" {
			return fmt.Errorf("建筑 id=%d 缺少 code/name", id)
		}
		for i, lv := range list {
			if lv.Level != int32(i+1) {
				return fmt.Errorf("建筑 id=%d 等级必须从 1 连续递增，第 %d 条是 level=%d", id, i+1, lv.Level)
			}
			if lv.Code != first.Code || lv.Name != first.Name {
				return fmt.Errorf("建筑 id=%d 的 code/name 在各等级必须一致", id)
			}
			if lv.MaxHp < 1 {
				return fmt.Errorf("建筑 id=%d level=%d 血量必须 >= 1", id, lv.Level)
			}
			if lv.FootprintX < 1 || lv.FootprintZ < 1 {
				return fmt.Errorf("建筑 id=%d level=%d 占格必须 >= 1", id, lv.Level)
			}
			if lv.UpgradeCost < 0 || (lv.Level == 1 && lv.UpgradeCost <= 0) {
				return fmt.Errorf("建筑 id=%d level=%d 花费非法（建造造价必须 > 0）：%d", id, lv.Level, lv.UpgradeCost)
			}
			if !tintPattern.MatchString(lv.TintHex) {
				return fmt.Errorf("建筑 id=%d level=%d tintHex=%q 非法（需 #RRGGBB）", id, lv.Level, lv.TintHex)
			}
			if lv.AttackDamage > 0 && (lv.AttackRange <= 0 || lv.AttackInterval <= 0) {
				return fmt.Errorf("建筑 id=%d level=%d 有攻击伤害就必须有射程与间隔", id, lv.Level)
			}
			if lv.IncomePerSec < 0 {
				return fmt.Errorf("建筑 id=%d level=%d 产出不能为负", id, lv.Level)
			}
		}
	}
	return nil
}

func writeGo(path string, levels []Level) error {
	var sb strings.Builder
	sb.WriteString("// Code generated by cmd/configgen from config/buildings.xlsx; DO NOT EDIT.\n")
	sb.WriteString("// 改数值请编辑 Excel 后重跑：go run ./cmd/configgen\n\n")
	sb.WriteString("package config\n\n")
	sb.WriteString("// Table 全部「建筑 × 等级」配置行（按 id、level 升序）\n")
	sb.WriteString("var Table = []Level{\n")
	for _, lv := range levels {
		fmt.Fprintf(&sb, "\t{ID: %d, Code: %q, Name: %q, Level: %d, MaxHp: %d, UpgradeCost: %d, "+
			"FootprintX: %d, FootprintZ: %d, AttackDamage: %d, AttackRange: %s, AttackInterval: %s, "+
			"IncomePerSec: %d, VisualScale: %s, TintHex: %q, Note: %q},\n",
			lv.ID, lv.Code, lv.Name, lv.Level, lv.MaxHp, lv.UpgradeCost,
			lv.FootprintX, lv.FootprintZ, lv.AttackDamage,
			fmtFloat(lv.AttackRange), fmtFloat(lv.AttackInterval), lv.IncomePerSec,
			fmtFloat(lv.VisualScale), lv.TintHex, lv.Note)
	}
	sb.WriteString("}\n")

	src, err := format.Source([]byte(sb.String()))
	if err != nil {
		return fmt.Errorf("生成代码格式化失败: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, src, 0o644)
}

func writeJSON(path string, levels []Level) error {
	type jsonLevel struct {
		ID             int32   `json:"id"`
		Code           string  `json:"code"`
		Name           string  `json:"name"`
		Level          int32   `json:"level"`
		MaxHp          int32   `json:"maxHp"`
		UpgradeCost    int32   `json:"upgradeCost"`
		FootprintX     int32   `json:"footprintX"`
		FootprintZ     int32   `json:"footprintZ"`
		AttackDamage   int32   `json:"attackDamage"`
		AttackRange    float64 `json:"attackRange"`
		AttackInterval float64 `json:"attackInterval"`
		IncomePerSec   int32   `json:"incomePerSec"`
		VisualScale    float64 `json:"visualScale"`
		TintHex        string  `json:"tintHex"`
		Note           string  `json:"note,omitempty"`
	}
	doc := struct {
		Source string      `json:"source"`
		Levels []jsonLevel `json:"levels"`
	}{Source: "config/buildings.xlsx（go run ./cmd/configgen 生成，勿手改）"}
	for _, lv := range levels {
		doc.Levels = append(doc.Levels, jsonLevel{
			ID: lv.ID, Code: lv.Code, Name: lv.Name, Level: lv.Level,
			MaxHp: lv.MaxHp, UpgradeCost: lv.UpgradeCost,
			FootprintX: lv.FootprintX, FootprintZ: lv.FootprintZ,
			AttackDamage: lv.AttackDamage, AttackRange: lv.AttackRange, AttackInterval: lv.AttackInterval,
			IncomePerSec: lv.IncomePerSec, VisualScale: lv.VisualScale, TintHex: lv.TintHex, Note: lv.Note,
		})
	}
	buf, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, append(buf, '\n'), 0o644)
}

func printSummary(levels []Level) {
	byID := map[int32][]Level{}
	order := []int32{}
	for _, lv := range levels {
		if _, ok := byID[lv.ID]; !ok {
			order = append(order, lv.ID)
		}
		byID[lv.ID] = append(byID[lv.ID], lv)
	}
	sort.Slice(order, func(a, b int) bool { return order[a] < order[b] })
	fmt.Println("配置摘要：")
	for _, id := range order {
		list := byID[id]
		costs := make([]string, 0, len(list))
		hps := make([]string, 0, len(list))
		for _, lv := range list {
			costs = append(costs, strconv.Itoa(int(lv.UpgradeCost)))
			hps = append(hps, strconv.Itoa(int(lv.MaxHp)))
		}
		fmt.Printf("  id=%d %-7s %-4s 等级 1~%d  造价[%s]  血量[%s]\n",
			id, list[0].Code, list[0].Name, len(list), strings.Join(costs, ","), strings.Join(hps, ","))
	}
}

func parseInt(s string) (int32, error) {
	if s == "" {
		return 0, nil
	}
	v, err := strconv.ParseInt(strings.TrimSpace(s), 10, 32)
	return int32(v), err
}

func parseFloat(s string) (float64, error) {
	if s == "" {
		return 0, nil
	}
	return strconv.ParseFloat(strings.TrimSpace(s), 64)
}

func fmtFloat(v float64) string {
	if v == float64(int64(v)) {
		return strconv.FormatInt(int64(v), 10)
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}
