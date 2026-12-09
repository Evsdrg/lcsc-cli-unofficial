package main

import (
	"net/http"
	"testing"
)

func TestCookieHeaderAndUpdate(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	s := NewCookieStore()

	// 空
	if h := s.header("so.szlcsc.com"); h != "" {
		t.Fatalf("空 header=%q", h)
	}

	// update 吸收 set-cookie
	changed := s.update("so.szlcsc.com", []*http.Cookie{
		{Name: "JSESSIONID", Value: "abc", Domain: "so.szlcsc.com"},
		{Name: "acw_tc", Value: "xyz", Domain: ".szlcsc.com"},
	})
	if !changed {
		t.Fatal("应报告变更")
	}
	h := s.header("so.szlcsc.com")
	if h == "" {
		t.Fatal("header 不应为空")
	}
	// 子域 cookie 也应带上（domain .szlcsc.com 匹配 so.szlcsc.com）
	if !containsStr(h, "JSESSIONID=abc") || !containsStr(h, "acw_tc=xyz") {
		t.Fatalf("header=%q", h)
	}

	// 其他域不应带 szlcsc 的 cookie
	if h2 := s.header("passport.jlc.com"); containsStr(h2, "JSESSIONID") {
		t.Fatalf("跨域泄漏: %q", h2)
	}
}

func TestCookieUpdateDelete(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	s := NewCookieStore()
	s.update("x.com", []*http.Cookie{{Name: "a", Value: "1", Domain: "x.com"}})
	// MaxAge<0 删除
	s.update("x.com", []*http.Cookie{{Name: "a", Value: "", Domain: "x.com", MaxAge: -1}})
	if h := s.header("x.com"); containsStr(h, "a=1") {
		t.Fatalf("删除失败: %q", h)
	}
}

func TestCookieSaveLoad(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	s := NewCookieStore()
	s.update("so.szlcsc.com", []*http.Cookie{{Name: "t", Value: "v", Domain: "so.szlcsc.com"}})
	if err := s.save(); err != nil {
		t.Fatalf("save: %v", err)
	}
	s2 := NewCookieStore()
	if h := s2.header("so.szlcsc.com"); !containsStr(h, "t=v") {
		t.Fatalf("重新加载失败: %q", h)
	}
}

func TestCookieSummaryAndClear(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	s := NewCookieStore()
	s.update("a.com", []*http.Cookie{{Name: "n1", Value: "v", Domain: "a.com"}})
	sum := s.Summary()
	if names, ok := sum["a.com"]; !ok || len(names) != 1 || names[0] != "n1" {
		t.Fatalf("summary=%v", sum)
	}
	if err := s.Clear(); err != nil {
		t.Fatalf("clear: %v", err)
	}
	if len(s.Summary()) != 0 {
		t.Fatal("clear 后应空")
	}
}

func containsStr(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
