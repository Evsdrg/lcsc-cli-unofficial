package main

import (
	"fmt"
	"math"
	"os"
	"sort"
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
	preorder bool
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

// flagUsage 声明每个子命令允许的 flag；不在表里的 flag 视为误用并报错（避免静默忽略）。
var flagUsage = map[string]map[string]bool{
	"search":     {"json": true, "limit": true, "page": true, "sort": true, "stock": true, "preorder": true, "brand": true, "package": true, "arrange": true, "param": true, "minprice": true, "maxprice": true, "keyword": true},
	"filter":     {"json": true, "limit": true, "page": true, "sort": true, "stock": true, "preorder": true, "catalog": true, "keyword": true, "brand": true, "package": true, "arrange": true, "param": true, "minprice": true, "maxprice": true, "facets": true, "raw": true},
	"part":       {"json": true},
	"substitute": {"json": true, "price": true},
	"resolve":    {"json": true, "limit": true, "sort": true, "stock": true, "preorder": true, "all": true},
	"catalogs":   {"json": true, "match": true, "leaf": true},
	"bom":        {"json": true, "qty": true},
	"pdf":        {"json": true, "out": true, "list": true, "type": true},
	"eda":        {"json": true, "out": true, "what": true},
}

// checkFlagScope 校验 flag 是否属于该子命令；返回错误文本（空串表示通过）。
func checkFlagScope(cmd string, args []string) string {
	allowed, ok := flagUsage[cmd]
	if !ok {
		return ""
	}
	for _, a := range args {
		if !strings.HasPrefix(a, "--") {
			continue
		}
		name := strings.TrimPrefix(a, "--")
		if eq := strings.IndexByte(name, '='); eq >= 0 {
			name = name[:eq]
		}
		if !allowed[name] {
			var list []string
			for k := range allowed {
				list = append(list, "--"+k)
			}
			sort.Strings(list)
			return fmt.Sprintf("%s 不支持参数 --%s（可用: %s）", cmd, name, strings.Join(list, " "))
		}
	}
	return ""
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
	"preorder": {kindBool, func(f *flags, _ string) { f.preorder = true }},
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
	// --package 不能按逗号拆分：立创 94% 的封装名本身含逗号（如 SMD,4x4mm）。
	// 多封装用重复 --package；需要逗号分隔多值请用 --param "封装=..."（会先整体匹配再回退拆分）。
	"package": {kindAppend, func(f *flags, v string) { f.packages = append(f.packages, strings.TrimSpace(v)) }},
	"arrange": {kindCSV, func(f *flags, v string) { f.arranges = append(f.arranges, splitCSV(v)...) }},
	"param":   {kindAppend, func(f *flags, v string) { f.params = append(f.params, v) }},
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
			if hasVal {
				return f, pos, failUsage("--%s 不接受取值", name)
			}
			spec.set(&f, "")
			continue
		}
		if !hasVal {
			if i+1 >= len(args) || strings.HasPrefix(args[i+1], "--") {
				fmt.Fprintf(os.Stderr, "参数 --%s 缺少取值\n", name)
				return f, pos, 1
			}
			i++
			val = args[i]
		}
		if msg := validateFlagValue(spec.kind, name, val); msg != "" {
			fmt.Fprintln(os.Stderr, msg)
			return f, pos, 1
		}
		spec.set(&f, val)
	}
	return f, pos, 0
}

// validateFlagValue 按类型校验取值，返回错误信息（空串表示通过）。
func validateFlagValue(kind flagKind, name, val string) string {
	switch kind {
	case kindInt:
		n, err := strconv.Atoi(val)
		if err != nil {
			return fmt.Sprintf("参数 --%s 需要整数，收到 %q", name, val)
		}
		switch name {
		case "limit":
			if n < 1 {
				return "--limit 需 >= 1"
			}
		case "page":
			if n < 1 {
				return "--page 需 >= 1"
			}
		case "qty":
			if n < 1 {
				return "--qty 需 >= 1"
			}
		}
	case kindInt64:
		if _, err := strconv.ParseInt(val, 10, 64); err != nil {
			return fmt.Sprintf("参数 --%s 需要整数，收到 %q", name, val)
		}
	case kindFloat:
		f, err := strconv.ParseFloat(val, 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return fmt.Sprintf("参数 --%s 需要有限数字，收到 %q", name, val)
		}
		if (name == "minprice" || name == "maxprice") && f < 0 {
			return fmt.Sprintf("参数 --%s 不能为负", name)
		}
	case kindString:
		switch name {
		case "type":
			if val != "spec" && val != "cert" && val != "all" {
				return fmt.Sprintf("--type 需要 spec、cert 或 all，收到 %q", val)
			}
		case "what":
			if val != "symbol" && val != "footprint" && val != "both" {
				return fmt.Sprintf("--what 需要 symbol、footprint 或 both，收到 %q", val)
			}
		}
	}
	return ""
}
