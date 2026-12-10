package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	hostSearch   = "https://so.szlcsc.com"
	hostItem     = "https://item.szlcsc.com"
	hostList     = "https://list.szlcsc.com"
	hostICSearch = "https://icsearch.szlcsc.com"
	hostPassport = "https://passport.jlc.com"

	mobileUA = "Mozilla/5.0 (iPhone; CPU iPhone OS 18_1_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Mobile/15E148 Html5Plus/1.0 (Immersed/20) uni-app"
)

// Client 封装立创商城移动端只读接口，带 SQLite 缓存/归档与登录态 Cookie。
type Client struct {
	http    *http.Client
	UA      string
	store   *Store
	cookies *CookieStore
	// loginHeaders 由外部（登录会话）注入，附加到业务请求。
	loginHeaders map[string]string
	// warnedOnce 记录本次进程是否已提醒过过期（并发安全），避免重复刷屏。
	warnMu     sync.Mutex
	warnedOnce bool
}

func NewClient(cfg Config) *Client {
	return &Client{
		http:    &http.Client{Timeout: 20 * time.Second},
		UA:      mobileUA,
		store:   OpenStore(cfg),
		cookies: NewCookieStore(),
	}
}

func (c *Client) Close() { c.store.Close() }

// apiResponse 是立创接口的通用外层：{code,msg,result}。
type apiResponse[T any] struct {
	Code   int    `json:"code"`
	Msg    string `json:"msg"`
	Result T      `json:"result"`
}

// do 执行请求，非 200 视为错误。
func (c *Client) do(ctx context.Context, method, rawurl string, params url.Values, body []byte, extraHeaders map[string]string) ([]byte, error) {
	respBody, status, err := c.doRaw(ctx, method, rawurl, params, body, extraHeaders)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d: %s", status, snippet(respBody))
	}
	return respBody, nil
}

// doRaw executes requests that only require HTTP status validation for caching.
func (c *Client) doRaw(ctx context.Context, method, rawURL string, params url.Values, body []byte, headers map[string]string) ([]byte, int, error) {
	return c.request(ctx, method, rawURL, params, body, headers, nil)
}

// request validates both cached and fetched bodies before they can be returned as successful data.
func (c *Client) request(ctx context.Context, method, rawURL string, params url.Values, body []byte, headers map[string]string, validate func([]byte) error) ([]byte, int, error) {
	u := rawURL
	if len(params) > 0 {
		u += "?" + params.Encode()
	}
	var key string
	var stale CacheEntry
	var haveStale bool
	if method == http.MethodGet && c.store.Enabled() {
		key = cacheKey(u)
		if entry, ok := c.store.Get(key); ok && (validate == nil || validate(entry.Body) == nil) {
			if entry.ExpiresAt > time.Now().Unix() {
				return entry.Body, http.StatusOK, nil
			}
			if c.store.staleMode != "revalidate" {
				c.warnStale(key, entry.FetchedAt)
				return entry.Body, http.StatusOK, nil
			}
			stale, haveStale = entry, true
		}
	}
	data, status, err := c.fetchWithRetry(ctx, method, u, body, headers)
	if err == nil && status == http.StatusOK && validate != nil {
		err = validate(data)
	}
	if err == nil && status == http.StatusOK {
		if key != "" {
			c.store.Put(key, data, ttlFor(u, c.store.ttl))
		}
		return data, status, nil
	}
	if haveStale && ctx.Err() == nil {
		c.warnStale(key, stale.FetchedAt)
		return stale.Body, http.StatusOK, nil
	}
	return data, status, err
}

// fetch 实际发出 HTTP 请求（含 UA/Cookie/登录头），并更新 Cookie。
func (c *Client) fetch(ctx context.Context, method, u string, body []byte, extraHeaders map[string]string) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, method, u, bytes.NewReader(body))
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("User-Agent", c.UA)
	req.Header.Set("X-Lc-Source", "Ios")
	req.Header.Set("Accept", "*/*")
	req.Header.Set("Accept-Language", "zh-CN,zh-Hans;q=0.9")
	req.Header.Set("Origin", "https://m.szlcsc.com")
	req.Header.Set("Referer", "https://m.szlcsc.com/")
	if len(body) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range extraHeaders {
		req.Header.Set(k, v)
	}
	for k, v := range c.loginHeaders {
		req.Header.Set(k, v)
	}
	if ck := c.cookies.header(hostOf(u)); ck != "" {
		req.Header.Set("Cookie", ck)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("请求失败: %w", err)
	}
	defer resp.Body.Close()
	respBody, err := readResponseBody(resp.Body, 8<<20)
	if err != nil {
		return nil, resp.StatusCode, err
	}
	if c.cookies.update(hostOf(u), resp.Cookies()) {
		_ = c.cookies.save()
	}
	return respBody, resp.StatusCode, nil
}

// fetchWithRetry 对 GET 请求做有限重试（网络错误或 5xx，指数退避）。
func (c *Client) fetchWithRetry(ctx context.Context, method, u string, body []byte, extraHeaders map[string]string) ([]byte, int, error) {
	if method != http.MethodGet {
		return c.fetch(ctx, method, u, body, extraHeaders)
	}
	var lastBody []byte
	var lastStatus int
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			d := time.Duration(attempt) * 300 * time.Millisecond
			select {
			case <-ctx.Done():
				return nil, 0, ctx.Err()
			case <-time.After(d):
			}
		}
		b, status, err := c.fetch(ctx, method, u, body, extraHeaders)
		if errors.Is(err, errBodyTooLarge) || (err == nil && status < 500) {
			return b, status, nil
		}
		lastBody, lastStatus, lastErr = b, status, err
	}
	if lastErr != nil {
		return nil, lastStatus, lastErr
	}
	return lastBody, lastStatus, nil
}

// warnStale 在 stderr 提示缓存过期（不污染 --json 的 stdout）。每次进程只提醒一次，避免刷屏。
func (c *Client) warnStale(_ string, fetchedAt int64) {
	c.warnMu.Lock()
	if c.warnedOnce {
		c.warnMu.Unlock()
		return
	}
	c.warnedOnce = true
	c.warnMu.Unlock()
	age := time.Since(time.Unix(fetchedAt, 0))
	fmt.Fprintf(os.Stderr, "⚠ 数据已过期（缓存于 %s 前），建议拉新数据：lcsc-cli config set stale_mode revalidate 或 lcsc-cli cache clear\n", humanDur(age))
}

// getJSON only publishes a decoded result after JSON and business status validation.
func getJSON[T any](ctx context.Context, c *Client, rawURL string, params url.Values) (T, error) {
	var result T
	validate := func(body []byte) error {
		var response apiResponse[T]
		if err := json.Unmarshal(body, &response); err != nil {
			return fmt.Errorf("解析响应失败: %w", err)
		}
		if response.Code != 200 {
			return fmt.Errorf("接口返回 code=%d msg=%q", response.Code, response.Msg)
		}
		result = response.Result
		return nil
	}
	body, status, err := c.request(ctx, http.MethodGet, rawURL, params, nil, nil, validate)
	if err != nil {
		return result, err
	}
	if status != http.StatusOK {
		return result, fmt.Errorf("HTTP %d: %s", status, snippet(body))
	}
	return result, nil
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

// ListQuery 是列表/筛选查询的全部条件。
type ListQuery struct {
	Catalog   int64
	Keyword   string
	Page      int
	PageSize  int
	Sort      int
	InStock   bool
	Brands    []string // 品牌ID
	Standards []string // 封装
	Arranges  []string // 包装
	Params    []string // 形如 "ARM Cortex-M3@param_13056"，多个用 $ 连接
	PriceMin  float64
	PriceMax  float64

	// WantFacets controls local decoding. It does not change the request or cache key.
	WantFacets bool
}

func (q ListQuery) values() url.Values {
	p := url.Values{}
	p.Set("catalog", itoa64(q.Catalog))
	p.Set("keyword", q.Keyword)
	p.Set("currPage", itoa(q.Page))
	p.Set("pageSize", itoa(q.PageSize))
	p.Set("sort", itoa(q.Sort))
	p.Set("stock", boolStr(q.InStock))
	if len(q.Brands) > 0 {
		p.Set("brand", strings.Join(q.Brands, "$"))
	}
	if len(q.Standards) > 0 {
		p.Set("standard", strings.Join(q.Standards, "$"))
	}
	if len(q.Arranges) > 0 {
		p.Set("arrange", strings.Join(q.Arranges, "$"))
	}
	if len(q.Params) > 0 {
		p.Set("param", strings.Join(q.Params, "$"))
	}
	if q.PriceMin > 0 {
		p.Set("queryBeginPrice", ftoa(q.PriceMin))
	}
	if q.PriceMax > 0 {
		p.Set("queryEndPrice", ftoa(q.PriceMax))
	}
	return p
}

// List 执行列表/筛选查询，返回产品与聚合筛选面。
func (c *Client) List(ctx context.Context, q ListQuery) ([]Product, *Facets, error) {
	if q.Page == 0 {
		q.Page = 1
	}
	if q.PageSize == 0 {
		q.PageSize = 30
	}
	params := q.values()
	if !q.WantFacets {
		r, err := getJSON[listSummary](ctx, c, hostList+listPath, params)
		if err != nil {
			return nil, nil, err
		}
		return r.ProductList, &Facets{Total: r.Total}, nil
	}
	r, err := getJSON[listResult](ctx, c, hostList+listPath, params)
	if err != nil {
		return nil, nil, err
	}
	f := &Facets{Total: r.Total, Brands: r.GroupBrand, Standards: r.GroupStd, Arranges: r.GroupArr, Params: r.ParamList}
	return r.ProductList, f, nil
}

// ListByCatalog 兼容旧调用（无筛选）。
func (c *Client) ListByCatalog(ctx context.Context, catalog int64, keyword string, page, pageSize, sort int, inStock bool) ([]Product, error) {
	prods, _, err := c.List(ctx, ListQuery{Catalog: catalog, Keyword: keyword, Page: page, PageSize: pageSize, Sort: sort, InStock: inStock})
	return prods, err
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

// Catalogs 返回完整分类树。
func (c *Client) Catalogs(ctx context.Context) ([]CatalogNode, error) {
	r, err := getJSON[catalogBrandResult](ctx, c, hostSearch+"/phone/p/catalog/brand/list", nil)
	if err != nil {
		return nil, err
	}
	return r.CatalogList, nil
}

// LoginStatus 通过 passport 校验登录态；返回是否已登录及用户信息。
func (c *Client) LoginStatus(ctx context.Context) (bool, map[string]interface{}, error) {
	body := []byte(`{"appId":"LC_PUB"}`)
	respBody, status, err := c.doRaw(ctx, http.MethodPost, hostPassport+"/api/cas/sso/get-user-info", nil, body,
		map[string]string{"Origin": "https://passport.jlc.com", "Referer": "https://passport.jlc.com/"})
	if err != nil {
		return false, nil, err
	}
	var wrap struct {
		Success bool                   `json:"success"`
		Code    int                    `json:"code"`
		Data    map[string]interface{} `json:"data"`
		Message string                 `json:"message"`
	}
	if err := json.Unmarshal(respBody, &wrap); err != nil {
		return false, nil, err
	}
	if status == http.StatusOK && wrap.Success && wrap.Code == 200 {
		return true, wrap.Data, nil
	}
	return false, nil, nil
}

func hostOf(rawurl string) string {
	u, err := url.Parse(rawurl)
	if err != nil {
		return ""
	}
	return u.Hostname()
}

func snippet(b []byte) string {
	s := strings.TrimSpace(string(b))
	if len(s) > 200 {
		return s[:200] + "…"
	}
	return s
}

// cacheKey 由 URL 计算缓存键。
// 注意：不能剔除 pageSize——否则 limit=10 的缓存会被 limit=30 的请求命中，返回不足的数据。
func cacheKey(u string) string {
	h := sha256.Sum256([]byte(u))
	return hex.EncodeToString(h[:16])
}

// ttlFor 按接口类型决定缓存时长。价格/库存用 priceTTL（默认 24h）。
func ttlFor(rawurl string, priceTTL time.Duration) time.Duration {
	switch {
	case strings.Contains(rawurl, "/catalog/brand/list"):
		return 7 * 24 * time.Hour
	case strings.Contains(rawurl, "/product/list"), strings.Contains(rawurl, "/product/search"):
		return priceTTL // 价格/库存
	case strings.Contains(rawurl, "item.szlcsc.com/phone/p/"):
		return 24 * time.Hour // 详情
	}
	return priceTTL
}

func humanDur(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%d 秒", int(d.Seconds()))
	}
	if d < time.Hour {
		return fmt.Sprintf("%d 分钟", int(d.Minutes()))
	}
	if d < 24*time.Hour {
		return fmt.Sprintf("%.1f 小时", d.Hours())
	}
	return fmt.Sprintf("%.1f 天", d.Hours()/24)
}
