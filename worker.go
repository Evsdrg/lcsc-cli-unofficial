package main

import (
	"context"
	"sync"
	"sync/atomic"
)

// batchConcurrency limits concurrent lookups made by a batch in one CLI process.
const batchConcurrency = 5

// parallelFor starts at most limit workers and stops taking work on cancellation.
func parallelFor(ctx context.Context, n, limit int, fn func(int)) {
	var next atomic.Int64
	var workers sync.WaitGroup
	for range min(n, max(1, limit)) {
		workers.Go(func() {
			for ctx.Err() == nil {
				i := next.Add(1) - 1
				if i >= int64(n) || ctx.Err() != nil {
					return
				}
				fn(int(i))
			}
		})
	}
	workers.Wait()
}
