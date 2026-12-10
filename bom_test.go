package main

import (
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
)

// 验证按起订量计算的实际下单量与采购成本。
func TestBomOrderQty(t *testing.T) {
	cases := []struct {
		qty       int
		minBuy    int64
		wantOrder int
		wantBelow bool
	}{
		{1, 3000, 3000, true},
		{3000, 3000, 3000, false},
		{5000, 3000, 5000, false},
		{100, 0, 100, false}, // 无起订量
		{500, 840, 840, true},
	}
	for _, c := range cases {
		orderQty, below := bomOrderQty(c.qty, c.minBuy)
		if orderQty != c.wantOrder || below != c.wantBelow {
			t.Errorf("qty=%d minBuy=%d -> orderQty=%d below=%v, want %d/%v",
				c.qty, c.minBuy, orderQty, below, c.wantOrder, c.wantBelow)
		}
	}
}

func TestParseBomReader(t *testing.T) {
	input := "# 注释\nc841384 2\n\nTPS22996DRLR 3\nC84610\nC9999,100 # 备注\nC123abc 3\nC222 0\nC333 大量\nC444 1 extra\n"
	lines, skipped, err := parseBomReader(strings.NewReader(input), 1)
	want := []bomLine{{"C841384", 2}, {"C84610", 1}, {"C9999", 100}}
	if err != nil || !slices.Equal(lines, want) {
		t.Fatalf("lines = %+v, err = %v, want %+v", lines, err, want)
	}
	for i, text := range []string{"第 4 行", "第 7 行", "第 8 行", "第 9 行", "第 10 行"} {
		if len(skipped) != 5 || !strings.Contains(skipped[i], text) {
			t.Fatalf("skipped = %v", skipped)
		}
	}
}

func TestParseBomReaderReadError(t *testing.T) {
	r := io.MultiReader(strings.NewReader("C123 1\n"), iotest.ErrReader(io.ErrUnexpectedEOF))
	lines, skipped, err := parseBomReader(r, 1)
	if !errors.Is(err, io.ErrUnexpectedEOF) || lines != nil || skipped != nil {
		t.Fatalf("lines = %v, skipped = %v, err = %v", lines, skipped, err)
	}
}
