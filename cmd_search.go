package main

import (
	"context"
	"fmt"
	"os"

	"text/tabwriter"
)

// cmdSearch 关键词/C编号搜索，并补全库存与起价。
// 默认只返回现货可购的料（立创自备库存）；--preorder 才包含需预定的料。
// 若默认搜索为空但有符合条件的预定料，会在 stderr 提示并给出候选。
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
	rows, code := searchRows(ctx, c, query, f)
	if code != 0 {
		return code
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

// searchRows 执行搜索；默认只查现货，空结果时回退查预定并在 stderr 提示。
func searchRows(ctx context.Context, c *Client, query string, f flags) ([]searchRow, int) {
	items, err := c.Search(ctx, query, f.page, f.limit, f.sort, !f.preorder)
	if err != nil {
		return nil, failErr(err)
	}
	if len(items) == 0 {
		if !f.preorder {
			promptPreorder(ctx, c, query, f)
		}
		return nil, failEmpty()
	}
	enriched, err := enrichSearch(ctx, c, query, items, f)
	if err != nil {
		return nil, failUsage("%v", err)
	}
	if len(enriched) == 0 {
		if !f.preorder {
			promptPreorder(ctx, c, query, f)
		}
		return nil, failEmpty()
	}
	return enriched, 0
}

// promptPreorder 在默认（仅现货）搜索无结果时，回退查一次含预定的结果并提示。
func promptPreorder(ctx context.Context, c *Client, query string, f flags) {
	pf := f
	pf.preorder = true
	pf.limit = 5
	items, err := c.Search(ctx, query, 1, pf.limit, pf.sort, false)
	if err != nil || len(items) == 0 {
		return
	}
	rows, err := enrichSearch(ctx, c, query, items, pf)
	if err != nil {
		return
	}
	// c.Search(InStock=false) 是「不过滤」而非「仅预定」，必须本地筛掉现货行。
	var pre []searchRow
	for _, r := range rows {
		if r.Type == PurchasePreorder {
			pre = append(pre, r)
		}
	}
	rows = pre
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
	fmt.Fprintln(os.Stderr, "用 --preorder 查看完整结果；预定料交期与最终价格需向立创询价。")
}

// searchRow 是 search 子命令对外的统一行（已合并价格库存与购买方式）。
type searchRow struct {
	Code          string `json:"code"`
	Model         string `json:"model"`
	Brand         string `json:"brand"`
	Package       string `json:"package"`
	CatalogID     int64  `json:"catalogId"`
	CatalogName   string `json:"catalogName,omitempty"`
	Stock         int64  `json:"stock"`
	StockUnit     string `json:"stockUnit,omitempty"`
	StockJS       int64  `json:"stockJs,omitempty"`
	StockGD       int64  `json:"stockGd,omitempty"`
	PackageUnit   string `json:"packageUnit,omitempty"`
	PackageNumber int64  `json:"packageNumber,omitempty"`
	PurchaseInfo
	Weight       float64      `json:"weight,omitempty"`
	ProductCycle string       `json:"productCycle,omitempty"`
	Coupon       couponView   `json:"coupon"`
	HasPrice     bool         `json:"hasPrice"`
	PriceBreaks  []PriceBreak `json:"priceBreaks,omitempty"`
	PriceText    string       `json:"-"`
}

// productRow 是 filter 输出用的统一产品行，字段与 search/part/bom 对齐。
type productRow struct {
	Code          string `json:"code"`
	Model         string `json:"model"`
	Brand         string `json:"brand"`
	Package       string `json:"package"`
	CatalogID     int64  `json:"catalogId"`
	CatalogName   string `json:"catalogName"`
	Stock         int64  `json:"stock"`
	StockUnit     string `json:"stockUnit"`
	StockJS       int64  `json:"stockJs,omitempty"`
	StockGD       int64  `json:"stockGd,omitempty"`
	PackageUnit   string `json:"packageUnit,omitempty"`
	PackageNumber int64  `json:"packageNumber,omitempty"`
	PurchaseInfo
	Weight       float64      `json:"weight,omitempty"`
	ProductCycle string       `json:"productCycle,omitempty"`
	Coupon       couponView   `json:"coupon"`
	PriceBreaks  []PriceBreak `json:"priceBreaks"`
}

type couponView struct {
	Amount    float64 `json:"amount"`
	Threshold float64 `json:"threshold"`
}

// toProductRow 把 list 接口的 Product 转成统一行；购买方式先按 list 字段算，
// 无现货需预定的起购量由调用方补全（PC 页 convesionRatio）。
func toProductRow(p Product) productRow {
	return productRow{
		Code: p.Code, Model: p.Model, Brand: p.BrandName, Package: p.Standard,
		CatalogID: p.CatalogID, CatalogName: p.CatalogName,
		Stock: p.TotalStock, StockUnit: p.StockUnit, StockJS: p.JsWarehouseStock, StockGD: p.GdWarehouseStock,
		PackageUnit: p.PackageUnit, PackageNumber: p.PackageNumber,
		PurchaseInfo: purchaseInfo(p, nil),
		Weight:       p.ProductWeight, ProductCycle: p.ProductCycle,
		Coupon:      couponView{Amount: p.CouponAmount, Threshold: p.CouponThreshold},
		PriceBreaks: p.PriceList,
	}
}

// enrichSearch 对搜索结果按 catalog 回查 list 接口补全库存/价格。
// 无过滤条件时：对 Search 返回的每条结果在 list 接口按 code 补全。
// 有过滤条件时：Search 接口本身不支持服务端过滤（实测传 brand/param 无效），
// 因此改用 list 接口（支持 keyword + 全部过滤条件）做服务端过滤，返回真实命中集。
func enrichSearch(ctx context.Context, c *Client, query string, items []SearchProduct, f flags) ([]searchRow, error) {
	hasFilter := len(f.brands) > 0 || len(f.packages) > 0 || len(f.arranges) > 0 ||
		len(f.params) > 0 || f.minPrice > 0 || f.maxPrice > 0
	catalogs := map[int64]bool{}
	for _, it := range items {
		if it.CatalogID != 0 {
			catalogs[it.CatalogID] = true
		}
	}

	if hasFilter {
		return searchWithFilter(ctx, c, query, catalogs, f)
	}

	byCode := map[string]Product{}
	for cat := range catalogs {
		prods, _, err := c.List(ctx, ListQuery{Catalog: cat, Keyword: query, Page: 1, PageSize: 30,
			Sort: f.sort, InStock: !f.preorder})
		if err == nil {
			for _, p := range prods {
				byCode[normalizeCode(p.Code)] = p
			}
		}
	}
	rows := make([]searchRow, 0, len(items))
	for _, it := range items {
		p, ok := byCode[normalizeCode(it.Code)]
		r := searchRow{Code: it.Code, Model: it.Model, Brand: it.BrandName, Package: it.Standard,
			CatalogID: it.CatalogID, CatalogName: it.CatalogName, PriceText: "-"}
		if ok {
			r.Stock, r.PriceBreaks, r.HasPrice, r.PriceText = p.TotalStock, p.PriceList, true, firstPrice(p.PriceList)
			r.StockUnit, r.PackageUnit, r.PackageNumber = p.StockUnit, p.PackageUnit, p.PackageNumber
			r.StockJS, r.StockGD = p.JsWarehouseStock, p.GdWarehouseStock
			r.PurchaseInfo = purchaseInfo(p, nil)
			r.Weight, r.ProductCycle = p.ProductWeight, p.ProductCycle
			r.Coupon = couponView{Amount: p.CouponAmount, Threshold: p.CouponThreshold}
		}
		rows = append(rows, r)
	}
	fillSearchPreorder(ctx, c, rows, byCode)
	return rows, nil
}

// searchWithFilter 在 list 接口上做服务端过滤（search 接口不支持参数过滤）。
// catalog 集合由 Search 结果推导；每个 catalog 按「该分类自己的参数编码」+ keyword+条件查询后合并去重。
func searchWithFilter(ctx context.Context, c *Client, query string, catalogs map[int64]bool, f flags) ([]searchRow, error) {
	if len(catalogs) == 0 {
		return nil, nil
	}
	seen := map[string]bool{}
	rows := make([]searchRow, 0, f.limit)
	byCode := map[string]Product{}
	for cat := range catalogs {
		// 参数编码按分类不同，必须逐个分类解析，不能跨分类合并。
		var params []ParamGroup
		var pBrands, pStds []string
		if len(f.params) > 0 {
			_, ff, err := c.List(ctx, ListQuery{Catalog: cat, Page: 1, PageSize: 1})
			if err != nil {
				return nil, err
			}
			params, pBrands, pStds, err = newParamResolver(ff).resolveParamExprs(f.params)
			if err != nil {
				return nil, err
			}
		}
		brands := append(append([]string{}, f.brands...), pBrands...)
		stds := append(append([]string{}, f.packages...), pStds...)
		for _, chunk := range chunkParams(params, maxRangeExpand) {
			prods, _, err := c.List(ctx, ListQuery{Catalog: cat, Keyword: query, Page: f.page, PageSize: f.limit,
				Sort: f.sort, InStock: !f.preorder, Brands: brands, Standards: stds, Arranges: f.arranges,
				Params: chunk, PriceMin: f.minPrice, PriceMax: f.maxPrice})
			if err != nil {
				return nil, err
			}
			for _, p := range prods {
				key := normalizeCode(p.Code)
				if seen[key] {
					continue
				}
				seen[key] = true
				byCode[key] = p
				rows = append(rows, toSearchRow(p))
			}
		}
	}
	if len(rows) > f.limit {
		rows = rows[:f.limit]
	}
	fillSearchPreorder(ctx, c, rows, byCode)
	return rows, nil
}

// toSearchRow 把 list 接口的 Product 转成 search 行。
func toSearchRow(p Product) searchRow {
	return searchRow{
		Code: p.Code, Model: p.Model, Brand: p.BrandName, Package: p.Standard,
		CatalogID: p.CatalogID, CatalogName: p.CatalogName,
		Stock: p.TotalStock, StockUnit: p.StockUnit, StockJS: p.JsWarehouseStock, StockGD: p.GdWarehouseStock,
		PackageUnit: p.PackageUnit, PackageNumber: p.PackageNumber,
		PurchaseInfo: purchaseInfo(p, nil),
		Weight:       p.ProductWeight, ProductCycle: p.ProductCycle,
		Coupon:   couponView{Amount: p.CouponAmount, Threshold: p.CouponThreshold},
		HasPrice: true, PriceBreaks: p.PriceList, PriceText: firstPrice(p.PriceList),
	}
}

// cmdFilter 按分类 + 条件筛选。
func cmdFilter(ctx context.Context, c *Client, f flags) int {
	if f.catalog == 0 {
		fmt.Fprintln(os.Stderr, "filter 需要 --catalog <id>（用 lcsc-cli catalogs 查分类 id）")
		return 1
	}
	if f.limit > 30 {
		fmt.Fprintf(os.Stderr, "⚠ --limit 上限为 30（已按 30 处理；更多请用 --page 翻页）\n")
		f.limit = 30
	}

	// 解析 --param 表达式（名=值 / 名>=值 / 值@编码 / 品牌=名 / 封装=名），
	// 并做取值校验。需要该分类完整的筛选面（未过滤）来解析与校验。
	var params []ParamGroup
	var pBrands, pStds []string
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
		Catalog: f.catalog, Keyword: f.keyword, Page: f.page, PageSize: f.limit, Sort: f.sort, InStock: !f.preorder,
		Brands:    append(append([]string{}, f.brands...), pBrands...),
		Standards: append(append([]string{}, f.packages...), pStds...),
		Arranges:  f.arranges, Params: nil,
		PriceMin: f.minPrice, PriceMax: f.maxPrice,
	}
	// 范围展开超过单次请求上限时按片查询并合并（同参数多值是 OR）。
	chunks := chunkParams(params, maxRangeExpand)
	var prods []Product
	var facets *Facets
	seenProds := map[string]bool{}
	need := f.page * f.limit // 分片模式：全局第 1..need 名必须从各片取够才能正确排序
	if len(chunks) > 1 {
		// 分片模式：要拿到「全局第 offset+1 .. offset+limit 名」，每片必须先取足前 offset+limit 名，
		// 合并排序后再切。否则每片只取 30 条会漏掉本该进入全局前 N 的候选。
		// 接口 pageSize 上限 30，所以每片翻 ceil(need/30) 页。
		pagesPerChunk := (need + 29) / 30
		for _, chunk := range chunks {
			for pg := 1; pg <= pagesPerChunk; pg++ {
				q.Params = chunk
				q.Page = pg
				q.PageSize = 30
				pp, ff, err := c.List(ctx, q)
				if err != nil {
					return failErr(err)
				}
				if facets == nil {
					facets = ff
				}
				if len(pp) == 0 {
					break
				}
				for _, p := range pp {
					key := normalizeCode(p.Code)
					if seenProds[key] {
						continue
					}
					seenProds[key] = true
					prods = append(prods, p)
				}
				if len(pp) < 30 {
					break
				}
			}
		}
		if len(prods) > 1 {
			sortProducts(prods, f.sort)
		}
		offset := (f.page - 1) * f.limit
		if offset >= len(prods) {
			prods = nil
		} else {
			prods = prods[offset:]
			if len(prods) > f.limit {
				prods = prods[:f.limit]
			}
		}
	} else {
		q.Params = firstChunk(params)
		pp, ff, err := c.List(ctx, q)
		if err != nil {
			return failErr(err)
		}
		facets = ff
		prods = pp
	}
	if facets == nil {
		facets = &Facets{}
	}

	// total 语义：接口 total 封顶显示 500，分页约可取到 1500 条。
	total := facets.Total
	capped := total >= listTotalCap
	hasMore := len(prods) >= f.limit
	note := ""
	if capped {
		note = fmt.Sprintf("总数封顶显示 %d；分页约可取到 %d 条，更多的请用 --param/--brand/--minprice 等收窄", listTotalCap, listFetchLimit)
	}
	// 范围展开分片时：每片只取接口上限 30 条，合并后 total 只是单片显示值，
	// 且候选集合是「每片前 30 条」的并集，不等于全量命中集。
	if len(chunks) > 1 {
		msg := fmt.Sprintf("范围参数已分 %d 片查询（单片 %d 档以内）", len(chunks), maxRangeExpand)
		msg += "；total 仅为单片显示值"
		msg += fmt.Sprintf("；每片已取前 %d 名合并排序", need)
		if note != "" {
			note += "；" + msg
		} else {
			note = msg
		}
	}

	if len(prods) == 0 {
		if !f.preorder {
			promptFilterPreorder(ctx, c, f, params, pBrands, pStds)
		}
		return failEmpty()
	}

	rows := make([]productRow, len(prods))
	byCode := map[string]Product{}
	for i, p := range prods {
		rows[i] = toProductRow(p)
		byCode[normalizeCode(p.Code)] = p
	}
	fillProductPreorder(ctx, c, rows, byCode)

	if f.json {
		out := map[string]interface{}{"total": total, "capped": capped, "hasMore": hasMore}
		if f.raw {
			out["products"] = prods // 原始字段（兼容旧输出）
		} else {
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
	printProductTable(rows)
	if f.facets {
		printFacets(facets)
	}
	return 0
}

// promptFilterPreorder 在默认（仅现货）筛选为空时，回退查一次含预定的结果并提示。
// 必须带上与主查询相同的参数条件（params/brands/standards），否则提示的候选与筛选条件无关。
func promptFilterPreorder(ctx context.Context, c *Client, f flags, params []ParamGroup, extraBrands, extraStds []string) {
	pf := f
	pf.preorder = true
	pf.limit = 5
	prods, _, err := c.List(ctx, ListQuery{
		Catalog: pf.catalog, Keyword: pf.keyword, Page: 1, PageSize: pf.limit, Sort: pf.sort, InStock: false,
		Brands:    append(append([]string{}, pf.brands...), extraBrands...),
		Standards: append(append([]string{}, pf.packages...), extraStds...),
		Arranges:  pf.arranges, Params: firstChunk(params),
		PriceMin: pf.minPrice, PriceMax: pf.maxPrice,
	})
	if err != nil || len(prods) == 0 {
		return
	}
	var rows []productRow
	byCode := map[string]Product{}
	for _, p := range prods {
		r := toProductRow(p)
		if r.Type != PurchasePreorder { // InStock=false 是「不过滤」，本地筛掉现货
			continue
		}
		rows = append(rows, r)
		byCode[normalizeCode(p.Code)] = p
	}
	if len(rows) == 0 {
		return
	}
	if len(rows) > pf.limit {
		rows = rows[:pf.limit]
	}
	fillProductPreorder(ctx, c, rows, byCode)
	fmt.Fprintln(os.Stderr, "提示: 没有现货料，但有以下需预定的候选：")
	for _, r := range rows {
		fmt.Fprintf(os.Stderr, "  %s %s %s 起价¥%s\n", r.Code, r.Model, r.PurchaseInfo.Text(), firstPrice(r.PriceBreaks))
	}
	fmt.Fprintln(os.Stderr, "用 --preorder 查看完整结果；预定料交期与最终价格需向立创询价。")
}
