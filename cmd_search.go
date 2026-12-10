package main

import (
	"context"
	"fmt"
	"os"
	"text/tabwriter"
)

func limitListPage(f flags) flags {
	if f.limit > listPageSize {
		fmt.Fprintf(os.Stderr, "⚠ --limit 上限为 %d（可用 --page 翻页）\n", listPageSize)
		f.limit = listPageSize
	}
	return f
}

func cmdSearch(ctx context.Context, c *Client, query string, f flags) int {
	if query == "" {
		query = f.keyword
	}
	if query == "" {
		return failUsage("缺少查询词")
	}
	f = limitListPage(f)
	hasFilter := len(f.brands) > 0 || len(f.packages) > 0 || len(f.arranges) > 0 ||
		len(f.params) > 0 || f.minPrice > 0 || f.maxPrice > 0
	var rows []searchRow
	var err error
	if hasFilter {
		rows, err = searchWithFilter(ctx, c, query, f)
	} else {
		var items []SearchProduct
		items, err = c.Search(ctx, query, f.page, f.limit, f.sort, !f.preorder)
		if err == nil {
			rows = enrichSearch(ctx, c, query, items, f)
		}
		if err == nil && len(rows) == 0 && !f.preorder && f.page == 1 {
			promptPreorder(ctx, c, query, f)
		}
	}
	if err != nil {
		return filterExit(err)
	}
	if len(rows) == 0 {
		return failEmpty()
	}
	if f.json {
		emitJSON(rows)
		return 0
	}
	tw := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "C编号\t型号\t品牌\t封装\t库存\t购买\t起价")
	for _, r := range rows {
		stock := "?"
		if r.HasPrice {
			stock = itoa64(r.Stock)
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n", r.Code, r.Model, r.Brand, r.Package, stock, r.PurchaseInfo.Text(), r.PriceText)
	}
	tw.Flush()
	return 0
}

const preorderHintLimit = 5

func promptPreorder(ctx context.Context, c *Client, query string, f flags) {
	f.preorder = true
	items, err := c.Search(ctx, query, 1, listPageSize, f.sort, false)
	if err != nil || len(items) == 0 {
		return
	}
	var candidates []SearchProduct
	for _, item := range items {
		if item.StockStatus == "no" {
			candidates = append(candidates, item)
		}
		if len(candidates) == preorderHintLimit {
			break
		}
	}
	rows := enrichSearch(ctx, c, query, candidates, f)
	var hints []searchRow
	for _, r := range rows {
		if r.Type == PurchasePreorder {
			hints = append(hints, r)
		}
	}
	printPreorderHints(hints)
}

func printPreorderHints(rows []searchRow) {
	if len(rows) == 0 {
		return
	}
	fmt.Fprintln(os.Stderr, "提示: 没有现货料，但有以下需预定的候选：")
	for _, r := range rows {
		price := r.PriceText
		if price == "-" {
			price = "?"
		}
		fmt.Fprintf(os.Stderr, "  %s %s %s 起价¥%s\n", r.Code, r.Model, r.PurchaseInfo.Text(), price)
	}
	fmt.Fprintln(os.Stderr, "用 --preorder 查看含预定料的结果，预定料交期与最终价格需向立创询价。")
}

func searchCatalogs(items []SearchProduct) []int64 {
	seen := make(map[int64]bool)
	var catalogs []int64
	for _, item := range items {
		if item.CatalogID != 0 && !seen[item.CatalogID] {
			seen[item.CatalogID] = true
			catalogs = append(catalogs, item.CatalogID)
		}
	}
	return catalogs
}

// enrichSearch 按分类批量回查价格库存，保留搜索接口的候选顺序。
func enrichSearch(ctx context.Context, c *Client, query string, items []SearchProduct, f flags) []searchRow {
	byCode := make(map[string]Product)
	for _, catalog := range searchCatalogs(items) {
		products, _, err := c.List(ctx, ListQuery{Catalog: catalog, Keyword: query, Page: 1, PageSize: listPageSize,
			Sort: f.sort, InStock: !f.preorder})
		if err == nil {
			for _, p := range products {
				byCode[normalizeCode(p.Code)] = p
			}
		}
	}
	rows := make([]searchRow, 0, len(items))
	for _, it := range items {
		r := searchRow{PriceText: "-"}
		if p, ok := byCode[normalizeCode(it.Code)]; ok {
			r = toSearchRow(p)
		}
		r.Code, r.Model, r.Brand, r.Package = it.Code, it.Model, it.BrandName, it.Standard
		r.CatalogID, r.CatalogName = it.CatalogID, it.CatalogName
		rows = append(rows, r)
	}
	fillSearchPreorder(ctx, c, rows, byCode)
	return rows
}

// searchWithFilter 固定从搜索首页发现分类，实际筛选和分页由列表接口执行。
func searchWithFilter(ctx context.Context, c *Client, keyword string, f flags) ([]searchRow, error) {
	items, err := c.Search(ctx, keyword, 1, listPageSize, f.sort, false)
	if err != nil {
		return nil, err
	}
	var queries []ListQuery
	for _, catalog := range searchCatalogs(items) {
		planned, err := prepareListQueries(ctx, c, catalog, keyword, f)
		if err != nil {
			return nil, err
		}
		queries = append(queries, planned...)
	}
	page, err := queryListPage(ctx, c, queries, f.page, f.limit)
	if err != nil {
		return nil, err
	}
	if len(page.products) == 0 && !f.preorder && f.page == 1 {
		promptListPreorder(ctx, c, queries)
	}
	return searchProductRows(ctx, c, page.products), nil
}

func searchProductRows(ctx context.Context, c *Client, products []Product) []searchRow {
	rows := make([]searchRow, 0, len(products))
	byCode := make(map[string]Product, len(products))
	for _, p := range products {
		byCode[normalizeCode(p.Code)] = p
		rows = append(rows, toSearchRow(p))
	}
	fillSearchPreorder(ctx, c, rows, byCode)
	return rows
}
