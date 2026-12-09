package main

import (
	"testing"
	"time"
)

func TestStorePutGetStatsClear(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	s := OpenStore(Config{ArchiveEnabled: true, StaleMode: "serve-stale", TTLHours: 1})
	defer s.Close()
	if !s.Enabled() {
		t.Fatal("store 应启用")
	}

	// 未命中
	if _, ok := s.Get("missing"); ok {
		t.Fatal("不应命中")
	}

	s.Put("k1", []byte("hello"), time.Hour)
	e, ok := s.Get("k1")
	if !ok || string(e.Body) != "hello" {
		t.Fatalf("Get k1 = %q ok=%v", e.Body, ok)
	}
	if e.ExpiresAt <= time.Now().Unix() {
		t.Error("k1 应未过期")
	}

	total, fresh := s.Stats()
	if total != 1 || fresh != 1 {
		t.Fatalf("Stats=%d,%d want 1,1", total, fresh)
	}

	if err := s.Clear(); err != nil {
		t.Fatalf("Clear: %v", err)
	}
	if total, _ := s.Stats(); total != 0 {
		t.Fatalf("Clear 后应为 0, got %d", total)
	}
}

func TestStoreExpiredStillReturned(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	s := OpenStore(Config{ArchiveEnabled: true, TTLHours: 1})
	defer s.Close()

	// 写入已过期项（负 TTL）
	s.Put("old", []byte("stale-data"), -time.Second)
	e, ok := s.Get("old")
	if !ok {
		t.Fatal("过期项也应能取回（归档语义）")
	}
	if string(e.Body) != "stale-data" {
		t.Fatalf("body=%q", e.Body)
	}
	if e.ExpiresAt >= time.Now().Unix() {
		t.Error("应已过期")
	}
	// Stats: total=1, fresh=0
	if total, fresh := s.Stats(); total != 1 || fresh != 0 {
		t.Fatalf("Stats=%d,%d want 1,0", total, fresh)
	}
}

func TestStoreOverwrite(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	s := OpenStore(Config{ArchiveEnabled: true, TTLHours: 1})
	defer s.Close()
	s.Put("k", []byte("v1"), time.Hour)
	s.Put("k", []byte("v2"), time.Hour)
	e, _ := s.Get("k")
	if string(e.Body) != "v2" {
		t.Fatalf("覆盖失败, got %q", e.Body)
	}
	if total, _ := s.Stats(); total != 1 {
		t.Fatalf("应仍 1 条, got %d", total)
	}
}

func TestStoreDisabled(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	s := OpenStore(Config{ArchiveEnabled: false})
	defer s.Close()
	if s.Enabled() {
		t.Fatal("archive=false 时应禁用")
	}
	s.Put("k", []byte("v"), time.Hour)
	if _, ok := s.Get("k"); ok {
		t.Fatal("禁用时不应命中")
	}
	if total, _ := s.Stats(); total != 0 {
		t.Fatal("禁用时 Stats 应为 0")
	}
}
