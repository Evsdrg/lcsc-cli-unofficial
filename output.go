package main

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"text/tabwriter"
)

// emitJSON 以缩进 JSON 打印到 stdout。
func emitJSON(v interface{}) {
	b, _ := json.MarshalIndent(v, "", "  ")
	fmt.Println(string(b))
}

// failErr 打印错误到 stderr，返回退出码 3。
func failErr(err error) int {
	fmt.Fprintf(os.Stderr, "错误: %v\n", err)
	return 3
}

// failEmpty 表示未查到结果，返回退出码 2。
func failEmpty() int {
	fmt.Fprintln(os.Stderr, "未查到结果")
	return 2
}

// failUsage 打印参数/用法错误到 stderr，返回退出码 1。
func failUsage(format string, args ...interface{}) int {
	fmt.Fprintf(os.Stderr, "参数错误: "+format+"\n", args...)
	return 1
}

// firstPrice 返回首档价格文本。
func firstPrice(pl []PriceBreak) string {
	if len(pl) == 0 {
		return "-"
	}
	return fmt.Sprintf("%.4g", pl[0].Price)
}

// splitCSV 按逗号切分并去空白/空项。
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

// head 返回切片前 n 项。
func head(s []string, n int) []string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

// coded 是带 C 编号的可比较对象（SearchProduct / Product 均实现）。
type coded interface {
	cCode() string
}

func (p SearchProduct) cCode() string { return p.Code }
func (p Product) cCode() string       { return p.Code }

// pickExact 在切片中按 C 编号（大小写不敏感）精确匹配。
func pickExact[T coded](list []T, code string) *T {
	for i := range list {
		if strings.EqualFold(list[i].cCode(), code) {
			return &list[i]
		}
	}
	return nil
}

// printDetail 打印单料详情（人类可读）。
func printDetail(d detailView) {
	fmt.Printf("%s  %s\n", d.Code, d.Model)
	fmt.Printf("  名称: %s\n", d.Name)
	fmt.Printf("  品牌: %s\n", d.BrandName)
	fmt.Printf("  封装: %s   分类: %s\n", d.Standard, d.CatalogName)
	fmt.Printf("  库存: %d %s（江苏仓 %d / 广东仓 %d）\n", d.TotalStock, d.StockUnit, d.JsStock, d.GdStock)
	fmt.Printf("  最小包装: %d %s   购买: %s   重量: %.4g g   交期: %s\n", d.PackageNumber, d.PackageUnit, d.PurchaseInfo.Text(), d.Weight, d.Cycle)
	if d.Type == PurchasePreorder && d.PreorderKind == PreorderSourcing {
		fmt.Println("  ⚠ 该料无现货，属委托代采（立创不主动备货），起购量大且价格需询价")
	}
	if d.GroupMinBuy > 0 {
		fmt.Printf("  立推活动: %.4g 元（需 %d 起，可选；普通价仍可买）\n", d.GroupPrice, d.GroupMinBuy)
	}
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

// printFacets 打印聚合筛选面。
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

// printProductTable 打印 filter 共用的产品列表表格。
func printProductTable(rows []productRow) {
	tw := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "C编号\t型号\t品牌\t封装\t库存\t购买\t起价")
	for _, r := range rows {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%d\t%s\t%s\n", r.Code, r.Model, r.Brand, r.Package, r.Stock, r.PurchaseInfo.Text(), firstPrice(r.PriceBreaks))
	}
	tw.Flush()
}

// printSearchRows 打印 searchRow 表格（带包装列和购买方式）。
func printSearchRows(rows []searchRow) {
	tw := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "C编号\t型号\t品牌\t封装\t包装\t库存\t购买\t起价")
	for _, r := range rows {
		pack := ""
		if r.PackageUnit != "" || r.PackageNumber > 0 {
			pack = fmt.Sprintf("%d%s", r.PackageNumber, r.PackageUnit)
		}
		stock := "?"
		if r.HasPrice {
			stock = itoa64(r.Stock)
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
			r.Code, r.Model, r.Brand, r.Package, pack, stock, r.PurchaseInfo.Text(), r.PriceText)
	}
	tw.Flush()
}

// sortByStockDesc 按库存降序稳定排序。
func sortByStockDesc(rows []searchRow) {
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].Stock > rows[j].Stock })
}

// joinLabels 用逗号连接标签。
func joinLabels(labels []string) string { return strings.Join(labels, ",") }

// parallelFor 以最多 conc 个并发执行 fn(i)，i ∈ [0,n)。
func parallelFor(n, conc int, fn func(i int)) {
	if conc < 1 {
		conc = 1
	}
	sem := make(chan struct{}, conc)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			fn(i)
		}(i)
	}
	wg.Wait()
}

// sortProducts 按 sort 参数在本地排序（仅用于分片合并后的全局排序）。
// 0 综合（保持接口顺序）/ 1 价格升 / 2 价格降 / 6 销量 / 8 库存降 / 9 库存升。
func sortProducts(ps []Product, sortMode int) {
	switch sortMode {
	case 1:
		sort.SliceStable(ps, func(i, j int) bool { return firstPriceNum(ps[i]) < firstPriceNum(ps[j]) })
	case 2:
		sort.SliceStable(ps, func(i, j int) bool { return firstPriceNum(ps[i]) > firstPriceNum(ps[j]) })
	case 8:
		sort.SliceStable(ps, func(i, j int) bool { return ps[i].TotalStock > ps[j].TotalStock })
	case 9:
		sort.SliceStable(ps, func(i, j int) bool { return ps[i].TotalStock < ps[j].TotalStock })
	}
}

// firstPriceNum 返回首个阶梯价；无报价按极大值处理，保证排在最后。
func firstPriceNum(p Product) float64 {
	if len(p.PriceList) == 0 {
		return 1e18
	}
	return p.PriceList[0].Price
}
