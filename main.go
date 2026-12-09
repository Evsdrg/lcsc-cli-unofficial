package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"text/tabwriter"
)

const usage = `lcsc-cli — 立创商城元器件查询（只读，非官方接口）

用法:
  lcsc-cli search <关键词>                 按型号/关键词/C编号搜索（自动带库存与起价）
  lcsc-cli part <C编号|型号>               单料详情（参数/阶梯价/库存/数据手册）
  lcsc-cli substitute <C编号> [--price]       查替代料（--price 附库存/起价对比）
  lcsc-cli resolve <型号|C编号> [--all]        型号→全部候选 C 号（品牌/封装/库存/价格对比）
  lcsc-cli pdf <C编号|型号> [--type spec|cert|all] [--out 目录] [--list]
                                            下载数据手册/认证/材料声明
  lcsc-cli eda <C编号|型号> [--what symbol|footprint|both] [--out 目录]
                                            导出 EasyEDA 符号/封装 JSON
  lcsc-cli filter --catalog <id> [条件...] 按分类+条件筛选（品牌/封装/参数/价格/包装）
  lcsc-cli catalogs [--match 名称]         查看分类树（找 catalog id）
  lcsc-cli bom [文件] [--qty N]            批量查 BOM（每行 C编号 [数量]；- 或省略读 stdin）
  lcsc-cli login --from-browser [会话]     从已登录浏览器导入 Cookie（复用登录态）
  lcsc-cli logout                          清除登录 Cookie
  lcsc-cli status                          查看登录态/缓存/Cookie
  lcsc-cli config show|set <k> <v>         配置（archive_enabled / stale_mode / ttl_hours）
  lcsc-cli cache clear                     清空本地缓存

通用参数:
  --json                 输出 JSON（供程序消费）
  --limit N              条数（默认 10，列表接口上限 30）
  --page N               页码（默认 1）
  --sort N               0综合 1价格升 2价格降 6销量 8库存降 9库存升
  --stock                仅显示有库存

筛选参数（filter / search）:
  --catalog <id>         分类 id（用 catalogs 查）
  --keyword <词>         关键词
  --brand <id,id>        品牌 id（可逗号分隔，值见 facets.brands[].value）
  --package <封装>       封装，如 LQFP-48(7x7)，逗号分隔多个
  --param "名=值"        参数筛选（按名称自动解析编码），可重复
  --param "值@编码"      参数筛选（直接给编码，如 "ARM Cortex-M3@param_13056"）
  --minprice <元> --maxprice <元>   价格区间
  --facets               附带输出可选筛选项（品牌/封装/参数取值）

退出码: 0 成功; 1 用法/参数错误; 2 未查到; 3 接口/网络错误
`

var reCcode = regexp.MustCompile(`^[Cc][0-9]+$`)

type flags struct {
	json     bool
	limit    int
	page     int
	sort     int
	stock    bool
	catalog  int64
	keyword  string
	brands   []string
	packages []string
	arranges []string
	params   []string
	minPrice float64
	maxPrice float64
	facets   bool
	match    string
	qty      int
	ptype    string
	out      string
	list     bool
	all      bool
	what     string
	price    bool
}

func main() { os.Exit(run(os.Args[1:])) }

func run(args []string) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		fmt.Fprint(os.Stdout, usage)
		if len(args) == 0 {
			return 1
		}
		return 0
	}
	cmd := args[0]

	cfg, cfgExists := LoadConfig()

	// meta 命令（config/login/logout/cache）不需要首运行询问；其余命令首次运行时询问。
	switch cmd {
	case "config", "login", "logout", "cache":
	default:
		cfg = InitIfNeeded(cfg, cfgExists)
	}

	// 这些子命令自带参数，跳过通用 flag 解析，直接分发。
	switch cmd {
	case "config":
		return cmdConfig(cfg, args[1:])
	case "login":
		return cmdLogin(context.Background(), args[1:])
	case "logout":
		return cmdLogout()
	case "status":
		return cmdStatus(context.Background(), cfg)
	case "cache":
		if len(args) > 1 && args[1] == "clear" {
			c := NewClient(cfg)
			defer c.Close()
			if err := c.store.Clear(); err != nil && !os.IsNotExist(err) {
				return failErr(err)
			}
			fmt.Println("缓存已清空")
			return 0
		}
		fmt.Fprintln(os.Stderr, "用法: lcsc-cli cache clear")
		return 1
	}

	f := flags{limit: 10, page: 1, qty: 1}
	var pos []string
	need := func(i int) (string, bool) { return "", false }
	_ = need
	for i := 1; i < len(args); i++ {
		a := args[i]
		take := func() (string, bool) {
			if i+1 < len(args) {
				i++
				return args[i], true
			}
			return "", false
		}
		eq := func(prefix string) (string, bool) {
			if strings.HasPrefix(a, prefix+"=") {
				return strings.TrimPrefix(a, prefix+"="), true
			}
			return "", false
		}
		switch {
		case a == "--json":
			f.json = true
		case a == "--stock":
			f.stock = true
		case a == "--facets":
			f.facets = true
		case a == "--limit":
			if v, ok := take(); ok {
				f.limit, _ = strconv.Atoi(v)
			}
		case a == "--page":
			if v, ok := take(); ok {
				f.page, _ = strconv.Atoi(v)
			}
		case a == "--sort":
			if v, ok := take(); ok {
				f.sort, _ = strconv.Atoi(v)
			}
		case a == "--catalog":
			if v, ok := take(); ok {
				f.catalog, _ = strconv.ParseInt(v, 10, 64)
			}
		case a == "--keyword":
			if v, ok := take(); ok {
				f.keyword = v
			}
		case a == "--match":
			if v, ok := take(); ok {
				f.match = v
			}
		case a == "--qty":
			if v, ok := take(); ok {
				f.qty, _ = strconv.Atoi(v)
			}
		case a == "--type":
			if v, ok := take(); ok {
				f.ptype = v
			}
		case a == "--out":
			if v, ok := take(); ok {
				f.out = v
			}
		case a == "--list":
			f.list = true
		case a == "--all":
			f.all = true
		case a == "--price":
			f.price = true
		case a == "--what":
			if v, ok := take(); ok {
				f.what = v
			}
		case a == "--brand":
			if v, ok := take(); ok {
				f.brands = append(f.brands, splitCSV(v)...)
			}
		case a == "--package":
			if v, ok := take(); ok {
				f.packages = append(f.packages, splitCSV(v)...)
			}
		case a == "--arrange":
			if v, ok := take(); ok {
				f.arranges = append(f.arranges, splitCSV(v)...)
			}
		case a == "--param":
			if v, ok := take(); ok {
				f.params = append(f.params, v)
			}
		case a == "--minprice":
			if v, ok := take(); ok {
				f.minPrice, _ = strconv.ParseFloat(v, 64)
			}
		case a == "--maxprice":
			if v, ok := take(); ok {
				f.maxPrice, _ = strconv.ParseFloat(v, 64)
			}
		// 等号形式
		case func() bool { _, ok := eq("--limit"); return ok }():
			v, _ := eq("--limit")
			f.limit, _ = strconv.Atoi(v)
		case func() bool { _, ok := eq("--page"); return ok }():
			v, _ := eq("--page")
			f.page, _ = strconv.Atoi(v)
		case func() bool { _, ok := eq("--sort"); return ok }():
			v, _ := eq("--sort")
			f.sort, _ = strconv.Atoi(v)
		case func() bool { _, ok := eq("--catalog"); return ok }():
			v, _ := eq("--catalog")
			f.catalog, _ = strconv.ParseInt(v, 10, 64)
		case func() bool { _, ok := eq("--keyword"); return ok }():
			v, _ := eq("--keyword")
			f.keyword = v
		case strings.HasPrefix(a, "-"):
			fmt.Fprintf(os.Stderr, "未知参数: %s\n", a)
			return 1
		default:
			pos = append(pos, a)
		}
	}

	ctx := context.Background()
	c := NewClient(cfg)
	defer c.Close()
	query := strings.Join(pos, " ")

	switch cmd {
	case "search":
		return cmdSearch(ctx, c, query, f)
	case "filter":
		return cmdFilter(ctx, c, f)
	case "part":
		return cmdPart(ctx, c, query, f)
	case "substitute":
		return cmdSubstitute(ctx, c, query, f)
	case "catalogs":
		return cmdCatalogs(ctx, c, f)
	case "bom":
		file := ""
		if len(pos) > 0 {
			file = pos[0]
		}
		return cmdBom(ctx, c, file, f.qty, f.json)
	case "pdf":
		return cmdPDF(ctx, c, query, f)
	case "resolve":
		return cmdResolve(ctx, c, query, f)
	case "eda":
		return cmdEDA(ctx, c, query, f)
	default:
		fmt.Fprintf(os.Stderr, "未知子命令: %s\n", cmd)
		return 1
	}
}

// ---------- search ----------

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

// ---------- filter ----------

func cmdFilter(ctx context.Context, c *Client, f flags) int {
	if f.catalog == 0 {
		fmt.Fprintln(os.Stderr, "filter 需要 --catalog <id>（用 lcsc-cli catalogs 查分类 id）")
		return 1
	}
	if f.limit > 30 {
		f.limit = 30
	}
	// 解析参数筛选："名=值" → "值@编码"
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
	tw := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
	fmt.Fprintf(tw, "共约 %d 条（本页 %d）\n", facets.Total, len(prods))
	fmt.Fprintln(tw, "C编号\t型号\t品牌\t封装\t库存\t起价")
	for _, p := range prods {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%d\t%s\n", p.Code, p.Model, p.BrandName, p.Standard, p.TotalStock, firstPrice(p.PriceList))
	}
	tw.Flush()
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
	var needFacets bool
	for _, p := range raw {
		if !strings.Contains(p, "@param_") && strings.Contains(p, "=") {
			needFacets = true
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

func printFacets(f *Facets) {
	fmt.Println("\n可选筛选:")
	if len(f.Brands) > 0 {
		fmt.Println("  品牌(前10):")
		for i, b := range f.Brands {
			if i >= 10 {
				break
			}
			fmt.Printf("    %s (id=%s, %d)\n", b.Label, b.Value, b.Count)
		}
	}
	if len(f.Standards) > 0 {
		fmt.Println("  封装(前10):")
		for i, s := range f.Standards {
			if i >= 10 {
				break
			}
			fmt.Printf("    %s (%d)\n", s.Label, s.Count)
		}
	}
	if len(f.Params) > 0 {
		fmt.Println("  参数:")
		for _, p := range f.Params {
			fmt.Printf("    %s [%s] 取值示例: %s\n", p.ParameterName, p.ParameterCode, strings.Join(head(p.ParameterValueList, 6), " / "))
		}
	}
}

// ---------- part ----------

func cmdPart(ctx context.Context, c *Client, query string, f flags) int {
	var code, signID string
	var catalog int64
	if reCcode.MatchString(query) {
		code = strings.ToUpper(query)
		list, err := c.Search(ctx, code, 1, 10, 0, false)
		if err != nil {
			return failErr(err)
		}
		hit := pickExact(list, code)
		if hit == nil {
			return failEmpty()
		}
		signID, catalog = hit.ProductSignID, hit.CatalogID
	} else {
		if query == "" {
			fmt.Fprintln(os.Stderr, "缺少型号")
			return 1
		}
		list, err := c.Search(ctx, query, 1, f.limit, 0, false)
		if err != nil {
			return failErr(err)
		}
		if len(list) == 0 {
			return failEmpty()
		}
		hit := list[0]
		code, signID, catalog = hit.Code, hit.ProductSignID, hit.CatalogID
	}
	det, err := c.Detail(ctx, signID)
	if err != nil {
		return failErr(err)
	}
	var prod *Product
	if catalog != 0 {
		if pl, err := c.ListByCatalog(ctx, catalog, code, 1, 10, 0, false); err == nil {
			prod = pickExactProduct(pl, code)
		}
	}
	out := detailView{Detail: det, Code: code}
	if prod != nil {
		out.PriceList, out.TotalStock, out.StockUnit = prod.PriceList, prod.TotalStock, prod.StockUnit
		out.PackageUnit, out.PackageNumber = prod.PackageUnit, prod.PackageNumber
		out.MinBuyNumber = prod.MinWholeNumber
		out.JsStock, out.GdStock = prod.JsWarehouseStock, prod.GdWarehouseStock
		out.Weight, out.Cycle = prod.ProductWeight, prod.ProductCycle
		out.CouponAmount, out.CouponThreshold = prod.CouponAmount, prod.CouponThreshold
	}
	if f.json {
		emitJSON(out)
		return 0
	}
	printDetail(out)
	return 0
}

type detailView struct {
	*Detail
	Code            string
	PriceList       []PriceBreak
	TotalStock      int64
	StockUnit       string
	PackageUnit     string
	PackageNumber   int64
	MinBuyNumber    int64
	JsStock         int64
	GdStock         int64
	Weight          float64
	Cycle           string
	CouponAmount    float64
	CouponThreshold float64
}

func (d detailView) MarshalJSON() ([]byte, error) {
	m := map[string]interface{}{
		"code": d.Code, "model": d.Model, "name": d.Name, "brand": d.BrandName,
		"package": d.Standard, "category": d.CatalogName, "pdfUrl": d.PdfURL, "param": d.Param,
		"stock": d.TotalStock, "stockUnit": d.StockUnit, "stockJs": d.JsStock, "stockGd": d.GdStock,
		"packageUnit": d.PackageUnit, "packageNumber": d.PackageNumber, "minBuyNumber": d.MinBuyNumber,
		"weight": d.Weight, "productCycle": d.Cycle,
		"coupon":      map[string]interface{}{"amount": d.CouponAmount, "threshold": d.CouponThreshold},
		"priceBreaks": d.PriceList,
	}
	return json.MarshalIndent(m, "", "  ")
}

// ---------- substitute ----------

func cmdSubstitute(ctx context.Context, c *Client, query string, f flags) int {
	code := strings.ToUpper(strings.TrimSpace(query))
	if !reCcode.MatchString(code) {
		fmt.Fprintln(os.Stderr, "替代料查询需要 C 编号，例如 C8734")
		return 1
	}
	subs, err := c.Substitute(ctx, code)
	if err != nil {
		return failErr(err)
	}
	if len(subs) == 0 {
		return failEmpty()
	}

	// --price：并发补全每条替代料的库存与起价（带缓存，轻量）
	type subRow struct {
		Substitute
		Stock     *int64   `json:"stock,omitempty"`
		UnitPrice *float64 `json:"unitPrice,omitempty"`
	}
	var rows []subRow
	var origPrice float64
	if f.price {
		if op, err := resolveProduct(ctx, c, code); err == nil && op != nil {
			origPrice = priceAtQty(op.PriceList, 1)
		}
		rows = make([]subRow, len(subs))
		sem := make(chan struct{}, 5)
		var wg sync.WaitGroup
		for i, s := range subs {
			rows[i] = subRow{Substitute: s}
			wg.Add(1)
			go func(i int, code string) {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				if p, err := resolveProduct(ctx, c, code); err == nil && p != nil {
					st := p.TotalStock
					pr := priceAtQty(p.PriceList, 1)
					rows[i].Stock = &st
					rows[i].UnitPrice = &pr
				}
			}(i, s.ProductCode)
		}
		wg.Wait()
	} else {
		rows = make([]subRow, len(subs))
		for i, s := range subs {
			rows[i] = subRow{Substitute: s}
		}
	}

	if f.json {
		emitJSON(map[string]interface{}{"code": code, "originalPrice": origPrice, "substitutes": rows})
		return 0
	}
	tw := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
	if f.price {
		if origPrice > 0 {
			fmt.Printf("原型号 %s 起价 ¥%.4f（下方为替代料对比）\n", code, origPrice)
		}
		fmt.Fprintln(tw, "C编号\t型号\t品牌\t封装\t相似度\t库存\t起价\t标签")
		for _, r := range rows {
			stock, price := "?", "?"
			if r.Stock != nil {
				stock = itoa64(*r.Stock)
			}
			if r.UnitPrice != nil {
				price = fmt.Sprintf("%.4f", *r.UnitPrice)
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%.0f\t%s\t%s\t%s\n",
				r.ProductCode, r.ProductModel, r.BrandName, r.EncapStandard, r.SimScore, stock, price, strings.Join(r.SubLabel, ","))
		}
	} else {
		fmt.Fprintln(tw, "C编号\t型号\t品牌\t封装\t相似度\t标签")
		for _, r := range rows {
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%.0f\t%s\n", r.ProductCode, r.ProductModel, r.BrandName, r.EncapStandard, r.SimScore, strings.Join(r.SubLabel, ","))
		}
	}
	tw.Flush()
	return 0
}

// ---------- catalogs ----------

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
				// 仍递归，子节点可能匹配
				print(n.SonList, depth)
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

// ---------- 辅助 ----------

func pickExact(list []SearchProduct, code string) *SearchProduct {
	for i := range list {
		if strings.EqualFold(list[i].Code, code) {
			return &list[i]
		}
	}
	return nil
}
func pickExactProduct(list []Product, code string) *Product {
	for i := range list {
		if strings.EqualFold(list[i].Code, code) {
			return &list[i]
		}
	}
	return nil
}
func firstPrice(pl []PriceBreak) string {
	if len(pl) == 0 {
		return "-"
	}
	return fmt.Sprintf("%.4g", pl[0].Price)
}

func printDetail(d detailView) {
	fmt.Printf("%s  %s\n", d.Code, d.Model)
	fmt.Printf("  名称: %s\n", d.Name)
	fmt.Printf("  品牌: %s\n", d.BrandName)
	fmt.Printf("  封装: %s   分类: %s\n", d.Standard, d.CatalogName)
	fmt.Printf("  库存: %d %s（江苏仓 %d / 广东仓 %d）\n", d.TotalStock, d.StockUnit, d.JsStock, d.GdStock)
	fmt.Printf("  最小包装: %d %s   起订: %d   重量: %.4g g   交期: %s\n", d.PackageNumber, d.PackageUnit, d.MinBuyNumber, d.Weight, d.Cycle)
	if d.CouponAmount > 0 {
		fmt.Printf("  券: 满 ¥%.0f 减 ¥%.0f\n", d.CouponThreshold, d.CouponAmount)
	}
	if d.PdfURL != "" {
		fmt.Printf("  数据手册: https://atta.szlcsc.com/%s\n", strings.TrimPrefix(d.PdfURL, "/"))
	}
	if len(d.Param) > 0 {
		keys := make([]string, 0, len(d.Param))
		for k := range d.Param {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		fmt.Println("  参数:")
		for _, k := range keys {
			fmt.Printf("    - %s: %v\n", k, d.Param[k])
		}
	}
	if len(d.PriceList) > 0 {
		fmt.Println("  阶梯价:")
		for _, p := range d.PriceList {
			end := "∞"
			if p.EndNumber > 0 {
				end = itoa64(p.EndNumber)
			}
			fmt.Printf("    %d-%s: ¥%.4f\n", p.StartNumber, end, p.Price)
		}
	}
}

func emitJSON(v interface{}) {
	b, _ := json.MarshalIndent(v, "", "  ")
	fmt.Println(string(b))
}
func failErr(err error) int {
	fmt.Fprintf(os.Stderr, "错误: %v\n", err)
	return 3
}
func failEmpty() int {
	fmt.Fprintln(os.Stderr, "未查到结果")
	return 2
}

func splitCSV(s string) []string {
	var out []string
	for _, x := range strings.Split(s, ",") {
		x = strings.TrimSpace(x)
		if x != "" {
			out = append(out, x)
		}
	}
	return out
}
func head(s []string, n int) []string {
	if len(s) > n {
		return s[:n]
	}
	return s
}
