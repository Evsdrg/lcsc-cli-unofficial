# `--json` 输出字段

- `search` → 数组：`code, model, brand, package, catalogId, stock, stockUnit, packageUnit, packageNumber, hasPrice, priceBreaks[]`
- `part` → 对象：`code, model, name, brand, package, category, pdfUrl, param{}, stock, stockJs, stockGd, packageUnit, packageNumber, minBuyNumber, weight, productCycle, coupon{}, priceBreaks[]`
- `substitute` → 数组：`productCode, productModel, brandName, encapStandard, simScore, subLabel[]`
  （`--price` 时每条多 `stock`/`unitPrice`，外层多 `originalPrice`）
- `resolve` → `{query, count, candidates[]}`（candidates 同 search 行）
- `pdf` → `{code, files[]}`，files 元素 `{category(spec|cert), name, url}`
- `eda` → `{code, title, package, model3d, thumb, szlcsc, symbol?, footprint?}`
- `filter` → `{total, capped, hasMore, products[], note?, facets?}`（`capped`=总数封顶 500，`note` 提示分页上限）
- `bom` → `{items[], total}`

`priceBreaks[]` 元素 `{startNumber, endNumber, price}`，`endNumber=-1` 表示无上限。
