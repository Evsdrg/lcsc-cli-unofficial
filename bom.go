package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"text/tabwriter"
	"unicode"
)

// bomLine 是从 BOM 输入解析出的一行有效需求。
type bomLine struct {
	Code string
	Qty  int
}

// parseBomReader checks the complete C number and any explicit quantity.
func parseBomReader(r io.Reader, qtyDefault int) (lines []bomLine, skipped []string, err error) {
	sc := bufio.NewScanner(r)
	for lineNo := 1; sc.Scan(); lineNo++ {
		text, _, _ := strings.Cut(sc.Text(), "#")
		fields := strings.FieldsFunc(text, func(r rune) bool { return r == ',' || r == ';' || unicode.IsSpace(r) })
		if len(fields) == 0 {
			continue
		}
		line, issue := parseBomFields(fields, qtyDefault)
		if issue != "" {
			skipped = append(skipped, fmt.Sprintf("第 %d 行（%s）: %s", lineNo, issue, clipText(strings.TrimSpace(text), 60)))
			continue
		}
		lines = append(lines, line)
	}
	if err := sc.Err(); err != nil {
		return nil, nil, fmt.Errorf("读取 BOM: %w", err)
	}
	return lines, skipped, nil
}

func parseBomFields(fields []string, qtyDefault int) (bomLine, string) {
	if !reCcode.MatchString(fields[0]) {
		return bomLine{}, "首列需为完整 C 编号，型号可先用 resolve 转换"
	}
	if len(fields) > 2 {
		return bomLine{}, "只允许 C 编号与数量两列"
	}
	qty := qtyDefault
	if len(fields) == 2 {
		var err error
		qty, err = strconv.Atoi(fields[1])
		if err != nil || qty <= 0 {
			return bomLine{}, "数量须为正整数"
		}
	}
	return bomLine{Code: normalizeCode(fields[0]), Qty: qty}, ""
}

// cmdBom 批量查询一份 BOM（C 编号列表），输出库存、单价与整单金额。
func cmdBom(ctx context.Context, c *Client, file string, qtyDefault int, jsonOut bool) int {
	var reader io.Reader = os.Stdin
	if file != "" && file != "-" {
		f, err := os.Open(file)
		if err != nil {
			return failErr(err)
		}
		defer f.Close()
		reader = f
	}
	lines, skipped, err := parseBomReader(reader, qtyDefault)
	if err != nil {
		return failErr(err)
	}
	if len(skipped) > 0 {
		fmt.Fprintf(os.Stderr, "⚠ 跳过 %d 行无效 BOM 输入\n", len(skipped))
		for _, s := range skipped {
			fmt.Fprintln(os.Stderr, "  "+s)
		}
	}
	if len(lines) == 0 {
		return failUsage("BOM 无有效行")
	}

	type row struct {
		Code    string `json:"code"`
		Model   string `json:"model"`
		Brand   string `json:"brand"`
		Package string `json:"package"`
		Qty     int    `json:"qty"`
		Stock   int64  `json:"stock"`
		PurchaseInfo
		MinBuy     int64        `json:"minBuyNumber,omitempty"` // 真实起购量（现货=拆零倍数，预定=代采倍数）
		Split      int64        `json:"splitRatio,omitempty"`   // 拆零递增倍数（现货）
		OrderQty   int          `json:"orderQty"`               // 实际下单量 = max(需求量, 起订量)
		UnitPrice  float64      `json:"unitPrice"`              // 需求量对应的阶梯单价
		OrderPrice float64      `json:"orderUnitPrice"`         // 实际下单量对应的阶梯单价
		LineTotal  float64      `json:"lineTotal"`              // 按需求量的物料成本
		OrderCost  float64      `json:"orderCost"`              // 按实际下单量的采购成本
		OK         bool         `json:"ok"`
		Issue      string       `json:"issue,omitempty"`
		Shortage   bool         `json:"shortage,omitempty"`
		BelowMOQ   bool         `json:"belowMoq,omitempty"`
		Breaks     []PriceBreak `json:"priceBreaks,omitempty"`
	}
	rows := make([]row, len(lines))
	products := lookupBomProducts(ctx, c, lines)
	var total, orderTotal float64
	var shortage, belowMOQ, missing, noPrice, failed int
	for i, ln := range lines {
		r := row{Code: ln.Code, Qty: ln.Qty, OrderQty: ln.Qty}
		lookup := products[ln.Code]
		switch {
		case lookup.err != nil:
			r.Issue = "lookup_failed"
			failed++
		case lookup.product == nil:
			r.Issue = "not_found"
			missing++
		default:
			p := lookup.product
			r.Model, r.Brand, r.Package = p.Model, p.BrandName, p.Standard
			r.Stock, r.Breaks, r.Split = p.TotalStock, p.PriceList, p.SplitRatio
			r.PurchaseInfo = lookup.purchase
			r.MinBuy = lookup.purchase.MinOrderQty
			r.OrderQty, r.BelowMOQ = bomOrderQty(ln.Qty, r.MinBuy)
			r.UnitPrice = priceAtQty(p.PriceList, ln.Qty)
			r.OrderPrice = r.UnitPrice
			if r.BelowMOQ {
				r.OrderPrice = priceAtQty(p.PriceList, r.OrderQty)
			}
			r.LineTotal = r.UnitPrice * float64(ln.Qty)
			r.OrderCost = r.OrderPrice * float64(r.OrderQty)
			r.OK = r.UnitPrice > 0 && r.OrderPrice > 0
			if !r.OK {
				r.Issue = "no_price"
				noPrice++
			}
			r.Shortage = r.Stock < int64(r.OrderQty)
		}
		rows[i] = r
		total += r.LineTotal
		orderTotal += r.OrderCost
		if r.Shortage {
			shortage++
		}
		if r.BelowMOQ {
			belowMOQ++
		}
	}
	status := 0
	if failed > 0 {
		status = 3
	} else if missing+noPrice > 0 {
		status = 2
	}
	complete := status == 0 && len(skipped) == 0
	if !complete {
		fmt.Fprintf(os.Stderr, "BOM 合计不完整（未找到 %d 行、无报价 %d 行、查询失败 %d 行、跳过 %d 行）\n", missing, noPrice, failed, len(skipped))
	}
	if jsonOut {
		out := map[string]any{"items": rows, "total": total, "orderTotal": orderTotal, "complete": complete}
		if len(skipped) > 0 {
			out["skippedCount"] = len(skipped)
		}
		if shortage > 0 {
			out["shortageCount"] = shortage
		}
		if belowMOQ > 0 {
			out["belowMoqCount"] = belowMOQ
		}
		if code := emitJSON(out); code != 0 {
			return code
		}
		return status
	}
	tw := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "C编号\t型号\t品牌\t封装\t数量\t购买\t起购\t库存\t单价\t需求成本\t采购成本")
	for _, r := range rows {
		if !r.OK {
			labels := map[string]string{"not_found": "未找到", "no_price": "无报价", "lookup_failed": "查询失败"}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%d\t-\t-\t-\t%s\t-\t-\n", r.Code, r.Model, r.Brand, r.Package, r.Qty, labels[r.Issue])
			continue
		}
		var marks []string
		if r.BelowMOQ {
			marks = append(marks, fmt.Sprintf("⚠低于起订量(下%d)", r.OrderQty))
		}
		if r.Shortage {
			marks = append(marks, "⚠库存不足")
		}
		mark := ""
		if len(marks) > 0 {
			mark = "  " + strings.Join(marks, " ")
		}
		// 单价列展示「需求数量对应的阶梯价」；「采购成本」列已按实际下单量重算。
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%d\t%s\t%d\t%d\t¥%.4f\t¥%.2f\t¥%.2f%s\n",
			r.Code, r.Model, r.Brand, r.Package, r.Qty, r.PurchaseInfo.Short(), r.MinBuy, r.Stock, r.UnitPrice, r.LineTotal, r.OrderCost, mark)
	}
	tw.Flush()
	fmt.Printf("\n物料清单按需求量估算: ¥%.2f\n", total)
	if belowMOQ > 0 || orderTotal != total {
		fmt.Printf("实际采购金额（按起订量下单）: ¥%.2f\n", orderTotal)
	}
	if shortage > 0 {
		fmt.Printf("⚠ %d 行库存低于下单量（已按标价计算，实际可能无法全部采购）\n", shortage)
	}
	if belowMOQ > 0 {
		fmt.Printf("⚠ %d 行需求数量低于最小起订量（请按「采购成本」列备货/报价）\n", belowMOQ)
	}
	return status
}

type bomProduct struct {
	product  *Product
	purchase PurchaseInfo
	err      error
}

// lookupBomProducts 每个 C 编号只查一次，数量和报价仍由原始行各自计算。
func lookupBomProducts(ctx context.Context, c *Client, lines []bomLine) map[string]bomProduct {
	products := make(map[string]bomProduct)
	var codes []string
	for _, line := range lines {
		if _, exists := products[line.Code]; !exists {
			products[line.Code] = bomProduct{}
			codes = append(codes, line.Code)
		}
	}
	results := make([]bomProduct, len(codes))
	parallelFor(ctx, len(codes), batchConcurrency, func(i int) {
		p, err := resolveProduct(ctx, c, codes[i])
		results[i].err = err
		if err == nil && p != nil {
			results[i] = bomProduct{product: p, purchase: c.lookupPurchaseInfo(ctx, *p)}
		}
	})
	for i, code := range codes {
		if results[i].err != nil {
			fmt.Fprintf(os.Stderr, "查询 %s: %v\n", code, results[i].err)
		}
		products[code] = results[i]
	}
	return products
}

func bomOrderQty(qty int, minBuy int64) (int, bool) {
	if int64(qty) < minBuy {
		return int(minBuy), true
	}
	return qty, false
}

// resolveProduct 通过搜索+列表接口取到带价格库存的 Product（带缓存）。
func resolveProduct(ctx context.Context, c *Client, code string) (*Product, error) {
	list, err := c.Search(ctx, code, 1, 10, 0, false)
	if err != nil {
		return nil, err
	}
	hit := pickExact(list, code)
	if hit == nil {
		return nil, nil
	}
	prods, err := c.ListByCatalog(ctx, hit.CatalogID, code, 1, 10, 0, false)
	if err != nil {
		return nil, err
	}
	if p := pickExact(prods, code); p != nil {
		return p, nil
	}
	return nil, nil
}

// priceAtQty 按数量取阶梯价。
func priceAtQty(breaks []PriceBreak, qty int) float64 {
	if len(breaks) == 0 {
		return 0
	}
	best := breaks[0]
	for _, candidate := range breaks[1:] {
		// 低于所有起始数量时沿用最小数量档，否则取不超过需求量的最高数量档。
		switch {
		case best.StartNumber > int64(qty) && candidate.StartNumber < best.StartNumber:
			best = candidate
		case best.StartNumber <= candidate.StartNumber && candidate.StartNumber <= int64(qty):
			best = candidate
		}
	}
	return best.Price
}
