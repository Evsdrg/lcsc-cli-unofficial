package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"text/tabwriter"
)

// cmdPart 单料详情。
func cmdPart(ctx context.Context, c *Client, query string, f flags) int {
	if query == "" {
		fmt.Fprintln(os.Stderr, "缺少 C 编号或型号")
		return 1
	}
	code, signID, _, err := resolveRef(ctx, c, query)
	if err != nil {
		return failErr(err)
	}
	det, err := c.Detail(ctx, signID)
	if err != nil {
		return failErr(err)
	}
	var prod *Product
	if det.CatalogID != 0 {
		if pl, err := c.ListByCatalog(ctx, det.CatalogID, code, 1, 10, 0, false); err == nil {
			prod = pickExact(pl, code)
		}
	}
	out := detailView{Detail: det, Code: code}
	if prod != nil {
		out.PriceList, out.TotalStock, out.StockUnit = prod.PriceList, prod.TotalStock, prod.StockUnit
		out.PackageUnit, out.PackageNumber = prod.PackageUnit, prod.PackageNumber
		out.JsStock, out.GdStock = prod.JsWarehouseStock, prod.GdWarehouseStock
		out.Weight, out.Cycle = prod.ProductWeight, prod.ProductCycle
		out.CouponAmount, out.CouponThreshold = prod.CouponAmount, prod.CouponThreshold
		pcInfo := purchaseInfo(*prod, nil)
		if pcInfo.Type == PurchasePreorder {
			if pc, err := c.PCPageInfo(ctx, prod.ID); err == nil && pc != nil {
				pcInfo = purchaseInfo(*prod, pc)
			}
		}
		out.PurchaseInfo = pcInfo
	}
	if len(det.Param) == 0 {
		fmt.Fprintf(os.Stderr, "提示: 立创未提供该料参数，建议 lcsc-cli pdf %s --out . 下载手册核实\n", code)
	}
	if f.json {
		emitJSON(out)
		return 0
	}
	printDetail(out)
	return 0
}

type detailView struct {
	*Detail
	Code          string
	PriceList     []PriceBreak
	TotalStock    int64
	StockUnit     string
	PackageUnit   string
	PackageNumber int64
	PurchaseInfo
	JsStock         int64
	GdStock         int64
	Weight          float64
	Cycle           string
	CouponAmount    float64
	CouponThreshold float64
}

func (d detailView) MarshalJSON() ([]byte, error) {
	m := map[string]interface{}{
		"code": d.Code, "model": d.Model, "name": d.Name, "brand": d.BrandName,
		"package": d.Standard, "category": d.CatalogName, "pdfUrl": d.PdfURL, "param": d.Param,
		"stock": d.TotalStock, "stockUnit": d.StockUnit, "stockJs": d.JsStock, "stockGd": d.GdStock,
		"packageUnit": d.PackageUnit, "packageNumber": d.PackageNumber,
		"purchaseType": d.Type, "minOrderQty": d.MinOrderQty, "minBuyNumber": d.MinOrderQty, "preorderKind": d.PreorderKind,
		"groupMinBuyNumber": d.GroupMinBuy, "groupPrice": d.GroupPrice,
		"weight": d.Weight, "productCycle": d.Cycle,
		"coupon":      map[string]interface{}{"amount": d.CouponAmount, "threshold": d.CouponThreshold},
		"priceBreaks": d.PriceList,
	}
	return json.MarshalIndent(m, "", "  ")
}

// cmdSubstitute 查替代料（--price 附库存/价格对比）。
func cmdSubstitute(ctx context.Context, c *Client, query string, f flags) int {
	code := normalizeCode(query)
	if !reCcode.MatchString(code) {
		fmt.Fprintln(os.Stderr, "替代料查询需要 C 编号，例如 C8734")
		return 1
	}
	subs, err := c.Substitute(ctx, code)
	if err != nil {
		return failErr(err)
	}
	if len(subs) == 0 {
		return failEmpty()
	}

	// subRow 在替代料基础上可选附库存/起价与购买方式。
	type subRow struct {
		Substitute
		Stock        *int64   `json:"stock,omitempty"`
		UnitPrice    *float64 `json:"unitPrice,omitempty"`
		PurchaseType string   `json:"purchaseType,omitempty"`
		MinOrderQty  int64    `json:"minOrderQty,omitempty"`
		PreorderKind string   `json:"preorderKind,omitempty"`
		purchaseText string   // 仅文本输出用
	}
	rows := make([]subRow, len(subs))
	for i, s := range subs {
		rows[i] = subRow{Substitute: s}
	}
	var origPrice float64
	if f.price {
		if op, err := resolveProduct(ctx, c, code); err == nil && op != nil {
			origPrice = priceAtQty(op.PriceList, 1)
		}
		fill := func(i int, code string) {
			p, err := resolveProduct(ctx, c, code)
			if err != nil || p == nil {
				return
			}
			st := p.TotalStock
			pr := priceAtQty(p.PriceList, 1)
			rows[i].Stock = &st
			rows[i].UnitPrice = &pr
			pi := purchaseInfo(*p, nil)
			if pi.Type == PurchasePreorder {
				if pc, err := c.PCPageInfo(ctx, p.ID); err == nil && pc != nil {
					pi = purchaseInfo(*p, pc)
				}
			}
			rows[i].PurchaseType = pi.Type
			rows[i].MinOrderQty = pi.MinOrderQty
			rows[i].PreorderKind = pi.PreorderKind
			rows[i].purchaseText = pi.Text()
		}
		parallelFor(len(subs), 5, func(i int) { fill(i, subs[i].ProductCode) })
	}

	if f.json {
		emitJSON(map[string]interface{}{"code": code, "originalPrice": origPrice, "substitutes": rows})
		return 0
	}
	tw := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
	if f.price {
		if origPrice > 0 {
			fmt.Printf("原型号 %s 起价 ¥%.4f（下方为替代料对比）\n", code, origPrice)
		}
		fmt.Fprintln(tw, "C编号\t型号\t品牌\t封装\t相似度\t库存\t起价\t购买\t标签")
		for _, r := range rows {
			stock, price, buy := "?", "?", "?"
			if r.Stock != nil {
				stock = itoa64(*r.Stock)
			}
			if r.UnitPrice != nil {
				price = fmt.Sprintf("%.4f", *r.UnitPrice)
			}
			if r.purchaseText != "" {
				buy = r.purchaseText
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%.0f\t%s\t%s\t%s\t%s\n",
				r.ProductCode, r.ProductModel, r.BrandName, r.EncapStandard, r.SimScore, stock, price, buy, joinLabels(r.SubLabel))
		}
	} else {
		fmt.Fprintln(tw, "C编号\t型号\t品牌\t封装\t相似度\t标签")
		for _, r := range rows {
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%.0f\t%s\n",
				r.ProductCode, r.ProductModel, r.BrandName, r.EncapStandard, r.SimScore, joinLabels(r.SubLabel))
		}
	}
	tw.Flush()
	return 0
}
