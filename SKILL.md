---
name: lcsc-parts
description: 查询立创商城（szlcsc.com / 嘉立创 LCSC）的元器件信息——按型号/关键词搜料、查单价与阶梯价、库存、封装、参数表、数据手册、替代料。当用户需要选型、比价、查库存、找替代料、或根据需求找具体型号时使用。
allowed-tools: Bash(lcsc-cli:*)
---

# lcsc-parts — 立创商城元器件查询

用 `lcsc-cli` 这个单二进制查询立创商城的真实元器件数据（非官方只读接口，无需登录）。
**输出一律加 `--json` 便于解析**；给人看时可省略。

## 何时用

- 「找一颗 STM32F103C8T6 / 查 C8734 多少钱 / 10k 0603 电阻有哪些 / 这个料库存多少」
- 「STM32F103 有没有国产替代 / 找 pin-to-pin 替代料」
- 「按需求选型」：先用 `search` 缩小范围，再 `part` 看参数与价格，必要时 `substitute` 找替代。

## 命令

```bash
lcsc-cli search "<关键词>"  [--limit N] [--sort N] [--stock] [--json]
lcsc-cli part   <C编号|型号> [--json]
lcsc-cli substitute <C编号>  [--json]
```

- `search`：关键词或 C 编号搜索，**自动补全库存与起价**（内部对结果分类回查价格接口）。
  - `--sort`：0 综合 / 1 价格升 / 2 价格降 / 6 销量 / 8 库存降 / 9 库存升
  - `--stock`：仅显示有库存
- `part`：单料详情——参数表、阶梯价、库存、最小包装、数据手册链接。传 C 编号精确查，传型号取首个匹配。
- `substitute`：按 C 编号查替代料，含相似度 `simScore` 与标签（如「封装相同」），覆盖国产/海外。

## 输出字段（--json）

- `search` → 数组：`code, model, brand, package, catalogId, stock, hasPrice, priceBreaks[]`
- `part` → 对象：`code, model, name, brand, package, category, pdfUrl, param{}, stock, packageUnit, packageNumber, minBuyNumber, priceBreaks[]`
- `substitute` → 数组：`productCode, productModel, brandName, encapStandard, simScore, subLabel[]`

`priceBreaks[]` 元素：`{startNumber, endNumber, price}`，`endNumber=-1` 表示无上限。

## 退出码

`0` 成功 · `1` 用法/参数错误 · `2` 未查到 · `3` 接口/网络错误。
脚本里据此判断，不要靠 grep stdout。

## 注意

- 非官方接口，可能变动；对批量查询加延时、控制频率，遵守站点条款。
- `part` 的 `pdfUrl` 是相对路径，完整地址为 `https://atta.szlcsc.com/` + `pdfUrl`。
- 价格随行情/数量变化，以实时返回为准；下单前以官网页面为准。
