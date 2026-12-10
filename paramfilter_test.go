package main

import (
	"fmt"
	"strings"
	"testing"
)

func TestParseNumber(t *testing.T) {
	cases := []struct {
		in   string
		want float64
		dim  string
		ok   bool
	}{
		{"72MHz", 72, "freq", true},
		{"1GHz", 1000, "freq", true},
		{"72000kHz", 72, "freq", true},
		{"8KB", 8, "mem", true},
		{"1MB", 1024, "mem", true},
		{"8192B", 8, "mem", true},
		{"500mW", 0.5, "power", true},
		{"2", 2, "plain", true},
		{"-40℃", 0, "", false}, // 无法解析（带非支持单位）
	}
	for _, c := range cases {
		num, dim, _, ok := parseNumber(c.in)
		if ok != c.ok {
			t.Errorf("parseNumber(%q) ok=%v want %v", c.in, ok, c.ok)
			continue
		}
		if ok && (num != c.want || dim != c.dim) {
			t.Errorf("parseNumber(%q)=%v,%s want %v,%s", c.in, num, dim, c.want, c.dim)
		}
	}
}

func TestExpandRange(t *testing.T) {
	vals := []string{"-", "48MHz", "72MHz", "100MHz", "160MHz", "1GHz"}
	got, err := expandRange(vals, ">=", "72MHz")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"72MHz", "100MHz", "160MHz", "1GHz"}
	if len(got) != len(want) {
		t.Fatalf("expandRange >=72MHz got %v want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("expandRange >=72MHz got %v want %v", got, want)
		}
	}

	mem := []string{"2KB", "8KB", "20KB", "64B"}
	got2, _ := expandRange(mem, ">=", "8KB")
	if len(got2) != 2 || got2[0] != "8KB" || got2[1] != "20KB" {
		t.Fatalf("expandRange >=8KB got %v", got2)
	}

	// 单位不匹配应报错
	if _, err := expandRange(vals, ">=", "8KB"); err == nil {
		t.Fatal("expected unit mismatch error")
	}
}

func testResolver() *paramResolver {
	return newParamResolver(&Facets{
		Params: []ParamFacet{
			{ParameterName: "CPU内核", ParameterCode: "param_13056", ParameterValueList: []string{"ARM Cortex-M3", "RISC-V4C", "STM8"}},
			{ParameterName: "CPU最大主频", ParameterCode: "param_31011_n", ParameterValueList: []string{"48MHz", "72MHz", "100MHz"}},
		},
		Brands:    []FacetItem{{Label: "WCH(沁恒)", Value: "74"}},
		Standards: []FacetItem{{Label: "QFN-32(4x4)", Value: "QFN-32(4x4)"}},
	})
}

func TestResolveParamExprs(t *testing.T) {
	r := testResolver()

	// 名=值 单值
	p, _, _, err := r.resolveParamExprs([]string{"CPU内核=RISC-V4C"})
	if err != nil || len(p) != 1 || p[0].String() != "RISC-V4C@param_13056" {
		t.Fatalf("单值: %v %v", p, err)
	}

	// 名=值 多值 OR（逗号）
	p, _, _, err = r.resolveParamExprs([]string{"CPU内核=RISC-V4C,STM8"})
	if err != nil || p[0].String() != "RISC-V4C@param_13056$STM8@param_13056" {
		t.Fatalf("多值: %v %v", p, err)
	}

	// 范围 >=
	p, _, _, err = r.resolveParamExprs([]string{"CPU最大主频>=72MHz"})
	if err != nil || p[0].String() != "72MHz@param_31011_n$100MHz@param_31011_n" || !p[0].Range {
		t.Fatalf("范围: %v %v", p, err)
	}

	// 直接编码透传
	p, _, _, err = r.resolveParamExprs([]string{"RISC-V4C@param_13056"})
	if err != nil || p[0].String() != "RISC-V4C@param_13056" {
		t.Fatalf("编码透传: %v %v", p, err)
	}

	// 品牌 / 封装
	_, brands, stds, err := r.resolveParamExprs([]string{"品牌=WCH(沁恒)", "封装=QFN-32(4x4)"})
	if err != nil || len(brands) != 1 || brands[0] != "74" || len(stds) != 1 || stds[0] != "QFN-32(4x4)" {
		t.Fatalf("品牌封装: %v %v %v", brands, stds, err)
	}

	// 非法取值 -> 报错
	if _, _, _, err := r.resolveParamExprs([]string{"CPU内核=ARM Cortex-M7"}); err == nil {
		t.Fatal("期望非法取值报错")
	}
	// 不存在参数 -> 报错
	if _, _, _, err := r.resolveParamExprs([]string{"GPU核=X"}); err == nil {
		t.Fatal("期望未知参数报错")
	}
	// 不存在品牌 -> 报错
	if _, _, _, err := r.resolveParamExprs([]string{"品牌=不存在的品牌"}); err == nil {
		t.Fatal("期望未知品牌报错")
	}
}

func TestParseNumberTolerance(t *testing.T) {
	cases := []struct {
		in   string
		want float64
		dim  string
	}{
		{"±0.5℃", 0.5, "temp"},
		{"±3%RH", 3, "pct"},
		{"±2%", 2, "pct"},
		{"±1.5", 1.5, "plain"},
		{"±0.25℃", 0.25, "temp"},
	}
	for _, c := range cases {
		num, dim, _, ok := parseNumber(c.in)
		if !ok || num != c.want || dim != c.dim {
			t.Errorf("parseNumber(%q)=%v,%s,%v want %v,%s", c.in, num, dim, ok, c.want, c.dim)
		}
	}
	// 范围串仍然不可解析（应跳过，不参与数值比较）
	if _, _, _, ok := parseNumber("-40℃~+85℃"); ok {
		t.Error("-40℃~+85℃ 不应被解析为单值")
	}
}

func TestExpandRangeTolerance(t *testing.T) {
	vals := []string{"-", "±2℃", "±1℃", "±0.5℃", "±0.2℃"}
	got, err := expandRange(vals, "<=", "±0.5℃")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"±0.5℃", "±0.2℃"}
	if len(got) != len(want) {
		t.Fatalf("expandRange <=±0.5℃ got %v want %v", got, want)
	}

	hum := []string{"±5%RH", "±3%RH", "±2%RH"}
	got2, err := expandRange(hum, "<=", "±3%RH")
	if err != nil {
		t.Fatal(err)
	}
	if len(got2) != 2 || got2[0] != "±3%RH" || got2[1] != "±2%RH" {
		t.Fatalf("expandRange <=±3%%RH got %v", got2)
	}

	// 无量纲阈值配带单位取值：应可比较（不报单位不匹配）
	if _, err := expandRange(vals, "<=", "0.5"); err != nil {
		t.Fatalf("plain threshold vs temp values 不应报错: %v", err)
	}
}

func TestChunkParams(t *testing.T) {
	// 小范围不分片
	small := []ParamGroup{{Code: "param_a", Values: []string{"1A", "2A"}, Range: true}}
	if got := chunkParams(small, 150); len(got) != 1 || got[0][0] != "1A@param_a$2A@param_a" {
		t.Fatalf("小范围: %v", got)
	}
	// 611 档按 150 分片 → 5 片，每片不超过 150 档
	big := make([]string, 611)
	for i := range big {
		big[i] = fmt.Sprintf("%dA", i+1)
	}
	groups := []ParamGroup{{Code: "param_b", Values: big, Range: true}}
	chunks := chunkParams(groups, 150)
	if len(chunks) != 5 {
		t.Fatalf("期望 5 片，得到 %d", len(chunks))
	}
	total := 0
	for _, c := range chunks {
		n := len(strings.Split(c[0], "$"))
		if n > 150 {
			t.Fatalf("单片 %d 档超过 150", n)
		}
		total += n
	}
	if total != 611 {
		t.Fatalf("总档位 %d != 611", total)
	}
	// 非范围组不分片（名=值 的多值 OR 不拆）
	eq := []ParamGroup{{Code: "param_c", Values: []string{"X", "Y"}}, {Code: "param_d", Values: big[:400]}}
	chunks = chunkParams(eq, 150)
	if len(chunks) != 1 {
		t.Fatalf("非范围组不应分片: %d 片", len(chunks))
	}
}

func TestPackageNameNotSplit(t *testing.T) {
	r := newParamResolver(&Facets{
		Brands:    []FacetItem{{Label: "TDK", Value: "1"}},
		Standards: []FacetItem{{Label: "SMD,4x4mm", Value: ""}},
	})
	// 封装名含逗号，必须整串保留
	_, _, stds, err := r.resolveParamExprs([]string{"封装=SMD,4x4mm"})
	if err != nil || len(stds) != 1 || stds[0] != "SMD,4x4mm" {
		t.Fatalf("封装不应拆逗号: %v %v", stds, err)
	}
	// 品牌仍按逗号多值
	_, brands, _, err := r.resolveParamExprs([]string{"品牌=TDK"})
	if err != nil || len(brands) != 1 {
		t.Fatalf("品牌: %v %v", brands, err)
	}
}

func TestChunkParamsPagination(t *testing.T) {
	// 分片后要取全局前 N 名：need = page*limit，每片页数 = ceil(need/30)
	big := make([]string, 300)
	for i := range big {
		big[i] = fmt.Sprintf("%d", i+1)
	}
	chunks := chunkParams([]ParamGroup{{Code: "p", Values: big, Range: true}}, 150)
	if len(chunks) != 2 {
		t.Fatalf("期望 2 片，得到 %d", len(chunks))
	}
	// 合并后覆盖全部 300 个值
	seen := map[string]bool{}
	for _, c := range chunks {
		for _, v := range strings.Split(c[0], "$") {
			seen[v] = true
		}
	}
	if len(seen) != 300 {
		t.Fatalf("分片丢失取值: %d", len(seen))
	}
}
