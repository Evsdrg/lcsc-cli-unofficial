# 登录与缓存

## 登录（可选）

数据查询匿名即可用；登录主要降低 WAF 频控触发概率。登录是嘉立创统一登录中心 `passport.jlc.com`（CAS SSO，含 SM-2 加密/验证码/短信），不适合脚本自动化。采用「浏览器登录 → 导入 Cookie」：

```bash
agent-browser --session lcsc --headed open https://www.szlcsc.com   # 手动登录
lcsc-cli login --from-browser lcsc                                  # 导入该会话 Cookie
lcsc-cli status                                                     # 校验
```

也可手工：`lcsc-cli login --cookie "k=v; k2=v2" --domain szlcsc.com`。
Cookie 存 `~/.config/lcsc-cli/cookies.json`(0600)，`logout` 清除。

## 缓存 / 归档

价格/库存默认缓存 24h（`ttl_hours`），详情 24h，分类树 7d；存本地 SQLite `~/.config/lcsc-cli/cache.db`。**过期不删、归档保留**，按 `stale_mode`：

- `serve-stale`（默认）：过期仍返回旧数据，并在 stderr 提示「数据已过期，建议拉新」（不影响 `--json` 的 stdout）。
- `revalidate` 会在过期时拉新，失败时回退到通过校验的旧数据并提示。

关闭 SQLite 归档或数据库初始化失败时，CLI 使用进程内缓存。响应正文最多保留 16 MiB、512 条，超限时淘汰最久未使用的项。

```bash
lcsc-cli config show
lcsc-cli config set ttl_hours 24
lcsc-cli config set stale_mode revalidate   # 默认 serve-stale
lcsc-cli config set archive_enabled false   # 关闭归档（仅内存缓存）
lcsc-cli cache clear
```
