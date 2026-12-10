package main

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
)

// 购买方式：立创商城的料分两类——
//   - in_stock 现货可购：立创自有库存，可直接下单，起购量是拆零倍数 splitRatio；
//   - preorder 需预定：无现货，立创代为采购或周期性备货，起购量是 convesionRatio。
//
// 注意：list 接口的 minWholeNumber 是「整包装数量」（整盘/整盒），不是起购量；
// 而移动端详情接口的 minBuyNumber 对无现货料恒为 1，也不可用。真实起购量只在
// PC 商品页（/product/jpg_<id>.html）的 convesionRatio 字段里。
const (
	PurchaseInStock  = "in_stock"
	PurchasePreorder = "preorder"
)

// 预定子类型。
const (
	// PreorderStocked 立创自己会周期性备货，无现货但通常 1 个起。
	PreorderStocked = "stocked"
	// PreorderSourcing 立创不主动备货，用户委托代采，通常上千起。
	PreorderSourcing = "sourcing"
	// PreorderUnknown 尚未取到 PC 页信息，起购量未知。
	PreorderUnknown = "unknown"
)

// pcPageInfo 是 PC 商品页（/product/jpg_<id>.html）里决定购买方式的字段。
type pcPageInfo struct {
	MinBuyNumber    int64
	MinWholeNumber  int64
	SaleRuleGroupID int64
	ConversionRatio int64
}

// rePCPurchase 精确锚定商品 JSON 里的四连字段，避免误匹配立推活动对象里的 minBuyNumber。
// minWholeNumber 可能缺失（null 或整个键不存在）。
var rePCPurchase = regexp.MustCompile(
	`"minBuyNumber"\s*:\s*"?(\d+)"?\s*,\s*(?:"minWholeNumber"\s*:\s*(?:"?(\d+)"?|null)\s*,\s*)?` +
		`"saleRuleGroupId"\s*:\s*"?(\d+)"?\s*,\s*"convesionRatio"\s*:\s*"?(\d+)"?`)

// PCPageInfo 抓取 PC 商品页并解析真实起购量。
// 只对无现货料需要调用（现货料用 list 的 splitRatio 即可）。
func (c *Client) PCPageInfo(ctx context.Context, productID int64) (*pcPageInfo, error) {
	if productID <= 0 {
		return nil, nil
	}
	u := fmt.Sprintf("%s/product/jpg_%d.html", hostItem, productID)
	body, _, err := c.doRaw(ctx, "GET", u, nil, nil, nil)
	if err != nil {
		return nil, err
	}
	m := rePCPurchase.FindSubmatch(body)
	if m == nil {
		return nil, nil
	}
	atoi := func(b []byte) int64 {
		if len(b) == 0 {
			return 0
		}
		v, _ := strconv.ParseInt(string(b), 10, 64)
		return v
	}
	return &pcPageInfo{
		MinBuyNumber:    atoi(m[1]),
		MinWholeNumber:  atoi(m[2]),
		SaleRuleGroupID: atoi(m[3]),
		ConversionRatio: atoi(m[4]),
	}, nil
}

// PurchaseInfo 是面向用户的购买方式与真实起购量。
type PurchaseInfo struct {
	// Type 为 in_stock（现货可购）或 preorder（需预定）。
	Type string `json:"purchaseType"`
	// MinOrderQty 是真实起购量（现货=拆零倍数，预定=代采倍数）。
	MinOrderQty int64 `json:"minOrderQty"`
	// PreorderKind 仅 Type=preorder 时出现：stocked（周期备货）/ sourcing（委托代采）/ unknown。
	PreorderKind string `json:"preorderKind,omitempty"`
	// GroupMinBuy 是立推活动价要求的起购量（立推是可选优惠，不影响普通价购买）。
	GroupMinBuy int64 `json:"groupMinBuyNumber,omitempty"`
	// GroupPrice 是立推活动价。
	GroupPrice float64 `json:"groupPrice,omitempty"`
}

// purchaseInfo 计算购买方式。pc 可为 nil：当时只知无现货但未取到 PC 页时起购量记为未知。
func purchaseInfo(p Product, pc *pcPageInfo) PurchaseInfo {
	info := PurchaseInfo{}
	if g := p.GroupActivity; g != nil {
		info.GroupMinBuy, info.GroupPrice = g.MinBuyNumber, g.GroupPrice
	}
	if p.ProductStockStatus == "yes" {
		info.Type = PurchaseInStock
		info.MinOrderQty = p.SplitRatio
		if info.MinOrderQty <= 0 {
			info.MinOrderQty = 1
		}
		return info
	}
	info.Type = PurchasePreorder
	if pc != nil && pc.ConversionRatio > 0 {
		info.MinOrderQty = pc.ConversionRatio
	} else if pc != nil {
		info.MinOrderQty = 1
	} else {
		info.PreorderKind = PreorderUnknown
		return info
	}
	if info.MinOrderQty <= 1 {
		info.PreorderKind = PreorderStocked
	} else {
		info.PreorderKind = PreorderSourcing
	}
	return info
}

// Text 返回人类可读的购买方式。
func (p PurchaseInfo) Text() string {
	if p.Type == PurchaseInStock {
		return fmt.Sprintf("现货·%d起", p.MinOrderQty)
	}
	if p.PreorderKind == PreorderUnknown || p.MinOrderQty <= 0 {
		return "需预定"
	}
	if p.PreorderKind == PreorderSourcing {
		return fmt.Sprintf("预定代采·%d起", p.MinOrderQty)
	}
	return "预定备货·1起"
}

// Short 返回表格用的短标记。
func (p PurchaseInfo) Short() string {
	if p.Type == PurchaseInStock {
		return "现货"
	}
	return "预定"
}

func (c *Client) lookupPurchaseInfo(ctx context.Context, p Product) PurchaseInfo {
	if p.ProductStockStatus != "yes" {
		if pc, err := c.PCPageInfo(ctx, p.ID); err == nil && pc != nil {
			return purchaseInfo(p, pc)
		}
	}
	return purchaseInfo(p, nil)
}

// fillSearchPreorder 对无现货行补全真实起购量（PC 页 convesionRatio）。
func fillSearchPreorder(ctx context.Context, c *Client, rows []searchRow, prods map[string]Product) {
	var idx []int
	for i := range rows {
		if rows[i].Type == PurchasePreorder && rows[i].PreorderKind == PreorderUnknown {
			idx = append(idx, i)
		}
	}
	if len(idx) == 0 {
		return
	}
	parallelFor(ctx, len(idx), batchConcurrency, func(k int) {
		i := idx[k]
		if p, ok := prods[normalizeCode(rows[i].Code)]; ok {
			rows[i].PurchaseInfo = c.lookupPurchaseInfo(ctx, p)
		}
	})
}

// fillProductPreorder 同 fillSearchPreorder，用于 filter 的 productRow。
func fillProductPreorder(ctx context.Context, c *Client, rows []productRow, prods map[string]Product) {
	var idx []int
	for i := range rows {
		if rows[i].Type == PurchasePreorder && rows[i].PreorderKind == PreorderUnknown {
			idx = append(idx, i)
		}
	}
	if len(idx) == 0 {
		return
	}
	parallelFor(ctx, len(idx), batchConcurrency, func(k int) {
		i := idx[k]
		if p, ok := prods[normalizeCode(rows[i].Code)]; ok {
			rows[i].PurchaseInfo = c.lookupPurchaseInfo(ctx, p)
		}
	})
}
