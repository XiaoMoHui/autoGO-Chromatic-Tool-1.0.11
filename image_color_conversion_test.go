package main

import (
	"go/parser"
	"go/token"
	"strings"
	"testing"
)

func TestConvertLazyElfOfficialCall(t *testing.T) {
	input := `(636,1230,672,1250,"ac9476-202020","-4|0|978167-202020|12|0|5a2b2b-202020",0,0.9)`
	got, err := convertLazyElfColorConfig(input)
	if err != nil {
		t.Fatalf("convert failed: %v", err)
	}
	want := `(636, 1230, 672, 1250, "ac9476-202020,-4,0,978167-202020,12,0,5a2b2b-202020", 0.9, 0, 0)`
	if got.Code != want {
		t.Fatalf("code mismatch\n got: %s\nwant: %s", got.Code, want)
	}
}

func TestConvertLazyElfOfficialCallWithWrapperAndWhitespace(t *testing.T) {
	input := "  FindMultiColors(\n  10, 20, 30, 40,\n  \"ffffff-101010\",\n  \"-1|-2|ff0000-202020\",\n  2,\n  0.85\n);  "
	got, err := convertLazyElfColorConfig(input)
	if err != nil {
		t.Fatalf("convert failed: %v", err)
	}
	want := `(10, 20, 30, 40, "ffffff-101010,-1,-2,ff0000-202020", 0.85, 2, 0)`
	if got.Code != want {
		t.Fatalf("code mismatch\n got: %s\nwant: %s", got.Code, want)
	}
}

func TestConvertLazyElfOfficialCallRejectsWrongArgs(t *testing.T) {
	cases := []string{
		`(636,1230,672,1250,"ac9476-202020","-4|0|978167-202020",0)`,
		`(636,1230,672,1250,"ac9476-202020","-4|0|978167-202020",0,0.9,0)`,
		`(636,1230,672,1250,"ac9476-202020","-4|0|978167-202020",0,0.9`,
		`(636,1230,672,1250,ac9476-202020,"-4|0|978167-202020",0,0.9)`,
	}
	for _, input := range cases {
		if got, err := convertLazyElfColorConfig(input); err == nil {
			t.Errorf("expected error for %q, got %q", input, got.Code)
		}
	}
}

func TestConvertLazyElfArrayToGoSlice(t *testing.T) {
	input := `local a = {
{"名称",{636,1230,672,1250},"ac9476-202020","-4|0|978167-202020|12|0|5a2b2b-202020",0,0.9} ;
{"名称2",{1,2,3,4},"e91e1e-202020","-3|-11|fab008-202020",1,0.85} ;
}`
	got, err := convertLazyElfColorConfig(input)
	if err != nil {
		t.Fatalf("convert failed: %v", err)
	}
	want := `// a 切片
var a = []*Colorcfg{
	{Name: "名称", Rect: [4]int{636, 1230, 672, 1250}, Colors: "ac9476-202020,-4,0,978167-202020,12,0,5a2b2b-202020", Sim: 0.9, Dir: 0, DisplayID: 0},
	{Name: "名称2", Rect: [4]int{1, 2, 3, 4}, Colors: "e91e1e-202020,-3,-11,fab008-202020", Sim: 0.85, Dir: 1, DisplayID: 0},
}`
	if got.Code != want {
		t.Fatalf("code mismatch\n got:\n%s\nwant:\n%s", got.Code, want)
	}
	if got.Kind != "Lua 数组 → Go 切片" {
		t.Fatalf("kind mismatch: %q", got.Kind)
	}
	assertValidGeneratedGo(t, got.Code)
}

func TestConvertLazyElfTableToGoMap(t *testing.T) {
	input := `local a = {
Tap={"Tap",{1,2,3,4},"ffffff-202020","-2|-6|3399ff-202020",0,0.9} ;
NP={"NP",{5,6,7,8},"f6f7f7-202020","-1|5|f6f7f7-202020",0,0.9} ;
}`
	got, err := convertLazyElfColorConfig(input)
	if err != nil {
		t.Fatalf("convert failed: %v", err)
	}
	want := `// a map
var a = map[string]*Colorcfg{
	"Tap": {Name: "Tap", Rect: [4]int{1, 2, 3, 4}, Colors: "ffffff-202020,-2,-6,3399ff-202020", Sim: 0.9, Dir: 0, DisplayID: 0},
	"NP": {Name: "NP", Rect: [4]int{5, 6, 7, 8}, Colors: "f6f7f7-202020,-1,5,f6f7f7-202020", Sim: 0.9, Dir: 0, DisplayID: 0},
}`
	if got.Code != want {
		t.Fatalf("code mismatch\n got:\n%s\nwant:\n%s", got.Code, want)
	}
	if got.Kind != "Lua 表格 → Go map" {
		t.Fatalf("kind mismatch: %q", got.Kind)
	}
	assertValidGeneratedGo(t, got.Code)
}

func TestConvertLazyElfVariableToGoVariable(t *testing.T) {
	input := `aaaa = {"名称",{636,1230,672,1250},"ac9476-202020","-4|0|978167-202020|12|0|5a2b2b-202020",0,0.9} ;`
	got, err := convertLazyElfColorConfig(input)
	if err != nil {
		t.Fatalf("convert failed: %v", err)
	}
	want := `var aaaa = &Colorcfg{Name: "名称", Rect: [4]int{636, 1230, 672, 1250}, Colors: "ac9476-202020,-4,0,978167-202020,12,0,5a2b2b-202020", Sim: 0.9, Dir: 0, DisplayID: 0}`
	if got.Code != want {
		t.Fatalf("code mismatch\n got:\n%s\nwant:\n%s", got.Code, want)
	}
	if got.Kind != "变量格式 → Go 变量" {
		t.Fatalf("kind mismatch: %q", got.Kind)
	}
	assertValidGeneratedGo(t, got.Code)
}

func TestConvertLazyElfFlatCoordinates(t *testing.T) {
	input := `local a = {
{"名称",636,1230,672,1250,"ac9476-202020","-4|0|978167-202020|12|0|5a2b2b-202020",0,0.9} ;
}`
	got, err := convertLazyElfColorConfig(input)
	if err != nil {
		t.Fatalf("convert failed: %v", err)
	}
	want := `// a 切片
var a = []*Colorcfg{
	{Name: "名称", Rect: [4]int{636, 1230, 672, 1250}, Colors: "ac9476-202020,-4,0,978167-202020,12,0,5a2b2b-202020", Sim: 0.9, Dir: 0, DisplayID: 0},
}`
	if got.Code != want {
		t.Fatalf("code mismatch\n got:\n%s\nwant:\n%s", got.Code, want)
	}
}

func TestConvertLazyElfRawRowUsesDefaultVariable(t *testing.T) {
	input := `{"QQ",636,1230,672,1250,"e91e1e-202020","-3|-11|fab008-202020",0,0.9}`
	got, err := convertLazyElfColorConfig(input)
	if err != nil {
		t.Fatalf("convert failed: %v", err)
	}
	want := `var Zhaosevar = &Colorcfg{Name: "QQ", Rect: [4]int{636, 1230, 672, 1250}, Colors: "e91e1e-202020,-3,-11,fab008-202020", Sim: 0.9, Dir: 0, DisplayID: 0}`
	if got.Code != want {
		t.Fatalf("code mismatch\n got:\n%s\nwant:\n%s", got.Code, want)
	}
}

func TestConvertLazyElfBracketKeyAndComments(t *testing.T) {
	input := `-- 懒人精灵配置
local Zsm = {
  ["Tap"] = {"Tap", {1,2,3,4}, "ffffff-202020", "-2|-6|3399ff-202020", 0, 0.9}; -- 注释
}`
	got, err := convertLazyElfColorConfig(input)
	if err != nil {
		t.Fatalf("convert failed: %v", err)
	}
	want := `// Zsm map
var Zsm = map[string]*Colorcfg{
	"Tap": {Name: "Tap", Rect: [4]int{1, 2, 3, 4}, Colors: "ffffff-202020,-2,-6,3399ff-202020", Sim: 0.9, Dir: 0, DisplayID: 0},
}`
	if got.Code != want {
		t.Fatalf("code mismatch\n got:\n%s\nwant:\n%s", got.Code, want)
	}
}

func TestConvertLazyElfEmptyExtraColors(t *testing.T) {
	input := `{"单点", {1,2,3,4}, "ffffff-202020", "", 0, 0.9}`
	got, err := convertLazyElfColorConfig(input)
	if err != nil {
		t.Fatalf("convert failed: %v", err)
	}
	want := `var Zhaosevar = &Colorcfg{Name: "单点", Rect: [4]int{1, 2, 3, 4}, Colors: "ffffff-202020", Sim: 0.9, Dir: 0, DisplayID: 0}`
	if got.Code != want {
		t.Fatalf("code mismatch\n got:\n%s\nwant:\n%s", got.Code, want)
	}
}

func TestConvertLazyElfRejectsInvalidInput(t *testing.T) {
	cases := []string{
		``,
		`local a = {}`,
		`local a = { {"缺项", {1,2,3,4}, "ffffff-202020"} }`,
		`local a = { {"名称", {1,2,3}, "ffffff-202020", "", 0, 0.9} }`,
		`local a = { {"名称", {1,2,3,4}, "ffffff-202020", "", 0.5, 0.9} }`,
		`local a = { {"名称", {1,2,3,4}, "ffffff-202020", "", 0, "0.9"} }`,
		`local a = { a={"A",{1,2,3,4},"ffffff-202020","",0,0.9}, {"B",{1,2,3,4},"ffffff-202020","",0,0.9} }`,
		`local a = { a={"A",{1,2,3,4},"ffffff-202020","",0,0.9}, a={"B",{1,2,3,4},"ffffff-202020","",0,0.9} }`,
		`local map = {"A",{1,2,3,4},"ffffff-202020","",0,0.9}`,
		`local a = { {"A",{1,2,3,4},"ffffff-202020","",0,0.9} } }`,
	}
	for _, input := range cases {
		if got, err := convertLazyElfColorConfig(input); err == nil {
			t.Errorf("expected error for %q, got %q", input, got.Code)
		}
	}
}

func TestConvertLazyElfMixedCommaAndSemicolonSeparators(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  string
	}{
		{
			name: "数组行间逗号、行内分号混用",
			input: `local Zsl = {
{"QQ",{636,1230,672,1250},"e91e1e-202020","-3|-11|fab008-202020",0,0.9},
{"MT",{1,2,3,4},"f6f6f6-202020","-3|-5|ffffff-202020",0,0.9};
{"Tap",{5,6,7,8},"ffffff-202020","-2|-6|3399ff-202020",0,0.9},
}`,
			want: `// Zsl 切片
var Zsl = []*Colorcfg{
	{Name: "QQ", Rect: [4]int{636, 1230, 672, 1250}, Colors: "e91e1e-202020,-3,-11,fab008-202020", Sim: 0.9, Dir: 0, DisplayID: 0},
	{Name: "MT", Rect: [4]int{1, 2, 3, 4}, Colors: "f6f6f6-202020,-3,-5,ffffff-202020", Sim: 0.9, Dir: 0, DisplayID: 0},
	{Name: "Tap", Rect: [4]int{5, 6, 7, 8}, Colors: "ffffff-202020,-2,-6,3399ff-202020", Sim: 0.9, Dir: 0, DisplayID: 0},
}`,
		},
		{
			name: "表格项间分号与逗号混用",
			input: `local Zsm = {
QQ={"QQ",{1,2,3,4},"e91e1e-202020","-3|-11|fab008-202020",0,0.9};
MT={"MT",{5,6,7,8},"f6f6f6-202020","-3|-5|ffffff-202020",0,0.9},
["Tap"]={"Tap",{9,10,11,12},"ffffff-202020","-2|-6|3399ff-202020",0,0.9}
}`,
			want: `// Zsm map
var Zsm = map[string]*Colorcfg{
	"QQ": {Name: "QQ", Rect: [4]int{1, 2, 3, 4}, Colors: "e91e1e-202020,-3,-11,fab008-202020", Sim: 0.9, Dir: 0, DisplayID: 0},
	"MT": {Name: "MT", Rect: [4]int{5, 6, 7, 8}, Colors: "f6f6f6-202020,-3,-5,ffffff-202020", Sim: 0.9, Dir: 0, DisplayID: 0},
	"Tap": {Name: "Tap", Rect: [4]int{9, 10, 11, 12}, Colors: "ffffff-202020,-2,-6,3399ff-202020", Sim: 0.9, Dir: 0, DisplayID: 0},
}`,
		},
		{
			name: "数组行内字段用分号分隔",
			input: `local a = {
{"QQ";{636,1230,672,1250};"e91e1e-202020";"-3|-11|fab008-202020";0;0.9}
}`,
			want: `// a 切片
var a = []*Colorcfg{
	{Name: "QQ", Rect: [4]int{636, 1230, 672, 1250}, Colors: "e91e1e-202020,-3,-11,fab008-202020", Sim: 0.9, Dir: 0, DisplayID: 0},
}`,
		},
	}
	for _, tc := range cases {
		got, err := convertLazyElfColorConfig(tc.input)
		if err != nil {
			t.Fatalf("%s: convert failed: %v", tc.name, err)
		}
		if got.Code != tc.want {
			t.Fatalf("%s: code mismatch\n got:\n%s\nwant:\n%s", tc.name, got.Code, tc.want)
		}
		assertValidGeneratedGo(t, got.Code)
	}
}

func TestConvertLazyElfBareRowsWithoutOuterTable(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  string
	}{
		{
			name: "分号分隔的多条裸行",
			input: `{"QQ",{636,1230,672,1250},"e91e1e-202020","-3|-11|fab008-202020",0,0.9};
{"MT",{1,2,3,4},"f6f6f6-202020","-3|-5|ffffff-202020",0,0.9};`,
			want: `// Zhaoseslice 切片
var Zhaoseslice = []*Colorcfg{
	{Name: "QQ", Rect: [4]int{636, 1230, 672, 1250}, Colors: "e91e1e-202020,-3,-11,fab008-202020", Sim: 0.9, Dir: 0, DisplayID: 0},
	{Name: "MT", Rect: [4]int{1, 2, 3, 4}, Colors: "f6f6f6-202020,-3,-5,ffffff-202020", Sim: 0.9, Dir: 0, DisplayID: 0},
}`,
		},
		{
			name: "逗号与分号混用的多条裸行（带变量名）",
			input: `local Zsl =
{"QQ",{636,1230,672,1250},"e91e1e-202020","-3|-11|fab008-202020",0,0.9},
{"MT",{1,2,3,4},"f6f6f6-202020","-3|-5|ffffff-202020",0,0.9};
{"Tap",{5,6,7,8},"ffffff-202020","-2|-6|3399ff-202020",0,0.9},`,
			want: `// Zsl 切片
var Zsl = []*Colorcfg{
	{Name: "QQ", Rect: [4]int{636, 1230, 672, 1250}, Colors: "e91e1e-202020,-3,-11,fab008-202020", Sim: 0.9, Dir: 0, DisplayID: 0},
	{Name: "MT", Rect: [4]int{1, 2, 3, 4}, Colors: "f6f6f6-202020,-3,-5,ffffff-202020", Sim: 0.9, Dir: 0, DisplayID: 0},
	{Name: "Tap", Rect: [4]int{5, 6, 7, 8}, Colors: "ffffff-202020,-2,-6,3399ff-202020", Sim: 0.9, Dir: 0, DisplayID: 0},
}`,
		},
	}
	for _, tc := range cases {
		got, err := convertLazyElfColorConfig(tc.input)
		if err != nil {
			t.Fatalf("%s: convert failed: %v", tc.name, err)
		}
		if got.Code != tc.want {
			t.Fatalf("%s: code mismatch\n got:\n%s\nwant:\n%s", tc.name, got.Code, tc.want)
		}
		assertValidGeneratedGo(t, got.Code)
	}
}

func TestConvertLazyElfChineseNamedRows(t *testing.T) {
	input := `取消购买 = {"取消购买",{102,689,345,826},"eeac60-202020","-1|0|fffbd7-202020",0,0.9}`
	got, err := convertLazyElfColorConfig(input)
	if err != nil {
		t.Fatalf("convert failed: %v", err)
	}
	want := `var 取消购买 = &Colorcfg{Name: "取消购买", Rect: [4]int{102, 689, 345, 826}, Colors: "eeac60-202020,-1,0,fffbd7-202020", Sim: 0.9, Dir: 0, DisplayID: 0}`
	if got.Code != want {
		t.Fatalf("code mismatch\n got:\n%s\nwant:\n%s", got.Code, want)
	}
	assertValidGeneratedGo(t, got.Code)
}

func TestConvertLazyElfMultipleNamedVariables(t *testing.T) {
	input := `取消购买 = {"取消购买" , {102 , 689 , 345 , 826} , "eeac60-202020" , "-16|-3|a7622e-202020|-15|0|a7622e-202020|-8|0|fffbd7-202020|3|-11|a7622e-202020|5|-9|a7622e-202020|9|-8|a7622e-202020|5|-13|fffbd7-202020|20|-14|fffbd7-202020|8|-8|a7622e-202020|0|1|eeac60-202020|-1|3|eeab60-202020|5|9|fffbd7-202020|-16|-2|a7622e-202020|-21|-14|fffbd7-202020" , 0 , 0.9}
顶部花币 = {"顶部花币" , 7 , 4 , 448 , 77 , "f8a437-202020" , "-6|-9|f79e2f-202020|-7|-7|f8a237-202020|5|-10|f59d34-202020|6|-6|f7a949-202020|-1|-7|fff981-202020|1|-5|fff98b-202020|0|0|f8a437-202020|1|2|f7ad4a-202020|-3|-3|fef98d-202020|-5|0|fef88c-202020|6|-1|fce173-202020|10|1|f7a136-202020|6|-9|faa33a-202020|0|-5|fff88d-202020|-1|0|f79f34-202020" , 0 , 0.9} ;`
	got, err := convertLazyElfColorConfig(input)
	if err != nil {
		t.Fatalf("convert failed: %v", err)
	}
	lines := strings.Split(got.Code, "\n")
	if len(lines) != 2 {
		t.Fatalf("expected 2 variable declarations, got %d:\n%s", len(lines), got.Code)
	}
	wantFirstPrefix := `var 取消购买 = &Colorcfg{Name: "取消购买", Rect: [4]int{102, 689, 345, 826}, Colors: "eeac60-202020,-16,-3,a7622e-202020,`
	if !strings.HasPrefix(lines[0], wantFirstPrefix) {
		t.Fatalf("unexpected first declaration:\n%s", lines[0])
	}
	wantSecondPrefix := `var 顶部花币 = &Colorcfg{Name: "顶部花币", Rect: [4]int{7, 4, 448, 77}, Colors: "f8a437-202020,-6,-9,f79e2f-202020,`
	if !strings.HasPrefix(lines[1], wantSecondPrefix) {
		t.Fatalf("unexpected second declaration:\n%s", lines[1])
	}
	if !strings.HasSuffix(lines[0], `, Sim: 0.9, Dir: 0, DisplayID: 0}`) || !strings.HasSuffix(lines[1], `, Sim: 0.9, Dir: 0, DisplayID: 0}`) {
		t.Fatalf("unexpected declaration suffix:\n%s", got.Code)
	}
	if got.Kind != "变量格式 → Go 变量（2 项）" {
		t.Fatalf("kind mismatch: %q", got.Kind)
	}
	assertValidGeneratedGo(t, got.Code)
}

func TestConvertLazyElfCodeImportRoundTrip(t *testing.T) {
	input := `local Zsl = {
{"QQ",{636,1230,672,1250},"e91e1e-202020","-3|-11|fab008-202020",0,0.9} ;
}`
	got, err := convertLazyElfColorConfig(input)
	if err != nil {
		t.Fatalf("convert failed: %v", err)
	}
	if !strings.Contains(got.Code, `Colors: "e91e1e-202020,-3,-11,fab008-202020"`) {
		t.Fatalf("unexpected colors in generated code: %s", got.Code)
	}
	assertValidGeneratedGo(t, got.Code)
}

func assertValidGeneratedGo(t *testing.T, code string) {
	t.Helper()
	if _, err := parser.ParseFile(token.NewFileSet(), "", "package p\n"+code+"\n", 0); err != nil {
		t.Fatalf("generated code is not valid Go: %v\n%s", err, code)
	}
}
