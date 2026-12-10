package main

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"
)

// bomLine 是从 BOM 输入解析出的一行有效需求。
type bomLine struct {
	Code string
	Qty  int
}

// parseBomReader 解析 BOM 文本。返回有效行与无法识别的行（含行号，供告警）。
// 首列必须是 C 编号；空行与 # 注释跳过。
func parseBomReader(sc *bufio.Scanner, qtyDefault int) (lines []bomLine, skipped []string) {
	re := regexp.MustCompile(`^([Cc][0-9]+)`)
	lineNo := 0
	for sc.Scan() {
		lineNo++
		s := strings.TrimSpace(sc.Text())
		if s == "" || strings.HasPrefix(s, "#") {
			continue
		}
		fields := strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == '\t' || r == ' ' || r == ';' })
		if len(fields) == 0 {
			continue
		}
		m := re.FindStringSubmatch(fields[0])
		if m == nil {
			skipped = append(skipped, fmt.Sprintf("第 %d 行: %s", lineNo, clipText(s, 60)))
			continue
		}
		q := qtyDefault
		if len(fields) > 1 {
			if v, err := strconv.Atoi(fields[1]); err == nil && v > 0 {
				q = v
			}
		}
		lines = append(lines, bomLine{Code: strings.ToUpper(m[1]), Qty: q})
	}
	return lines, skipped
}

// cmdBom 批量查询一份 BOM（C 编号列表），输出库存、单价与整单金额。
// 输入可来自文件或 stdin（每行 "C8734" 或 "C8734 100" / "C8734,100"）。
func cmdBom(ctx context.Context, c *Client, file string, qtyDefault int, jsonOut bool) int {
	var sc *bufio.Scanner
	if file == "" || file == "-" {
		sc = bufio.NewScanner(os.Stdin)
	} else {
		f, err := os.Open(file)
		if err != nil {
			return failErr(err)
		}
		defer f.Close()
		sc = bufio.NewScanner(f)
	}

	lines, skipped := parseBomReader(sc, qtyDefault)
	if len(lines) == 0 {
		fmt.Fprintln(os.Stderr, "未从输入解析到任何 C 编号")
		if len(skipped) > 0 {
			fmt.Fprintf(os.Stderr, "以下 %d 行无法识别（BOM 首列需为 C 编号，型号请先用 resolve 转 C 号）:\n", len(skipped))
			for _, s := range skipped {
				fmt.Fprintln(os.Stderr, "  "+s)
			}
		}
		return 1
	}
	if len(skipped) > 0 {
		fmt.Fprintf(os.Stderr, "⚠ 跳过 %d 行无法识别的输入（BOM 首列需为 C 编号，型号请先用 resolve 转 C 号）:\n", len(skipped))
		for _, s := range skipped {
			fmt.Fprintln(os.Stderr, "  "+s)
		}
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
		Shortage   bool         `json:"shortage,omitempty"`
		BelowMOQ   bool         `json:"belowMoq,omitempty"`
		Breaks     []PriceBreak `json:"priceBreaks,omitempty"`
	}
	rows := make([]row, len(lines))
	var total, orderTotal float64
	// 并发查询（最多 5 路），避免逐行串行耗时。
	parallelFor(len(lines), 5, func(i int) {
		ln := lines[i]
		r := row{Code: ln.Code, Qty: ln.Qty, OrderQty: ln.Qty}
		if p, err := resolveProduct(ctx, c, ln.Code); err == nil && p != nil {
			r.Model, r.Brand, r.Package = p.Model, p.BrandName, p.Standard
			r.Stock, r.Breaks, r.Split = p.TotalStock, p.PriceList, p.SplitRatio
			pi := purchaseInfo(*p, nil)
			if pi.Type == PurchasePreorder {
				if pc, err := c.PCPageInfo(ctx, p.ID); err == nil && pc != nil {
					pi = purchaseInfo(*p, pc)
				}
			}
			r.PurchaseInfo = pi
			r.MinBuy = pi.MinOrderQty
			// 实际下单量 = max(需求量, 起购量)；需求已超过起购量时按需求量下单。
			if r.MinBuy > 0 && int64(ln.Qty) < r.MinBuy {
				r.BelowMOQ = true
				r.OrderQty = int(r.MinBuy)
			}
			// 两个口径分开算：需求量单价 vs 实际下单量单价（阶梯价可能不同档）。
			r.UnitPrice = priceAtQty(p.PriceList, ln.Qty)
			r.OrderPrice = priceAtQty(p.PriceList, r.OrderQty)
			r.LineTotal = r.UnitPrice * float64(ln.Qty)
			r.OrderCost = r.OrderPrice * float64(r.OrderQty)
			r.OK = r.UnitPrice > 0
			r.Shortage = r.OK && r.Stock < int64(r.OrderQty)
		}
		rows[i] = r
	})
	for _, r := range rows {
		total += r.LineTotal
		orderTotal += r.OrderCost
	}

	var shortage, belowMOQ int
	for _, r := range rows {
		if r.Shortage {
			shortage++
		}
		if r.BelowMOQ {
			belowMOQ++
		}
	}
	if jsonOut {
		out := map[string]interface{}{"items": rows, "total": total, "orderTotal": orderTotal}
		if shortage > 0 {
			out["shortageCount"] = shortage
		}
		if belowMOQ > 0 {
			out["belowMoqCount"] = belowMOQ
		}
		emitJSON(out)
		return 0
	}
	tw := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "C编号\t型号\t品牌\t封装\t数量\t购买\t起购\t库存\t单价\t需求成本\t采购成本")
	for _, r := range rows {
		if !r.OK {
			fmt.Fprintf(tw, "%s\t-\t-\t-\t%d\t-\t-\t-\t缺货/未找到\t-\t-\n", r.Code, r.Qty)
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
	return 0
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
	// 按起始数量排序，找最后一个 start<=qty
	sorted := append([]PriceBreak{}, breaks...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].StartNumber < sorted[j].StartNumber })
	price := sorted[0].Price
	for _, b := range sorted {
		if int64(qty) >= b.StartNumber {
			price = b.Price
		}
	}
	return price
}
