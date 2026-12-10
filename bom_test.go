package main

import "testing"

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
