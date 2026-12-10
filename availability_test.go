package main

import "testing"

func TestPurchaseInfo(t *testing.T) {
	cases := []struct {
		name string
		p    Product
		pc   *pcPageInfo
		want PurchaseInfo
	}{
		{"现货 split=1", Product{ProductStockStatus: "yes", SplitRatio: 1}, nil,
			PurchaseInfo{Type: PurchaseInStock, MinOrderQty: 1}},
		{"现货 split=5", Product{ProductStockStatus: "yes", SplitRatio: 5}, nil,
			PurchaseInfo{Type: PurchaseInStock, MinOrderQty: 5}},
		{"现货 split=100 阻容", Product{ProductStockStatus: "yes", SplitRatio: 100}, nil,
			PurchaseInfo{Type: PurchaseInStock, MinOrderQty: 100}},
		{"无现货 代采1000", Product{ProductStockStatus: "no"}, &pcPageInfo{ConversionRatio: 1000, MinBuyNumber: 1000},
			PurchaseInfo{Type: PurchasePreorder, MinOrderQty: 1000, PreorderKind: PreorderSourcing}},
		{"无现货 周期备货1", Product{ProductStockStatus: "no"}, &pcPageInfo{ConversionRatio: 1, MinBuyNumber: 1},
			PurchaseInfo{Type: PurchasePreorder, MinOrderQty: 1, PreorderKind: PreorderStocked}},
		{"无现货 未取PC", Product{ProductStockStatus: "no"}, nil,
			PurchaseInfo{Type: PurchasePreorder, PreorderKind: PreorderUnknown}},
		{"立推活动", Product{ProductStockStatus: "yes", SplitRatio: 1, GroupActivity: &GroupActivity{MinBuyNumber: 5000, GroupPrice: 1.836}}, nil,
			PurchaseInfo{Type: PurchaseInStock, MinOrderQty: 1, GroupMinBuy: 5000, GroupPrice: 1.836}},
	}
	for _, c := range cases {
		got := purchaseInfo(c.p, c.pc)
		if got != c.want {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
}

func TestPurchaseText(t *testing.T) {
	cases := []struct {
		info PurchaseInfo
		want string
	}{
		{PurchaseInfo{Type: PurchaseInStock, MinOrderQty: 1}, "现货·1起"},
		{PurchaseInfo{Type: PurchaseInStock, MinOrderQty: 100}, "现货·100起"},
		{PurchaseInfo{Type: PurchasePreorder, PreorderKind: PreorderSourcing, MinOrderQty: 1000}, "预定代采·1000起"},
		{PurchaseInfo{Type: PurchasePreorder, PreorderKind: PreorderStocked, MinOrderQty: 1}, "预定备货·1起"},
		{PurchaseInfo{Type: PurchasePreorder, PreorderKind: PreorderUnknown}, "需预定"},
	}
	for _, c := range cases {
		if got := c.info.Text(); got != c.want {
			t.Errorf("Text(%+v) = %q, want %q", c.info, got, c.want)
		}
	}
}

func TestParsePCPurchase(t *testing.T) {
	// 真实页面片段：minWholeNumber 可能缺失
	cases := []struct {
		name string
		body string
		want *pcPageInfo
	}{
		{"完整", `..."minBuyNumber":1000,"minWholeNumber":2000,"saleRuleGroupId":10010,"convesionRatio":1000,...`, &pcPageInfo{1000, 2000, 10010, 1000}},
		{"minWhole缺失", `..."minBuyNumber":1000,"saleRuleGroupId":1,"convesionRatio":1000,...`, &pcPageInfo{1000, 0, 1, 1000}},
		{"null", `..."minBuyNumber":1000,"minWholeNumber":null,"saleRuleGroupId":1,"convesionRatio":1000,...`, &pcPageInfo{1000, 0, 1, 1000}},
		{"立推对象不误匹配", `..."minBuyNumber":5000,"minWholeNumber":2500,"groupTotalNumber":30000,...` + "\n" + `..."minBuyNumber":1,"minWholeNumber":2500,"saleRuleGroupId":10039,"convesionRatio":1,...`, &pcPageInfo{1, 2500, 10039, 1}},
		{"无匹配", `...nothing...`, nil},
	}
	for _, c := range cases {
		m := rePCPurchase.FindSubmatch([]byte(c.body))
		var got *pcPageInfo
		if m != nil {
			atoi := func(b []byte) int64 {
				var v int64
				for _, ch := range b {
					v = v*10 + int64(ch-'0')
				}
				return v
			}
			got = &pcPageInfo{atoi(m[1]), atoi(m[2]), atoi(m[3]), atoi(m[4])}
		}
		if (got == nil) != (c.want == nil) || (got != nil && *got != *c.want) {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
}
