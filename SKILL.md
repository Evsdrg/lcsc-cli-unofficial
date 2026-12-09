---
name: lcsc-parts
description: 查询立创商城（嘉立创 LCSC / szlcsc.com）元器件——按型号/关键词/C 编号搜料、单价与阶梯价、库存、封装、参数、数据手册下载、替代料、按分类+参数条件筛选、BOM 批量比价、EasyEDA 符号/封装导出。用户要选型、比价、查库存/交期、找替代料、下载手册、核算 BOM 时使用。
allowed-tools: Bash(lcsc-cli:*)
---

# lcsc-parts — 立创商城元器件查询

`lcsc-cli` 是单二进制 CLI，查询立创商城的真实元器件数据（非官方只读接口，只读、无需登录即可用）。

**两条基本规则**
- 要程序解析结果就加 `--json`：stdout 只输出纯 JSON（错误/过期提醒走 stderr，不污染 stdout）。
- `pdf`、`eda` 是**落盘命令**：加 `--out <目录>` 才写文件；只加 `--json` 时**只输出清单/JSON、不落盘**。

## 任务 → 命令速查

| 需求 | 命令 |
|---|---|
| 按型号/关键词搜料 | `lcsc-cli search "<关键词>" --json` |
| 查 C 号详情（参数/阶梯价/库存/交期/手册链接） | `lcsc-cli part C8734 --json` |
| 型号对应哪些 C 号（同型号多品牌/封装/包装） | `lcsc-cli resolve <型号> --all --json` |
| 按分类 + 参数选型 | `lcsc-cli filter --catalog <id> --param "名=值" --facets --json` |
| 找替代料并比价 | `lcsc-cli substitute C8734 --price --json` |
| 下载数据手册 / ROHS 等认证 | `lcsc-cli pdf C8734 --type all --out ./docs` |
| 导出 EasyEDA 符号/封装 | `lcsc-cli eda C8734 --out ./eda` |
| BOM 批量核算 | `lcsc-cli bom bom.txt --json` |
| 查分类 id | `lcsc-cli catalogs --match 单片机` |

## 命令

### search — 搜索
```bash
lcsc-cli search "<关键词>" [--limit N] [--sort N] [--stock] [--json]
```
- 接受关键词或 C 编号；**自动补全库存与起价**（内部按分类回查价格接口）。
- 同型号常有多个 C 号（不同品牌/封装），需要对比时用 `resolve`。

### part — 单料详情
```bash
lcsc-cli part <C编号|型号> [--json]
```
- 参数表、阶梯价、库存（江苏/广东仓分列）、最小包装、交期、券、数据手册相对路径。

### resolve — 型号 → 全部候选 C 号
```bash
lcsc-cli resolve <型号|C编号> [--all] [--json]
```
- 默认列「型号精确一致」的 C 号（按库存降序）；`--all` 含模糊变体（如 `LM358B`、`LM358DR`）。
- 输出带 品牌/封装/包装/库存/起价，用于看清一个型号对应哪些料、哪个库存足。

### filter — 分类 + 条件筛选
```bash
lcsc-cli filter --catalog <id> [--keyword <词>] [--brand id,id] [--package 封装] \
  [--param "名=值"] [--arrange 包装] [--minprice N] [--maxprice N] \
  [--stock] [--sort N] [--limit N] [--page N] [--facets] [--json]
```
- `--catalog` 必填，分类 id 用 `catalogs --match <名称>` 查（如 `单片机(MCU/MPU/SOC)`=11329）。
- `--param` 两种写法：`"CPU内核=ARM Cortex-M7"`（按名字自动解析编码）或 `"ARM Cortex-M7@param_13056"`（直接给编码）。
- 不知参数名/可选值时先跑 `--facets`：列出品牌、封装、参数（按分类不同，如 MCU 有 14 类）的编码与可选值。
- `--limit` 上限 30；`total` 封顶约 500（接口特性，并非实际总量）。

### substitute — 替代料
```bash
lcsc-cli substitute <C编号> [--price] [--json]
```
- 列出替代料（含相似度 `simScore` 与标签如「封装相同」，国产+海外）。
- `--price`：并发补全每条替代料的库存/起价，并与原型号起价对比（带缓存）。

### pdf — 数据手册 / 认证下载（落盘）
```bash
lcsc-cli pdf <C编号|型号> [--type spec|cert|all] [--out 目录] [--list] [--json]
```
- `--type spec`（默认）只下规格书；`cert` 只下 ROHS/REACH/材料声明；`all` 全下。
- `--list` 只列文件名+URL；`--out` 指定目录；`--json` 只输出清单不下载。
- 规格书走 `atta.szlcsc.com` 直链（无需鉴权）；认证走 PC 详情页取 annexNumber 再调附件接口。

### eda — EasyEDA 符号/封装导出（落盘）
```bash
lcsc-cli eda <C编号|型号> [--what symbol|footprint|both] [--out 目录] [--json]
```
- 导出原理图符号（docType 2）与封装（docType 4）JSON 到 `--out`；`--json` 只输出不落盘。
- 附 3D 模型名（`model3d`）与 LCSC 价格库存元信息，供 KiCad/AD 转换。
- 3D 仅名称+封装轮廓，无现成 `.step` 下载。

### bom — BOM 批量核算
```bash
lcsc-cli bom [文件|-] [--qty N] [--json]     # 每行 "C编号 [数量]"，省略/- 读 stdin
```
- 批量查库存、按数量取阶梯价、算整单金额；缺料/缺货行会标出。`--qty` 为无数量行的默认数量。

### catalogs — 分类树
```bash
lcsc-cli catalogs [--match 名称] [--json]
```
- 查 `filter --catalog` 需要的分类 id。

## 通用参数

| 参数 | 含义 |
|---|---|
| `--json` | 输出纯 JSON（程序解析用） |
| `--limit N` | 条数（默认 10，列表接口上限 30） |
| `--page N` | 页码（默认 1） |
| `--sort N` | 0 综合 · 1 价格升 · 2 价格降 · 6 销量 · 8 库存降 · 9 库存升 |
| `--stock` | 仅显示有库存 |
| `--k v` / `--k=v` | 两种写法等价 |

## 输出字段（--json）

- `search` → 数组：`code, model, brand, package, catalogId, stock, stockUnit, packageUnit, packageNumber, hasPrice, priceBreaks[]`
- `part` → 对象：`code, model, name, brand, package, category, pdfUrl, param{}, stock, stockJs, stockGd, packageUnit, packageNumber, minBuyNumber, weight, productCycle, coupon{}, priceBreaks[]`
- `substitute` → 数组：`productCode, productModel, brandName, encapStandard, simScore, subLabel[]`（`--price` 时每条多 `stock`/`unitPrice`，外层多 `originalPrice`）
- `resolve` → `{query, count, candidates[]}`（candidates 同 search 行）
- `pdf` → `{code, files[]}`，files 元素 `{category(spec|cert), name, url}`
- `eda` → `{code, title, package, model3d, thumb, szlcsc, symbol?, footprint?}`
- `filter` → `{total, products[], facets?}`；`bom` → `{items[], total}`

`priceBreaks[]` 元素 `{startNumber, endNumber, price}`，`endNumber=-1` 表示无上限。

## 退出码

`0` 成功 · `1` 用法/参数错误 · `2` 未查到 · `3` 接口/网络错误。脚本据此判断，不要 grep stdout 猜结果。

## 登录（可选，降风控/解锁登录态能力）

数据查询匿名即可用；登录主要降低 WAF 频控触发概率。登录是嘉立创统一登录中心 `passport.jlc.com`（CAS SSO，含 SM-2 加密/验证码/短信），不适合脚本自动化。采用「浏览器登录→导入 Cookie」：

```bash
agent-browser --session lcsc --headed open https://www.szlcsc.com   # 手动登录
lcsc-cli login --from-browser lcsc                                  # 导入该会话 Cookie
lcsc-cli status                                                     # 校验
```
也可手工：`lcsc-cli login --cookie "k=v; k2=v2" --domain szlcsc.com`。Cookie 存 `~/.config/lcsc-cli/cookies.json`(0600)，`logout` 清除。

## 缓存 / 归档

价格/库存默认缓存 24h（`ttl_hours`），详情 24h，分类树 7d；存本地 SQLite `~/.config/lcsc-cli/cache.db`。**过期不删、归档保留**，按 `stale_mode` 处理：

- `serve-stale`（默认）：过期仍返回旧数据，并在 stderr 提示「数据已过期，建议拉新」（不影响 `--json` 的 stdout）。
- `revalidate`：过期即拉新，失败回退旧数据并提示。

```bash
lcsc-cli config show
lcsc-cli config set ttl_hours 24
lcsc-cli config set stale_mode revalidate   # 默认 serve-stale
lcsc-cli config set archive_enabled false   # 关闭归档（仅内存缓存）
lcsc-cli cache clear
```
批量查同一料不重复打接口，显著降低风控触发；批量场景优先用 `bom`。

## 注意

- 非官方接口，可能变动；控制频率、遵守站点条款。
- `part` 的 `pdfUrl` 为相对路径，完整地址 `https://atta.szlcsc.com/` + `pdfUrl`。
- 价格随行情/数量变化，以实时返回为准；下单前以官网为准。
