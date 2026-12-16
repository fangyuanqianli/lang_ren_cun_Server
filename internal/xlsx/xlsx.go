// Package xlsx 是极简的 xlsx 读写实现（只支持本项目配置表需要的子集）。
//
// 只依赖标准库 archive/zip + encoding/xml：一张表、纯文本/数值单元格、
// 共享字符串（Excel 保存时产生）与内联字符串（本包写出的格式）都支持。
// 复杂特性（公式、合并单元格、日期格式、样式）一律忽略——配置表不需要。
package xlsx

import (
	"archive/zip"
	"encoding/xml"
	"fmt"
	"strconv"
	"strings"
)

// decodeZipXML 解压并解析 zip 内的 XML 部件
func decodeZipXML(f *zip.File, v any) error {
	rc, err := f.Open()
	if err != nil {
		return fmt.Errorf("读取 %s 失败: %w", f.Name, err)
	}
	defer rc.Close()
	if err := xml.NewDecoder(rc).Decode(v); err != nil {
		return fmt.Errorf("解析 %s 失败: %w", f.Name, err)
	}
	return nil
}

// ReadSheet 读取指定工作表并展开成 [][]string（按 row/cell 的引用位置定位，空单元格补 ""）。
// sheetName 为空时取第一张表。行尾的空列会被裁掉，便于上层解析。
func ReadSheet(path, sheetName string) ([][]string, error) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return nil, fmt.Errorf("打开 xlsx 失败: %w", err)
	}
	defer zr.Close()

	files := make(map[string]*zip.File, len(zr.File))
	for _, f := range zr.File {
		files[strings.TrimPrefix(f.Name, "/")] = f
	}

	shared, err := readSharedStrings(files["xl/sharedStrings.xml"])
	if err != nil {
		return nil, err
	}

	sheetPath := ""
	if name := strings.TrimSpace(sheetName); name != "" {
		sheetPath = findSheetPath(files, name)
		if sheetPath == "" {
			return nil, fmt.Errorf("xlsx: 找不到工作表 %q", name)
		}
	} else {
		sheetPath = firstSheetPath(files)
	}
	f, ok := files[sheetPath]
	if !ok {
		return nil, fmt.Errorf("xlsx: 缺少工作表 %q", sheetPath)
	}
	return readSheetXML(f, shared)
}

// ---------- sharedStrings ----------

type sharedStringsXML struct {
	SI []struct {
		T string `xml:"t"`
		R []struct {
			T string `xml:"t"`
		} `xml:"r"`
	} `xml:"si"`
}

func readSharedStrings(f *zip.File) ([]string, error) {
	if f == nil {
		return nil, nil
	}
	var doc sharedStringsXML
	if err := decodeZipXML(f, &doc); err != nil {
		return nil, err
	}
	out := make([]string, 0, len(doc.SI))
	for _, si := range doc.SI {
		if si.T != "" || len(si.R) == 0 {
			out = append(out, si.T)
			continue
		}
		var sb strings.Builder
		for _, r := range si.R {
			sb.WriteString(r.T)
		}
		out = append(out, sb.String())
	}
	return out, nil
}

// ---------- worksheet ----------

type worksheetXML struct {
	Rows []struct {
		R     int `xml:"r,attr"`
		Cells []struct {
			Ref  string `xml:"r,attr"`
			Type string `xml:"t,attr"`
			V    string `xml:"v"`
			IS   struct {
				T string `xml:"t"`
				R []struct {
					T string `xml:"t"`
				} `xml:"r"`
			} `xml:"is"`
		} `xml:"c"`
	} `xml:"sheetData>row"`
}

func readSheetXML(f *zip.File, shared []string) ([][]string, error) {
	var doc worksheetXML
	if err := decodeZipXML(f, &doc); err != nil {
		return nil, err
	}

	rows := make([][]string, 0, len(doc.Rows))
	for _, row := range doc.Rows {
		line := make([]string, 0, len(row.Cells))
		for _, c := range row.Cells {
			col := colIndex(c.Ref)
			if col < 0 {
				continue
			}
			for len(line) < col {
				line = append(line, "")
			}
			line = append(line, cellText(c.Type, c.V, c.IS.T, shared))
		}
		for len(line) > 0 && line[len(line)-1] == "" {
			line = line[:len(line)-1]
		}
		rows = append(rows, line)
	}
	return rows, nil
}

func cellText(typ, v, inline string, shared []string) string {
	switch typ {
	case "s": // 共享字符串索引
		idx, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil || idx < 0 || idx >= len(shared) {
			return ""
		}
		return shared[idx]
	case "inlineStr":
		return inline
	case "str", "b": // 公式结果 / 布尔
		return trimNumber(v)
	default:
		return trimNumber(v)
	}
}

// trimNumber 把 Excel 存的 "1.0" 还原成 "1"，非数字原样返回。
func trimNumber(v string) string {
	s := strings.TrimSpace(v)
	if s == "" {
		return ""
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		if f == float64(int64(f)) {
			return strconv.FormatInt(int64(f), 10)
		}
		return strconv.FormatFloat(f, 'f', -1, 64)
	}
	return s
}

// colIndex 解析单元格引用（如 "AB12"）的列号，0 起。
func colIndex(ref string) int {
	n := 0
	for _, ch := range ref {
		if ch >= 'A' && ch <= 'Z' {
			n = n*26 + int(ch-'A'+1)
			continue
		}
		if ch >= 'a' && ch <= 'z' {
			n = n*26 + int(ch-'a'+1)
			continue
		}
		break
	}
	if n == 0 {
		return -1
	}
	return n - 1
}

// ---------- sheet 定位 ----------

func firstSheetPath(files map[string]*zip.File) string {
	if _, ok := files["xl/worksheets/sheet1.xml"]; ok {
		return "xl/worksheets/sheet1.xml"
	}
	for name := range files {
		if strings.HasPrefix(name, "xl/worksheets/") && strings.HasSuffix(name, ".xml") {
			return name
		}
	}
	return "xl/worksheets/sheet1.xml"
}

// findSheetPath 通过 workbook.xml + 关系表把 sheet 名映射到 worksheet 路径。
func findSheetPath(files map[string]*zip.File, sheetName string) string {
	wbFile := files["xl/workbook.xml"]
	relFile := files["xl/_rels/workbook.xml.rels"]
	if wbFile == nil || relFile == nil {
		return ""
	}
	var wb struct {
		Sheets []struct {
			Name string `xml:"name,attr"`
			RID  string `xml:"id,attr"`
		} `xml:"sheets>sheet"`
	}
	if err := decodeZipXML(wbFile, &wb); err != nil {
		return ""
	}
	var rels struct {
		Items []struct {
			ID     string `xml:"Id,attr"`
			Target string `xml:"Target,attr"`
		} `xml:"Relationship"`
	}
	if err := decodeZipXML(relFile, &rels); err != nil {
		return ""
	}
	for _, s := range wb.Sheets {
		if s.Name != sheetName {
			continue
		}
		for _, r := range rels.Items {
			if r.ID != s.RID {
				continue
			}
			target := strings.TrimPrefix(strings.TrimPrefix(r.Target, "/"), "xl/")
			if !strings.HasPrefix(target, "worksheets/") {
				target = "worksheets/" + target
			}
			return "xl/" + target
		}
	}
	return ""
}
