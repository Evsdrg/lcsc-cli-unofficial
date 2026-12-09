package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Cache 是基于单 JSON 文件的简单磁盘缓存，对 Client.get 透明。
// 价格/库存类短 TTL，详情/分类类长 TTL。可用 LCSC_NO_CACHE=1 禁用，
// LCSC_CACHE_TTL（分钟）覆盖默认价格库存 TTL。
type Cache struct {
	mu      sync.Mutex
	path    string
	enabled bool
	data    map[string]cacheEntry
	dirty   bool
}

type cacheEntry struct {
	Exp  int64           `json:"exp"`
	Body json.RawMessage `json:"body"`
}

func cacheDir() string {
	if d := os.Getenv("XDG_CACHE_HOME"); d != "" {
		return filepath.Join(d, "lcsc-cli")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".cache", "lcsc-cli")
}

// ttlFor 根据接口路径决定缓存时长。
func ttlFor(rawurl string) time.Duration {
	min := 10 * time.Minute // 价格/库存默认 10 分钟
	switch {
	case contains(rawurl, "/catalog/brand/list"):
		return 7 * 24 * time.Hour
	case contains(rawurl, "/phone/p/"): // 详情
		return 24 * time.Hour
	case contains(rawurl, "/product/list"), contains(rawurl, "/product/search"):
		if v := os.Getenv("LCSC_CACHE_TTL"); v != "" {
			if m, err := time.ParseDuration(v + "m"); err == nil {
				return m
			}
		}
		return min
	}
	return 10 * time.Minute
}

func NewCache() *Cache {
	c := &Cache{path: filepath.Join(cacheDir(), "cache.json"), enabled: os.Getenv("LCSC_NO_CACHE") == ""}
	c.load()
	return c
}

func (c *Cache) load() {
	c.data = map[string]cacheEntry{}
	b, err := os.ReadFile(c.path)
	if err != nil {
		return
	}
	_ = json.Unmarshal(b, &c.data)
}

func (c *Cache) flush() {
	if !c.dirty || !c.enabled {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	// 清理过期项，控制体积
	now := time.Now().Unix()
	for k, v := range c.data {
		if v.Exp < now {
			delete(c.data, k)
		}
	}
	_ = os.MkdirAll(filepath.Dir(c.path), 0o755)
	b, _ := json.Marshal(c.data)
	tmp := c.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err == nil {
		_ = os.Rename(tmp, c.path)
	}
	c.dirty = false
}

func cacheKey(rawurl string, body []byte) string {
	h := sha256.Sum256(append([]byte(rawurl), body...))
	return hex.EncodeToString(h[:16])
}

// Get 命中返回 body。
func (c *Cache) Get(key string) ([]byte, bool) {
	if !c.enabled {
		return nil, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.data[key]
	if !ok || e.Exp < time.Now().Unix() {
		return nil, false
	}
	return e.Body, true
}

// Set 写入缓存。
func (c *Cache) Set(key string, body []byte, ttl time.Duration) {
	if !c.enabled {
		return
	}
	c.mu.Lock()
	c.data[key] = cacheEntry{Exp: time.Now().Add(ttl).Unix(), Body: append([]byte(nil), body...)}
	c.dirty = true
	c.mu.Unlock()
}

// Stats 返回缓存条目数与文件路径。
func (c *Cache) Stats() (int, string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.data), c.path
}

// Clear 清空缓存文件。
func (c *Cache) Clear() error {
	c.mu.Lock()
	c.data = map[string]cacheEntry{}
	c.dirty = true
	c.mu.Unlock()
	return os.Remove(c.path)
}

func contains(s, sub string) bool { return len(s) >= len(sub) && indexOf(s, sub) >= 0 }
func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
