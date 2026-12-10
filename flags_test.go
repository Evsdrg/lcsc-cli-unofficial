package main

import (
	"strings"
	"testing"
)

func TestParseFlagsBasic(t *testing.T) {
	f, pos, code := parseFlags([]string{"STM32F103", "--limit", "5", "--json", "--stock"})
	if code != 0 {
		t.Fatalf("code=%d", code)
	}
	if len(pos) != 1 || pos[0] != "STM32F103" {
		t.Fatalf("pos=%v", pos)
	}
	if f.limit != 5 || !f.json || !f.stock {
		t.Fatalf("f=%+v", f)
	}
}

func TestParseFlagsEqualsForm(t *testing.T) {
	f, pos, code := parseFlags([]string{"--limit=7", "--catalog=11329", "--sort=8", "keyword"})
	if code != 0 {
		t.Fatalf("code=%d", code)
	}
	if f.limit != 7 || f.catalog != 11329 || f.sort != 8 {
		t.Fatalf("f=%+v", f)
	}
	if len(pos) != 1 || pos[0] != "keyword" {
		t.Fatalf("pos=%v", pos)
	}
}

func TestParseFlagsDefaults(t *testing.T) {
	f, _, code := parseFlags(nil)
	if code != 0 {
		t.Fatalf("code=%d", code)
	}
	if f.limit != 10 || f.page != 1 || f.qty != 1 {
		t.Fatalf("默认值错误: %+v", f)
	}
}

func TestParseFlagsCSVAndAppend(t *testing.T) {
	f, _, code := parseFlags([]string{"--brand", "74,169", "--brand", "134", "--package", "SOIC-8", "--param", "a=1", "--param", "b=2"})
	if code != 0 {
		t.Fatalf("code=%d", code)
	}
	if len(f.brands) != 3 || f.brands[0] != "74" || f.brands[2] != "134" {
		t.Fatalf("brands=%v", f.brands)
	}
	if len(f.packages) != 1 || f.packages[0] != "SOIC-8" {
		t.Fatalf("packages=%v", f.packages)
	}
	if len(f.params) != 2 || f.params[1] != "b=2" {
		t.Fatalf("params=%v", f.params)
	}
}

func TestParseFlagsUnknown(t *testing.T) {
	_, _, code := parseFlags([]string{"--bogus", "x"})
	if code != 1 {
		t.Fatalf("未知参数应返回 1, got %d", code)
	}
}

func TestParseFlagsMissingValue(t *testing.T) {
	_, _, code := parseFlags([]string{"--limit"})
	if code != 1 {
		t.Fatalf("缺值应返回 1, got %d", code)
	}
}

func TestParseFlagsValueLooksLikeFlag(t *testing.T) {
	// --limit 后跟一个以 -- 开头的 token：应视为缺值报错（不能静默变成 0）。
	_, _, code := parseFlags([]string{"--limit", "--json"})
	if code != 1 {
		t.Fatalf("--limit --json 应为缺值错误 code=1, got %d", code)
	}
}

func TestParseFlagsInvalidNumbers(t *testing.T) {
	cases := [][]string{
		{"--limit", "abc"},
		{"--limit", "0"},
		{"--page", "-1"},
		{"--qty", "x"},
		{"--catalog", "abc"},
		{"--minprice", "abc"},
		{"--maxprice", "-1"},
		{"--minprice", "NaN"},
		{"--maxprice", "+Inf"},
		{"--type", "typo"},
		{"--what", "typo"},
		{"--json=false"},
	}
	for _, c := range cases {
		if _, _, code := parseFlags(c); code != 1 {
			t.Errorf("parseFlags(%v) 应返回 1, got %d", c, code)
		}
	}
}

func TestParseFlagsFloat(t *testing.T) {
	f, _, code := parseFlags([]string{"--minprice", "0.5", "--maxprice=2.5"})
	if code != 0 || f.minPrice != 0.5 || f.maxPrice != 2.5 {
		t.Fatalf("code=%d f=%+v", code, f)
	}
}

func TestCheckFlagScope(t *testing.T) {
	cases := []struct {
		cmd  string
		args []string
		want string // 空串=通过
	}{
		{"search", []string{"ESP32", "--limit", "5", "--json"}, ""},
		{"search", []string{"ESP32", "--out", "/tmp"}, "不支持参数 --out"},
		{"part", []string{"C244368", "--catalog", "9"}, "不支持参数 --catalog"},
		{"filter", []string{"--catalog", "11329", "--facets"}, ""},
		{"search", []string{"--facets"}, "不支持参数 --facets"},
		{"bom", []string{"--qty", "10"}, ""},
		{"pdf", []string{"--type", "all", "--out", "x"}, ""},
		{"unknowncmd", []string{"--whatever"}, ""}, // 未登记的命令不拦截
	}
	for _, c := range cases {
		got := checkFlagScope(c.cmd, c.args)
		if c.want == "" {
			if got != "" {
				t.Errorf("checkFlagScope(%q,%v) = %q, 期望通过", c.cmd, c.args, got)
			}
			continue
		}
		if !strings.Contains(got, c.want) {
			t.Errorf("checkFlagScope(%q,%v) = %q, 期望包含 %q", c.cmd, c.args, got, c.want)
		}
	}
}

func TestPackageFlagNotCSV(t *testing.T) {
	f, _, code := parseFlags([]string{"filter", "--package", "SMD,4x4mm"})
	if code != 0 {
		t.Fatalf("parseFlags 失败: %d", code)
	}
	if len(f.packages) != 1 || f.packages[0] != "SMD,4x4mm" {
		t.Fatalf("--package 不应拆逗号: %v", f.packages)
	}
	// 重复 --package 累积
	f2, _, _ := parseFlags([]string{"filter", "--package", "A", "--package", "B"})
	if len(f2.packages) != 2 {
		t.Fatalf("重复 --package 应累积: %v", f2.packages)
	}
}
