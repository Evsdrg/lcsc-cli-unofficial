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

	type line struct {
		Code string
		Qty  int
	}
	var lines []line
	re := regexp.MustCompile(`^([Cc][0-9]+)`)
	for sc.Scan() {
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
			continue
		}
		q := qtyDefault
		if len(fields) > 1 {
			if v, err := strconv.Atoi(fields[1]); err == nil && v > 0 {
				q = v
			}
		}
		lines = append(lines, line{Code: strings.ToUpper(m[1]), Qty: q})
	}
	if len(lines) == 0 {
		fmt.Fprintln(os.Stderr, "未从输入解析到任何 C 编号")
		return 1
	}

	type row struct {
		Code      string       `json:"code"`
		Model     string       `json:"model"`
		Brand     string       `json:"brand"`
		Package   string       `json:"package"`
		Qty       int          `json:"qty"`
		Stock     int64        `json:"stock"`
		UnitPrice float64      `json:"unitPrice"`
		LineTotal float64      `json:"lineTotal"`
		OK        bool         `json:"ok"`
		Shortage  bool         `json:"shortage,omitempty"`
		Breaks    []PriceBreak `json:"priceBreaks,omitempty"`
	}
	rows := make([]row, len(lines))
	var total float64
	// 并发查询（最多 5 路），避免逐行串行耗时。
	parallelFor(len(lines), 5, func(i int) {
		ln := lines[i]
		r := row{Code: ln.Code, Qty: ln.Qty}
		if p, err := resolveProduct(ctx, c, ln.Code); err == nil && p != nil {
			r.Model, r.Brand, r.Package = p.Model, p.BrandName, p.Standard
			r.Stock, r.Breaks = p.TotalStock, p.PriceList
			r.UnitPrice = priceAtQty(p.PriceList, ln.Qty)
			r.LineTotal = r.UnitPrice * float64(ln.Qty)
			r.OK = r.UnitPrice > 0
			r.Shortage = r.OK && r.Stock < int64(ln.Qty)
		}
		rows[i] = r
	})
	for _, r := range rows {
		total += r.LineTotal
	}

	var shortage int
	for _, r := range rows {
		if r.Shortage {
			shortage++
		}
	}
	if jsonOut {
		out := map[string]interface{}{"items": rows, "total": total}
		if shortage > 0 {
			out["shortageCount"] = shortage
		}
		emitJSON(out)
		return 0
	}
	tw := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "C编号\t型号\t品牌\t封装\t数量\t库存\t单价\t小计")
	for _, r := range rows {
		if !r.OK {
			fmt.Fprintf(tw, "%s\t-\t-\t-\t%d\t-\t缺货/未找到\t-\n", r.Code, r.Qty)
			continue
		}
		mark := ""
		if r.Shortage {
			mark = "  ⚠库存不足"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%d\t%d\t¥%.4f\t¥%.2f%s\n",
			r.Code, r.Model, r.Brand, r.Package, r.Qty, r.Stock, r.UnitPrice, r.LineTotal, mark)
	}
	tw.Flush()
	fmt.Printf("\n整单合计: ¥%.2f\n", total)
	if shortage > 0 {
		fmt.Printf("⚠ %d 行库存不足（已按标价计算，实际可能无法全部采购）\n", shortage)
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
