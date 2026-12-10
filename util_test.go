package main

import (
	"encoding/json"
	"testing"
	"time"
)

func TestNormalizeCode(t *testing.T) {
	cases := map[string]string{" c8734 ": "C8734", "C8734": "C8734", "c1": "C1"}
	for in, want := range cases {
		if got := normalizeCode(in); got != want {
			t.Errorf("normalizeCode(%q)=%q want %q", in, got, want)
		}
	}
}

func TestReCcode(t *testing.T) {
	yes := []string{"C8734", "c1", "C999999999"}
	no := []string{"C", "8734", "C87a4", "LCSC", ""}
	for _, s := range yes {
		if !reCcode.MatchString(s) {
			t.Errorf("%q 应匹配", s)
		}
	}
	for _, s := range no {
		if reCcode.MatchString(s) {
			t.Errorf("%q 不应匹配", s)
		}
	}
}

func TestSplitCSV(t *testing.T) {
	got := splitCSV(" a, b ,,c ")
	want := []string{"a", "b", "c"}
	if len(got) != len(want) {
		t.Fatalf("got %v want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v want %v", got, want)
		}
	}
}

func TestHead(t *testing.T) {
	s := []string{"a", "b", "c"}
	if got := head(s, 2); len(got) != 2 || got[1] != "b" {
		t.Errorf("head(,2)=%v", got)
	}
	if got := head(s, 10); len(got) != 3 {
		t.Errorf("head(,10) 应返回全部")
	}
}

func TestFirstPrice(t *testing.T) {
	if got := firstPrice(nil); got != "-" {
		t.Errorf("空应返回 -, got %q", got)
	}
	pl := []PriceBreak{{StartNumber: 1, Price: 0.01234}}
	if got := firstPrice(pl); got != "0.01234" {
		t.Errorf("got %q", got)
	}
}

func TestSortByStockDesc(t *testing.T) {
	rows := []searchRow{{Code: "A", Stock: 5}, {Code: "B", Stock: 100}, {Code: "C", Stock: 5}}
	sortByStockDesc(rows)
	if rows[0].Code != "B" {
		t.Errorf("降序首项应为 B, got %s", rows[0].Code)
	}
	// 稳定：A 仍在 C 前
	if rows[1].Code != "A" || rows[2].Code != "C" {
		t.Errorf("稳定性破坏: %v", []string{rows[1].Code, rows[2].Code})
	}
}

func TestHumanDur(t *testing.T) {
	cases := []struct {
		d    time.Duration
		want string
	}{
		{30 * time.Second, "30 秒"},
		{5 * time.Minute, "5 分钟"},
		{3 * time.Hour, "3.0 小时"},
		{48 * time.Hour, "2.0 天"},
	}
	for _, c := range cases {
		if got := humanDur(c.d); got != c.want {
			t.Errorf("humanDur(%v)=%q want %q", c.d, got, c.want)
		}
	}
}

func TestTTLFor(t *testing.T) {
	price := 24 * time.Hour
	if got := ttlFor("https://so.szlcsc.com/phone/p/catalog/brand/list", price); got != 7*24*time.Hour {
		t.Errorf("分类树应 7 天, got %v", got)
	}
	if got := ttlFor("https://list.szlcsc.com/phone/p/product/list", price); got != price {
		t.Errorf("列表应用 priceTTL, got %v", got)
	}
	if got := ttlFor("https://item.szlcsc.com/phone/p/abc", price); got != 24*time.Hour {
		t.Errorf("详情应 24h, got %v", got)
	}
	// 关键回归：/phone/p/ 不应误匹配 product/list
	if got := ttlFor("https://list.szlcsc.com/phone/p/product/list", 2*time.Hour); got != 2*time.Hour {
		t.Errorf("价格库存应走 priceTTL, got %v", got)
	}
}

func TestPriceAtQty(t *testing.T) {
	breaks := []PriceBreak{
		{StartNumber: 100, EndNumber: -1, Price: 0.5},
		{StartNumber: 1, EndNumber: 9, Price: 1.0},
		{StartNumber: 10, EndNumber: 99, Price: 0.8},
	}
	cases := map[int]float64{0: 1.0, 1: 1.0, 9: 1.0, 10: 0.8, 50: 0.8, 100: 0.5, 1000: 0.5}
	for qty, want := range cases {
		if got := priceAtQty(breaks, qty); got != want {
			t.Errorf("priceAtQty(%d)=%v want %v", qty, got, want)
		}
	}
	if got := priceAtQty(nil, 5); got != 0 {
		t.Errorf("空阶梯价应 0, got %v", got)
	}
}

func TestEnsureSlash(t *testing.T) {
	if ensureSlash("/a") != "/a" || ensureSlash("a") != "/a" {
		t.Error("ensureSlash 错误")
	}
}

func TestSanitizeName(t *testing.T) {
	if got := sanitizeName(`a/b:c*d?.pdf`); got != "a_b_c_d_.pdf" {
		t.Errorf("got %q", got)
	}
	if got := sanitizeName("   "); got != "download.pdf" {
		t.Errorf("空名应回落, got %q", got)
	}
}

func TestExtract3DModel(t *testing.T) {
	raw := json.RawMessage(`{"head":{"c_para":{"3DModel":"LQFP-48_H1.4"}}}`)
	if got := extract3DModel(raw); got != "LQFP-48_H1.4" {
		t.Errorf("got %q", got)
	}
	if got := extract3DModel(nil); got != "" {
		t.Errorf("nil 应空, got %q", got)
	}
	if got := extract3DModel(json.RawMessage(`not json`)); got != "" {
		t.Errorf("非法 json 应空, got %q", got)
	}
}

func TestParseBool(t *testing.T) {
	truthy := []string{"1", "true", "yes", "y", "on", "TRUE"}
	falsy := []string{"0", "false", "no", "n", "off"}
	for _, s := range truthy {
		if !parseBool(s, false) {
			t.Errorf("%q 应 true", s)
		}
	}
	for _, s := range falsy {
		if parseBool(s, true) {
			t.Errorf("%q 应 false", s)
		}
	}
	if !parseBool("garbage", true) || parseBool("garbage", false) {
		t.Error("未知值应返回默认")
	}
}

func TestCacheKeyDeterministic(t *testing.T) {
	if cacheKey("http://x/a") != cacheKey("http://x/a") {
		t.Error("同输入应同 key")
	}
	if cacheKey("http://x/a") == cacheKey("http://x/b") {
		t.Error("不同输入应不同 key")
	}
}

func TestDomainMatches(t *testing.T) {
	cases := []struct {
		host, dom string
		want      bool
	}{
		{"so.szlcsc.com", "szlcsc.com", true},
		{"szlcsc.com", "szlcsc.com", true},
		{"passport.jlc.com", "jlc.com", true},
		{"evil.com", "szlcsc.com", false},
		{"notszlcsc.com", "szlcsc.com", false},
	}
	for _, c := range cases {
		if got := domainMatches(c.host, c.dom); got != c.want {
			t.Errorf("domainMatches(%q,%q)=%v want %v", c.host, c.dom, got, c.want)
		}
	}
}
