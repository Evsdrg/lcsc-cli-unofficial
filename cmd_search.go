package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"text/tabwriter"
)

// cmdSearch 关键词/C编号搜索，并补全库存与起价。
func cmdSearch(ctx context.Context, c *Client, query string, f flags) int {
	if query == "" {
		fmt.Fprintln(os.Stderr, "缺少查询词")
		return 1
	}
	items, err := c.Search(ctx, query, 1, f.limit, f.sort, f.stock)
	if err != nil {
		return failErr(err)
	}
	if len(items) == 0 {
		return failEmpty()
	}
	enriched := enrichSearch(ctx, c, query, items, f)
	if f.json {
		emitJSON(enriched)
		return 0
	}
	tw := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "C编号\t型号\t品牌\t封装\t库存\t起价")
	for _, r := range enriched {
		stock := "?"
		if r.HasPrice {
			stock = itoa64(r.Stock)
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n", r.Code, r.Model, r.Brand, r.Package, stock, r.PriceText)
	}
	tw.Flush()
	return 0
}

// searchRow 是 search 子命令对外的统一行（已合并价格库存）。
type searchRow struct {
	Code          string       `json:"code"`
	Model         string       `json:"model"`
	Brand         string       `json:"brand"`
	Package       string       `json:"package"`
	CatalogID     int64        `json:"catalogId"`
	Stock         int64        `json:"stock"`
	StockUnit     string       `json:"stockUnit,omitempty"`
	PackageUnit   string       `json:"packageUnit,omitempty"`
	PackageNumber int64        `json:"packageNumber,omitempty"`
	HasPrice      bool         `json:"hasPrice"`
	PriceBreaks   []PriceBreak `json:"priceBreaks,omitempty"`
	PriceText     string       `json:"-"`
}

// enrichSearch 对搜索结果按 catalog 回查 list 接口补全库存/价格。
func enrichSearch(ctx context.Context, c *Client, query string, items []SearchProduct, f flags) []searchRow {
	catalogs := map[int64]bool{}
	for _, it := range items {
		if it.CatalogID != 0 {
			catalogs[it.CatalogID] = true
		}
	}
	byCode := map[string]Product{}
	for cat := range catalogs {
		prods, _, err := c.List(ctx, ListQuery{Catalog: cat, Keyword: query, Page: 1, PageSize: f.limit, Sort: f.sort, InStock: f.stock,
			Brands: f.brands, Standards: f.packages, Arranges: f.arranges, PriceMin: f.minPrice, PriceMax: f.maxPrice})
		if err == nil {
			for _, p := range prods {
				byCode[strings.ToUpper(p.Code)] = p
			}
		}
	}
	rows := make([]searchRow, 0, len(items))
	for _, it := range items {
		r := searchRow{Code: it.Code, Model: it.Model, Brand: it.BrandName, Package: it.Standard, CatalogID: it.CatalogID, PriceText: "-"}
		if p, ok := byCode[strings.ToUpper(it.Code)]; ok {
			r.Stock, r.PriceBreaks, r.HasPrice, r.PriceText = p.TotalStock, p.PriceList, true, firstPrice(p.PriceList)
			r.StockUnit, r.PackageUnit, r.PackageNumber = p.StockUnit, p.PackageUnit, p.PackageNumber
		}
		rows = append(rows, r)
	}
	return rows
}

// cmdFilter 按分类 + 条件筛选。
func cmdFilter(ctx context.Context, c *Client, f flags) int {
	if f.catalog == 0 {
		fmt.Fprintln(os.Stderr, "filter 需要 --catalog <id>（用 lcsc-cli catalogs 查分类 id）")
		return 1
	}
	if f.limit > 30 {
		f.limit = 30
	}
	params, err := resolveParams(ctx, c, f.catalog, f.params)
	if err != nil {
		return failErr(err)
	}
	q := ListQuery{
		Catalog: f.catalog, Keyword: f.keyword, Page: f.page, PageSize: f.limit, Sort: f.sort, InStock: f.stock,
		Brands: f.brands, Standards: f.packages, Arranges: f.arranges, Params: params,
		PriceMin: f.minPrice, PriceMax: f.maxPrice,
	}
	prods, facets, err := c.List(ctx, q)
	if err != nil {
		return failErr(err)
	}
	if len(prods) == 0 {
		return failEmpty()
	}
	if f.json {
		out := map[string]interface{}{"total": facets.Total, "products": prods}
		if f.facets {
			out["facets"] = facets
		}
		emitJSON(out)
		return 0
	}
	fmt.Printf("共约 %d 条（本页 %d）\n", facets.Total, len(prods))
	printProductTable(prods, true)
	if f.facets {
		printFacets(facets)
	}
	return 0
}

// resolveParams 把 "名=值" 解析成 "值@编码"；"值@编码" 原样保留。
func resolveParams(ctx context.Context, c *Client, catalog int64, raw []string) ([]string, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	needFacets := false
	for _, p := range raw {
		if !strings.Contains(p, "@param_") && strings.Contains(p, "=") {
			needFacets = true
			break
		}
	}
	var params []ParamFacet
	if needFacets {
		_, facets, err := c.List(ctx, ListQuery{Catalog: catalog, Page: 1, PageSize: 1})
		if err != nil {
			return nil, err
		}
		params = facets.Params
	}
	out := make([]string, 0, len(raw))
	for _, p := range raw {
		if strings.Contains(p, "@param_") {
			out = append(out, p)
			continue
		}
		kv := strings.SplitN(p, "=", 2)
		if len(kv) != 2 {
			return nil, fmt.Errorf("参数格式错误: %q（应为 名=值 或 值@编码）", p)
		}
		name, val := strings.TrimSpace(kv[0]), strings.TrimSpace(kv[1])
		code := ""
		for _, pf := range params {
			if pf.ParameterName == name || strings.Contains(pf.ParameterName, name) {
				code = pf.ParameterCode
				break
			}
		}
		if code == "" {
			return nil, fmt.Errorf("找不到参数 %q 的编码（可用 lcsc-cli filter --catalog %d --facets 查看参数名）", name, catalog)
		}
		out = append(out, val+"@"+code)
	}
	return out, nil
}
