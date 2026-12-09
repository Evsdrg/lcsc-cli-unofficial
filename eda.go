package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const easyedaAPI = "https://easyeda.com/api/products/%s/components?version=6.5.42"

// EDAData 是 EasyEDA 组件解析后的结构化数据。
type EDAData struct {
	Code      string          `json:"code"`
	Title     string          `json:"title"`
	Package   string          `json:"package"`
	Model3D   string          `json:"model3d"`
	Thumb     string          `json:"thumb"`
	Symbol    json.RawMessage `json:"symbol"`    // 原理图符号 JSON
	Footprint json.RawMessage `json:"footprint"` // 封装 JSON
	Szlcsc    struct {
		Number string  `json:"number"`
		Price  float64 `json:"price"`
		Stock  int     `json:"stock"`
		URL    string  `json:"url"`
	} `json:"szlcsc"`
}

type easyedaRaw struct {
	Success bool   `json:"success"`
	Code    int    `json:"code"`
	Message string `json:"message"`
	Result  struct {
		UUID    string          `json:"uuid"`
		Title   string          `json:"title"`
		DataStr json.RawMessage `json:"dataStr"`
		Thumb   string          `json:"thumb"`
		Szlcsc  struct {
			Number string  `json:"number"`
			Price  float64 `json:"price"`
			Stock  int     `json:"stock"`
			URL    string  `json:"url"`
		} `json:"szlcsc"`
		PackageDetail struct {
			Title   string          `json:"title"`
			DataStr json.RawMessage `json:"dataStr"`
		} `json:"packageDetail"`
	} `json:"result"`
}

// FetchEDA 拉取 EasyEDA 组件（符号 + 封装）。C 号不存在或未收录返回 error。
func (c *Client) FetchEDA(ctx context.Context, code string) (*EDAData, error) {
	u := fmt.Sprintf(easyedaAPI, code)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0 Safari/537.36")
	cl := &http.Client{Timeout: 25 * time.Second}
	resp, err := cl.Do(req)
	if err != nil {
		return nil, fmt.Errorf("请求 EasyEDA 失败: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	var raw easyedaRaw
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("解析 EasyEDA 响应失败: %w", err)
	}
	if !raw.Success {
		msg := raw.Message
		if msg == "" {
			msg = fmt.Sprintf("code=%d", raw.Code)
		}
		return nil, fmt.Errorf("EasyEDA 未收录该料: %s", msg)
	}
	d := &EDAData{
		Code: code, Title: raw.Result.Title, Thumb: raw.Result.Thumb,
		Symbol: raw.Result.DataStr, Footprint: raw.Result.PackageDetail.DataStr,
	}
	d.Package = raw.Result.PackageDetail.Title
	d.Szlcsc.Number = raw.Result.Szlcsc.Number
	d.Szlcsc.Price = raw.Result.Szlcsc.Price
	d.Szlcsc.Stock = raw.Result.Szlcsc.Stock
	d.Szlcsc.URL = raw.Result.Szlcsc.URL
	// 从封装 dataStr 提取 3DModel 名
	d.Model3D = extract3DModel(raw.Result.PackageDetail.DataStr)
	return d, nil
}

// extract3DModel 从封装 JSON 里取 head.c_para["3DModel"]。
func extract3DModel(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var m map[string]interface{}
	if json.Unmarshal(raw, &m) != nil {
		return ""
	}
	head, _ := m["head"].(map[string]interface{})
	if head == nil {
		return ""
	}
	para, _ := head["c_para"].(map[string]interface{})
	if para == nil {
		return ""
	}
	if v, ok := para["3DModel"].(string); ok {
		return v
	}
	return ""
}

// cmdEDA 处理 eda 子命令：导出符号/封装 JSON。
func cmdEDA(ctx context.Context, c *Client, query string, f flags) int {
	if query == "" {
		fmt.Fprintln(os.Stderr, "用法: lcsc-cli eda <C编号> [--what symbol|footprint|both] [--out 目录] [--json]")
		return 1
	}
	code := strings.ToUpper(strings.TrimSpace(query))
	if !reCcode.MatchString(code) {
		// 型号入口：先解析
		c2, _, _, err := resolveRef(ctx, c, query)
		if err != nil {
			return failErr(err)
		}
		code = c2
	}
	d, err := c.FetchEDA(ctx, code)
	if err != nil {
		return failErr(err)
	}
	what := f.what
	if what == "" {
		what = "both"
	}
	if f.json {
		out := map[string]interface{}{
			"code": d.Code, "title": d.Title, "package": d.Package,
			"model3d": d.Model3D, "thumb": d.Thumb, "szlcsc": d.Szlcsc,
		}
		if what == "symbol" || what == "both" {
			out["symbol"] = d.Symbol
		}
		if what == "footprint" || what == "both" {
			out["footprint"] = d.Footprint
		}
		emitJSON(out)
		return 0
	}

	dir := f.out
	if dir == "" {
		dir = "."
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return failErr(err)
	}
	fmt.Printf("%s  %s\n  封装: %s   3D: %s\n", d.Code, d.Title, d.Package, d.Model3D)
	var written []string
	if what == "symbol" || what == "both" {
		if len(d.Symbol) > 0 {
			p := filepath.Join(dir, d.Code+"_symbol.json")
			_ = os.WriteFile(p, d.Symbol, 0o644)
			written = append(written, p)
		}
	}
	if what == "footprint" || what == "both" {
		if len(d.Footprint) > 0 {
			p := filepath.Join(dir, d.Code+"_footprint.json")
			_ = os.WriteFile(p, d.Footprint, 0o644)
			written = append(written, p)
		}
	}
	meta, _ := json.MarshalIndent(map[string]interface{}{
		"code": d.Code, "title": d.Title, "package": d.Package, "model3d": d.Model3D,
		"thumb": d.Thumb, "szlcsc": d.Szlcsc,
	}, "", "  ")
	mp := filepath.Join(dir, d.Code+"_meta.json")
	_ = os.WriteFile(mp, meta, 0o644)
	written = append(written, mp)
	for _, p := range written {
		fi, _ := os.Stat(p)
		fmt.Printf("  ✓ %s (%d bytes)\n", p, fi.Size())
	}
	return 0
}
