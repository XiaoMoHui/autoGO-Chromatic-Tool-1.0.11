package main

import (
	"strings"
	"testing"
)

func TestConvertLazyElfImageNamedRows(t *testing.T) {
	input := `后收获 = {"后收获" , 157 , 284 , 535 , 1020 , "后1.png|后2.png|后3.png" , 0.85 , true} ;
前往结算 = {"前往结算" , {476 , 621 , 559 , 681} , "jiesuan.png" , 0.83 , true} ;`
	got, err := convertLazyElfImageConfig(input)
	if err != nil {
		t.Fatalf("convert failed: %v", err)
	}
	want := strings.Join([]string{
		`var 后收获 = &Imagecfg{Name: "后收获", Rect: [4]int{157, 284, 535, 1020}, Picture: "后1.png|后2.png|后3.png", IsGray: true, IsTransparent: false, Sim: 0.85, DisplayID: 0}`,
		`var 前往结算 = &Imagecfg{Name: "前往结算", Rect: [4]int{476, 621, 559, 681}, Picture: "jiesuan.png", IsGray: true, IsTransparent: false, Sim: 0.83, DisplayID: 0}`,
	}, "\n")
	if got.Code != want {
		t.Fatalf("code mismatch\n got:\n%s\nwant:\n%s", got.Code, want)
	}
	if got.Kind != "变量格式 → Go 变量（2 项）" {
		t.Fatalf("kind mismatch: %q", got.Kind)
	}
	assertValidGeneratedGo(t, got.Code)
}

func TestConvertLazyElfImageArrayToGoSlice(t *testing.T) {
	input := `local Ztl = {
{"QQ", {0,0,0,0}, "QQ.png", 0.8, true};
{"MT", {0, 0, 0, 0}, "MT.png", 0.8, false},
}`
	got, err := convertLazyElfImageConfig(input)
	if err != nil {
		t.Fatalf("convert failed: %v", err)
	}
	want := `// Ztl 切片
var Ztl = []*Imagecfg{
	{Name: "QQ", Rect: [4]int{0, 0, 0, 0}, Picture: "QQ.png", IsGray: true, IsTransparent: false, Sim: 0.8, DisplayID: 0},
	{Name: "MT", Rect: [4]int{0, 0, 0, 0}, Picture: "MT.png", IsGray: false, IsTransparent: false, Sim: 0.8, DisplayID: 0},
}`
	if got.Code != want {
		t.Fatalf("code mismatch\n got:\n%s\nwant:\n%s", got.Code, want)
	}
	if got.Kind != "Lua 数组 → Go 切片" {
		t.Fatalf("kind mismatch: %q", got.Kind)
	}
	assertValidGeneratedGo(t, got.Code)
}

func TestConvertLazyElfImageTableToGoMap(t *testing.T) {
	input := `local Ztm = {
游戏中心 = {"游戏中心", {0,0,0,0}, "游戏中心.png", 0.8, true} ;
}`
	got, err := convertLazyElfImageConfig(input)
	if err != nil {
		t.Fatalf("convert failed: %v", err)
	}
	want := `// Ztm map
var Ztm = map[string]*Imagecfg{
	"游戏中心": {Name: "游戏中心", Rect: [4]int{0, 0, 0, 0}, Picture: "游戏中心.png", IsGray: true, IsTransparent: false, Sim: 0.8, DisplayID: 0},
}`
	if got.Code != want {
		t.Fatalf("code mismatch\n got:\n%s\nwant:\n%s", got.Code, want)
	}
	if got.Kind != "Lua 表格 → Go map" {
		t.Fatalf("kind mismatch: %q", got.Kind)
	}
	assertValidGeneratedGo(t, got.Code)
}

func TestConvertLazyElfImageRejectsInvalidInput(t *testing.T) {
	cases := []string{
		``,
		`local a = {}`,
		`local a = { {"缺项", {1,2,3,4}, "a.png"} }`,
		`local a = { {"名称", {1,2,3}, "a.png", 0.8, true} }`,
		`local a = { {"名称", {1,2,3,4}, "", 0.8, true} }`,
		`local a = { {"名称", {1,2,3,4}, "a.png", "0.8", true} }`,
		`local a = { {"名称", {1,2,3,4}, "a.png", 0.8, "yes"} }`,
		`local a = { {"名称", {1,2,3,4}, "a.png", 0.8, 2} }`,
		`local map = { {"名称", {1,2,3,4}, "a.png", 0.8, true} }`,
	}
	for _, input := range cases {
		if got, err := convertLazyElfImageConfig(input); err == nil {
			t.Errorf("expected error for %q, got %q", input, got.Code)
		}
	}
}
