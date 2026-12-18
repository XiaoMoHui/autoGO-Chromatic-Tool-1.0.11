package main

import (
	"strings"
	"testing"
)

func TestConvertLazyElfFontNamedRows(t *testing.T) {
	input := `关闭计分板 = {"关闭计分板" , 28 , {622 , 673 , 717 , 714} , "关" , "99acb4-303030" , 0.9 , 10 , 10} ,
已准备 = {"已准备" , 28 , {603,516,679,576} , "已准备" , "4f575c-151515" , 0.8 , 10 , 10} ,`
	got, err := convertLazyElfFontConfig(input)
	if err != nil {
		t.Fatalf("convert failed: %v", err)
	}
	want := strings.Join([]string{
		`var 关闭计分板 = &Fontcfg{Name: "关闭计分板", Rect: [4]int{622, 673, 717, 714}, Text: "关", Threshold: "99acb4-303030", Sim: 0.9, DictName: "28", DisplayID: 0}`,
		`var 已准备 = &Fontcfg{Name: "已准备", Rect: [4]int{603, 516, 679, 576}, Text: "已准备", Threshold: "4f575c-151515", Sim: 0.8, DictName: "28", DisplayID: 0}`,
	}, "\n")
	if got.Code != want {
		t.Fatalf("code mismatch\n got:\n%s\nwant:\n%s", got.Code, want)
	}
	if got.Kind != "变量格式 → Go 变量（2 项）" {
		t.Fatalf("kind mismatch: %q", got.Kind)
	}
	assertValidGeneratedGo(t, got.Code)
}

func TestConvertLazyElfFontArrayToGoSlice(t *testing.T) {
	input := `local Zzl = {
{"M|T", "MT管理器", {0,0,0,0}, "M|T", "ffffff-101010", 0.8, 10, 10};
{"管|理", 28, 0, 0, 0, 0, "管|理", "ffffff-101010", 0.8, 10, 10},
}`
	got, err := convertLazyElfFontConfig(input)
	if err != nil {
		t.Fatalf("convert failed: %v", err)
	}
	want := `// Zzl 切片
var Zzl = []*Fontcfg{
	{Name: "M|T", Rect: [4]int{0, 0, 0, 0}, Text: "M|T", Threshold: "ffffff-101010", Sim: 0.8, DictName: "MT管理器", DisplayID: 0},
	{Name: "管|理", Rect: [4]int{0, 0, 0, 0}, Text: "管|理", Threshold: "ffffff-101010", Sim: 0.8, DictName: "28", DisplayID: 0},
}`
	if got.Code != want {
		t.Fatalf("code mismatch\n got:\n%s\nwant:\n%s", got.Code, want)
	}
	if got.Kind != "Lua 数组 → Go 切片" {
		t.Fatalf("kind mismatch: %q", got.Kind)
	}
	assertValidGeneratedGo(t, got.Code)
}

func TestConvertLazyElfFontTableToGoMap(t *testing.T) {
	input := `local Zzm = {
MT = {"M|T", 28, {0,0,0,0}, "M|T", "ffffff-101010", 0.8, 10, 10};
["管理"] = {"管|理", 28, {0,0,0,0}, "管|理", "ffffff-101010", 0.8, 10, 10};
}`
	got, err := convertLazyElfFontConfig(input)
	if err != nil {
		t.Fatalf("convert failed: %v", err)
	}
	want := `// Zzm map
var Zzm = map[string]*Fontcfg{
	"MT": {Name: "M|T", Rect: [4]int{0, 0, 0, 0}, Text: "M|T", Threshold: "ffffff-101010", Sim: 0.8, DictName: "28", DisplayID: 0},
	"管理": {Name: "管|理", Rect: [4]int{0, 0, 0, 0}, Text: "管|理", Threshold: "ffffff-101010", Sim: 0.8, DictName: "28", DisplayID: 0},
}`
	if got.Code != want {
		t.Fatalf("code mismatch\n got:\n%s\nwant:\n%s", got.Code, want)
	}
	if got.Kind != "Lua 表格 → Go map" {
		t.Fatalf("kind mismatch: %q", got.Kind)
	}
	assertValidGeneratedGo(t, got.Code)
}

func TestConvertLazyElfFontWithoutExtraParams(t *testing.T) {
	input := `local Zzv = {"M|T" , 28 , {0,0,0,0} , "M|T" , "ffffff-101010" , 0.8}`
	got, err := convertLazyElfFontConfig(input)
	if err != nil {
		t.Fatalf("convert failed: %v", err)
	}
	want := `var Zzv = &Fontcfg{Name: "M|T", Rect: [4]int{0, 0, 0, 0}, Text: "M|T", Threshold: "ffffff-101010", Sim: 0.8, DictName: "28", DisplayID: 0}`
	if got.Code != want {
		t.Fatalf("code mismatch\n got:\n%s\nwant:\n%s", got.Code, want)
	}
	assertValidGeneratedGo(t, got.Code)
}

func TestConvertLazyElfFontRejectsInvalidInput(t *testing.T) {
	cases := []string{
		``,
		`local a = {}`,
		`local a = { {"缺项", 28, {1,2,3,4}, "字", "ffffff-101010"} }`,
		`local a = { {"名称", 28, {1,2,3}, "字", "ffffff-101010", 0.8} }`,
		`local a = { {"名称", 28, {1,2,3,4}, "", "ffffff-101010", 0.8} }`,
		`local a = { {"名称", 28, {1,2,3,4}, "字", "", 0.8} }`,
		`local a = { {"名称", 28, {1,2,3,4}, "字", "ffffff-101010", "0.8"} }`,
		`local a = { {"名称", true, {1,2,3,4}, "字", "ffffff-101010", 0.8} }`,
		`local a = { {"名称", 28, {1,2,3,4}, "字", "ffffff-101010", 0.8, 1, 2, 3} }`,
	}
	for _, input := range cases {
		if got, err := convertLazyElfFontConfig(input); err == nil {
			t.Errorf("expected error for %q, got %q", input, got.Code)
		}
	}
}
