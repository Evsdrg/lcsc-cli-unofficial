# `--json` 输出字段

- `search` → 数组：`code, model, brand, package, catalogId, catalogName, stock, stockUnit, stockJs, stockGd, packageUnit, packageNumber, purchaseType, minOrderQty, preorderKind?, groupMinBuyNumber?, groupPrice?, weight, productCycle, coupon{}, hasPrice, priceBreaks[]`
- `part` → 对象：`code, model, name, brand, package, category, pdfUrl, param{}, stock, stockJs, stockGd, packageUnit, packageNumber, purchaseType, minOrderQty, minBuyNumber, preorderKind?, groupMinBuyNumber?, groupPrice?, weight, productCycle, coupon{}, priceBreaks[]`
- `substitute` → `{code, originalPrice, substitutes[]}`，substitutes 元素 `productCode, productModel, brandName, encapStandard, simScore, subLabel[]`
  （`--price` 时每条多 `stock`/`unitPrice`/`purchaseType`/`minOrderQty`/`preorderKind?`）
- `resolve` → `{query, count, exactMatch, candidates[]}`（candidates 同 search 行；`exactMatch=false` 表示只有模糊匹配）
- `pdf` → `{code, files[]}`，files 元素 `{category(spec|cert), name, url, external?}`（`external=true` 为原厂官网直链）
- `eda` → `{code, title, package, model3d, thumb, szlcsc, symbol?, footprint?}`
- `filter` → `{total, capped, hasMore, products[], note?, facets?}`（`capped`=总数封顶 500，`note` 提示分页上限）；`products[]` 与 search/part 对齐：`code, model, brand, package, catalogId, catalogName, stock, stockUnit, stockJs, stockGd, packageUnit, packageNumber, purchaseType, minOrderQty, preorderKind?, groupMinBuyNumber?, groupPrice?, weight, productCycle, coupon{}, priceBreaks[]`。加 `--raw` 则返回立创原始字段（`brandName / totalStockNumber / priceList` …）
- `bom` → `{items[], total, orderTotal}`，items 元素 `{code, model, brand, package, qty, stock, purchaseType, minOrderQty, preorderKind?, minBuyNumber?, splitRatio?, orderQty, unitPrice, orderUnitPrice, lineTotal, orderCost, ok, shortage?, belowMoq?, priceBreaks[]}`（`unitPrice`=需求量对应阶梯价，`orderUnitPrice`=实际下单量对应阶梯价）；`total`=按需求量估算，`orderTotal`=按起订量的实际采购额；有对应行时顶层多 `shortageCount` / `belowMoqCount`

> 分片筛选的 `total`、`capped` 和 `facets` 仅描述首个分片，`hasMore` 表示还有或可能还有候选。

BOM 的 `complete` 表示每个输入行均已纳入合计。行级 `issue` 可为 `not_found`、`no_price` 或 `lookup_failed`。跳过无效输入行时，顶层返回 `skippedCount`。PDF 下载结果额外包含已写入路径 `written[]` 和失败文件名 `failed[]`。

> 注：`search / part / bom / filter / resolve` 统一使用精简字段（`brand / stock / priceBreaks`）；仅 `substitute` 保留专有字段（`productModel / encapStandard / simScore / subLabel`）。`catalogs --match` 支持口语别名（TFT/GPS/功放/麦克风/WiFi/mcu 等），`--leaf` 仅列可用叶子。

`priceBreaks[]` 元素 `{startNumber, endNumber, price}`，`endNumber=-1` 表示无上限。

购买方式字段：
- `purchaseType`：`in_stock`（现货可购，立创自有库存）/ `preorder`（需预定，无现货）。
- `minOrderQty`：真实起购量。现货=拆零倍数 `splitRatio`；预定=PC 页 `convesionRatio`（`sourcing` 常 1000 起，`stocked` 常 1 起）。
- `preorderKind`（仅预定）：`sourcing` 委托代采 / `stocked` 立创周期备货 / `unknown` 未取到页面信息。
- `groupMinBuyNumber` / `groupPrice`（仅当有立推活动）：立推价要求的起购量与活动价；它是可选优惠，普通价仍可买。
