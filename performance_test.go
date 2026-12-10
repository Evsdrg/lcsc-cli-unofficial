package main

import (
	"context"
	"testing"
)

func BenchmarkPriceAtQty(b *testing.B) {
	breaks := make([]PriceBreak, 16)
	for i := range breaks {
		breaks[i] = PriceBreak{StartNumber: int64((15 - i) * 10), Price: float64(i) + 0.5}
	}
	var price float64
	b.ReportAllocs()
	for b.Loop() {
		price = priceAtQty(breaks, 67)
	}
	if price != 9.5 {
		b.Fatalf("price = %v", price)
	}
}

func BenchmarkParallelFor1000(b *testing.B) {
	results := make([]int, 1000)
	b.ReportAllocs()
	ctx := context.Background()
	for b.Loop() {
		parallelFor(ctx, len(results), batchConcurrency, func(i int) { results[i] = i })
	}
}
