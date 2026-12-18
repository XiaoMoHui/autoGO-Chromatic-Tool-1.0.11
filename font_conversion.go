package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// lazyElfFontConfig 是懒人精灵单条私有字库配置解析后的中间结构。
type lazyElfFontConfig struct {
	Name      string
	Rect      [4]int
	Text      string
	Threshold string
	Sim       float64
	DictName  string
}

// convertLazyElfFontConfig 将懒人精灵字库格式转换为 AutoGo 的 Fontcfg 格式。
// 支持：
//   - Lua 数组：转 Go 切片（[]*Fontcfg）；
//   - Lua 表格：转 Go map（map[string]*Fontcfg）；
//   - 单条/多条变量：转 Go 变量（var X = &Fontcfg{...}）。
//
// 懒人格式为 {备注名称, 字库句柄, 坐标/范围, 查找文本, 二值化颜色, 置信度, 附加参数, 附加参数}，
// 最后两个附加参数不参与转换；坐标同时支持 {x1,y1,x2,y2} 与平铺的 x1,y1,x2,y2；
// AutoGo 侧缺少的 屏幕 ID 固定 0。
func convertLazyElfFontConfig(text string) (lazyElfConversion, error) {
	trimmed := strings.TrimSpace(strings.TrimPrefix(text, "\ufeff"))
	if trimmed == "" {
		return lazyElfConversion{}, fmt.Errorf("请输入懒人精灵格式内容")
	}
	trimmed = strings.TrimSpace(strings.TrimRight(trimmed, "; \t\r\n"))

	code, kind, err := buildLazyElfGroups(trimmed, buildLazyElfFontGoCode)
	if err != nil {
		return lazyElfConversion{}, err
	}
	return lazyElfConversion{Code: code, Kind: kind}, nil
}

func buildLazyElfFontGoCode(variableName string, value luaLiteralValue) (string, string, error) {
	if value.kind != luaLiteralKindTable || value.table == nil {
		return "", "", fmt.Errorf("未找到字库配置表")
	}
	table := value.table

	if looksLikeLazyElfRow(table) {
		row, err := parseLazyElfFontRow(table)
		if err != nil {
			return "", "", err
		}
		name := strings.TrimSpace(variableName)
		if name == "" {
			name = "Zikuvar"
		}
		if err := validateLazyElfGoVarName(name); err != nil {
			return "", "", err
		}
		code := fmt.Sprintf("var %s = &Fontcfg{%s}", name, formatLazyElfFontConfigFields(row))
		return code, "变量格式 → Go 变量", nil
	}

	if len(table.entries) == 0 {
		return "", "", fmt.Errorf("Lua 表中没有字库配置")
	}

	keyed := table.entries[0].keyed
	for _, entry := range table.entries {
		if entry.keyed != keyed {
			return "", "", fmt.Errorf("Lua 表不能混用数组项和键值项")
		}
	}

	if keyed {
		name := strings.TrimSpace(variableName)
		if name == "" {
			name = "Zikumap"
		}
		if err := validateLazyElfGoVarName(name); err != nil {
			return "", "", err
		}
		var b strings.Builder
		fmt.Fprintf(&b, "// %s map\nvar %s = map[string]*Fontcfg{\n", name, name)
		seen := make(map[string]bool, len(table.entries))
		for _, entry := range table.entries {
			if entry.key == "" {
				return "", "", fmt.Errorf("表格键不能为空")
			}
			if seen[entry.key] {
				return "", "", fmt.Errorf("表格键 %q 重复，无法生成 Go map", entry.key)
			}
			seen[entry.key] = true
			if entry.value.kind != luaLiteralKindTable || entry.value.table == nil {
				return "", "", fmt.Errorf("表格键 %q 对应的值必须是字库配置行", entry.key)
			}
			row, err := parseLazyElfFontRow(entry.value.table)
			if err != nil {
				return "", "", fmt.Errorf("表格键 %q 对应行无效：%w", entry.key, err)
			}
			fmt.Fprintf(&b, "\t%s: {%s},\n", strconv.Quote(entry.key), formatLazyElfFontConfigFields(row))
		}
		b.WriteString("}")
		return b.String(), "Lua 表格 → Go map", nil
	}

	name := strings.TrimSpace(variableName)
	if name == "" {
		name = "Zikuslice"
	}
	if err := validateLazyElfGoVarName(name); err != nil {
		return "", "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "// %s 切片\nvar %s = []*Fontcfg{\n", name, name)
	for i, entry := range table.entries {
		if entry.value.kind != luaLiteralKindTable || entry.value.table == nil {
			return "", "", fmt.Errorf("第 %d 项必须是字库配置行", i+1)
		}
		row, err := parseLazyElfFontRow(entry.value.table)
		if err != nil {
			return "", "", fmt.Errorf("第 %d 项无效：%w", i+1, err)
		}
		fmt.Fprintf(&b, "\t{%s},\n", formatLazyElfFontConfigFields(row))
	}
	b.WriteString("}")
	return b.String(), "Lua 数组 → Go 切片", nil
}

func parseLazyElfFontRow(table *luaLiteralTableData) (lazyElfFontConfig, error) {
	row := lazyElfFontConfig{}
	if table == nil || len(table.entries) == 0 {
		return row, fmt.Errorf("字库配置行为空")
	}
	for _, entry := range table.entries {
		if entry.keyed {
			return row, fmt.Errorf("字库配置行不支持键值项")
		}
	}
	entries := table.entries

	textIndex, thresholdIndex, simIndex := 3, 4, 5
	flat := len(entries) >= 9 && entries[2].value.kind == luaLiteralKindNumber
	if flat {
		if len(entries) < 9 || len(entries) > 11 {
			return row, fmt.Errorf("字库配置行（平铺坐标）应为 9~11 项（名称, 字库句柄, x1, y1, x2, y2, 查找文本, 二值化颜色, 置信度, 附加参数...），实际为 %d 项", len(entries))
		}
		for i := 0; i < 4; i++ {
			value, err := lazyElfNumberToInt(entries[2+i].value, fmt.Sprintf("坐标 %d", i+1))
			if err != nil {
				return row, err
			}
			row.Rect[i] = value
		}
		textIndex, thresholdIndex, simIndex = 6, 7, 8
	} else {
		if len(entries) < 6 || len(entries) > 8 {
			return row, fmt.Errorf("字库配置行应为 6~8 项（名称, 字库句柄, {x1,y1,x2,y2}, 查找文本, 二值化颜色, 置信度, 附加参数...），实际为 %d 项", len(entries))
		}
		rectValue := entries[2].value
		if rectValue.kind != luaLiteralKindTable || rectValue.table == nil {
			return row, fmt.Errorf("第 3 项应为 {x1,y1,x2,y2} 范围表或平铺坐标")
		}
		rectTable := rectValue.table
		if len(rectTable.entries) != 4 {
			return row, fmt.Errorf("范围 {x1,y1,x2,y2} 应包含 4 个整数，实际为 %d 项", len(rectTable.entries))
		}
		for i, entry := range rectTable.entries {
			if entry.keyed {
				return row, fmt.Errorf("范围表不支持键值项")
			}
			value, err := lazyElfNumberToInt(entry.value, fmt.Sprintf("范围坐标 %d", i+1))
			if err != nil {
				return row, err
			}
			row.Rect[i] = value
		}
	}

	if entries[0].value.kind != luaLiteralKindString {
		return row, fmt.Errorf("第 1 项备注名称必须是字符串")
	}
	row.Name = entries[0].value.str

	dictName, err := lazyElfFontDictName(entries[1].value)
	if err != nil {
		return row, err
	}
	row.DictName = dictName

	if entries[textIndex].value.kind != luaLiteralKindString {
		return row, fmt.Errorf("查找文本项必须是字符串")
	}
	text := strings.TrimSpace(entries[textIndex].value.str)
	if text == "" {
		return row, fmt.Errorf("查找文本不能为空")
	}
	row.Text = text

	if entries[thresholdIndex].value.kind != luaLiteralKindString {
		return row, fmt.Errorf("二值化颜色项必须是字符串")
	}
	threshold := strings.TrimSpace(entries[thresholdIndex].value.str)
	if threshold == "" {
		return row, fmt.Errorf("二值化颜色不能为空")
	}
	row.Threshold = threshold

	sim, err := lazyElfNumberToFloat(entries[simIndex].value, "置信度")
	if err != nil {
		return row, err
	}
	row.Sim = sim
	return row, nil
}

// lazyElfFontDictName 把懒人字库句柄（数字或字符串）统一转换为字符串。
func lazyElfFontDictName(value luaLiteralValue) (string, error) {
	switch value.kind {
	case luaLiteralKindString:
		name := strings.TrimSpace(value.str)
		if name == "" {
			return "", fmt.Errorf("字库句柄不能为空")
		}
		return name, nil
	case luaLiteralKindNumber:
		if value.num == math.Trunc(value.num) {
			return strconv.FormatInt(int64(value.num), 10), nil
		}
		return strconv.FormatFloat(value.num, 'f', -1, 64), nil
	}
	return "", fmt.Errorf("字库句柄必须是字符串或数字")
}

func formatLazyElfFontConfigFields(row lazyElfFontConfig) string {
	parts := []string{
		"Name: " + strconv.Quote(row.Name),
		fmt.Sprintf("Rect: [4]int{%d, %d, %d, %d}", row.Rect[0], row.Rect[1], row.Rect[2], row.Rect[3]),
		"Text: " + strconv.Quote(row.Text),
		"Threshold: " + strconv.Quote(row.Threshold),
		"Sim: " + formatLazyElfFloat(row.Sim),
		"DictName: " + strconv.Quote(row.DictName),
		"DisplayID: 0",
	}
	return strings.Join(parts, ", ")
}
