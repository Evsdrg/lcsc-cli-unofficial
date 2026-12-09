package main

import (
	"os"
	"testing"
)

func TestConfigDefaultAndSave(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg, exists := LoadConfig()
	if exists {
		t.Fatal("首次应不存在")
	}
	if cfg.ArchiveEnabled != true || cfg.StaleMode != "serve-stale" || cfg.TTLHours != 24 {
		t.Fatalf("默认配置错误: %+v", cfg)
	}

	cfg.StaleMode = "revalidate"
	cfg.TTLHours = 0.5
	if err := SaveConfig(cfg); err != nil {
		t.Fatalf("save: %v", err)
	}
	got, exists := LoadConfig()
	if !exists {
		t.Fatal("应已存在")
	}
	if got.StaleMode != "revalidate" || got.TTLHours != 0.5 {
		t.Fatalf("回读错误: %+v", got)
	}
}

func TestConfigNormalization(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	// 写一个非法 stale_mode 和 0 ttl 的配置
	os.MkdirAll(configDir(), 0o755)
	os.WriteFile(configPath(), []byte(`{"archive_enabled":true,"stale_mode":"bogus","ttl_hours":0}`), 0o644)
	cfg, exists := LoadConfig()
	if !exists {
		t.Fatal("应存在")
	}
	if cfg.StaleMode != "serve-stale" {
		t.Errorf("非法 stale_mode 应回落 serve-stale, got %q", cfg.StaleMode)
	}
	if cfg.TTLHours != 24 {
		t.Errorf("0 ttl 应回落 24, got %v", cfg.TTLHours)
	}
}

func TestCmdConfigSet(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := defaultConfig()

	if code := cmdConfig(cfg, []string{"set", "stale_mode", "revalidate"}); code != 0 {
		t.Fatalf("set stale_mode code=%d", code)
	}
	cfg, _ = LoadConfig()
	if cfg.StaleMode != "revalidate" {
		t.Fatalf("未持久化: %+v", cfg)
	}

	if code := cmdConfig(cfg, []string{"set", "ttl_hours", "6"}); code != 0 {
		t.Fatalf("set ttl code=%d", code)
	}
	cfg, _ = LoadConfig()
	if cfg.TTLHours != 6 {
		t.Fatalf("ttl 未生效: %v", cfg.TTLHours)
	}

	// 非法 stale_mode
	if code := cmdConfig(cfg, []string{"set", "stale_mode", "bad"}); code != 1 {
		t.Fatalf("非法 stale_mode 应 1, got %d", code)
	}
	// 未知 key
	if code := cmdConfig(cfg, []string{"set", "nope", "1"}); code != 1 {
		t.Fatalf("未知 key 应 1, got %d", code)
	}
}

func TestStaleModeDesc(t *testing.T) {
	if staleModeDesc("revalidate") == staleModeDesc("serve-stale") {
		t.Error("两种模式描述应不同")
	}
}
