package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// newTestClient 构造一个指向临时目录、可注入 ttl/stale 的 Client。
func newTestClient(t *testing.T, cfg Config) *Client {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	c := &Client{
		http:    &http.Client{Timeout: 5 * time.Second},
		UA:      "test",
		store:   OpenStore(cfg),
		cookies: NewCookieStore(),
	}
	t.Cleanup(c.Close)
	return c
}

// countingServer 返回固定 body 并统计被请求次数。
func countingServer(t *testing.T, body string) (*httptest.Server, *int32) {
	t.Helper()
	var n int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&n, 1)
		fmt.Fprint(w, body)
	}))
	t.Cleanup(ts.Close)
	return ts, &n
}

func TestDoRawCacheHit(t *testing.T) {
	c := newTestClient(t, Config{ArchiveEnabled: true, StaleMode: "serve-stale", TTLHours: 1})
	ts, count := countingServer(t, `{"ok":1}`)

	ctx := context.Background()
	b1, st1, err := c.doRaw(ctx, http.MethodGet, ts.URL+"/x", nil, nil, nil)
	if err != nil || st1 != 200 || string(b1) != `{"ok":1}` {
		t.Fatalf("首次请求: b=%q st=%d err=%v", b1, st1, err)
	}
	// 第二次应命中缓存，不再打 server
	b2, _, err := c.doRaw(ctx, http.MethodGet, ts.URL+"/x", nil, nil, nil)
	if err != nil || string(b2) != `{"ok":1}` {
		t.Fatalf("缓存命中: b=%q err=%v", b2, err)
	}
	if got := atomic.LoadInt32(count); got != 1 {
		t.Fatalf("应只请求 1 次, got %d", got)
	}
}

func TestDoRawServeStale(t *testing.T) {
	c := newTestClient(t, Config{ArchiveEnabled: true, StaleMode: "serve-stale", TTLHours: 1})
	ts, count := countingServer(t, "FRESH")
	url := ts.URL + "/x"

	// 预置一个过期缓存项
	c.store.Put(cacheKey(url), []byte("STALE"), -time.Second)

	b, st, err := c.doRaw(context.Background(), http.MethodGet, url, nil, nil, nil)
	if err != nil || st != 200 {
		t.Fatalf("st=%d err=%v", st, err)
	}
	if string(b) != "STALE" {
		t.Fatalf("serve-stale 应返回旧数据, got %q", b)
	}
	if got := atomic.LoadInt32(count); got != 0 {
		t.Fatalf("serve-stale 不应请求 server, got %d", got)
	}
}

func TestDoRawRevalidate(t *testing.T) {
	c := newTestClient(t, Config{ArchiveEnabled: true, StaleMode: "revalidate", TTLHours: 1})
	ts, count := countingServer(t, "FRESH")
	url := ts.URL + "/x"
	c.store.Put(cacheKey(url), []byte("STALE"), -time.Second)

	b, st, err := c.doRaw(context.Background(), http.MethodGet, url, nil, nil, nil)
	if err != nil || st != 200 {
		t.Fatalf("st=%d err=%v", st, err)
	}
	if string(b) != "FRESH" {
		t.Fatalf("revalidate 应拉新, got %q", b)
	}
	if got := atomic.LoadInt32(count); got != 1 {
		t.Fatalf("revalidate 应请求 1 次, got %d", got)
	}
}

func TestDoRawNon200NotCached(t *testing.T) {
	c := newTestClient(t, Config{ArchiveEnabled: true, StaleMode: "serve-stale", TTLHours: 1})
	var n int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&n, 1)
		w.WriteHeader(500)
		fmt.Fprint(w, "err")
	}))
	t.Cleanup(ts.Close)

	if _, err := c.do(context.Background(), http.MethodGet, ts.URL+"/x", nil, nil, nil); err == nil {
		t.Fatal("500 应返回错误")
	}
	first := atomic.LoadInt32(&n)
	if first != 3 {
		t.Fatalf("500 应重试共 3 次, got %d", first)
	}
	// 再请求一次仍打 server（未被缓存）
	_, _ = c.do(context.Background(), http.MethodGet, ts.URL+"/x", nil, nil, nil)
	if got := atomic.LoadInt32(&n); got != first+3 {
		t.Fatalf("非 200 不应缓存，应再重试 3 次，got %d", got)
	}
}

func TestRateLimitResponseIsNotRetried(t *testing.T) {
	c := newTestClient(t, Config{})
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		w.Header().Set("Retry-After", "10")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	t.Cleanup(srv.Close)
	_, status, err := c.doRaw(context.Background(), http.MethodGet, srv.URL, nil, nil, nil)
	if err != nil || status != http.StatusTooManyRequests || requests.Load() != 1 {
		t.Fatalf("status = %d, err = %v, requests = %d", status, err, requests.Load())
	}
}

func TestDoRawConcurrent(t *testing.T) {
	c := newTestClient(t, Config{ArchiveEnabled: true, StaleMode: "serve-stale", TTLHours: 1})
	ts, _ := countingServer(t, "ok")
	ctx := context.Background()

	var wg sync.WaitGroup
	for i := 0; i < 40; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			url := fmt.Sprintf("%s/p%d", ts.URL, i%5) // 5 个不同 URL，制造并发写缓存
			if _, _, err := c.doRaw(ctx, http.MethodGet, url, nil, nil, nil); err != nil {
				t.Errorf("并发请求失败: %v", err)
			}
		}(i)
	}
	wg.Wait()
}

func TestParallelFor(t *testing.T) {
	n := 100
	out := make([]int, n)
	parallelFor(context.Background(), n, 8, func(i int) { out[i] = i * 2 })
	for i := 0; i < n; i++ {
		if out[i] != i*2 {
			t.Fatalf("out[%d]=%d want %d", i, out[i], i*2)
		}
	}
}
