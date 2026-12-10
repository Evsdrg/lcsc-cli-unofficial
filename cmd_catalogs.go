package main

import (
	"context"
	"fmt"
	"os"
	"strings"
)

// catalogAliases 把常见口语/缩写映射到立创内部分类名，供 catalogs --match 使用。
// 键为小写；命中后用内部名过滤，否则回退原词（保持兼容）。
var catalogAliases = map[string]string{
	"tft": "LCD显示屏", "液晶": "LCD显示屏", "lcd": "LCD显示屏", "彩屏": "LCD显示屏",
	"屏": "显示屏", "屏幕": "显示屏",
	"oled": "OLED显示屏",
	"gps":  "卫星定位模块", "北斗": "卫星定位模块", "gnss": "卫星定位模块", "定位": "卫星定位模块",
	"功放": "音频功率放大器", "音频功放": "音频功率放大器",
	"麦克风": "咪头/麦克风", "咪头": "咪头/麦克风", "话筒": "咪头/麦克风",
	"mems麦克风": "MEMS麦克风", "硅麦": "MEMS麦克风",
	"喇叭": "扬声器/喇叭", "扬声器": "扬声器/喇叭", "speaker": "扬声器/喇叭",
	"wifi": "WiFi模块", "wi-fi": "WiFi模块",
	"蓝牙": "蓝牙模块", "ble": "蓝牙模块", "bluetooth": "蓝牙模块",
	"mcu": "单片机(MCU/MPU/SOC)", "单片机": "单片机(MCU/MPU/SOC)", "微控制器": "单片机(MCU/MPU/SOC)",
	"无线收发": "无线收发芯片", "lora": "无线收发芯片",
	// 数据转换（目标名无括号，修正）
	"adc": "模数转换芯片ADC", "dac": "数模转换芯片DAC",
	// 存储（修正目标名）
	"flash": "NOR FLASH", "nor": "NOR FLASH", "nor flash": "NOR FLASH", "eeprom": "EEPROM",
	// 传感器
	"空气质量": "气体传感器", "空气": "气体传感器", "气体": "气体传感器",
	"颗粒物": "PM2.5传感器", "pm2.5": "PM2.5传感器", "粉尘": "PM2.5传感器",
	"光强": "环境光传感器", "照度": "环境光传感器", "光照": "环境光传感器", "光线": "环境光传感器",
	// 电源
	"充电芯片": "电池管理", "充电管理": "电池管理", "mppt": "电池管理", "太阳能充电": "电池管理",
	"降压": "DC-DC电源芯片", "升压": "DC-DC电源芯片", "dcdc": "DC-DC电源芯片", "dc-dc": "DC-DC电源芯片",
	// 通信
	"cat1": "2G/3G/4G/5G模块", "cat.1": "2G/3G/4G/5G模块", "lte": "2G/3G/4G/5G模块", "蜂窝": "2G/3G/4G/5G模块",
	// 计时
	"rtc": "实时时钟(RTC)", "时间戳": "实时时钟(RTC)",
}

// mapAlias 返回实际用于匹配的分类名（命中别名则映射，否则原样）。
func mapAlias(match string) string {
	if m, ok := catalogAliases[strings.ToLower(strings.TrimSpace(match))]; ok {
		return m
	}
	return match
}

// filterCatalogTree 过滤分类树：保留「自身名含词」的节点及其完整子树，
// 以及「后代有命中」的祖先节点（仅挂过滤后的后代）。用于让 --match 对 JSON 也生效。
func filterCatalogTree(nodes []CatalogNode, word string) []CatalogNode {
	var out []CatalogNode
	for _, n := range nodes {
		if strings.Contains(n.CatalogName, word) {
			out = append(out, n) // 自身命中：保留整棵子树
			continue
		}
		if sub := filterCatalogTree(n.SonList, word); len(sub) > 0 {
			nn := n
			nn.SonList = sub
			out = append(out, nn)
		}
	}
	return out
}

// cmdCatalogs 打印分类树。
func cmdCatalogs(ctx context.Context, c *Client, f flags) int {
	tree, err := c.Catalogs(ctx)
	if err != nil {
		return failErr(err)
	}

	word := ""
	if f.match != "" {
		word = mapAlias(f.match)
	}

	if f.json {
		out := tree
		if word != "" {
			out = filterCatalogTree(tree, word)
		}
		if f.leaf {
			out = leafOnlyTree(out)
		}
		if len(out) == 0 {
			fmt.Fprintf(os.Stderr, "未找到匹配 %q 的分类（试试其他关键词或 catalogs --match 子串）\n", f.match)
			return 2
		}
		emitJSON(out)
		return 0
	}

	var print func(nodes []CatalogNode, path []string, depth int)
	matchedAny := false
	print = func(nodes []CatalogNode, path []string, depth int) {
		for _, n := range nodes {
			isLeaf := len(n.SonList) == 0
			matched := word == "" || strings.Contains(n.CatalogName, word)
			if matched && (!f.leaf || (isLeaf && n.Count > 0)) {
				matchedAny = true
				pad := strings.Repeat("  ", depth)
				tag := ""
				if isLeaf {
					tag = " 【叶子·可作 --catalog】"
				}
				fmt.Printf("%s%s (id=%d, %d)%s\n", pad, n.CatalogName, n.CatalogID, n.Count, tag)
			}
			print(n.SonList, append(path, n.CatalogName), depth+1)
		}
	}
	print(tree, nil, 0)
	if word != "" && !matchedAny {
		fmt.Fprintf(os.Stderr, "未找到匹配 %q 的分类\n", f.match)
		return 2
	}
	return 0
}

// leafOnlyTree 只保留 count>0 的叶子（及悬挂它们的祖先），用于 --leaf 的 JSON 输出。
func leafOnlyTree(nodes []CatalogNode) []CatalogNode {
	var out []CatalogNode
	for _, n := range nodes {
		if len(n.SonList) == 0 {
			if n.Count > 0 {
				out = append(out, n)
			}
			continue
		}
		if sub := leafOnlyTree(n.SonList); len(sub) > 0 {
			nn := n
			nn.SonList = sub
			out = append(out, nn)
		}
	}
	return out
}

// cmdResolve 解析型号 → 全部候选 C 号（同型号不同品牌/封装/包装）。
func cmdResolve(ctx context.Context, c *Client, query string, f flags) int {
	if query == "" {
		fmt.Fprintln(os.Stderr, "用法: lcsc-cli resolve <型号|C编号> [--all] [--json]")
		return 1
	}
	// C 编号直接给结果
	if reCcode.MatchString(strings.TrimSpace(query)) {
		code := normalizeCode(query)
		items, err := c.Search(ctx, code, 1, 10, 0, false)
		if err != nil {
			return failErr(err)
		}
		if pickExact(items, code) == nil {
			return failEmpty()
		}
		rows, err := enrichSearch(ctx, c, code, items, f)
		if err != nil {
			return failErr(err)
		}
		return outputResolve(code, rows, f, true)
	}

	items, err := c.Search(ctx, query, 1, f.limit, f.sort, !f.preorder)
	if err != nil {
		return failErr(err)
	}
	if len(items) == 0 {
		if !f.preorder {
			promptPreorder(ctx, c, query, f)
		}
		return failEmpty()
	}
	rows, err := enrichSearch(ctx, c, query, items, f)
	if err != nil {
		return failErr(err)
	}

	// 默认只保留与查询型号完全一致的（消歧）；--all 保留全部模糊匹配
	var matched []searchRow
	exact := false
	for _, r := range rows {
		if strings.EqualFold(strings.TrimSpace(r.Model), strings.TrimSpace(query)) {
			exact = true
			break
		}
	}
	for _, r := range rows {
		if f.all || strings.EqualFold(strings.TrimSpace(r.Model), strings.TrimSpace(query)) {
			matched = append(matched, r)
		}
	}
	if len(matched) == 0 {
		fmt.Fprintf(os.Stderr, "提示: 没有型号精确等于 %q 的料，显示模糊匹配结果（共 %d 条）\n", query, len(rows))
		matched = rows
		exact = false
	}
	sortByStockDesc(matched)
	return outputResolve(query, matched, f, exact)
}

func outputResolve(query string, rows []searchRow, f flags, exact bool) int {
	if len(rows) == 0 {
		return failEmpty()
	}
	if f.json {
		emitJSON(map[string]interface{}{
			"query": query, "count": len(rows), "exactMatch": exact, "candidates": rows,
		})
		return 0
	}
	if !exact {
		fmt.Printf("%s：%d 个候选 C 号（模糊匹配，无完全同名型号）\n", query, len(rows))
	} else {
		fmt.Printf("%s：%d 个候选 C 号\n", query, len(rows))
	}
	printSearchRows(rows)
	return 0
}
