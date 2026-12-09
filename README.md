# lcsc-cli

立创商城（szlcsc.com，嘉立创 / LCSC 体系）元器件查询命令行工具。**Go 单二进制、零运行时依赖、可交叉编译分发**，附带 `SKILL.md` 供 agent 作为 skill 使用。

> 非官方、只读接口。接口随时可能变动，请控制调用频率并遵守站点条款。

## 能力

| 子命令 | 作用 |
|---|---|
| `search` | 关键词/C编号搜索，自动补全库存与起价 |
| `part` | 单料详情：参数表、阶梯价、库存(江苏/广东仓)、最小包装、券、交期、数据手册 |
| `substitute` | 替代料（含相似度、标签，国产+海外） |
| `filter` | 按分类 + 条件筛选（品牌/封装/参数/价格/包装），`--facets` 列出可选值 |
| `catalogs` | 分类树，查 catalog id |
| `bom` | 批量查 BOM：按数量取阶梯价、算整单金额 |
| `login`/`logout`/`status`/`cache` | 登录态（导入 Cookie）、缓存管理 |

## 构建

```bash
make build        # 生成 ./lcsc-cli
make dist         # 交叉编译到 dist/（linux/darwin/windows × amd64/arm64）
```

或 `go build -o lcsc-cli .`（Go 1.21+）。

## 用法示例

```bash
lcsc-cli search "STM32F103" --limit 5
lcsc-cli part C8734
lcsc-cli substitute C8734
lcsc-cli catalogs --match 单片机
lcsc-cli filter --catalog 11329 --brand 74 --package "LQFP-48(7x7)" --limit 5
lcsc-cli filter --catalog 11329 --param "CPU内核=ARM Cortex-M7" --facets
printf 'C8734 100\nC25804 5000\n' | lcsc-cli bom
lcsc-cli filter --catalog 11329 --limit 5 --json
```

## 登录（减少风控 / 解锁登录态）

登录走**嘉立创统一登录中心 `passport.jlc.com`（CAS SSO）**，有 SM-2 密码加密、图形/滑块验证码、短信验证码，不适合脚本自动化。本工具用「**浏览器手动登录 → 导入 Cookie 复用**」：

```bash
agent-browser --session lcsc --headed open https://www.szlcsc.com   # 手动登录
lcsc-cli login --from-browser lcsc                                  # 导入该会话 Cookie
lcsc-cli status                                                     # 校验
```

- 也可手工：`lcsc-cli login --cookie "k=v; k2=v2" --domain szlcsc.com`
- Cookie 存 `~/.config/lcsc-cli/cookies.json`（0600）；`logout` 清除。
- 说明：数据查询接口当前匿名即可用（有 WAF 频控）；登录主要降低风控触发概率，并为将来接入购物车/订单/BOM 管理等登录态能力预留（这些接口匿名返回 403「非法ACL-URL」）。

## 缓存

透明磁盘缓存（`~/.cache/lcsc-cli/cache.json`），按接口类型分级 TTL：

| 数据 | TTL |
|---|---|
| 价格/库存（search、list） | 10 分钟（`LCSC_CACHE_TTL=<分钟>` 可调） |
| 详情（part） | 24 小时 |
| 分类树（catalogs） | 7 天 |

`LCSC_NO_CACHE=1` 禁用；`lcsc-cli cache clear` 清空。实测：filter 冷 398ms → 热 4ms；part 冷 1060ms → 热 4ms。批量查料走缓存，显著降低请求数。

## 数据来源与实现要点

| 子命令 | 立创接口 |
|---|---|
| `search` | `so.szlcsc.com/phone/p/product/search`（列表+catalogId）→ `list.szlcsc.com/phone/p/product/list?catalog=...`（补库存/阶梯价） |
| `part` | 搜索定位 → `item.szlcsc.com/phone/p/{productSignId}`（参数/PDF）+ list 补价 |
| `substitute` | `icsearch.szlcsc.com/phone/p/sub/list?mainCode=Cxxx` |
| `filter` | `list.szlcsc.com/phone/p/product/list`，facet 来自返回的 `groupBrand/groupStandard/paramList` |
| `catalogs` | `so.szlcsc.com/phone/p/catalog/brand/list` |
| 登录校验 | `passport.jlc.com/api/cas/sso/get-user-info`（POST `{"appId":"LC_PUB"}`） |

实测坑：

- 搜索接口 `product/search` **不含可靠价格库存**，必须按 `catalogId` 回查 `product/list`。
- `product/list` **必须带 `catalog`**，否则 `402 目录不存在`；`pageSize` 上限 **30**；`total` 封顶 **500**。
- 筛选参数：`brand=<品牌id>`、`standard=<封装>`、`arrange=<包装>`、`param=<值>@<参数编码>`（多个用 `$` 连接）、`queryBeginPrice/queryEndPrice`。参数编码见 `--facets` 的 `params[].parameterCode`。
- 仓库常见的 `product/price/stock` 有未逆向签名 `s` 且实测 `500`，**不要用**，价格走 `product/list`。
- 业务接口需伪装移动端 UA（`iPhone…uni-app` + `X-Lc-Source: Ios` + `Origin/Referer: m.szlcsc.com`）；匿名响应会下发 `JSESSIONID` 等 Cookie。

## 目录结构

```
main.go      CLI 入口、参数解析、子命令、表格/JSON 输出
client.go    立创接口封装（HTTP + 缓存 + Cookie + 筛选 + 分类 + 登录校验）
cache.go     磁盘缓存
cookies.go   Cookie 持久化
login.go     登录导入 / status / logout
bom.go       BOM 批量查询
types.go     数据结构
util.go      小工具
SKILL.md     agent skill 定义
```

## License

仅供个人研究/自用。接口归立创商城所有，请遵守其服务条款。
