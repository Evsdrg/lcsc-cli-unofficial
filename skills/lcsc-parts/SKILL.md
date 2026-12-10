---
name: lcsc-parts
description: 非官方第三方工具，查询立创商城（嘉立创 LCSC / szlcsc.com）元器件——搜料、单价与阶梯价、库存、封装、参数、数据手册下载、替代料、按分类+参数筛选、BOM 批量比价、EasyEDA 符号/封装导出。用户要选型、比价、查库存/交期、找替代料、下载手册、核算 BOM 时使用。
allowed-tools: Bash(lcsc-cli:*)
---

# lcsc-parts

> ⚠️ 非官方第三方工具，与立创商城 / 嘉立创 / LCSC 无隶属关系。

`lcsc-cli` 单二进制查询立创商城元器件（非官方只读接口，匿名可用）。

**基本规则**
- 要程序解析就加 `--json`：stdout 纯 JSON，错误/过期提醒走 stderr。
- `pdf` 和 `eda` 默认写到当前目录，可用 `--out` 指定目录。单独加 `--json` 时只输出 JSON。`pdf` 同时指定 `--out` 和 `--json` 时会下载附件并输出下载结果。

## 任务 → 命令

| 需求 | 命令 |
|---|---|
| 按型号/关键词搜料 | `lcsc-cli search "<关键词>" --json` |
| 搜料 + 品牌/参数/价格过滤 | `lcsc-cli search "<关键词>" --brand 74 --param "CPU内核=RISC-V4C" --json` |
| 详情（参数/阶梯价/库存/交期/手册链接） | `lcsc-cli part C8734 --json` |
| 型号对应哪些 C 号 | `lcsc-cli resolve <型号> --all --json` |
| 按分类 + 参数选型 | `lcsc-cli filter --catalog <id> --param "名=值" --facets --json` |
| 按封装精确筛选 | `lcsc-cli filter --catalog 544 --package "SMD,4x4mm"`（封装名含逗号，不要拆开） |
| 替代料并比价 | `lcsc-cli substitute C8734 --price --json` |
| 下载数据手册 / 认证 | `lcsc-cli pdf C8734 --type all --out ./docs` |
| 导出 EasyEDA 符号/封装 | `lcsc-cli eda C8734 --out ./eda` |
| BOM 批量核算 | `lcsc-cli bom bom.txt --json` |
| 查分类 id | `lcsc-cli catalogs --match 单片机` |

## 通用参数

| 参数 | 含义 |
|---|---|
| `--json` | 输出纯 JSON |
| `--limit N` | 条数（默认 10，上限 30，超出会提示） |
| `--page N` | 页码（默认 1，search/filter 均支持） |
| `--sort N` | 0 综合 · 1 价升 · 2 价降 · 6 销量 · 8 库存降 · 9 库存升 |
| `--stock` | 仅显示有库存（与默认行为一致，保留兼容） |
| `--preorder` | 包含需预定的料（默认只返回现货可购，见下） |
| `--k v` / `--k=v` | 两种写法等价 |

**现货 vs 预定**：默认只查现货可购（立创自有库存，起购量是拆零倍数，芯片常 1/5、阻容常 100）；无现货料属预定（`sourcing`=委托代采，常 1000 起；`stocked`=立创周期备货，常 1 起），默认不返回，只在无现货结果时于 stderr 提示候选。需要看预定料加 `--preorder`。

退出码 `0` 表示成功，`1` 表示用法或参数错误，`2` 表示未找到所需结果，`3` 表示请求、解析或 I/O 失败。
参数只对其所属子命令有效，用错会报错；数值参数非法值会报错（不会静默变 0）。

## 详细参考

- `references/commands.md` — 各子命令完整用法与参数
- `references/output.md` — `--json` 输出字段
- `references/login-cache.md` — 登录与缓存/归档
