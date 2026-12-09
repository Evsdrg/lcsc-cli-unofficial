---
name: lcsc-parts
description: 查询立创商城（szlcsc.com / 嘉立创 LCSC）的元器件信息——按型号/关键词搜料、查单价与阶梯价、库存、封装、参数表、数据手册、替代料、按分类+参数条件筛选、BOM 批量比价。当用户需要选型、比价、查库存、找替代料、按条件筛料、或对 BOM 核算成本时使用。
allowed-tools: Bash(lcsc-cli:*)
---

# lcsc-parts — 立创商城元器件查询

用 `lcsc-cli` 这个单二进制查询立创商城的真实元器件数据（非官方只读接口）。
**输出一律加 `--json` 便于解析**；给人看时可省略。

## 何时用

- 「找一颗 STM32F103C8T6 / 查 C8734 多少钱 / 10k 0603 电阻有哪些 / 这个料库存多少」
- 「STM32F103 有没有国产替代 / 找 pin-to-pin 替代料」
- 「型号对应哪些 C 号 / 同一个型号不同品牌怎么选」→ `resolve`
- 「下载这个料的数据手册 / ROHS 认证」→ `pdf`
- 「导出这个料的符号/封装」→ `eda`
- 「按需求选型」：`filter` 按分类+参数筛 → `part` 看详情 → 必要时 `substitute` 找替代。
- 「核算 BOM」：`bom` 批量查库存与阶梯价，算整单金额。

## 命令

```bash
lcsc-cli search "<关键词>"     [--limit N] [--sort N] [--stock] [--json]
lcsc-cli part   <C编号|型号>   [--json]
lcsc-cli substitute <C编号> [--price] [--json]
lcsc-cli resolve <型号|C编号> [--all] [--json]
lcsc-cli pdf <C编号|型号> [--type spec|cert|all] [--out 目录] [--list] [--json]
lcsc-cli eda <C编号|型号> [--what symbol|footprint|both] [--out 目录] [--json]
lcsc-cli filter --catalog <id> [--brand id,id] [--package 封装] [--param "名=值"] \
                [--minprice N] [--maxprice N] [--stock] [--sort N] [--limit N] [--facets] [--json]
lcsc-cli catalogs [--match 名称] [--json]
lcsc-cli bom [文件|-] [--qty N] [--json]      # 每行 "C编号 [数量]"，省略/- 读 stdin
lcsc-cli status / login / logout / cache clear
lcsc-cli config show | config set <archive_enabled|stale_mode|ttl_hours> <值>
```

- `search`：关键词或 C 编号搜索，**自动补全库存与起价**（内部按分类回查价格接口）。
- `part`：单料详情——参数表、阶梯价、库存（江苏/广东仓分列）、最小包装、券、交期、数据手册。
- `resolve`：**型号→全部候选 C 号**。同型号不同品牌/封装/包装会有多个 C 号；默认只列型号精确一致的（按库存降序），`--all` 列全部模糊匹配（含 LM358B 这类变体）。用于选型时看清一个型号对应哪些料、哪个库存足。
- `pdf`：**下载数据手册/认证**。默认下规格书（`pdfUrl` 直链，`atta.szlcsc.com` 无需鉴权）；`--type all` 额外拉 ROHS/REACH 认证、材料声明（走 PC 详情页取 annexNumber 再调附件接口）。`--list` 只列不下，`--out` 指定目录。
- `eda`：**导出 EasyEDA 符号/封装**。按 C 号取原理图符号（docType 2）与封装（docType 4）JSON，并附 3D 模型名与 LCSC 价格库存元信息。供 KiCad/AD 等工具转换。
- `substitute`：查替代料；`--price` 附每条替代料的库存/起价与对比（并发查、带缓存）。
- `filter`：按分类+条件筛选。`--facets` 会列出可选品牌/封装/参数取值（先 `--facets` 看，再按值筛）。
  - `--param "CPU内核=ARM Cortex-M7"`（按参数名，工具自动解析编码）或 `--param "ARM Cortex-M7@param_13056"`（直接给编码）
  - 分类 id 用 `catalogs --match 单片机` 查，例如 `单片机(MCU/MPU/SOC)` = 11329。
- `bom`：批量查询 + 按数量取阶梯价 + 整单金额；缺失/缺货的料会标出。
- `status`：看登录态、缓存条数、Cookie。`login` 见下方「登录」。

## 登录（减少风控、解锁登录态能力）

登录是**嘉立创统一登录中心 `passport.jlc.com`（CAS SSO）**，有 SM-2 密码加密、图形/滑块验证码、短信验证码，
不适合脚本自动化。本工具采用「**人在浏览器登录 → 导入 Cookie 复用**」的方式：

```bash
# 1) 用有头浏览器手动登录（agent-browser）
agent-browser --session lcsc --headed open https://www.szlcsc.com
#    在弹出的页面完成登录（手机号/扫码/账号均可）
# 2) 把该会话的 Cookie 导入 lcsc-cli
lcsc-cli login --from-browser lcsc
# 3) 校验
lcsc-cli status
```

也可手工粘贴：`lcsc-cli login --cookie "k=v; k2=v2" --domain szlcsc.com`。
Cookie 存于 `~/.config/lcsc-cli/cookies.json`（0600），`logout` 清除。

## 缓存 / 归档（重要）

价格/库存默认缓存 **24 小时**（`ttl_hours`），详情 24 小时，分类树 7 天。缓存存放在**本地 SQLite**（`~/.config/lcsc-cli/cache.db`）。

**过期不删除，而是归档**（保留在库里可离线/追溯），并按 `stale_mode` 处理：

- `serve-stale`（默认）：过期后**仍返回旧数据**，并在 stderr 提示「数据已过期，建议拉新」（不影响 `--json` 的 stdout）。
- `revalidate`：过期即**拉新**，成功则更新；拉取失败则回退旧数据并提示。

**首次运行**会询问「是否启用本地数据库归档」（非交互/agent 环境默认启用并在 stderr 提示）。

配置：

```bash
lcsc-cli config show
lcsc-cli config set ttl_hours 24            # 价格库存缓存时长（小时）
lcsc-cli config set stale_mode revalidate  # 过期即拉新（默认 serve-stale）
lcsc-cli config set archive_enabled false  # 关闭归档（仅内存缓存，不落盘）
lcsc-cli cache clear                       # 清空缓存表
```

批量查同一料不重复打接口，显著降低风控触发。

## 输出字段（--json）

- `search` → 数组：`code, model, brand, package, catalogId, stock, hasPrice, priceBreaks[]`
- `part` → 对象：`code, model, name, brand, package, category, pdfUrl, param{}, stock, stockJs, stockGd, packageUnit, packageNumber, minBuyNumber, weight, productCycle, coupon{}, priceBreaks[]`
- `substitute` → 数组：`productCode, productModel, brandName, encapStandard, simScore, subLabel[]`（`--price` 时每条多 `stock`/`unitPrice`，外层多 `originalPrice`）
- `resolve` → `{query, count, candidates[]}`，candidates 同 search 行（含 `packageUnit/packageNumber/stock/priceBreaks`）
- `pdf` → `{code, files[]}`，files 元素 `{category(spec|cert), name, url}`
- `eda` → `{code, title, package, model3d, thumb, szlcsc, symbol?, footprint?}`
- `filter` → `{total, products[], facets?}`；`bom` → `{items[], total}`

`priceBreaks[]` 元素：`{startNumber, endNumber, price}`，`endNumber=-1` 表示无上限。

## 退出码

`0` 成功 · `1` 用法/参数错误 · `2` 未查到 · `3` 接口/网络错误。脚本据此判断，不要 grep stdout。

## 注意

- 非官方接口，可能变动；批量查询请用 `bom`（带缓存）而非逐条裸调，并控制频率、遵守站点条款。
- `part` 的 `pdfUrl` 是相对路径，完整地址 `https://atta.szlcsc.com/` + `pdfUrl`。
- 价格随行情/数量变化，以实时返回为准；下单前以官网为准。
