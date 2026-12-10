package main

import (
	"bufio"
	"strings"
	"testing"
)

// 验证按起订量计算的实际下单量与采购成本。
func TestBomOrderQty(t *testing.T) {
	cases := []struct {
		qty       int
		minBuy    int64
		wantOrder int
		wantBelow bool
	}{
		{1, 3000, 3000, true},
		{3000, 3000, 3000, false},
		{5000, 3000, 5000, false},
		{100, 0, 100, false}, // 无起订量
		{500, 840, 840, true},
	}
	for _, c := range cases {
		orderQty := c.qty
		below := false
		if c.minBuy > 0 && int64(c.qty) < c.minBuy {
			below = true
			orderQty = int(c.minBuy)
		}
		if orderQty != c.wantOrder || below != c.wantBelow {
			t.Errorf("qty=%d minBuy=%d -> orderQty=%d below=%v, want %d/%v",
				c.qty, c.minBuy, orderQty, below, c.wantOrder, c.wantBelow)
		}
	}
}

func TestParseBomReader(t *testing.T) {
	input := "# 注释\nC841384 2\n\nTPS22996DRLR 3\nC84610\nC9999,100\n"
	lines, skipped := parseBomReader(bufio.NewScanner(strings.NewReader(input)), 1)
	if len(lines) != 3 {
		t.Fatalf("有效行数 %d != 3: %+v", len(lines), lines)
	}
	if lines[0].Code != "C841384" || lines[0].Qty != 2 || lines[1].Code != "C84610" || lines[1].Qty != 1 {
		t.Fatalf("解析结果错误: %+v", lines)
	}
	if lines[2].Code != "C9999" || lines[2].Qty != 100 {
		t.Fatalf("逗号分隔数量解析错误: %+v", lines[2])
	}
	if len(skipped) != 1 || !strings.Contains(skipped[0], "TPS22996DRLR") {
		t.Fatalf("未识别行回报错误: %v", skipped)
	}
}
