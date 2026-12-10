package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
)

const (
	listPath       = "/phone/p/product/list"
	listPageSize   = 30
	listURIBudget  = 3900 // 保守预算，包含路径和整个编码后的查询字符串。
	listShardLimit = 32
	listReadLimit  = 120 // 一次合并查询的列表请求预算，不含参数解析与详情补全。
)

type filterInputError struct{ error }

func filterExit(err error) int {
	var input filterInputError
	if errors.As(err, &input) {
		return failUsage("%v", err)
	}
	return failErr(err)
}

func prepareListQueries(ctx context.Context, c *Client, catalog int64, keyword string, f flags) ([]ListQuery, error) {
	q := ListQuery{
		Catalog: catalog, Keyword: keyword, Page: f.page, PageSize: f.limit,
		Sort: f.sort, InStock: !f.preorder, Brands: f.brands, Standards: f.packages,
		Arranges: f.arranges, PriceMin: f.minPrice, PriceMax: f.maxPrice, WantFacets: f.facets,
	}
	var groups []ParamGroup
	if len(f.params) > 0 {
		_, facets, err := c.List(ctx, ListQuery{Catalog: catalog, Page: 1, PageSize: 1, WantFacets: true})
		if err != nil {
			return nil, err
		}
		var brands, standards []string
		groups, brands, standards, err = newParamResolver(facets).resolveParamExprs(f.params)
		if err != nil {
			return nil, filterInputError{err}
		}
		q.Brands = append(slices.Clone(q.Brands), brands...)
		q.Standards = append(slices.Clone(q.Standards), standards...)
	}
	queries, err := planListQueries(q, groups, listURIBudget)
	if err != nil {
		return nil, filterInputError{err}
	}
	return queries, nil
}

// planListQueries 固定每个参数组的其他条件，将过长的多值 OR 拆为多个请求。
func planListQueries(base ListQuery, groups []ParamGroup, budget int) ([]ListQuery, error) {
	var queries []ListQuery
	var plan func([]ParamGroup) error
	plan = func(groups []ParamGroup) error {
		q := base
		longest, size := -1, 0
		for i, group := range groups {
			param := group.String()
			q.Params = append(q.Params, param)
			if len(group.Values) > 1 && len(param) > size {
				longest, size = i, len(param)
			}
		}
		// 为合并分页、预定探测和页大小变化预留额外字符。
		if len(listPath)+1+len(q.values().Encode())+8 <= budget {
			if len(queries) == listShardLimit {
				return fmt.Errorf("筛选超过 %d 个分片，请缩小参数范围", listShardLimit)
			}
			queries = append(queries, q)
			return nil
		}
		if longest < 0 {
			return fmt.Errorf("筛选条件编码后超过 %d 字节，请缩短查询词或减少条件", budget)
		}
		sub := slices.Clone(groups)
		values := sub[longest].Values
		mid := len(values) / 2
		sub[longest].Values = values[:mid]
		if err := plan(sub); err != nil {
			return err
		}
		sub[longest].Values = values[mid:]
		return plan(sub)
	}
	if err := plan(groups); err != nil {
		return nil, err
	}
	return queries, nil
}

type listPage struct {
	products []Product
	facets   *Facets
	hasMore  bool
}

// queryListPage 合并分类或分片。读取各路前缀后按 C 编号去重，再对候选窗口分页。
func queryListPage(ctx context.Context, c *Client, queries []ListQuery, page, size int) (listPage, error) {
	if len(queries) == 0 {
		return listPage{}, nil
	}
	if len(queries) == 1 {
		q := queries[0]
		q.Page, q.PageSize = page, size
		products, facets, err := c.List(ctx, q)
		if err != nil {
			return listPage{}, err
		}
		hasMore := len(products) == size && (facets.Total >= listTotalCap || page <= (facets.Total-1)/size)
		return listPage{products: products, facets: facets, hasMore: hasMore}, nil
	}
	if page > listFetchLimit/size {
		return listPage{}, filterInputError{fmt.Errorf("合并分页最多查询前 %d 条，请缩小筛选范围", listFetchLimit)}
	}
	end := page * size
	pages := min(end/listPageSize+1, listFetchLimit/listPageSize)
	batches := make([][]Product, len(queries))
	var out listPage
	requests := 0
	var mayHaveMore bool
	for i, q := range queries {
		for pg := 1; pg <= pages; pg++ {
			if requests == listReadLimit {
				return listPage{}, filterInputError{fmt.Errorf("合并分页超过 %d 次列表请求，请缩小筛选范围", listReadLimit)}
			}
			requests++
			q.Page, q.PageSize = pg, listPageSize
			q.WantFacets = q.WantFacets && out.facets == nil
			products, facets, err := c.List(ctx, q)
			if err != nil {
				return listPage{}, err
			}
			if out.facets == nil {
				out.facets = facets
			}
			batches[i] = append(batches[i], products...)
			more := len(products) >= listPageSize && (facets.Total >= listTotalCap || facets.Total > pg*listPageSize)
			if !more {
				break
			}
			mayHaveMore = mayHaveMore || pg == pages
		}
	}
	mode := queries[0].Sort
	merged := mergeListBatches(batches, mode, end)
	start := end - size
	if start < len(merged) {
		out.products = merged[start:min(end, len(merged))]
	}
	out.hasMore = len(merged) > end || (len(out.products) > 0 && mayHaveMore && end < listFetchLimit)
	return out, nil
}

// mergeListBatches 按各路排名交错并去重。价格和库存排序需要检查整个候选窗口。
func mergeListBatches(batches [][]Product, mode, end int) []Product {
	locallySortable := mode == 1 || mode == 2 || mode == 8 || mode == 9
	active := make([][]Product, 0, len(batches))
	for _, batch := range batches {
		if len(batch) > 0 {
			active = append(active, batch)
		}
	}
	seen := make(map[string]struct{})
	var merged []Product
	for len(active) > 0 {
		remaining := active[:0]
		for _, batch := range active {
			if len(batch) > 1 {
				remaining = append(remaining, batch[1:])
			}
			p := batch[0]
			key := normalizeCode(p.Code)
			if _, exists := seen[key]; key == "" || exists {
				continue
			}
			seen[key] = struct{}{}
			merged = append(merged, p)
			if !locallySortable && len(merged) > end {
				return merged
			}
		}
		active = remaining
	}
	sortProducts(merged, mode)
	return merged
}
