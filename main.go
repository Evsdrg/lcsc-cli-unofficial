package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"
	"text/tabwriter"
)

const usage = `lcsc-cli — 立创商城元器件查询（只读，非官方接口）

用法:
  lcsc-cli search <关键词>       按型号/关键词/C编号搜索
  lcsc-cli part <C编号>          查单个型号（含参数、阶梯价、库存、数据手册）
  lcsc-cli substitute <C编号>    查替代料
  lcsc-cli search ... --json     任意子命令加 --json 输出结构化结果

全局参数:
  --json            输出 JSON（供程序消费）
  --limit N         搜索结果条数（默认 10）
  --sort N          排序 0综合 1价格升 2价格降 6销量 8库存降 9库存升
  --stock           仅显示有库存

退出码: 0 成功; 1 用法/参数错误; 2 未查到; 3 接口/网络错误
`

var reCcode = regexp.MustCompile(`^[Cc][0-9]+$`)

type flags struct {
	json  bool
	limit int
	sort  int
	stock bool
}

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		fmt.Fprint(os.Stdout, usage)
		if len(args) == 0 {
			return 1
		}
		return 0
	}

	cmd := args[0]
	f := flags{limit: 10, sort: 0}
	var pos []string
	for i := 1; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--json":
			f.json = true
		case a == "--stock":
			f.stock = true
		case a == "--limit" && i+1 < len(args):
			i++
			fmt.Sscanf(args[i], "%d", &f.limit)
		case a == "--sort" && i+1 < len(args):
			i++
			fmt.Sscanf(args[i], "%d", &f.sort)
		case strings.HasPrefix(a, "--limit="):
			fmt.Sscanf(strings.TrimPrefix(a, "--limit="), "%d", &f.limit)
		case strings.HasPrefix(a, "--sort="):
			fmt.Sscanf(strings.TrimPrefix(a, "--sort="), "%d", &f.sort)
		case strings.HasPrefix(a, "-"):
			fmt.Fprintf(os.Stderr, "未知参数: %s\n", a)
			return 1
		default:
			pos = append(pos, a)
		}
	}
	if len(pos) == 0 {
		fmt.Fprintln(os.Stderr, "缺少查询词")
		return 1
	}
	query := strings.Join(pos, " ")

	ctx := context.Background()
	c := NewClient()

	switch cmd {
	case "search":
		return cmdSearch(ctx, c, query, f)
	case "part":
		return cmdPart(ctx, c, query, f)
	case "substitute":
		return cmdSubstitute(ctx, c, query, f)
	default:
		fmt.Fprintf(os.Stderr, "未知子命令: %s\n", cmd)
		return 1
	}
}

func cmdSearch(ctx context.Context, c *Client, query string, f flags) int {
	items, err := c.Search(ctx, query, 1, f.limit, f.sort, f.stock)
	if err != nil {
		return failErr(err)
	}
	if len(items) == 0 {
		return failEmpty()
	}

	// 搜索接口不含可靠价格库存：对结果涉及的每个分类回查 list 接口补全。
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
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n",
			r.Code, r.Model, r.Brand, r.Package, stock, r.PriceText)
	}
	tw.Flush()
	return 0
}

// searchRow 是 search 子命令对外的统一行（已合并价格库存）。
type searchRow struct {
	Code        string       `json:"code"`
	Model       string       `json:"model"`
	Brand       string       `json:"brand"`
	Package     string       `json:"package"`
	CatalogID   int64        `json:"catalogId"`
	Stock       int64        `json:"stock"`
	HasPrice    bool         `json:"hasPrice"`
	PriceBreaks []PriceBreak `json:"priceBreaks,omitempty"`
	PriceText   string       `json:"-"`
}

func enrichSearch(ctx context.Context, c *Client, query string, items []SearchProduct, f flags) []searchRow {
	// 收集结果涉及的不同 catalogId
	catalogs := map[int64]bool{}
	for _, it := range items {
		if it.CatalogID != 0 {
			catalogs[it.CatalogID] = true
		}
	}
	// 每个分类回查一次 list 接口（带关键词），建立 code -> Product 映射
	byCode := map[string]Product{}
	for cat := range catalogs {
		if pl, err := c.ListByCatalog(ctx, cat, query, 1, f.limit, f.sort, f.stock); err == nil {
			for _, p := range pl {
				byCode[strings.ToUpper(p.Code)] = p
			}
		}
	}

	rows := make([]searchRow, 0, len(items))
	for _, it := range items {
		r := searchRow{
			Code: it.Code, Model: it.Model, Brand: it.BrandName,
			Package: it.Standard, CatalogID: it.CatalogID, PriceText: "-",
		}
		if p, ok := byCode[strings.ToUpper(it.Code)]; ok {
			r.Stock = p.TotalStock
			r.PriceBreaks = p.PriceList
			r.HasPrice = true
			r.PriceText = firstPrice(p.PriceList)
		}
		rows = append(rows, r)
	}
	return rows
}

func cmdPart(ctx context.Context, c *Client, query string, f flags) int {
	// 1) 先解析出 C 编号 + productSignId + catalogId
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

	// 2) 详情（参数表 + pdf）
	det, err := c.Detail(ctx, signID)
	if err != nil {
		return failErr(err)
	}

	// 3) 阶梯价 + 库存（列表接口）
	var prod *Product
	if catalog != 0 {
		if pl, err := c.ListByCatalog(ctx, catalog, code, 1, 10, 0, false); err == nil {
			prod = pickExactProduct(pl, code)
		}
	}

	out := detailView{Detail: det, Code: code}
	if prod != nil {
		out.PriceList = prod.PriceList
		out.TotalStock = prod.TotalStock
		out.StockUnit = prod.StockUnit
		out.PackageUnit = prod.PackageUnit
		out.PackageNumber = prod.PackageNumber
		out.MinBuyNumber = prod.MinBuyNumber
	}

	if f.json {
		emitJSON(out)
		return 0
	}
	printDetail(out)
	return 0
}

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
	if f.json {
		emitJSON(subs)
		return 0
	}
	tw := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "C编号\t型号\t品牌\t封装\t相似度\t标签")
	for _, s := range subs {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%.0f\t%s\n",
			s.ProductCode, s.ProductModel, s.BrandName, s.EncapStandard, s.SimScore, strings.Join(s.SubLabel, ","))
	}
	tw.Flush()
	return 0
}

// ---- 辅助 ----

type detailView struct {
	*Detail
	Code          string
	PriceList     []PriceBreak
	TotalStock    int64
	StockUnit     string
	PackageUnit   string
	PackageNumber int64
	MinBuyNumber  int64
}

func (d detailView) MarshalJSON() ([]byte, error) {
	m := map[string]interface{}{
		"code":          d.Code,
		"model":         d.Model,
		"name":          d.Name,
		"brand":         d.BrandName,
		"package":       d.Standard,
		"category":      d.CatalogName,
		"pdfUrl":        d.PdfURL,
		"param":         d.Param,
		"stock":         d.TotalStock,
		"stockUnit":     d.StockUnit,
		"packageUnit":   d.PackageUnit,
		"packageNumber": d.PackageNumber,
		"minBuyNumber":  d.MinBuyNumber,
		"priceBreaks":   d.PriceList,
	}
	return json.MarshalIndent(m, "", "  ")
}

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
	fmt.Printf("  库存: %d %s   最小包装: %d %s   起订: %d\n", d.TotalStock, d.StockUnit, d.PackageNumber, d.PackageUnit, d.MinBuyNumber)
	if d.PdfURL != "" {
		fmt.Printf("  数据手册: https://atta.szlcsc.com/%s\n", strings.TrimPrefix(d.PdfURL, "/"))
	}
	if len(d.Param) > 0 {
		fmt.Println("  参数:")
		for k, v := range d.Param {
			fmt.Printf("    - %s: %v\n", k, v)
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
