package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestPlanListQueriesEncodedBudget(t *testing.T) {
	base := ListQuery{Catalog: 544, Keyword: "功率电感", Standards: []string{"SMD,4x4mm"}, Page: 1, PageSize: 30, InStock: true}
	groups := []ParamGroup{
		{Code: "param_a", Values: []string{"甲", "乙", "丙", "丁"}},
		{Code: "param_b", Values: []string{"±1%", "±2%", "±3%", "±4%"}},
	}
	budget := len(listPath) + len(base.values().Encode()) + 78
	queries, err := planListQueries(base, groups, budget)
	if err != nil || len(queries) < 2 {
		t.Fatalf("planned %d queries, err = %v", len(queries), err)
	}
	pairs := make(map[string]int)
	for _, q := range queries {
		uri := listPath + "?" + q.values().Encode()
		if len(uri) > budget || q.Keyword != base.Keyword || !q.InStock || !slices.Equal(q.Standards, base.Standards) {
			t.Fatalf("invalid query %s", uri)
		}
		for _, a := range strings.Split(q.Params[0], "$") {
			for _, b := range strings.Split(q.Params[1], "$") {
				pairs[a+"/"+b]++
			}
		}
	}
	for _, a := range groups[0].Values {
		for _, b := range groups[1].Values {
			if count := pairs[a+"@param_a/"+b+"@param_b"]; count != 1 {
				t.Errorf("pair %q/%q appears %d times", a, b, count)
			}
		}
	}
	if _, err := planListQueries(base, nil, 10); err == nil {
		t.Fatal("oversized fixed query accepted")
	}
}

type listTestTransport struct{ server *url.URL }

func (tr listTestTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	patched := r.Clone(r.Context())
	patched.URL.Scheme, patched.URL.Host = tr.server.Scheme, tr.server.Host
	return http.DefaultTransport.RoundTrip(patched)
}

func listTestClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	address, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	c := newTestClient(t, Config{})
	c.http.Transport = listTestTransport{address}
	return c
}

func TestQueryListPageMergeAcrossPages(t *testing.T) {
	c := listTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.URL.Path != listPath || q.Get("stock") != "true" || q.Get("standard") != "SMD,4x4mm" || q.Get("pageSize") != "30" {
			t.Errorf("unexpected request %s", r.URL)
			http.Error(w, "bad query", http.StatusBadRequest)
			return
		}
		start := 1
		if q.Get("catalog") == "2" {
			start = 2
		}
		pg, _ := strconv.Atoi(q.Get("currPage"))
		var items []Product
		for i := (pg - 1) * 30; i < min(35, pg*30); i++ {
			id := 2*i + start
			if start == 2 && i == 0 {
				id = 1 // Duplicate across shards.
			}
			items = append(items, Product{Code: fmt.Sprintf("C%d", id), PriceList: []PriceBreak{{Price: float64(id)}}})
		}
		_ = json.NewEncoder(w).Encode(apiResponse[listResult]{Code: 200, Result: listResult{ProductList: items, Total: 35}})
	})
	q := ListQuery{Catalog: 1, InStock: true, Sort: 1, Standards: []string{"SMD,4x4mm"}}
	other := q
	other.Catalog = 2
	queries := []ListQuery{q, other}
	for _, tc := range []struct{ page, first, n int }{{1, 1, 30}, {2, 32, 30}, {3, 62, 9}, {4, 0, 0}} {
		got, err := queryListPage(context.Background(), c, queries, tc.page, 30)
		if err != nil || len(got.products) != tc.n || got.hasMore != (tc.page < 3) {
			t.Fatalf("page %d: count=%d more=%v err=%v", tc.page, len(got.products), got.hasMore, err)
		}
		for i, p := range got.products {
			id := tc.first + i
			if tc.page == 1 && i > 0 {
				id++
			}
			if p.Code != fmt.Sprintf("C%d", id) {
				t.Fatalf("page %d product %d: %s, want C%d", tc.page, i, p.Code, id)
			}
		}
	}
	if _, err := queryListPage(context.Background(), c, queries, int(^uint(0)>>1), 30); err == nil {
		t.Fatal("unbounded page accepted")
	}
}

func TestMergeListBatchesInterleavesUnevenShards(t *testing.T) {
	batches := [][]Product{
		{{Code: "C1"}, {Code: "C4"}},
		nil,
		{{Code: "c1"}},
		{{Code: "C2"}, {Code: "C3"}, {Code: "C5"}, {Code: "C6"}},
	}
	got := mergeListBatches(batches, 6, 4)
	var codes []string
	for _, product := range got {
		codes = append(codes, product.Code)
	}
	if want := []string{"C1", "C2", "C4", "C3", "C5"}; !slices.Equal(codes, want) {
		t.Fatalf("codes = %v, want %v", codes, want)
	}
}

func TestSortProductsPutsUnpricedLast(t *testing.T) {
	for _, mode := range []int{1, 2} {
		products := []Product{{Code: "unknown"}, {Code: "low", PriceList: []PriceBreak{{Price: 1}}}, {Code: "high", PriceList: []PriceBreak{{Price: 2}}}}
		sortProducts(products, mode)
		if products[2].Code != "unknown" || (products[0].Code == "low") != (mode == 1) {
			t.Fatalf("mode %d: %+v", mode, products)
		}
	}
}
