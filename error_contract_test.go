package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"testing/iotest"
	"time"
)

func TestWriteJSONReportsErrors(t *testing.T) {
	var dst bytes.Buffer
	if err := writeJSON(&dst, make(chan int)); err == nil || dst.Len() != 0 {
		t.Fatalf("encode error = %v, bytes = %d", err, dst.Len())
	}
	if err := writeJSON(errorWriter{}, map[string]int{"a": 1}); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("write error = %v", err)
	}
}

type errorWriter struct{}

func (errorWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestWriteArtifactPreservesExistingFileOnReadError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.pdf")
	if err := os.WriteFile(path, []byte("previous"), 0o600); err != nil {
		t.Fatal(err)
	}
	broken := io.MultiReader(strings.NewReader("partial"), iotest.ErrReader(io.ErrUnexpectedEOF))
	if err := writeArtifact(path, broken); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("write error = %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "previous" {
		t.Fatalf("existing data = %q, err = %v", data, err)
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil || len(entries) != 1 {
		t.Fatalf("directory = %v, err = %v", entries, err)
	}
}

func TestExportEDAPartialFailure(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "C1_symbol.json"), 0o700); err != nil {
		t.Fatal(err)
	}
	if got := exportEDA(&EDAData{Code: "C1", Symbol: []byte(`{}`)}, "symbol", dir); got != 3 {
		t.Fatalf("exit = %d, want 3", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "C1_meta.json")); err != nil {
		t.Fatal(err)
	}
}

func TestReadResponseBodyLimitAndReadError(t *testing.T) {
	if body, err := readResponseBody(strings.NewReader("123"), 3); err != nil || string(body) != "123" {
		t.Fatalf("body = %q, err = %v", body, err)
	}
	if _, err := readResponseBody(strings.NewReader("1234"), 3); !errors.Is(err, errBodyTooLarge) {
		t.Fatalf("oversize error = %v", err)
	}
	if _, err := readResponseBody(iotest.ErrReader(io.ErrUnexpectedEOF), 3); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("read error = %v", err)
	}
}

func TestJSONCacheRejectsBusinessFailure(t *testing.T) {
	c := newTestClient(t, Config{TTLHours: 1})
	srv, count := countingServer(t, `{"code":500,"msg":"temporary failure"}`)
	c.store.Put(cacheKey(srv.URL), []byte(`{"code":500,"msg":"old invalid entry"}`), time.Hour)
	for range 2 {
		if _, err := getJSON[ListQuery](context.Background(), c, srv.URL, nil); err == nil || !strings.Contains(err.Error(), "temporary failure") {
			t.Fatalf("error = %v", err)
		}
	}
	if n := atomic.LoadInt32(count); n != 2 {
		t.Fatalf("requests = %d, want 2", n)
	}
}

func TestJSONCacheUsesValidStaleOnBusinessFailure(t *testing.T) {
	c := newTestClient(t, Config{StaleMode: "revalidate", TTLHours: 1})
	srv, count := countingServer(t, `{"code":500,"result":999}`)
	c.store.Put(cacheKey(srv.URL), []byte(`{"code":200,"result":123}`), -time.Hour)
	v, err := getJSON[int](context.Background(), c, srv.URL, nil)
	if v != 123 || err != nil || atomic.LoadInt32(count) != 1 {
		t.Fatalf("result = %d, err = %v, requests = %d", v, err, atomic.LoadInt32(count))
	}
	entry, _ := c.store.Get(cacheKey(srv.URL))
	if !strings.Contains(string(entry.Body), "123") {
		t.Fatalf("cached response = %q", entry.Body)
	}
}

func TestListDecodesFacetsOnDemandFromSameCache(t *testing.T) {
	var calls atomic.Int32
	c := listTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		fmt.Fprint(w, `{"code":200,"result":{"total":1,"productList":[{"code":"C1"}],"paramList":[{"parameterName":"rated"}]}}`)
	})
	q := ListQuery{Catalog: 1}
	products, summary, err := c.List(context.Background(), q)
	if err != nil || len(products) != 1 || summary.Total != 1 || len(summary.Params) != 0 {
		t.Fatalf("products = %v, summary = %+v, err = %v", products, summary, err)
	}
	q.WantFacets = true
	_, full, err := c.List(context.Background(), q)
	if err != nil || len(full.Params) != 1 || calls.Load() != 1 {
		t.Fatalf("full = %+v, requests = %d, err = %v", full, calls.Load(), err)
	}
}

func TestBOMIncompleteExitStatus(t *testing.T) {
	c := listTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("keyword") {
		case "C1":
			fmt.Fprint(w, `{"code":200,"result":{"productList":[]}}`)
		case "C2":
			fmt.Fprint(w, `{"code":500,"msg":"fixture lookup failed"}`)
		default:
			http.NotFound(w, r)
		}
	})
	for _, tc := range []struct {
		input  string
		status int
	}{
		{"C1 1\n", 2},
		{"C1 1\nC2 1\n", 3},
	} {
		path := filepath.Join(t.TempDir(), "bom.txt")
		if err := os.WriteFile(path, []byte(tc.input), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := cmdBom(context.Background(), c, path, 1, true); got != tc.status {
			t.Fatalf("input %q: exit = %d, want %d", tc.input, got, tc.status)
		}
	}
}

func TestPDFPartialDownload(t *testing.T) {
	c := listTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/phone/p/product/search":
			fmt.Fprint(w, `{"code":200,"result":{"productList":[{"code":"C1","id":1,"productSignId":"item1"}]}}`)
		case "/1.html":
			fmt.Fprint(w, `{"pdfDESProductId":"ABC"}`)
		case "/product/showProductPDFAndPCB":
			fmt.Fprint(w, `{"code":200,"result":{"fileTypeVOList":[{"fileType":"cert","detailVOList":[{"fileName":"first.pdf","fileUrl":"/first.pdf"},{"fileName":"second.pdf","fileUrl":"/second.pdf"}]}]}}`)
		case "/first.pdf":
			fmt.Fprint(w, "%PDF-fixture")
		default:
			http.NotFound(w, r)
		}
	})
	dir := t.TempDir()
	if got := cmdPDF(context.Background(), c, "C1", flags{ptype: "cert", json: true, out: dir}); got != 3 {
		t.Fatalf("exit = %d, want 3", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "first.pdf")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "second.pdf")); !os.IsNotExist(err) {
		t.Fatalf("failed PDF = %v", err)
	}
}
