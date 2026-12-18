package main

import (
	"fmt"
	"strconv"
	"strings"
)

// lazyElfImageConfig 是懒人精灵单条私有找图配置解析后的中间结构。
type lazyElfImageConfig struct {
	Name    string
	Rect    [4]int
	Picture string
	IsGray  bool
	Sim     float64
}

// convertLazyElfImageConfig 将懒人精灵找图格式转换为 AutoGo 的 Imagecfg 格式。
// 支持：
//   - Lua 数组：转 Go 切片（[]*Imagecfg）；
//   - Lua 表格：转 Go map（map[string]*Imagecfg）；
//   - 单条/多条变量：转 Go 变量（var X = &Imagecfg{...}）。
//
// 懒人格式为 {名称, 坐标/范围, 图片, 置信度, 是否灰度}，
// 坐标同时支持 {x1,y1,x2,y2} 与平铺的 x1,y1,x2,y2；
// AutoGo 侧缺少的 是否透明图 固定 false、屏幕 ID 固定 0。
func convertLazyElfImageConfig(text string) (lazyElfConversion, error) {
	trimmed := strings.TrimSpace(strings.TrimPrefix(text, "\ufeff"))
	if trimmed == "" {
		return lazyElfConversion{}, fmt.Errorf("请输入懒人精灵格式内容")
	}
	trimmed = strings.TrimSpace(strings.TrimRight(trimmed, "; \t\r\n"))

	code, kind, err := buildLazyElfGroups(trimmed, buildLazyElfImageGoCode)
	if err != nil {
		return lazyElfConversion{}, err
	}
	return lazyElfConversion{Code: code, Kind: kind}, nil
}

func buildLazyElfImageGoCode(variableName string, value luaLiteralValue) (string, string, error) {
	if value.kind != luaLiteralKindTable || value.table == nil {
		return "", "", fmt.Errorf("未找到图片配置表")
	}
	table := value.table

	if looksLikeLazyElfRow(table) {
		row, err := parseLazyElfImageRow(table)
		if err != nil {
			return "", "", err
		}
		name := strings.TrimSpace(variableName)
		if name == "" {
			name = "Zhaotuvar"
		}
		if err := validateLazyElfGoVarName(name); err != nil {
			return "", "", err
		}
		code := fmt.Sprintf("var %s = &Imagecfg{%s}", name, formatLazyElfImageConfigFields(row))
		return code, "变量格式 → Go 变量", nil
	}

	if len(table.entries) == 0 {
		return "", "", fmt.Errorf("Lua 表中没有图片配置")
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
			name = "Zhaotumap"
		}
		if err := validateLazyElfGoVarName(name); err != nil {
			return "", "", err
		}
		var b strings.Builder
		fmt.Fprintf(&b, "// %s map\nvar %s = map[string]*Imagecfg{\n", name, name)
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
				return "", "", fmt.Errorf("表格键 %q 对应的值必须是图片配置行", entry.key)
			}
			row, err := parseLazyElfImageRow(entry.value.table)
			if err != nil {
				return "", "", fmt.Errorf("表格键 %q 对应行无效：%w", entry.key, err)
			}
			fmt.Fprintf(&b, "\t%s: {%s},\n", strconv.Quote(entry.key), formatLazyElfImageConfigFields(row))
		}
		b.WriteString("}")
		return b.String(), "Lua 表格 → Go map", nil
	}

	name := strings.TrimSpace(variableName)
	if name == "" {
		name = "Zhaotuslice"
	}
	if err := validateLazyElfGoVarName(name); err != nil {
		return "", "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "// %s 切片\nvar %s = []*Imagecfg{\n", name, name)
	for i, entry := range table.entries {
		if entry.value.kind != luaLiteralKindTable || entry.value.table == nil {
			return "", "", fmt.Errorf("第 %d 项必须是图片配置行", i+1)
		}
		row, err := parseLazyElfImageRow(entry.value.table)
		if err != nil {
			return "", "", fmt.Errorf("第 %d 项无效：%w", i+1, err)
		}
		fmt.Fprintf(&b, "\t{%s},\n", formatLazyElfImageConfigFields(row))
	}
	b.WriteString("}")
	return b.String(), "Lua 数组 → Go 切片", nil
}

func parseLazyElfImageRow(table *luaLiteralTableData) (lazyElfImageConfig, error) {
	row := lazyElfImageConfig{}
	if table == nil || len(table.entries) == 0 {
		return row, fmt.Errorf("图片配置行为空")
	}
	for _, entry := range table.entries {
		if entry.keyed {
			return row, fmt.Errorf("图片配置行不支持键值项")
		}
	}
	entries := table.entries
	if len(entries) != 5 && len(entries) != 8 {
		return row, fmt.Errorf("图片配置行应为 5 项（名称, {x1,y1,x2,y2}, 图片, 置信度, 是否灰度）或 8 项（名称, x1, y1, x2, y2, 图片, 置信度, 是否灰度），实际为 %d 项", len(entries))
	}
	if entries[0].value.kind != luaLiteralKindString {
		return row, fmt.Errorf("第 1 项名称必须是字符串")
	}
	row.Name = entries[0].value.str

	pictureIndex, simIndex, grayIndex := 2, 3, 4
	if len(entries) == 8 {
		for i := 0; i < 4; i++ {
			value, err := lazyElfNumberToInt(entries[1+i].value, fmt.Sprintf("坐标 %d", i+1))
			if err != nil {
				return row, err
			}
			row.Rect[i] = value
		}
		pictureIndex, simIndex, grayIndex = 5, 6, 7
	} else {
		rectValue := entries[1].value
		if rectValue.kind != luaLiteralKindTable || rectValue.table == nil {
			return row, fmt.Errorf("第 2 项应为 {x1,y1,x2,y2} 范围表或平铺坐标")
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

	if entries[pictureIndex].value.kind != luaLiteralKindString {
		return row, fmt.Errorf("图片项必须是字符串")
	}
	picture := strings.TrimSpace(entries[pictureIndex].value.str)
	if picture == "" {
		return row, fmt.Errorf("图片内容不能为空")
	}
	row.Picture = picture

	sim, err := lazyElfNumberToFloat(entries[simIndex].value, "置信度")
	if err != nil {
		return row, err
	}
	row.Sim = sim

	isGray, err := lazyElfBoolValue(entries[grayIndex].value, "是否灰度")
	if err != nil {
		return row, err
	}
	row.IsGray = isGray
	return row, nil
}

func lazyElfBoolValue(value luaLiteralValue, field string) (bool, error) {
	switch value.kind {
	case luaLiteralKindBool:
		return value.str == "true", nil
	case luaLiteralKindNumber:
		if value.num == 0 {
			return false, nil
		}
		if value.num == 1 {
			return true, nil
		}
	}
	return false, fmt.Errorf("%s必须是 true 或 false", field)
}

func formatLazyElfImageConfigFields(row lazyElfImageConfig) string {
	parts := []string{
		"Name: " + strconv.Quote(row.Name),
		fmt.Sprintf("Rect: [4]int{%d, %d, %d, %d}", row.Rect[0], row.Rect[1], row.Rect[2], row.Rect[3]),
		"Picture: " + strconv.Quote(row.Picture),
		fmt.Sprintf("IsGray: %t", row.IsGray),
		"IsTransparent: false",
		"Sim: " + formatLazyElfFloat(row.Sim),
		"DisplayID: 0",
	}
	return strings.Join(parts, ", ")
}
