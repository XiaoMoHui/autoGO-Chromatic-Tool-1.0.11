package main

import (
	"fmt"
	"go/token"
	"math"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// lazyElfConversion 表示一次懒人精灵 → AutoGo 的转换结果。
type lazyElfConversion struct {
	Code string
	Kind string
}

// lazyElfColorConfig 是懒人精灵单条私有颜色配置解析后的中间结构。
type lazyElfColorConfig struct {
	Name      string
	Rect      [4]int
	Colors    string
	Direction int
	Sim       float64
}

type luaLiteralKind int

const (
	luaLiteralKindString luaLiteralKind = iota
	luaLiteralKindNumber
	luaLiteralKindTable
	luaLiteralKindBool
	luaLiteralKindNil
)

type luaLiteralValue struct {
	kind  luaLiteralKind
	str   string
	raw   string
	num   float64
	table *luaLiteralTableData
}

type luaLiteralEntry struct {
	key   string
	keyed bool
	value luaLiteralValue
}

type luaLiteralTableData struct {
	entries []luaLiteralEntry
}

// luaLiteralParser 只解析懒人精灵配置用到的 Lua 字面子集：
// 表构造、字符串、数字、布尔、nil 以及可选的 local/变量赋值。
type luaLiteralParser struct {
	src string
	pos int
}

// convertLazyElfColorConfig 将懒人精灵格式转换为 AutoGo 格式。
// 支持：
//   - 官方调用格式：转 AutoGo 官方调用参数；
//   - Lua 数组：转 Go 切片（[]*Colorcfg）；
//   - Lua 表格：转 Go map（map[string]*Colorcfg）；
//   - 单条变量：转 Go 变量（var X = &Colorcfg{...}）。
//
// 坐标同时支持 {x1,y1,x2,y2} 与平铺的 x1,y1,x2,y2 两种写法。
func convertLazyElfColorConfig(text string) (lazyElfConversion, error) {
	trimmed := strings.TrimSpace(strings.TrimPrefix(text, "\ufeff"))
	if trimmed == "" {
		return lazyElfConversion{}, fmt.Errorf("请输入懒人精灵格式内容")
	}

	trimmed = strings.TrimSpace(strings.TrimRight(trimmed, "; \t\r\n"))

	if inner, ok, err := splitLazyElfOfficialCall(trimmed); ok {
		if err != nil {
			return lazyElfConversion{}, err
		}
		code, err := convertLazyElfOfficialCall(inner)
		if err != nil {
			return lazyElfConversion{}, err
		}
		return lazyElfConversion{Code: code, Kind: "官方调用 → AutoGo 官方调用"}, nil
	}

	code, kind, err := convertLazyElfPrivateFormat(trimmed)
	if err != nil {
		return lazyElfConversion{}, err
	}
	return lazyElfConversion{Code: code, Kind: kind}, nil
}

// splitLazyElfOfficialCall 判断输入是否为官方调用格式
// （可能是裸参数列表 (...)，也允许 FindMultiColors(...) / images.FindMultiColors(...) 包装）。
func splitLazyElfOfficialCall(text string) (inner string, isCall bool, err error) {
	if strings.HasPrefix(text, "(") {
		if !strings.HasSuffix(text, ")") {
			return "", true, fmt.Errorf("官方调用格式括号不匹配")
		}
		return strings.TrimSpace(text[1 : len(text)-1]), true, nil
	}

	open := strings.IndexByte(text, '(')
	if open <= 0 || !strings.HasSuffix(text, ")") {
		return "", false, nil
	}
	prefix := strings.TrimSpace(text[:open])
	if !isLazyElfCallPrefix(prefix) {
		return "", false, nil
	}
	return strings.TrimSpace(text[open+1 : len(text)-1]), true, nil
}

func isLazyElfCallPrefix(prefix string) bool {
	if prefix == "" {
		return false
	}
	for _, part := range strings.Split(prefix, ".") {
		if part == "" || !isCallIdentStart(part[0]) {
			return false
		}
		for i := 1; i < len(part); i++ {
			if !isCallIdentPart(part[i]) {
				return false
			}
		}
	}
	return true
}

func splitLazyElfTopLevelArgs(inner string) ([]string, error) {
	args := make([]string, 0, 8)
	depth := 0
	var quote byte
	escaped := false
	start := 0
	for i := 0; i < len(inner); i++ {
		ch := inner[i]
		if quote != 0 {
			if escaped {
				escaped = false
				continue
			}
			if ch == '\\' {
				escaped = true
				continue
			}
			if ch == quote {
				quote = 0
			}
			continue
		}
		switch ch {
		case '"', '\'':
			quote = ch
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		case ',', ';':
			if depth == 0 {
				args = append(args, strings.TrimSpace(inner[start:i]))
				start = i + 1
			}
		}
	}
	if quote != 0 {
		return nil, fmt.Errorf("字符串未闭合")
	}
	if depth != 0 {
		return nil, fmt.Errorf("括号不匹配")
	}
	last := strings.TrimSpace(inner[start:])
	if last != "" || len(args) > 0 {
		args = append(args, last)
	}
	return args, nil
}

func convertLazyElfOfficialCall(inner string) (string, error) {
	args, err := splitLazyElfTopLevelArgs(inner)
	if err != nil {
		return "", err
	}
	if len(args) != 8 {
		return "", fmt.Errorf("官方调用格式应有 8 个参数（x1, y1, x2, y2, 颜色, 附加颜色, 方向, 置信度），实际为 %d 个", len(args))
	}

	var rect [4]int
	for i := 0; i < 4; i++ {
		value, err := strconv.Atoi(strings.TrimSpace(args[i]))
		if err != nil {
			return "", fmt.Errorf("第 %d 个坐标不是整数：%s", i+1, args[i])
		}
		rect[i] = value
	}
	baseColors, err := parseLazyElfStringArg(args[4], "颜色")
	if err != nil {
		return "", err
	}
	extraColors, err := parseLazyElfStringArg(args[5], "附加颜色")
	if err != nil {
		return "", err
	}
	direction, err := strconv.Atoi(strings.TrimSpace(args[6]))
	if err != nil {
		return "", fmt.Errorf("查找方向不是整数：%s", args[6])
	}
	sim, err := strconv.ParseFloat(strings.TrimSpace(args[7]), 64)
	if err != nil || math.IsNaN(sim) || math.IsInf(sim, 0) {
		return "", fmt.Errorf("置信度不是有效数字：%s", args[7])
	}

	colors := combineLazyElfColors(baseColors, extraColors)
	if colors == "" {
		return "", fmt.Errorf("颜色内容不能为空")
	}

	// AutoGo 官方格式最后 3 个参数依次为：置信度、查找方向、屏幕 ID。
	return fmt.Sprintf("(%d, %d, %d, %d, %s, %s, %d, 0)",
		rect[0], rect[1], rect[2], rect[3], strconv.Quote(colors), formatLazyElfFloat(sim), direction), nil
}

func parseLazyElfStringArg(arg, field string) (string, error) {
	arg = strings.TrimSpace(arg)
	if len(arg) >= 2 && (arg[0] == '"' || arg[0] == '\'') {
		p := &luaLiteralParser{src: arg}
		value, err := p.parseString()
		if err != nil {
			return "", fmt.Errorf("%s无效：%w", field, err)
		}
		p.skipSpaceAndComments()
		if p.pos != len(p.src) {
			return "", fmt.Errorf("%s字符串格式无效：%s", field, arg)
		}
		return value, nil
	}
	return "", fmt.Errorf("%s必须用引号包裹：%s", field, arg)
}

// combineLazyElfColors 将懒人精灵的「基准颜色 + | 分隔的附加点」合并为 AutoGo 逗号分隔格式。
func combineLazyElfColors(base, extra string) string {
	parts := make([]string, 0, 16)
	if base = strings.TrimSpace(base); base != "" {
		parts = append(parts, base)
	}
	if extra = strings.TrimSpace(extra); extra != "" {
		for _, token := range strings.Split(extra, "|") {
			if token = strings.TrimSpace(token); token != "" {
				parts = append(parts, token)
			}
		}
	}
	return strings.Join(parts, ",")
}

func formatLazyElfFloat(value float64) string {
	if value == 0 {
		return "0"
	}
	return strconv.FormatFloat(value, 'f', -1, 64)
}

type luaTopLevelItem struct {
	name    string
	hasName bool
	value   luaLiteralValue
}

type lazyElfGroup struct {
	name    string
	hasName bool
	value   luaLiteralValue
}

type lazyElfGoCodeBuilder func(variableName string, value luaLiteralValue) (string, string, error)

func convertLazyElfPrivateFormat(text string) (string, string, error) {
	return buildLazyElfGroups(text, buildLazyElfGoCode)
}

// parseLazyElfGroups 把顶层解析结果整理成待输出分组：
// 连续的单条配置行（首个带变量名、后续不带名）合并为切片；带名的单条行各自独立。
func parseLazyElfGroups(text string) ([]lazyElfGroup, error) {
	p := &luaLiteralParser{src: text}
	items, err := p.parseTopLevelItems()
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, fmt.Errorf("未找到配置表")
	}

	groups := make([]lazyElfGroup, 0, len(items))
	for i := 0; i < len(items); {
		item := items[i]
		if !isLazyElfRowValue(item.value) {
			groups = append(groups, lazyElfGroup{name: item.name, hasName: item.hasName, value: item.value})
			i++
			continue
		}

		// 单条配置行：若后面紧跟未命名的配置行，则合并为切片（保留首个变量名）。
		rows := []luaLiteralValue{item.value}
		j := i + 1
		for j < len(items) && !items[j].hasName && isLazyElfRowValue(items[j].value) {
			rows = append(rows, items[j].value)
			j++
		}
		value := item.value
		if len(rows) > 1 {
			merged := &luaLiteralTableData{entries: make([]luaLiteralEntry, 0, len(rows))}
			for _, row := range rows {
				merged.entries = append(merged.entries, luaLiteralEntry{value: row})
			}
			value = luaLiteralValue{kind: luaLiteralKindTable, table: merged}
		}
		groups = append(groups, lazyElfGroup{name: item.name, hasName: item.hasName, value: value})
		i = j
	}
	return groups, nil
}

func buildLazyElfGroups(text string, builder lazyElfGoCodeBuilder) (string, string, error) {
	groups, err := parseLazyElfGroups(text)
	if err != nil {
		return "", "", err
	}
	codes := make([]string, 0, len(groups))
	kinds := make([]string, 0, len(groups))
	for _, group := range groups {
		code, kind, err := builder(group.name, group.value)
		if err != nil {
			return "", "", err
		}
		codes = append(codes, code)
		kinds = append(kinds, kind)
	}
	return strings.Join(codes, "\n"), summarizeLazyElfKinds(kinds), nil
}

func isLazyElfRowValue(value luaLiteralValue) bool {
	return value.kind == luaLiteralKindTable && value.table != nil && looksLikeLazyElfRow(value.table)
}

func summarizeLazyElfKinds(kinds []string) string {
	if len(kinds) == 0 {
		return ""
	}
	if len(kinds) == 1 {
		return kinds[0]
	}
	allSame := true
	seen := make(map[string]bool, len(kinds))
	unique := make([]string, 0, len(kinds))
	for _, kind := range kinds {
		if kind != kinds[0] {
			allSame = false
		}
		if !seen[kind] {
			seen[kind] = true
			unique = append(unique, kind)
		}
	}
	if allSame {
		return fmt.Sprintf("%s（%d 项）", kinds[0], len(kinds))
	}
	return strings.Join(unique, " + ")
}

// parseTopLevelItems 解析整个输入，支持：
//   - 单条/多条变量赋值（如 `取消购买 = {...}`，变量名支持中文等 Unicode 标识符）；
//   - `local 变量 = {...}` 的数组/表格格式；
//   - 省略外层花括号、按行或 `,` / `;` 分隔的多条裸配置行。
func (p *luaLiteralParser) parseTopLevelItems() ([]luaTopLevelItem, error) {
	items := make([]luaTopLevelItem, 0, 1)
	for {
		p.skipSpaceAndComments()
		if p.pos >= len(p.src) {
			break
		}

		hadLocal := false
		if p.matchKeyword("local") {
			hadLocal = true
			p.skipSpaceAndComments()
		}

		item := luaTopLevelItem{}
		if p.pos < len(p.src) && p.peekByte() != '{' {
			saved := p.pos
			if ident, ok := p.tryParseIdentifier(); ok {
				p.skipSpaceAndComments()
				if p.peekByte() == '=' && p.peekByteAt(1) != '=' {
					p.pos++
					item.name = ident
					item.hasName = true
				} else {
					p.pos = saved
				}
			}
		}
		if hadLocal && !item.hasName {
			return nil, fmt.Errorf("local 后缺少变量名和赋值")
		}

		p.skipSpaceAndComments()
		value, err := p.parseValue()
		if err != nil {
			return nil, err
		}
		item.value = value
		items = append(items, item)

		p.skipSpaceAndComments()
		for p.pos < len(p.src) && (p.src[p.pos] == ';' || p.src[p.pos] == ',') {
			p.pos++
			p.skipSpaceAndComments()
		}
	}
	return items, nil
}

func buildLazyElfGoCode(variableName string, value luaLiteralValue) (string, string, error) {
	if value.kind != luaLiteralKindTable || value.table == nil {
		return "", "", fmt.Errorf("未找到颜色配置表")
	}
	table := value.table

	if looksLikeLazyElfRow(table) {
		row, err := parseLazyElfRow(table)
		if err != nil {
			return "", "", err
		}
		name := strings.TrimSpace(variableName)
		if name == "" {
			name = "Zhaosevar"
		}
		if err := validateLazyElfGoVarName(name); err != nil {
			return "", "", err
		}
		code := fmt.Sprintf("var %s = &Colorcfg{%s}", name, formatLazyElfConfigFields(row))
		return code, "变量格式 → Go 变量", nil
	}

	if len(table.entries) == 0 {
		return "", "", fmt.Errorf("Lua 表中没有颜色配置")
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
			name = "Zhaosemap"
		}
		if err := validateLazyElfGoVarName(name); err != nil {
			return "", "", err
		}
		var b strings.Builder
		fmt.Fprintf(&b, "// %s map\nvar %s = map[string]*Colorcfg{\n", name, name)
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
				return "", "", fmt.Errorf("表格键 %q 对应的值必须是颜色配置行", entry.key)
			}
			row, err := parseLazyElfRow(entry.value.table)
			if err != nil {
				return "", "", fmt.Errorf("表格键 %q 对应行无效：%w", entry.key, err)
			}
			fmt.Fprintf(&b, "\t%s: {%s},\n", strconv.Quote(entry.key), formatLazyElfConfigFields(row))
		}
		b.WriteString("}")
		return b.String(), "Lua 表格 → Go map", nil
	}

	name := strings.TrimSpace(variableName)
	if name == "" {
		name = "Zhaoseslice"
	}
	if err := validateLazyElfGoVarName(name); err != nil {
		return "", "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "// %s 切片\nvar %s = []*Colorcfg{\n", name, name)
	for i, entry := range table.entries {
		if entry.value.kind != luaLiteralKindTable || entry.value.table == nil {
			return "", "", fmt.Errorf("第 %d 项必须是颜色配置行", i+1)
		}
		row, err := parseLazyElfRow(entry.value.table)
		if err != nil {
			return "", "", fmt.Errorf("第 %d 项无效：%w", i+1, err)
		}
		fmt.Fprintf(&b, "\t{%s},\n", formatLazyElfConfigFields(row))
	}
	b.WriteString("}")
	return b.String(), "Lua 数组 → Go 切片", nil
}

func looksLikeLazyElfRow(table *luaLiteralTableData) bool {
	if table == nil || len(table.entries) == 0 {
		return false
	}
	first := table.entries[0]
	return !first.keyed && first.value.kind == luaLiteralKindString
}

func parseLazyElfRow(table *luaLiteralTableData) (lazyElfColorConfig, error) {
	row := lazyElfColorConfig{}
	if table == nil || len(table.entries) == 0 {
		return row, fmt.Errorf("颜色配置行为空")
	}
	for _, entry := range table.entries {
		if entry.keyed {
			return row, fmt.Errorf("颜色配置行不支持键值项")
		}
	}
	entries := table.entries
	if len(entries) != 6 && len(entries) != 9 {
		return row, fmt.Errorf("颜色配置行应为 6 项（名称, {x1,y1,x2,y2}, 颜色, 附加颜色, 方向, 置信度）或 9 项（名称, x1, y1, x2, y2, 颜色, 附加颜色, 方向, 置信度），实际为 %d 项", len(entries))
	}
	if entries[0].value.kind != luaLiteralKindString {
		return row, fmt.Errorf("第 1 项名称必须是字符串")
	}
	row.Name = entries[0].value.str

	colorsIndex, extraIndex, directionIndex, simIndex := 2, 3, 4, 5
	if len(entries) == 9 {
		for i := 0; i < 4; i++ {
			value, err := lazyElfNumberToInt(entries[1+i].value, fmt.Sprintf("坐标 %d", i+1))
			if err != nil {
				return row, err
			}
			row.Rect[i] = value
		}
		colorsIndex, extraIndex, directionIndex, simIndex = 5, 6, 7, 8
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

	if entries[colorsIndex].value.kind != luaLiteralKindString {
		return row, fmt.Errorf("颜色项必须是字符串")
	}
	if entries[extraIndex].value.kind != luaLiteralKindString {
		return row, fmt.Errorf("附加颜色项必须是字符串")
	}
	colors := combineLazyElfColors(entries[colorsIndex].value.str, entries[extraIndex].value.str)
	if colors == "" {
		return row, fmt.Errorf("颜色内容不能为空")
	}
	row.Colors = colors

	direction, err := lazyElfNumberToInt(entries[directionIndex].value, "查找方向")
	if err != nil {
		return row, err
	}
	sim, err := lazyElfNumberToFloat(entries[simIndex].value, "置信度")
	if err != nil {
		return row, err
	}
	row.Direction = direction
	row.Sim = sim
	return row, nil
}

func lazyElfNumberToInt(value luaLiteralValue, field string) (int, error) {
	if value.kind != luaLiteralKindNumber {
		return 0, fmt.Errorf("%s必须是整数", field)
	}
	if value.num != math.Trunc(value.num) {
		return 0, fmt.Errorf("%s必须是整数：%s", field, value.raw)
	}
	return int(value.num), nil
}

func lazyElfNumberToFloat(value luaLiteralValue, field string) (float64, error) {
	if value.kind != luaLiteralKindNumber {
		return 0, fmt.Errorf("%s必须是数字", field)
	}
	return value.num, nil
}

func formatLazyElfConfigFields(row lazyElfColorConfig) string {
	parts := []string{
		"Name: " + strconv.Quote(row.Name),
		fmt.Sprintf("Rect: [4]int{%d, %d, %d, %d}", row.Rect[0], row.Rect[1], row.Rect[2], row.Rect[3]),
		"Colors: " + strconv.Quote(row.Colors),
		"Sim: " + formatLazyElfFloat(row.Sim),
		fmt.Sprintf("Dir: %d", row.Direction),
		"DisplayID: 0",
	}
	return strings.Join(parts, ", ")
}

func validateLazyElfGoVarName(name string) error {
	if name == "" {
		return fmt.Errorf("变量名不能为空")
	}
	if token.Lookup(name).IsKeyword() {
		return fmt.Errorf("变量名 %q 是 Go 关键字，无法生成变量", name)
	}
	if !token.IsIdentifier(name) {
		return fmt.Errorf("变量名 %q 不是合法的 Go 标识符", name)
	}
	return nil
}

// luaIdentStartAt / luaIdentPartAt 按 Unicode 判断 Lua 标识符字符，
// 以兼容懒人精灵脚本中常见的中文变量名（Go 同样允许 Unicode 字母作为标识符）。
func luaIdentStartAt(s string, pos int) bool {
	if pos < 0 || pos >= len(s) {
		return false
	}
	ch := s[pos]
	if ch == '_' || (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') {
		return true
	}
	if ch < 0x80 {
		return false
	}
	r, _ := utf8.DecodeRuneInString(s[pos:])
	return r != utf8.RuneError && unicode.IsLetter(r)
}

func luaIdentPartAt(s string, pos int) bool {
	if pos < 0 || pos >= len(s) {
		return false
	}
	ch := s[pos]
	if ch == '_' || (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') {
		return true
	}
	if ch < 0x80 {
		return false
	}
	r, _ := utf8.DecodeRuneInString(s[pos:])
	return r != utf8.RuneError && (unicode.IsLetter(r) || unicode.IsDigit(r))
}

func luaIdentRuneSize(s string, pos int) int {
	if pos >= len(s) {
		return 0
	}
	if s[pos] < 0x80 {
		return 1
	}
	_, size := utf8.DecodeRuneInString(s[pos:])
	if size <= 0 {
		return 1
	}
	return size
}

func isCallIdentStart(ch byte) bool {
	return ch == '_' || (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z')
}

func isCallIdentPart(ch byte) bool {
	return isCallIdentStart(ch) || (ch >= '0' && ch <= '9')
}

func (p *luaLiteralParser) peekByte() byte {
	if p.pos >= len(p.src) {
		return 0
	}
	return p.src[p.pos]
}

func (p *luaLiteralParser) peekByteAt(offset int) byte {
	index := p.pos + offset
	if index < 0 || index >= len(p.src) {
		return 0
	}
	return p.src[index]
}

func (p *luaLiteralParser) consumeByte(ch byte) bool {
	if p.pos < len(p.src) && p.src[p.pos] == ch {
		p.pos++
		return true
	}
	return false
}

func (p *luaLiteralParser) skipSpaceAndComments() {
	for p.pos < len(p.src) {
		ch := p.src[p.pos]
		if ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n' {
			p.pos++
			continue
		}
		if ch == '-' && p.pos+1 < len(p.src) && p.src[p.pos+1] == '-' {
			p.pos += 2
			if p.pos+1 < len(p.src) && p.src[p.pos] == '[' && p.src[p.pos+1] == '[' {
				p.pos += 2
				if end := strings.Index(p.src[p.pos:], "]]"); end >= 0 {
					p.pos += end + 2
				} else {
					p.pos = len(p.src)
				}
				continue
			}
			for p.pos < len(p.src) && p.src[p.pos] != '\n' {
				p.pos++
			}
			continue
		}
		break
	}
}

func (p *luaLiteralParser) matchKeyword(keyword string) bool {
	if !strings.HasPrefix(p.src[p.pos:], keyword) {
		return false
	}
	end := p.pos + len(keyword)
	if end < len(p.src) && luaIdentPartAt(p.src, end) {
		return false
	}
	p.pos = end
	return true
}

func (p *luaLiteralParser) tryParseIdentifier() (string, bool) {
	saved := p.pos
	if !luaIdentStartAt(p.src, p.pos) {
		return "", false
	}
	p.pos += luaIdentRuneSize(p.src, p.pos)
	for p.pos < len(p.src) && luaIdentPartAt(p.src, p.pos) {
		p.pos += luaIdentRuneSize(p.src, p.pos)
	}
	return p.src[saved:p.pos], true
}

func (p *luaLiteralParser) parseValue() (luaLiteralValue, error) {
	p.skipSpaceAndComments()
	if p.pos >= len(p.src) {
		return luaLiteralValue{}, fmt.Errorf("内容不完整，缺少值")
	}
	ch := p.src[p.pos]
	switch {
	case ch == '{':
		table, err := p.parseTable()
		if err != nil {
			return luaLiteralValue{}, err
		}
		return luaLiteralValue{kind: luaLiteralKindTable, table: table}, nil
	case ch == '"' || ch == '\'':
		text, err := p.parseString()
		if err != nil {
			return luaLiteralValue{}, err
		}
		return luaLiteralValue{kind: luaLiteralKindString, str: text, raw: text}, nil
	case ch == '-' || ch == '+' || (ch >= '0' && ch <= '9'):
		return p.parseNumber()
	case luaIdentStartAt(p.src, p.pos):
		ident, _ := p.tryParseIdentifier()
		switch ident {
		case "true":
			return luaLiteralValue{kind: luaLiteralKindBool, str: "true", raw: ident}, nil
		case "false":
			return luaLiteralValue{kind: luaLiteralKindBool, str: "false", raw: ident}, nil
		case "nil":
			return luaLiteralValue{kind: luaLiteralKindNil, raw: ident}, nil
		default:
			return luaLiteralValue{}, fmt.Errorf("不支持的值 %q（字符串请使用引号包裹）", ident)
		}
	default:
		return luaLiteralValue{}, fmt.Errorf("无法识别的字符 %q", string(ch))
	}
}

func (p *luaLiteralParser) parseTable() (*luaLiteralTableData, error) {
	if !p.consumeByte('{') {
		return nil, fmt.Errorf("缺少左花括号 {")
	}
	table := &luaLiteralTableData{}
	for {
		p.skipSpaceAndComments()
		if p.pos >= len(p.src) {
			return nil, fmt.Errorf("缺少右花括号 }")
		}
		if p.src[p.pos] == '}' {
			p.pos++
			return table, nil
		}

		entry := luaLiteralEntry{}
		if p.src[p.pos] == '[' {
			p.pos++
			keyValue, err := p.parseValue()
			if err != nil {
				return nil, err
			}
			if keyValue.kind != luaLiteralKindString {
				return nil, fmt.Errorf("表格键必须是字符串")
			}
			p.skipSpaceAndComments()
			if !p.consumeByte(']') {
				return nil, fmt.Errorf("表格键缺少右方括号 ]")
			}
			p.skipSpaceAndComments()
			if !p.consumeByte('=') {
				return nil, fmt.Errorf("表格键后缺少 =")
			}
			p.skipSpaceAndComments()
			value, err := p.parseValue()
			if err != nil {
				return nil, err
			}
			entry.key = keyValue.str
			entry.keyed = true
			entry.value = value
		} else if luaIdentStartAt(p.src, p.pos) {
			saved := p.pos
			ident, _ := p.tryParseIdentifier()
			p.skipSpaceAndComments()
			if p.peekByte() == '=' && p.peekByteAt(1) != '=' {
				p.pos++
				p.skipSpaceAndComments()
				value, err := p.parseValue()
				if err != nil {
					return nil, err
				}
				entry.key = ident
				entry.keyed = true
				entry.value = value
			} else {
				p.pos = saved
				value, err := p.parseValue()
				if err != nil {
					return nil, err
				}
				entry.value = value
			}
		} else {
			value, err := p.parseValue()
			if err != nil {
				return nil, err
			}
			entry.value = value
		}

		table.entries = append(table.entries, entry)
		p.skipSpaceAndComments()
		if p.pos >= len(p.src) {
			return nil, fmt.Errorf("缺少右花括号 }")
		}
		if p.src[p.pos] == ',' || p.src[p.pos] == ';' {
			p.pos++
			continue
		}
		if p.src[p.pos] == '}' {
			p.pos++
			return table, nil
		}
		return nil, fmt.Errorf("表格项之间缺少逗号或分号")
	}
}

func (p *luaLiteralParser) parseString() (string, error) {
	if p.pos >= len(p.src) || (p.src[p.pos] != '"' && p.src[p.pos] != '\'') {
		return "", fmt.Errorf("缺少字符串引号")
	}
	quote := p.src[p.pos]
	p.pos++
	var b strings.Builder
	for p.pos < len(p.src) {
		ch := p.src[p.pos]
		p.pos++
		if ch == quote {
			return b.String(), nil
		}
		if ch == '\n' || ch == '\r' {
			return "", fmt.Errorf("字符串中不能直接换行")
		}
		if ch == '\\' {
			if p.pos >= len(p.src) {
				return "", fmt.Errorf("字符串转义不完整")
			}
			esc := p.src[p.pos]
			p.pos++
			switch esc {
			case 'n':
				b.WriteByte('\n')
			case 'r':
				b.WriteByte('\r')
			case 't':
				b.WriteByte('\t')
			case 'a':
				b.WriteByte('\a')
			case 'b':
				b.WriteByte('\b')
			case 'f':
				b.WriteByte('\f')
			case 'v':
				b.WriteByte('\v')
			case '\\':
				b.WriteByte('\\')
			case '"':
				b.WriteByte('"')
			case '\'':
				b.WriteByte('\'')
			case 'x':
				if p.pos+2 <= len(p.src) {
					if value, err := strconv.ParseUint(p.src[p.pos:p.pos+2], 16, 8); err == nil {
						b.WriteByte(byte(value))
						p.pos += 2
						break
					}
				}
				b.WriteByte('x')
			default:
				if esc >= '0' && esc <= '9' {
					digits := string(esc)
					for len(digits) < 3 && p.pos < len(p.src) && p.src[p.pos] >= '0' && p.src[p.pos] <= '9' {
						digits += string(p.src[p.pos])
						p.pos++
					}
					if value, err := strconv.Atoi(digits); err == nil && value <= 255 {
						b.WriteByte(byte(value))
					} else {
						b.WriteString(digits)
					}
				} else {
					b.WriteByte(esc)
				}
			}
			continue
		}
		b.WriteByte(ch)
	}
	return "", fmt.Errorf("字符串未闭合")
}

func (p *luaLiteralParser) parseNumber() (luaLiteralValue, error) {
	start := p.pos
	if p.peekByte() == '-' || p.peekByte() == '+' {
		p.pos++
	}
	digits := 0
	for p.pos < len(p.src) && p.src[p.pos] >= '0' && p.src[p.pos] <= '9' {
		p.pos++
		digits++
	}
	if p.peekByte() == '.' {
		p.pos++
		for p.pos < len(p.src) && p.src[p.pos] >= '0' && p.src[p.pos] <= '9' {
			p.pos++
			digits++
		}
	}
	if digits == 0 {
		return luaLiteralValue{}, fmt.Errorf("无效数字：%q", p.src[start:p.pos])
	}
	if p.peekByte() == 'e' || p.peekByte() == 'E' {
		save := p.pos
		p.pos++
		if p.peekByte() == '+' || p.peekByte() == '-' {
			p.pos++
		}
		expDigits := 0
		for p.pos < len(p.src) && p.src[p.pos] >= '0' && p.src[p.pos] <= '9' {
			p.pos++
			expDigits++
		}
		if expDigits == 0 {
			p.pos = save
		}
	}
	raw := p.src[start:p.pos]
	value, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
		return luaLiteralValue{}, fmt.Errorf("无效数字：%s", raw)
	}
	return luaLiteralValue{kind: luaLiteralKindNumber, num: value, raw: raw}, nil
}
