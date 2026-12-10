# 子命令参考

## search — 搜索
```bash
lcsc-cli search "<关键词>" [--limit N] [--page N] [--sort N] [--stock] [--preorder] [--json]
lcsc-cli search "<关键词>" [--brand 74] [--package 封装] [--param "名=值"] [--minprice N] [--maxprice N]
```
接受关键词或 C 编号，自动补全库存与起价。同型号常有多个 C 号，需要对比时用 `resolve`。

**默认只返回现货可购**（立创自有库存）。无现货料（`purchaseType=preorder`）默认被排除；若默认搜索无结果但有预定候选，会在 stderr 列出候选提示。加 `--preorder` 才返回预定料：
- `preorderKind=sourcing`：委托代采，立创不主动备货，起购量大（常见 1000 起），价格需询价、交期长。
- `preorderKind=stocked`：立创周期备货，无现货但通常 1 起。
- `preorderKind=unknown`：尚未取到 PC 页信息，起购量未知。

> 起购量 `minOrderQty`：现货=拆零倍数 `splitRatio`（芯片 1/5，阻容 100）；预定=PC 商品页 `convesionRatio`（真实代采倍数）。不要用 `minWholeNumber`（整包装数量）当起购量。

带 `--brand/--package/--param/--minprice/--maxprice` 时，因 Search 接口本身不支持服务端过滤，会改为在 list 接口上做服务端过滤（支持 `--page` 分页），结果是真实命中集。
`--keyword` 可作为位置参数的替代写法。

## part — 单料详情
```bash
lcsc-cli part <C编号|型号> [--json]
```
参数表、阶梯价、库存（江苏/广东仓分列）、最小包装、交期、券、数据手册相对路径。

## resolve — 型号 → 全部候选 C 号
```bash
lcsc-cli resolve <型号|C编号> [--all] [--preorder] [--json]
```
默认列「型号精确一致」的 C 号（按库存降序）；`--all` 含模糊变体（如 `LM358B`）；`--preorder` 含预定料。输出带品牌/封装/包装/库存/购买方式/起价。

## filter — 分类 + 条件筛选
```bash
lcsc-cli filter --catalog <id> [--keyword <词>] [--brand id,id] [--package 封装] \
  [--param "名=值"] [--arrange 包装] [--minprice N] [--maxprice N] \
  [--stock] [--preorder] [--sort N] [--limit N] [--page N] [--facets] [--json]
```
- `--catalog` 必填，分类 id 用 `catalogs --match <名称>` 查（如 `单片机(MCU/MPU/SOC)`=11329）。
- `--param` 支持四种写法（推荐用「能力筛选」，不必拉全量）：
  - `"CPU内核=ARM Cortex-M7"` 按参数名（自动解析编码）
  - `"CPU内核=RISC-V4C,STM8"` 多值 OR（逗号）
  - `"CPU最大主频>=72MHz"` / `"尺寸(inch)<=2"` 数值范围（>= <= > <，自动按 facet 取值展开，带单位换算）
  - `"温度精度<=±0.5℃"` / `"湿度精度<=±3%RH"` 精度类参数也支持范围（± 前缀按误差幅度比较；也可写 `"温度精度=±0.5℃"` 精确枚举）
  - `"值@param_13056"` 直接给编码
  - 另支持 `"品牌=WCH(沁恒)"`、`"封装=QFN-32(4x4)"` 以名取值
  - 多个 `--param` 之间为 AND；**取值/编码非法会直接报错（退出码 1），不会静默返回空**
  - ⚠ `--package` 与 `"封装=..."` **不按逗号拆分**：立创 94% 的封装名本身含逗号（`SMD,4x4mm`）。多个封装请重复 `--package`（`--package A --package B`）。
  - ⚠ `--brand` 只接受**品牌名**（如 `--brand "TI(德州仪器)"`）或**品牌 id**（`--brand 74`），不支持 `--brand "TDK,顺络"` 这种逗号多值；多品牌请重复 `--brand` 或用 `--param "品牌=..."`
- **范围参数过大时自动分片**：如 `"额定电流>=3A"`（611 个档位）超过单次请求上限（约 160 档）时会自动拆成多片查询并合并（实测 5 片约 2.4s）。分片时每片取接口上限 30 条、合并后在本地按 `--sort` 排序并分页；输出 `note` 会提示「范围参数已分 N 片查询」，`total` 仅为单片显示值。⚠ 候选集是「每片前 30 条」的并集，**不等于全量命中集**——范围很大时请叠加 `--brand/--package/--minprice` 收窄，或拆成多个小范围分别查。
- 不知参数名/可选值先跑 `--facets`（列出品牌、封装、各参数编码与可选值）。注意：部分小分类（如 PM2.5 传感器）立创没有配置参数 facet，此时返回只有 `brands/standards/arranges/total`、无 `params`，脚本解析需容错。
- `--limit` 上限 30。**`total` 封顶显示 500，且分页约只能取到 1500 条**——大分类务必先用 `--param`/`--brand`/`--minprice` 收窄，输出会带 `capped`/`note` 提示。
- 默认只返回现货；无现货结果时会提示预定候选，加 `--preorder` 查看预定料（语义同 `search`）。
- 注意：facet 能力筛选会漏掉「能力达标但未标注」的料（如某 I2S 功放「通道数=-」），关键件需用 `search`/`part` 复核。

## substitute — 替代料
```bash
lcsc-cli substitute <C编号> [--price] [--json]
```
列出替代料（含相似度与标签，国产+海外）；`--price` 并发补全每条库存/起价/购买方式（`purchaseType`/`minOrderQty`）并与原型号对比。

## pdf — 数据手册 / 认证下载（落盘）
```bash
lcsc-cli pdf <C编号|型号> [--type spec|cert|all] [--out 目录] [--list] [--json]
```
- `--type spec`（默认）规格书；`cert` 认证（ROHS/REACH/材料声明）；`all` 全部。
- `--list` 只列文件+URL；`--out` 指定目录；`--json` 只输出清单不下载。
- 部分商品立创侧无附件，只有原厂官网直链（`pdfLink`，如 ti.com），会以 `external: true` 标出；此时下载依赖原厂站点可用性。

## eda — EasyEDA 符号/封装导出（落盘）
```bash
lcsc-cli eda <C编号|型号> [--what symbol|footprint|both] [--out 目录] [--json]
```
导出原理图符号与封装 JSON 到 `--out`；`--json` 只输出不落盘。附 3D 模型名与元信息（无现成 `.step`）。

## bom — BOM 批量核算
```bash
lcsc-cli bom [文件|-] [--qty N] [--json]     # 每行 "C编号 [数量]"，省略/- 读 stdin
```
批量查库存、按数量取阶梯价、算整单金额；缺料/缺货行标出。`--qty` 为无数量行的默认数量。
BOM 首列必须是 C 编号；型号/描述等无法识别的行会在 stderr 逐行列出并告警（不再静默丢弃），需先用 `resolve` 转成 C 号。

输出同时给「物料清单按需求量估算」与「实际采购金额（按起购量下单）」两个数：
- 起购量按购买方式取：现货=`splitRatio`（拆零倍数），预定=`convesionRatio`（PC 页真实代采倍数）。
- 需求量低于起购量时标 `⚠低于起订量(下N)`，采购成本按起购量×阶梯价计算。
- 无现货的预定料会标 `预定`，其价格需向立创询价、交期较长。
- 库存低于实际下单量时标 `⚠库存不足`。
- `--json` 里每行含 `purchaseType / preorderKind / minOrderQty / minBuyNumber / splitRatio / orderQty / orderCost / belowMoq / shortage`，顶层含 `orderTotal / belowMoqCount / shortageCount`。

## catalogs — 分类树
```bash
lcsc-cli catalogs [--match 名称] [--leaf] [--json]
```
查 `filter --catalog` 需要的分类 id。`--match` 支持口语别名（TFT→LCD显示屏、GPS/北斗→卫星定位模块、功放→音频功率放大器、麦克风→咪头/麦克风、WiFi、蓝牙、mcu；空气质量→气体传感器、颗粒物/PM2.5/粉尘→PM2.5传感器、光强/照度→环境光传感器、充电芯片/太阳能充电→电池管理、降压/升压/DC-DC→DC-DC电源芯片、Cat.1/LTE→2G/3G/4G/5G模块、RTC/时间戳→实时时钟、adc/dac/flash/eeprom 等），也支持内部名。`--leaf` 只列 `count>0` 的叶子（可作 `--catalog`）。`--json` 同样按 `--match` 过滤。

## 通用行为约定

- **参数作用域**：每个子命令只接受自己的参数，用错（如 `part --catalog`）会明确报错，不再静默忽略。
- **数值校验**：`--limit/--page/--qty/--catalog/--minprice/--maxprice` 非法值报错退出码 1，不会静默变 0。
- **退出码**：成功 0；参数/用法错误 1；未查到 2；接口/网络错误 3。`catalogs` 无匹配也返回 2。
- **resolve 的 `exactMatch`**：`--json` 输出含 `exactMatch` 布尔值；`false` 表示没有型号完全同名的料，`candidates` 是模糊匹配结果（仍 exit 0，需自行判断是否可用）。
- **search 的过滤**：`--brand/--package/--param/--minprice/--maxprice` 走 list 接口服务端过滤（真实命中集），空则退出 2；不带过滤时仍走 Search 接口。
- **--limit**：上限 30（search/filter 均生效并提示）；BOM 为并发查询，库存不足的行会标注。
