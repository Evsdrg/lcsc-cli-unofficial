package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	hostSearch   = "https://so.szlcsc.com"
	hostItem     = "https://item.szlcsc.com"
	hostList     = "https://list.szlcsc.com"
	hostICSearch = "https://icsearch.szlcsc.com"

	mobileUA = "Mozilla/5.0 (iPhone; CPU iPhone OS 18_1_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Mobile/15E148 Html5Plus/1.0 (Immersed/20) uni-app"
)

// Client 封装立创商城移动端只读接口。
type Client struct {
	http *http.Client
	UA   string
}

func NewClient() *Client {
	return &Client{
		http: &http.Client{Timeout: 20 * time.Second},
		UA:   mobileUA,
	}
}

// apiResponse 是立创接口的通用外层：{code,msg,result}。
type apiResponse[T any] struct {
	Code   int    `json:"code"`
	Msg    string `json:"msg"`
	Result T      `json:"result"`
}

func (c *Client) get(ctx context.Context, rawurl string, params url.Values) ([]byte, error) {
	u := rawurl
	if len(params) > 0 {
		u = rawurl + "?" + params.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", c.UA)
	req.Header.Set("X-Lc-Source", "Ios")
	req.Header.Set("Accept", "*/*")
	req.Header.Set("Accept-Language", "zh-CN,zh-Hans;q=0.9")
	req.Header.Set("Origin", "https://m.szlcsc.com")
	req.Header.Set("Referer", "https://m.szlcsc.com/")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("请求失败: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, snippet(body))
	}
	return body, nil
}

// getJSON 解码到 apiResponse[T] 并校验 code==200。
func getJSON[T any](ctx context.Context, c *Client, rawurl string, params url.Values) (T, error) {
	var zero T
	body, err := c.get(ctx, rawurl, params)
	if err != nil {
		return zero, err
	}
	var wrap apiResponse[T]
	if err := json.Unmarshal(body, &wrap); err != nil {
		return zero, fmt.Errorf("解析响应失败: %w (body: %s)", err, snippet(body))
	}
	if wrap.Code != 200 {
		return zero, fmt.Errorf("接口返回 code=%d msg=%q", wrap.Code, wrap.Msg)
	}
	return wrap.Result, nil
}

// Search 关键词/C编号搜索。该接口不含可靠价格库存。
func (c *Client) Search(ctx context.Context, keyword string, page, pageSize, sort int, inStock bool) ([]SearchProduct, error) {
	p := url.Values{}
	p.Set("keyword", keyword)
	p.Set("currPage", itoa(page))
	p.Set("pageSize", itoa(pageSize))
	p.Set("sort", itoa(sort))
	p.Set("stock", boolStr(inStock))
	r, err := getJSON[searchResult](ctx, c, hostSearch+"/phone/p/product/search", p)
	if err != nil {
		return nil, err
	}
	return r.ProductList, nil
}

// ListByCatalog 按分类 + 关键词查（含阶梯价与库存）。catalog 未知时传 0 会失败，
// 故调用方通常先 Search 拿到 CatalogID 再调此接口。
func (c *Client) ListByCatalog(ctx context.Context, catalog int64, keyword string, page, pageSize, sort int, inStock bool) ([]Product, error) {
	p := url.Values{}
	p.Set("catalog", itoa64(catalog))
	p.Set("keyword", keyword)
	p.Set("currPage", itoa(page))
	p.Set("pageSize", itoa(pageSize))
	p.Set("sort", itoa(sort))
	p.Set("stock", boolStr(inStock))
	r, err := getJSON[listResult](ctx, c, hostList+"/phone/p/product/list", p)
	if err != nil {
		return nil, err
	}
	return r.ProductList, nil
}

// Detail 按 productSignId 取详情。
func (c *Client) Detail(ctx context.Context, signID string) (*Detail, error) {
	r, err := getJSON[Detail](ctx, c, hostItem+"/phone/p/"+signID, nil)
	if err != nil {
		return nil, err
	}
	return &r, nil
}

// Substitute 按主型号 C 编号取替代料。
func (c *Client) Substitute(ctx context.Context, mainCode string) ([]Substitute, error) {
	p := url.Values{}
	p.Set("mainCode", mainCode)
	r, err := getJSON[subResult](ctx, c, hostICSearch+"/phone/p/sub/list", p)
	if err != nil {
		return nil, err
	}
	out := append([]Substitute{}, r.SubList.Domestic...)
	out = append(out, r.SubList.Overseas...)
	return out, nil
}

func snippet(b []byte) string {
	s := strings.TrimSpace(string(b))
	if len(s) > 200 {
		return s[:200] + "…"
	}
	return s
}
