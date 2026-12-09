package main

import (
	"context"
	"fmt"
	"os"
	"sort"
	"strings"
	"text/tabwriter"
)

// cmdResolve 解析型号 → 全部候选 C 号（同型号不同品牌/封装/包装），带库存价格对比。
func cmdResolve(ctx context.Context, c *Client, query string, f flags) int {
	if query == "" {
		fmt.Fprintln(os.Stderr, "用法: lcsc-cli resolve <型号|C编号> [--all] [--json]")
		return 1
	}
	// C 编号直接给结果
	if reCcode.MatchString(strings.TrimSpace(query)) {
		code := strings.ToUpper(strings.TrimSpace(query))
		items, err := c.Search(ctx, code, 1, 10, 0, false)
		if err != nil {
			return failErr(err)
		}
		if pickExact(items, code) == nil {
			return failEmpty()
		}
		rows := enrichSearch(ctx, c, code, items, f)
		return outputResolve(code, rows, f)
	}

	// 型号搜索
	items, err := c.Search(ctx, query, 1, f.limit, f.sort, f.stock)
	if err != nil {
		return failErr(err)
	}
	if len(items) == 0 {
		return failEmpty()
	}
	rows := enrichSearch(ctx, c, query, items, f)

	// 默认只保留与查询型号完全一致的（消歧）；--all 保留全部模糊匹配
	var matched []searchRow
	for _, r := range rows {
		if f.all || strings.EqualFold(strings.TrimSpace(r.Model), strings.TrimSpace(query)) {
			matched = append(matched, r)
		}
	}
	if len(matched) == 0 {
		// 没有精确匹配型号，退回全部并提示
		fmt.Fprintf(os.Stderr, "提示: 没有型号精确等于 %q 的料，显示模糊匹配结果（共 %d 条）\n", query, len(rows))
		matched = rows
	}
	// 按库存降序，便于挑常用料
	sort.SliceStable(matched, func(i, j int) bool { return matched[i].Stock > matched[j].Stock })
	return outputResolve(query, matched, f)
}

func outputResolve(query string, rows []searchRow, f flags) int {
	if len(rows) == 0 {
		return failEmpty()
	}
	if f.json {
		emitJSON(map[string]interface{}{"query": query, "count": len(rows), "candidates": rows})
		return 0
	}
	fmt.Printf("%s：%d 个候选 C 号\n", query, len(rows))
	tw := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "C编号\t型号\t品牌\t封装\t包装\t库存\t起价")
	for _, r := range rows {
		pack := ""
		if r.PackageUnit != "" || r.PackageNumber > 0 {
			pack = fmt.Sprintf("%d%s", r.PackageNumber, r.PackageUnit)
		}
		stock := "?"
		if r.HasPrice {
			stock = itoa64(r.Stock)
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
			r.Code, r.Model, r.Brand, r.Package, pack, stock, r.PriceText)
	}
	tw.Flush()
	return 0
}
