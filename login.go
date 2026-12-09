package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// 登录态通过「从已登录的浏览器导入 Cookie」实现：不做密码/短信/滑块/扫码的自动化，
// 由人在真实浏览器完成登录（agent-browser 有头会话），再把 Cookie 导入本工具复用。
// 这样既规避了统一登录中心的 SM-2 加密、图形/滑块验证码与短信验证码，又符合风控。

type browserCookies struct {
	Success bool `json:"success"`
	Data    struct {
		Cookies []struct {
			Domain  string  `json:"domain"`
			Name    string  `json:"name"`
			Value   string  `json:"value"`
			Expires float64 `json:"expires"`
			Session bool    `json:"session"`
		} `json:"cookies"`
	} `json:"data"`
}

// importFromBrowser 调用 agent-browser 导出指定会话的 Cookie 并导入。
func importFromBrowser(session string) (int, error) {
	bin := os.Getenv("AGENT_BROWSER_BIN")
	if bin == "" {
		bin = "agent-browser"
	}
	args := []string{"cookies", "get", "--json"}
	if session != "" {
		args = append(args, "--session", session)
	}
	out, err := exec.Command(bin, args...).Output()
	if err != nil {
		return 0, fmt.Errorf("调用 %s 失败（是否已安装并在 PATH 中？）: %w", bin, err)
	}
	var bc browserCookies
	if err := json.Unmarshal(out, &bc); err != nil {
		return 0, fmt.Errorf("解析 agent-browser 输出失败: %w", err)
	}
	if !bc.Success || len(bc.Data.Cookies) == 0 {
		return 0, fmt.Errorf("未从浏览器取到 Cookie（会话 %q 是否已登录？）", session)
	}
	store := NewCookieStore()
	n := 0
	for _, ck := range bc.Data.Cookies {
		dom := strings.TrimPrefix(ck.Domain, ".")
		if dom == "" {
			continue
		}
		if store.data[dom] == nil {
			store.data[dom] = map[string]string{}
		}
		store.data[dom][ck.Name] = ck.Value
		n++
	}
	if err := store.save(); err != nil {
		return 0, err
	}
	return n, nil
}

// importFromString 从 "k=v; k2=v2" 字符串导入到指定域。
func importFromString(cookieStr, domain string) (int, error) {
	store := NewCookieStore()
	if store.data[domain] == nil {
		store.data[domain] = map[string]string{}
	}
	n := 0
	for _, pair := range strings.Split(cookieStr, ";") {
		pair = strings.TrimSpace(pair)
		if pair == "" {
			continue
		}
		kv := strings.SplitN(pair, "=", 2)
		if len(kv) != 2 {
			continue
		}
		store.data[domain][strings.TrimSpace(kv[0])] = strings.TrimSpace(kv[1])
		n++
	}
	if n == 0 {
		return 0, fmt.Errorf("未解析出任何 Cookie（格式应为 k=v; k2=v2）")
	}
	return n, store.save()
}

// cmdLogin 处理 login 子命令。
func cmdLogin(ctx context.Context, args []string) int {
	var fromBrowser, cookieStr, domain string
	session := os.Getenv("AGENT_BROWSER_SESSION")
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--from-browser":
			fromBrowser = "env"
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
				i++
				fromBrowser = args[i]
			}
		case a == "--cookie" && i+1 < len(args):
			i++
			cookieStr = args[i]
		case a == "--domain" && i+1 < len(args):
			i++
			domain = args[i]
		case a == "--session" && i+1 < len(args):
			i++
			session = args[i]
		}
	}
	if fromBrowser != "" {
		if fromBrowser == "env" {
			fromBrowser = session
		}
		n, err := importFromBrowser(fromBrowser)
		if err != nil {
			return failErr(err)
		}
		fmt.Printf("已从浏览器会话 %q 导入 %d 个 Cookie\n", fromBrowser, n)
		verifyLogin(ctx)
		return 0
	}
	if cookieStr != "" {
		if domain == "" {
			domain = "szlcsc.com"
		}
		n, err := importFromString(cookieStr, domain)
		if err != nil {
			return failErr(err)
		}
		fmt.Printf("已导入 %d 个 Cookie 到域 %q\n", n, domain)
		verifyLogin(ctx)
		return 0
	}
	fmt.Fprintln(os.Stderr, `用法:
  lcsc-cli login --from-browser [会话名]     从已登录的 agent-browser 会话导入 Cookie
  lcsc-cli login --cookie "k=v; k2=v2" [--domain szlcsc.com]
提示: 先 agent-browser --session <名> --headed open https://www.szlcsc.com 手动登录，再导入。`)
	return 1
}

// verifyLogin 校验并打印登录态。
func verifyLogin(ctx context.Context) {
	cfg, _ := LoadConfig()
	c := NewClient(cfg)
	defer c.Close()
	ok, data, err := c.LoginStatus(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "登录态校验失败: %v\n", err)
		return
	}
	if ok {
		name := ""
		for _, k := range []string{"nickName", "userName", "customerCode", "account", "phone"} {
			if v, has := data[k]; has && v != nil {
				name = fmt.Sprintf("%v", v)
				break
			}
		}
		fmt.Printf("✓ 登录有效%s\n", ifStr(name != "", "（用户: "+name+"）"))
	} else {
		fmt.Println("⚠ 登录无效或已过期，请重新在浏览器登录后导入")
	}
}

func ifStr(cond bool, s string) string {
	if cond {
		return s
	}
	return ""
}

// cmdStatus 展示登录态、缓存、Cookie 概览。
func cmdStatus(ctx context.Context, cfg Config) int {
	c := NewClient(cfg)
	defer c.Close()
	ok, data, err := c.LoginStatus(ctx)
	loginStr := "未登录"
	if err != nil {
		loginStr = "无法校验（" + err.Error() + "）"
	} else if ok {
		loginStr = "已登录"
		if v, has := data["nickName"]; has && v != nil {
			loginStr += "（" + fmt.Sprintf("%v", v) + "）"
		}
	}
	fmt.Printf("登录态: %s\n", loginStr)

	if c.store.Enabled() {
		total, fresh := c.store.Stats()
		fmt.Printf("缓存: 开启（SQLite 归档），%d 条（其中 %d 条在有效期内），%s\n", total, fresh, dbPath())
		fmt.Printf("策略: TTL %gh，过期后 %s\n", cfg.TTLHours, staleModeDesc(cfg.StaleMode))
	} else {
		fmt.Println("缓存: 关闭（数据库归档未启用，仅内存缓存）")
	}

	sum := c.cookies.Summary()
	if len(sum) == 0 {
		fmt.Println("Cookie: 无")
	} else {
		fmt.Println("Cookie:")
		for d, names := range sum {
			fmt.Printf("  %s: %s\n", d, strings.Join(names, ", "))
		}
	}
	return 0
}

// cmdLogout 清空登录 Cookie。
func cmdLogout() int {
	if err := NewCookieStore().Clear(); err != nil && !os.IsNotExist(err) {
		return failErr(err)
	}
	fmt.Println("已清除登录 Cookie")
	return 0
}
