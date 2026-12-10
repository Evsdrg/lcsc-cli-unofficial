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
		query = f.keyword
	}
	if query == "" {
		fmt.Fprintln(os.Stderr, "缺少查询词")
		return 1
	}
	if f.limit > 30 {
		fmt.Fprintf(os.Stderr, "⚠ --limit 上限为 30（已按 30 处理；更多请用 filter 分页）\n")
		f.limit = 30
	}
	items, err := c.Search(ctx, query, f.page, f.limit, f.sort, f.stock)
	if err != nil {
		return failErr(err)
	}
	if len(items) == 0 {
		return failEmpty()
	}
	enriched, err := enrichSearch(ctx, c, query, items, f)
	if err != nil {
		return failUsage("%v", err)
	}
	if len(enriched) == 0 {
		return failEmpty()
	}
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
	CatalogName   string       `json:"catalogName,omitempty"`
	Stock         int64        `json:"stock"`
	StockUnit     string       `json:"stockUnit,omitempty"`
	StockJS       int64        `json:"stockJs,omitempty"`
	StockGD       int64        `json:"stockGd,omitempty"`
	PackageUnit   string       `json:"packageUnit,omitempty"`
	PackageNumber int64        `json:"packageNumber,omitempty"`
	MinBuyNumber  int64        `json:"minBuyNumber,omitempty"`
	Weight        float64      `json:"weight,omitempty"`
	ProductCycle  string       `json:"productCycle,omitempty"`
	Coupon        couponView   `json:"coupon"`
	HasPrice      bool         `json:"hasPrice"`
	PriceBreaks   []PriceBreak `json:"priceBreaks,omitempty"`
	PriceText     string       `json:"-"`
}

// productRow 是 filter 输出用的统一产品行，字段与 search/part/bom 对齐。
type productRow struct {
	Code          string       `json:"code"`
	Model         string       `json:"model"`
	Brand         string       `json:"brand"`
	Package       string       `json:"package"`
	CatalogID     int64        `json:"catalogId"`
	CatalogName   string       `json:"catalogName"`
	Stock         int64        `json:"stock"`
	StockUnit     string       `json:"stockUnit"`
	StockJS       int64        `json:"stockJs,omitempty"`
	StockGD       int64        `json:"stockGd,omitempty"`
	PackageUnit   string       `json:"packageUnit,omitempty"`
	PackageNumber int64        `json:"packageNumber,omitempty"`
	MinBuyNumber  int64        `json:"minBuyNumber,omitempty"`
	Weight        float64      `json:"weight,omitempty"`
	ProductCycle  string       `json:"productCycle,omitempty"`
	Coupon        couponView   `json:"coupon"`
	PriceBreaks   []PriceBreak `json:"priceBreaks"`
}

type couponView struct {
	Amount    float64 `json:"amount"`
	Threshold float64 `json:"threshold"`
}

func toProductRow(p Product) productRow {
	return productRow{
		Code: p.Code, Model: p.Model, Brand: p.BrandName, Package: p.Standard,
		CatalogID: p.CatalogID, CatalogName: p.CatalogName,
		Stock: p.TotalStock, StockUnit: p.StockUnit, StockJS: p.JsWarehouseStock, StockGD: p.GdWarehouseStock,
		PackageUnit: p.PackageUnit, PackageNumber: p.PackageNumber, MinBuyNumber: p.MinWholeNumber,
		Weight: p.ProductWeight, ProductCycle: p.ProductCycle,
		Coupon:      couponView{Amount: p.CouponAmount, Threshold: p.CouponThreshold},
		PriceBreaks: p.PriceList,
	}
}

// enrichSearch 对搜索结果按 catalog 回查 list 接口补全库存/价格；
// 若给了 --brand/--package/--param/--minprice/--maxprice 等过滤条件，
// 则在搜索结果集上真正按条件过滤（而不是只影响补全），过滤后为空即无结果。
func enrichSearch(ctx context.Context, c *Client, query string, items []SearchProduct, f flags) ([]searchRow, error) {
	hasFilter := len(f.brands) > 0 || len(f.packages) > 0 || len(f.arranges) > 0 ||
		len(f.params) > 0 || f.minPrice > 0 || f.maxPrice > 0
	catalogs := map[int64]bool{}
	for _, it := range items {
		if it.CatalogID != 0 {
			catalogs[it.CatalogID] = true
		}
	}
	byCode := map[string]Product{}
	for cat := range catalogs {
		var params []string
		brands := append([]string{}, f.brands...)
		stds := append([]string{}, f.packages...)
		if len(f.params) > 0 {
			_, ff, err := c.List(ctx, ListQuery{Catalog: cat, Page: 1, PageSize: 1})
			if err != nil {
				return nil, err
			}
			ps, pbs, pss, err := newParamResolver(ff).resolveParamExprs(f.params)
			if err != nil {
				return nil, err
			}
			params = ps
			brands = append(brands, pbs...)
			stds = append(stds, pss...)
		}
		// 列表接口按 keyword+过滤条件取结果（接口上限 30），用于过滤与补全。
		prods, _, err := c.List(ctx, ListQuery{Catalog: cat, Keyword: query, Page: 1, PageSize: 30,
			Sort: f.sort, InStock: f.stock, Brands: brands, Standards: stds, Arranges: f.arranges,
			Params: params, PriceMin: f.minPrice, PriceMax: f.maxPrice})
		if err == nil {
			for _, p := range prods {
				byCode[strings.ToUpper(p.Code)] = p
			}
		}
	}
	rows := make([]searchRow, 0, len(items))
	for _, it := range items {
		p, ok := byCode[strings.ToUpper(it.Code)]
		if hasFilter && !ok {
			continue // 不满足过滤条件的搜索结果直接剔除
		}
		r := searchRow{Code: it.Code, Model: it.Model, Brand: it.BrandName, Package: it.Standard,
			CatalogID: it.CatalogID, CatalogName: it.CatalogName, PriceText: "-"}
		if ok {
			r.Stock, r.PriceBreaks, r.HasPrice, r.PriceText = p.TotalStock, p.PriceList, true, firstPrice(p.PriceList)
			r.StockUnit, r.PackageUnit, r.PackageNumber = p.StockUnit, p.PackageUnit, p.PackageNumber
			r.StockJS, r.StockGD = p.JsWarehouseStock, p.GdWarehouseStock
			r.MinBuyNumber, r.Weight, r.ProductCycle = p.MinWholeNumber, p.ProductWeight, p.ProductCycle
			r.Coupon = couponView{Amount: p.CouponAmount, Threshold: p.CouponThreshold}
		}
		rows = append(rows, r)
	}
	return rows, nil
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

	// 解析 --param 表达式（名=值 / 名>=值 / 值@编码 / 品牌=名 / 封装=名），
	// 并做取值校验。需要该分类完整的筛选面（未过滤）来解析与校验。
	var params, pBrands, pStds []string
	if len(f.params) > 0 {
		_, ff, err := c.List(ctx, ListQuery{Catalog: f.catalog, Page: 1, PageSize: 1})
		if err != nil {
			return failErr(err)
		}
		params, pBrands, pStds, err = newParamResolver(ff).resolveParamExprs(f.params)
		if err != nil {
			return failUsage("%v", err)
		}
	}

	q := ListQuery{
		Catalog: f.catalog, Keyword: f.keyword, Page: f.page, PageSize: f.limit, Sort: f.sort, InStock: f.stock,
		Brands:    append(append([]string{}, f.brands...), pBrands...),
		Standards: append(append([]string{}, f.packages...), pStds...),
		Arranges:  f.arranges, Params: params,
		PriceMin: f.minPrice, PriceMax: f.maxPrice,
	}
	prods, facets, err := c.List(ctx, q)
	if err != nil {
		return failErr(err)
	}

	// total 语义：接口 total 封顶显示 500，分页约可取到 1500 条。
	total := facets.Total
	capped := total >= listTotalCap
	hasMore := len(prods) >= f.limit
	note := ""
	if capped {
		note = fmt.Sprintf("总数封顶显示 %d；分页约可取到 %d 条，更多的请用 --param/--brand/--minprice 等收窄", listTotalCap, listFetchLimit)
	}

	if len(prods) == 0 {
		return failEmpty()
	}

	if f.json {
		out := map[string]interface{}{"total": total, "capped": capped, "hasMore": hasMore}
		if f.raw {
			out["products"] = prods // 原始字段（兼容旧输出）
		} else {
			rows := make([]productRow, len(prods))
			for i, p := range prods {
				rows[i] = toProductRow(p)
			}
			out["products"] = rows
		}
		if note != "" {
			out["note"] = note
		}
		if f.facets {
			out["facets"] = facets
		}
		emitJSON(out)
		return 0
	}
	if capped {
		fmt.Printf("共约 %d+ 条（本页 %d）⚠ %s\n", total, len(prods), note)
	} else {
		fmt.Printf("共 %d 条（本页 %d）\n", total, len(prods))
	}
	printProductTable(prods, true)
	if f.facets {
		printFacets(facets)
	}
	return 0
}
