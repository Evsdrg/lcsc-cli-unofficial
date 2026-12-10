package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// flags 汇总所有子命令可能用到的参数，由 parseFlags 统一填充。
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
	leaf     bool
	raw      bool
}

type flagKind int

const (
	kindBool flagKind = iota
	kindString
	kindInt
	kindInt64
	kindFloat
	kindCSV
	kindAppend
)

// flagSpec 描述一个参数如何落到 flags 上。
type flagSpec struct {
	kind flagKind
	set  func(f *flags, v string)
}

// flagSpecs 是参数表：name(不含 --) -> 规格。同时支持 --k v 与 --k=v 两种写法。
var flagSpecs = map[string]flagSpec{
	"json":     {kindBool, func(f *flags, _ string) { f.json = true }},
	"stock":    {kindBool, func(f *flags, _ string) { f.stock = true }},
	"facets":   {kindBool, func(f *flags, _ string) { f.facets = true }},
	"list":     {kindBool, func(f *flags, _ string) { f.list = true }},
	"all":      {kindBool, func(f *flags, _ string) { f.all = true }},
	"price":    {kindBool, func(f *flags, _ string) { f.price = true }},
	"leaf":     {kindBool, func(f *flags, _ string) { f.leaf = true }},
	"raw":      {kindBool, func(f *flags, _ string) { f.raw = true }},
	"limit":    {kindInt, func(f *flags, v string) { f.limit, _ = strconv.Atoi(v) }},
	"page":     {kindInt, func(f *flags, v string) { f.page, _ = strconv.Atoi(v) }},
	"sort":     {kindInt, func(f *flags, v string) { f.sort, _ = strconv.Atoi(v) }},
	"qty":      {kindInt, func(f *flags, v string) { f.qty, _ = strconv.Atoi(v) }},
	"catalog":  {kindInt64, func(f *flags, v string) { f.catalog, _ = strconv.ParseInt(v, 10, 64) }},
	"minprice": {kindFloat, func(f *flags, v string) { f.minPrice, _ = strconv.ParseFloat(v, 64) }},
	"maxprice": {kindFloat, func(f *flags, v string) { f.maxPrice, _ = strconv.ParseFloat(v, 64) }},
	"keyword":  {kindString, func(f *flags, v string) { f.keyword = v }},
	"match":    {kindString, func(f *flags, v string) { f.match = v }},
	"type":     {kindString, func(f *flags, v string) { f.ptype = v }},
	"out":      {kindString, func(f *flags, v string) { f.out = v }},
	"what":     {kindString, func(f *flags, v string) { f.what = v }},
	"brand":    {kindCSV, func(f *flags, v string) { f.brands = append(f.brands, splitCSV(v)...) }},
	"package":  {kindCSV, func(f *flags, v string) { f.packages = append(f.packages, splitCSV(v)...) }},
	"arrange":  {kindCSV, func(f *flags, v string) { f.arranges = append(f.arranges, splitCSV(v)...) }},
	"param":    {kindAppend, func(f *flags, v string) { f.params = append(f.params, v) }},
}

// parseFlags 解析参数，返回填充好的 flags、位置参数、以及出错时的退出码（0 表示正常）。
func parseFlags(args []string) (flags, []string, int) {
	f := flags{limit: 10, page: 1, qty: 1}
	var pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if !strings.HasPrefix(a, "--") {
			pos = append(pos, a)
			continue
		}
		name := strings.TrimPrefix(a, "--")
		val := ""
		hasVal := false
		if eq := strings.IndexByte(name, '='); eq >= 0 {
			val, hasVal = name[eq+1:], true
			name = name[:eq]
		}
		spec, ok := flagSpecs[name]
		if !ok {
			fmt.Fprintf(os.Stderr, "未知参数: %s\n", a)
			return f, pos, 1
		}
		if spec.kind == kindBool {
			spec.set(&f, "")
			continue
		}
		if !hasVal {
			if i+1 >= len(args) {
				fmt.Fprintf(os.Stderr, "参数 --%s 缺少取值\n", name)
				return f, pos, 1
			}
			i++
			val = args[i]
		}
		spec.set(&f, val)
	}
	return f, pos, 0
}
