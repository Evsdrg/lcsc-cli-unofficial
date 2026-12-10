package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// 立创列表接口的硬边界（实测）。
const (
	// listTotalCap 是列表接口 total 字段的显示封顶值；真实总数可能更多。
	listTotalCap = 500
	// listFetchLimit 是分页大约能取到的条数上限（page50≈1500），再往后返回空。
	listFetchLimit = 1500
	// maxRangeExpand 是单个范围表达式在**一次请求**里最多展开的取值数，防止 query string 过长导致 HTTP 414。
	// 实测：160 档（约 3.9KB URL）可用，180 档（约 4.4KB）就 414。
	// 超过该值的范围会由 chunkParams 分片查询后合并（如 额定电流>=3A 有 611 档 → 5 片）。
	maxRangeExpand = 150
)

// ParamGroup 是同一参数的一组取值。接口里同一参数的多值用 $ 连接表示 OR，
// 不同参数之间是 AND。Range 标记该组由范围表达式展开，取值过多时可按片拆分。
type ParamGroup struct {
	Code   string   // 参数编码，如 param_11295_n
	Values []string // 取值列表
	Range  bool     // 是否由范围展开（只有范围组允许分片）
}

// String 返回接口参数格式：v1@code$v2@code...
func (g ParamGroup) String() string {
	parts := make([]string, len(g.Values))
	for i, v := range g.Values {
		parts[i] = v + "@" + g.Code
	}
	return strings.Join(parts, "$")
}

// chunkParams 把参数组按单次请求可承载的取值数分片。
// GET 的 query string 约 180 个「值@编码」项就会 414（实测 160 档可用）。
// 分片只对 Range 组做：同参数多值本就是 OR，逐片查询再合并是等价的。
func chunkParams(groups []ParamGroup, maxPerChunk int) [][]string {
	if maxPerChunk <= 0 {
		maxPerChunk = maxRangeExpand
	}
	base := make([]string, len(groups))
	for i, g := range groups {
		base[i] = g.String()
	}
	for i, g := range groups {
		if !g.Range || len(g.Values) <= maxPerChunk {
			continue
		}
		var out [][]string
		for start := 0; start < len(g.Values); start += maxPerChunk {
			end := start + maxPerChunk
			if end > len(g.Values) {
				end = len(g.Values)
			}
			sub := make([]ParamGroup, len(groups))
			copy(sub, groups)
			sub[i] = ParamGroup{Code: g.Code, Values: g.Values[start:end], Range: true}
			out = append(out, chunkParams(sub, maxPerChunk)...)
		}
		return out
	}
	return [][]string{base}
}

// firstChunk 返回第一片参数（提示场景只需少量候选，不必跑全部分片）。
func firstChunk(groups []ParamGroup) []string {
	chunks := chunkParams(groups, maxRangeExpand)
	if len(chunks) == 0 {
		return nil
	}
	return chunks[0]
}

// paramResolver 汇总一个分类的筛选面，用于把人类可读的 --param 表达式
// 解析成接口参数，并校验取值。
type paramResolver struct {
	params    []ParamFacet
	brands    []FacetItem
	standards []FacetItem
}

func newParamResolver(f *Facets) *paramResolver {
	return &paramResolver{params: f.Params, brands: f.Brands, standards: f.Standards}
}

func (r *paramResolver) findParam(name string) *ParamFacet {
	for i := range r.params {
		if r.params[i].ParameterName == name {
			return &r.params[i]
		}
	}
	for i := range r.params {
		if strings.Contains(r.params[i].ParameterName, name) {
			return &r.params[i]
		}
	}
	return nil
}

// rangeExpr 是范围表达式，如 ">=72MHz"。
type rangeExpr struct{ op, val string }

// resolveParamExprs 把 --param 表达式解析为接口参数与品牌/封装过滤。
//
// 支持四种写法（可重复，跨表达式为 AND）：
//   - "名=值"         单值筛选，按参数名自动解析编码
//   - "名=值1,值2"     多值 OR
//   - "名>=值"/"名<=值" 数值范围（主频/RAM/尺寸 等），按 facet 取值列表展开
//   - "值@编码"        直接给参数编码
//
// 另支持 "品牌=名称"、"封装=规格" 两种以名取值的过滤（封装名可能含逗号，不拆分为多值）。
func (r *paramResolver) resolveParamExprs(raw []string) (params []ParamGroup, brands, standards []string, err error) {
	for _, expr := range raw {
		expr = strings.TrimSpace(expr)
		if expr == "" {
			continue
		}

		// 1) 直接给编码：值@param_xxx
		if strings.Contains(expr, "@param_") {
			val, code := splitAtCode(expr)
			if e := r.validateValueCode(code, val); e != nil {
				return nil, nil, nil, e
			}
			params = append(params, ParamGroup{Code: code, Values: []string{val}})
			continue
		}

		// 2) 数值范围：名>=值 / 名<=值 / 名>值 / 名<值
		if name, re, ok := splitRange(expr); ok {
			pf := r.findParam(name)
			if pf == nil {
				return nil, nil, nil, fmt.Errorf("找不到参数 %q（可用 filter --catalog <id> --facets 查看参数名）", name)
			}
			vals, e := expandRange(pf.ParameterValueList, re.op, re.val)
			if e != nil {
				return nil, nil, nil, fmt.Errorf("参数 %q 范围 %s%s: %w", name, re.op, re.val, e)
			}
			if len(vals) == 0 {
				return nil, nil, nil, fmt.Errorf("参数 %q 没有满足 %s%s 的取值", name, re.op, re.val)
			}
			params = append(params, ParamGroup{Code: pf.ParameterCode, Values: vals, Range: true})
			continue
		}

		// 3) 名=值
		name, val, ok := splitEq(expr)
		if !ok {
			return nil, nil, nil, fmt.Errorf("参数格式错误: %q（应为 名=值 / 名>=值 / 值@编码）", expr)
		}

		// 品牌 / 封装 特例：以名称取值
		if isBrandName(name) {
			for _, bn := range strings.Split(val, ",") {
				bn = strings.TrimSpace(bn)
				if bn == "" {
					continue
				}
				code, ok := r.brandCode(bn)
				if !ok {
					return nil, nil, nil, fmt.Errorf("找不到品牌 %q（可用 filter --catalog <id> --facets 查看品牌名，示例: %s）", bn, r.sampleBrands(6))
				}
				brands = append(brands, code)
			}
			continue
		}
		if isPackageName(name) {
			// 封装名本身可能含逗号（立创 94% 的封装是 SMD,4x4mm 这类），
			// 因此不做逗号拆分，整串作为一个值。多封装请重复 --package。
			if v := strings.TrimSpace(val); v != "" {
				standards = append(standards, v)
			}
			continue
		}

		// 参数名=值（支持逗号多值 OR）
		pf := r.findParam(name)
		if pf == nil {
			return nil, nil, nil, fmt.Errorf("找不到参数 %q（可用 filter --catalog <id> --facets 查看参数名）", name)
		}
		var values []string
		for _, v := range strings.Split(val, ",") {
			v = strings.TrimSpace(v)
			if v == "" {
				continue
			}
			if !sliceContains(pf.ParameterValueList, v) {
				return nil, nil, nil, fmt.Errorf("参数 %q 无取值 %q；可选: %s", name, v, sampleVals(pf.ParameterValueList, 8))
			}
			values = append(values, v)
		}
		if len(values) == 0 {
			return nil, nil, nil, fmt.Errorf("参数 %q 缺少取值", name)
		}
		params = append(params, ParamGroup{Code: pf.ParameterCode, Values: values})
	}
	return params, brands, standards, nil
}

// validateValueCode 校验「值@编码」：编码必须是该分类已有参数，取值须在候选列表内。
func (r *paramResolver) validateValueCode(code, val string) error {
	var pf *ParamFacet
	for i := range r.params {
		if r.params[i].ParameterCode == code {
			pf = &r.params[i]
			break
		}
	}
	if pf == nil {
		if len(r.params) == 0 {
			return nil // 拿不到 facet 时不做校验，避免误报
		}
		return fmt.Errorf("未知参数编码 %q（该分类无此参数；用 --facets 查看可用参数）", code)
	}
	if val != "" && len(pf.ParameterValueList) > 0 && !sliceContains(pf.ParameterValueList, val) {
		return fmt.Errorf("参数 %q 无取值 %q；可选: %s", pf.ParameterName, val, sampleVals(pf.ParameterValueList, 8))
	}
	return nil
}

func (r *paramResolver) brandCode(name string) (string, bool) {
	for _, b := range r.brands {
		if b.Label == name {
			return b.Value, true
		}
	}
	return "", false
}

func (r *paramResolver) sampleBrands(n int) string {
	var out []string
	for _, b := range r.brands {
		if b.Label == "" {
			continue
		}
		out = append(out, b.Label)
		if len(out) >= n {
			break
		}
	}
	return strings.Join(out, " / ")
}

// splitAtCode 拆出 "值" 与 "param_xxx" 编码。
func splitAtCode(expr string) (val, code string) {
	i := strings.LastIndex(expr, "@param_")
	if i < 0 {
		return expr, ""
	}
	return strings.TrimSpace(expr[:i]), expr[i+1:]
}

// splitRange 识别范围表达式，返回 参数名 与 (op, 阈值)。
func splitRange(expr string) (string, rangeExpr, bool) {
	for _, op := range []string{">=", "<=", ">", "<"} {
		if i := strings.Index(expr, op); i > 0 {
			return strings.TrimSpace(expr[:i]), rangeExpr{op, strings.TrimSpace(expr[i+len(op):])}, true
		}
	}
	return "", rangeExpr{}, false
}

// splitEq 拆分 "名=值"（此时已排除 >= <= > <）。
func splitEq(expr string) (name, val string, ok bool) {
	i := strings.Index(expr, "=")
	if i <= 0 {
		return "", "", false
	}
	return strings.TrimSpace(expr[:i]), strings.TrimSpace(expr[i+1:]), true
}

func isBrandName(name string) bool {
	switch name {
	case "品牌", "品牌名", "brand", "Brand", "厂家", "厂商":
		return true
	}
	return false
}

func isPackageName(name string) bool {
	switch name {
	case "封装", "封装规格", "package", "Package", "standard", "Standard":
		return true
	}
	return false
}

// expandRange 在 facet 取值列表里挑出满足数值条件的取值。
// 阈值可带单位（72MHz / 8KB / 2）；同量纲统一换算后比较。
func expandRange(vals []string, op, tstr string) ([]string, error) {
	tnum, tdim, tok, ok := parseNumber(tstr)
	if !ok {
		return nil, fmt.Errorf("无法解析阈值 %q（例: 72MHz / 8KB / 2）", tstr)
	}
	// 推断该参数的量纲（取第一个带单位的可解析值）
	dim := ""
	for _, v := range vals {
		if _, d, _, ok := parseNumber(v); ok && d != "plain" {
			dim = d
			break
		}
	}
	if tok && dim != "" && tdim != dim {
		return nil, fmt.Errorf("阈值单位(%s)与参数量纲(%s)不匹配", tdim, dim)
	}
	var out []string
	for _, v := range vals {
		num, _, _, ok := parseNumber(v)
		if !ok {
			continue
		}
		var match bool
		switch op {
		case ">=":
			match = num >= tnum
		case ">":
			match = num > tnum
		case "<=":
			match = num <= tnum
		case "<":
			match = num < tnum
		}
		if match {
			out = append(out, v)
		}
	}
	return out, nil
}

var numRe = regexp.MustCompile(`^(-?[\d.]+)\s*([A-Za-zΩ%]+)?$`)

// numReTol 匹配带 ± 前缀的公差值（如 ±0.5℃ / ±3%RH / ±2%）。
// 只用于「精度」类单值参数；范围串（如 -40℃~+85℃）不会被 numRe 匹配，仍跳过。
var numReTol = regexp.MustCompile(`^±\s*([\d.]+)\s*([A-Za-zΩ%℃]+)?$`)

// parseNumber 解析带单位的数值，归一化到各量纲的基准单位。
// 返回 (基准数值, 量纲, 是否带单位, 是否可解析)。纯数字量纲为 "plain"。
// 带 ± 前缀的精度值按误差幅度解析（±0.5℃ -> 0.5, temp），便于用 <= 筛选「精度优于」。
func parseNumber(s string) (float64, string, bool, bool) {
	s = strings.TrimSpace(s)
	if m := numReTol.FindStringSubmatch(s); m != nil {
		x, err := strconv.ParseFloat(m[1], 64)
		if err != nil {
			return 0, "", false, false
		}
		return scaleUnit(x, m[2]), dimOf(m[2]), m[2] != "", true
	}
	m := numRe.FindStringSubmatch(s)
	if m == nil {
		return 0, "", false, false
	}
	x, err := strconv.ParseFloat(m[1], 64)
	if err != nil {
		return 0, "", false, false
	}
	return scaleUnit(x, m[2]), dimOf(m[2]), m[2] != "", true
}

// dimOf 把单位映射到量纲名称；未知单位按 unit:<原文> 处理。
func dimOf(unit string) string {
	switch unit {
	case "":
		return "plain"
	case "kHz", "MHz", "GHz":
		return "freq"
	case "B", "Byte", "KB", "MB", "GB":
		return "mem"
	case "mW", "W":
		return "power"
	case "uA", "mA", "A":
		return "current"
	case "mV", "V":
		return "volt"
	case "kΩ", "Ω":
		return "ohm"
	case "%", "%RH":
		return "pct"
	case "℃":
		return "temp"
	case "bit":
		return "bit"
	default:
		return "unit:" + unit
	}
}

// scaleUnit 把数值按单位归一化到量纲基准单位。
func scaleUnit(x float64, unit string) float64 {
	switch unit {
	case "kHz":
		return x * 0.001
	case "GHz":
		return x * 1000
	case "B", "Byte":
		return x / 1024
	case "MB":
		return x * 1024
	case "GB":
		return x * 1024 * 1024
	case "mW":
		return x * 0.001
	case "uA":
		return x * 0.000001
	case "mA":
		return x * 0.001
	case "mV":
		return x * 0.001
	case "kΩ":
		return x * 1000
	}
	return x
}

func sliceContains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func sampleVals(list []string, n int) string {
	var out []string
	for _, v := range list {
		if v == "" || v == "-" {
			continue
		}
		out = append(out, v)
		if len(out) >= n {
			break
		}
	}
	return strings.Join(out, " / ")
}
