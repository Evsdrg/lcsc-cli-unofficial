# `--json` 输出字段

- `search` → 数组：`code, model, brand, package, catalogId, catalogName, stock, stockUnit, stockJs, stockGd, packageUnit, packageNumber, minBuyNumber, weight, productCycle, coupon{}, hasPrice, priceBreaks[]`
- `part` → 对象：`code, model, name, brand, package, category, pdfUrl, param{}, stock, stockJs, stockGd, packageUnit, packageNumber, minBuyNumber, weight, productCycle, coupon{}, priceBreaks[]`
- `substitute` → 数组：`productCode, productModel, brandName, encapStandard, simScore, subLabel[]`
  （`--price` 时每条多 `stock`/`unitPrice`，外层多 `originalPrice`）
- `resolve` → `{query, count, candidates[]}`（candidates 同 search 行）
- `pdf` → `{code, files[]}`，files 元素 `{category(spec|cert), name, url}`
- `eda` → `{code, title, package, model3d, thumb, szlcsc, symbol?, footprint?}`
- `filter` → `{total, capped, hasMore, products[], note?, facets?}`（`capped`=总数封顶 500，`note` 提示分页上限）；`products[]` 与 search/part 对齐：`code, model, brand, package, catalogId, catalogName, stock, stockUnit, stockJs, stockGd, packageUnit, packageNumber, minBuyNumber, weight, productCycle, coupon{}, priceBreaks[]`。加 `--raw` 则返回立创原始字段（`brandName / totalStockNumber / priceList` …）
- `bom` → `{items[], total, orderTotal}`，items 元素 `{code, model, brand, package, qty, stock, minBuyNumber?, splitRatio?, orderQty, unitPrice, orderUnitPrice, lineTotal, orderCost, ok, shortage?, belowMoq?, priceBreaks[]}`（`unitPrice`=需求量对应阶梯价，`orderUnitPrice`=实际下单量对应阶梯价）；`total`=按需求量估算，`orderTotal`=按起订量的实际采购额；有对应行时顶层多 `shortageCount` / `belowMoqCount`

> 注：`search / part / bom / filter / resolve` 统一使用精简字段（`brand / stock / priceBreaks`）；仅 `substitute` 保留专有字段（`productModel / encapStandard / simScore / subLabel`）。`catalogs --match` 支持口语别名（TFT/GPS/功放/麦克风/WiFi/mcu 等），`--leaf` 仅列可用叶子。

`priceBreaks[]` 元素 `{startNumber, endNumber, price}`，`endNumber=-1` 表示无上限。
