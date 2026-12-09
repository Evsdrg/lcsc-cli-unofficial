package main

import (
	"context"
	"fmt"
	"os"
	"strings"
)

// cmdCatalogs 打印分类树。
func cmdCatalogs(ctx context.Context, c *Client, f flags) int {
	tree, err := c.Catalogs(ctx)
	if err != nil {
		return failErr(err)
	}
	if f.json {
		emitJSON(tree)
		return 0
	}
	var print func(nodes []CatalogNode, depth int)
	print = func(nodes []CatalogNode, depth int) {
		for _, n := range nodes {
			if f.match != "" && !strings.Contains(n.CatalogName, f.match) {
				print(n.SonList, depth) // 仍递归，子节点可能匹配
				continue
			}
			pad := strings.Repeat("  ", depth)
			fmt.Printf("%s%s (id=%d, %d)\n", pad, n.CatalogName, n.CatalogID, n.Count)
			print(n.SonList, depth+1)
		}
	}
	print(tree, 0)
	return 0
}

// cmdResolve 解析型号 → 全部候选 C 号（同型号不同品牌/封装/包装）。
func cmdResolve(ctx context.Context, c *Client, query string, f flags) int {
	if query == "" {
		fmt.Fprintln(os.Stderr, "用法: lcsc-cli resolve <型号|C编号> [--all] [--json]")
		return 1
	}
	// C 编号直接给结果
	if reCcode.MatchString(strings.TrimSpace(query)) {
		code := normalizeCode(query)
		items, err := c.Search(ctx, code, 1, 10, 0, false)
		if err != nil {
			return failErr(err)
		}
		if pickExact(items, code) == nil {
			return failEmpty()
		}
		return outputResolve(code, enrichSearch(ctx, c, code, items, f), f)
	}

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
		fmt.Fprintf(os.Stderr, "提示: 没有型号精确等于 %q 的料，显示模糊匹配结果（共 %d 条）\n", query, len(rows))
		matched = rows
	}
	sortByStockDesc(matched)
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
	printSearchRows(rows)
	return 0
}
