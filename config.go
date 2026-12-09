package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/mattn/go-isatty"
)

// Config 是 lcsc-cli 的持久配置。
type Config struct {
	ArchiveEnabled bool    `json:"archive_enabled"` // 是否启用数据库归档（缓存过期后保留，可离线/追溯）
	StaleMode      string  `json:"stale_mode"`      // serve-stale(默认，返回旧+提醒) | revalidate(过期即拉新)
	TTLHours       float64 `json:"ttl_hours"`       // 价格/库存 TTL（小时），默认 24
}

func defaultConfig() Config {
	return Config{ArchiveEnabled: true, StaleMode: "serve-stale", TTLHours: 24}
}

func configPath() string { return filepath.Join(configDir(), "config.json") }

// LoadConfig 读取配置；exists=false 表示首次运行（尚未创建配置文件）。
func LoadConfig() (Config, bool) {
	cfg := defaultConfig()
	b, err := os.ReadFile(configPath())
	if err != nil {
		return cfg, false
	}
	_ = json.Unmarshal(b, &cfg)
	if cfg.StaleMode != "revalidate" {
		cfg.StaleMode = "serve-stale"
	}
	if cfg.TTLHours <= 0 {
		cfg.TTLHours = 24
	}
	return cfg, true
}

func SaveConfig(cfg Config) error {
	if err := os.MkdirAll(configDir(), 0o700); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(cfg, "", "  ")
	return os.WriteFile(configPath(), b, 0o600)
}

// InitIfNeeded 首次运行时询问是否启用数据库归档；非交互环境用默认并提示如何修改。
func InitIfNeeded(cfg Config, exists bool) Config {
	if exists {
		return cfg
	}
	if stdinIsTTY() {
		fmt.Println("首次运行 lcsc-cli —— 是否启用本地数据库归档？")
		fmt.Println("  启用后：价格/库存等缓存过期后不会被丢弃，会存入本地 SQLite 供离线查看与追溯。")
		fmt.Println("  [Y] 启用（推荐，默认）    [n] 关闭（仅本次会话内存缓存，不落盘）")
		fmt.Print("> ")
		r := bufio.NewReader(os.Stdin)
		ans, _ := r.ReadString('\n')
		ans = strings.ToLower(strings.TrimSpace(ans))
		cfg.ArchiveEnabled = !(ans == "n" || ans == "no")
	} else {
		fmt.Fprintln(os.Stderr, "（首次运行，已默认启用数据库归档；如需关闭：lcsc-cli config set archive_enabled false）")
	}
	_ = SaveConfig(cfg)
	return cfg
}

func stdinIsTTY() bool {
	return isatty.IsTerminal(os.Stdin.Fd())
}

// cmdConfig 处理 config 子命令：show / set。
func cmdConfig(cfg Config, args []string) int {
	if len(args) == 0 || args[0] == "show" {
		fmt.Printf("archive_enabled: %v   （过期后保留数据到本地 SQLite，可离线/追溯）\n", cfg.ArchiveEnabled)
		fmt.Printf("stale_mode:      %s   （serve-stale=返回旧数据并提醒；revalidate=过期即拉新）\n", cfg.StaleMode)
		fmt.Printf("ttl_hours:       %g   （价格/库存缓存时长，小时）\n", cfg.TTLHours)
		fmt.Printf("配置文件:        %s\n", configPath())
		return 0
	}
	if args[0] == "set" && len(args) >= 3 {
		key, val := args[1], args[2]
		switch key {
		case "archive_enabled":
			cfg.ArchiveEnabled = parseBool(val, true)
		case "stale_mode":
			if val != "revalidate" && val != "serve-stale" {
				fmt.Fprintln(os.Stderr, "stale_mode 只能是 serve-stale 或 revalidate")
				return 1
			}
			cfg.StaleMode = val
		case "ttl_hours":
			var f float64
			if _, err := fmt.Sscanf(val, "%g", &f); err != nil || f <= 0 {
				fmt.Fprintln(os.Stderr, "ttl_hours 需为正数")
				return 1
			}
			cfg.TTLHours = f
		default:
			fmt.Fprintf(os.Stderr, "未知配置项: %s（可用: archive_enabled, stale_mode, ttl_hours）\n", key)
			return 1
		}
		if err := SaveConfig(cfg); err != nil {
			return failErr(err)
		}
		fmt.Printf("已设置 %s = %s\n", key, val)
		return 0
	}
	fmt.Fprintln(os.Stderr, `用法:
  lcsc-cli config show
  lcsc-cli config set archive_enabled true|false
  lcsc-cli config set stale_mode serve-stale|revalidate
  lcsc-cli config set ttl_hours 24`)
	return 1
}

func parseBool(s string, def bool) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "1", "true", "yes", "y", "on":
		return true
	case "0", "false", "no", "n", "off":
		return false
	}
	return def
}

func staleModeDesc(m string) string {
	if m == "revalidate" {
		return "过期即拉新（拉取失败回退旧数据）"
	}
	return "返回旧数据并提醒（可 config set stale_mode revalidate 改为拉新）"
}
