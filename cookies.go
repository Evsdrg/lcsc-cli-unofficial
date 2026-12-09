package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// CookieStore 是跨进程持久化的 Cookie 存储，用于复用登录态。
// 数据以 {domain: {name: value}} 形式存于 ~/.config/lcsc-cli/cookies.json。
type CookieStore struct {
	mu   sync.Mutex
	path string
	data map[string]map[string]string
}

func configDir() string {
	if d := os.Getenv("XDG_CONFIG_HOME"); d != "" {
		return filepath.Join(d, "lcsc-cli")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "lcsc-cli")
}

func NewCookieStore() *CookieStore {
	s := &CookieStore{path: filepath.Join(configDir(), "cookies.json"), data: map[string]map[string]string{}}
	b, err := os.ReadFile(s.path)
	if err == nil {
		_ = json.Unmarshal(b, &s.data)
	}
	return s
}

// header 构造发往 host 的 Cookie 头（含域后缀匹配）。
func (s *CookieStore) header(host string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var parts []string
	for domain, kv := range s.data {
		if domainMatches(host, domain) {
			for k, v := range kv {
				parts = append(parts, k+"="+v)
			}
		}
	}
	sort.Strings(parts)
	return strings.Join(parts, "; ")
}

// update 吸收响应 Set-Cookie。
func (s *CookieStore) update(host string, setCookies []*http.Cookie) bool {
	if len(setCookies) == 0 {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	changed := false
	for _, c := range setCookies {
		domain := c.Domain
		if domain == "" {
			domain = host
		}
		domain = strings.TrimPrefix(domain, ".")
		if s.data[domain] == nil {
			s.data[domain] = map[string]string{}
		}
		if c.MaxAge < 0 { // 删除
			delete(s.data[domain], c.Name)
			changed = true
			continue
		}
		if s.data[domain][c.Name] != c.Value {
			s.data[domain][c.Name] = c.Value
			changed = true
		}
	}
	return changed
}

func (s *CookieStore) save() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(s.data, "", "  ")
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// Summary 返回每个域下的 cookie 名称（值脱敏），用于 status 展示。
func (s *CookieStore) Summary() map[string][]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string][]string{}
	for d, kv := range s.data {
		names := make([]string, 0, len(kv))
		for k := range kv {
			names = append(names, k)
		}
		sort.Strings(names)
		out[d] = names
	}
	return out
}

func (s *CookieStore) Clear() error {
	s.mu.Lock()
	s.data = map[string]map[string]string{}
	s.mu.Unlock()
	if err := os.Remove(s.path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func domainMatches(host, domain string) bool {
	if host == domain {
		return true
	}
	return strings.HasSuffix(host, "."+domain)
}
