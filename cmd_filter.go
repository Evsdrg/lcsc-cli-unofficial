package main

import (
	"context"
	"fmt"
)

func cmdFilter(ctx context.Context, c *Client, f flags) int {
	if f.catalog == 0 {
		return failUsage("filter 需要 --catalog <id>（用 lcsc-cli catalogs 查分类 id）")
	}
	f = limitListPage(f)
	queries, err := prepareListQueries(ctx, c, f.catalog, f.keyword, f)
	if err != nil {
		return filterExit(err)
	}
	page, err := queryListPage(ctx, c, queries, f.page, f.limit)
	if err != nil {
		return filterExit(err)
	}
	if len(page.products) == 0 {
		if !f.preorder && f.page == 1 {
			promptListPreorder(ctx, c, queries)
		}
		return failEmpty()
	}

	total := page.facets.Total
	capped := total >= listTotalCap
	var note string
	if len(queries) > 1 {
		note = fmt.Sprintf("筛选分 %d 个请求合并，total 和 facets 来自首个分片，排序及分页仅基于已读取候选", len(queries))
	} else if capped {
		note = fmt.Sprintf("总数封顶显示 %d，约可翻页取到 %d 条", listTotalCap, listFetchLimit)
	}
	if f.json {
		out := map[string]any{"total": total, "capped": capped, "hasMore": page.hasMore}
		if f.raw {
			out["products"] = page.products
		} else {
			out["products"] = filterProductRows(ctx, c, page.products)
		}
		if note != "" {
			out["note"] = note
		}
		if f.facets {
			out["facets"] = page.facets
		}
		return emitJSON(out)
	}
	switch {
	case len(queries) > 1:
		fmt.Printf("本页 %d 条 ⚠ %s\n", len(page.products), note)
	case capped:
		fmt.Printf("共约 %d+ 条（本页 %d）⚠ %s\n", total, len(page.products), note)
	default:
		fmt.Printf("共 %d 条（本页 %d）\n", total, len(page.products))
	}
	printProductTable(filterProductRows(ctx, c, page.products))
	if f.facets {
		printFacets(page.facets)
	}
	return 0
}

// promptListPreorder 用原筛选条件检查每个分片的第一页，收集少量已明确无现货的候选。
func promptListPreorder(ctx context.Context, c *Client, queries []ListQuery) {
	var candidates []Product
	seen := make(map[string]bool)
	for _, q := range queries {
		q.InStock, q.Page, q.PageSize = false, 1, listPageSize
		q.WantFacets = false
		products, _, err := c.List(ctx, q)
		if err != nil {
			continue
		}
		for _, p := range products {
			key := normalizeCode(p.Code)
			if p.ProductStockStatus == "no" && key != "" && !seen[key] {
				seen[key] = true
				candidates = append(candidates, p)
			}
			if len(candidates) == preorderHintLimit {
				break
			}
		}
		if len(candidates) == preorderHintLimit {
			break
		}
	}
	printPreorderHints(searchProductRows(ctx, c, candidates))
}

func filterProductRows(ctx context.Context, c *Client, products []Product) []productRow {
	rows := make([]productRow, 0, len(products))
	byCode := make(map[string]Product, len(products))
	for _, p := range products {
		byCode[normalizeCode(p.Code)] = p
		rows = append(rows, toProductRow(p))
	}
	fillProductPreorder(ctx, c, rows, byCode)
	return rows
}
