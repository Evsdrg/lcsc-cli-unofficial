package main

import (
	"context"
	"sync/atomic"
	"testing"
)

func TestParallelForBoundsAndCancelsWork(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	const limit = 5
	started := make(chan struct{}, limit)
	var calls atomic.Int32
	done := make(chan struct{})
	go func() {
		defer close(done)
		parallelFor(ctx, 1000, limit, func(i int) {
			calls.Add(1)
			started <- struct{}{}
			<-ctx.Done()
		})
	}()
	for range limit {
		<-started
	}
	cancel()
	<-done
	if n := calls.Load(); n != limit {
		t.Fatalf("started %d tasks, want %d", n, limit)
	}
}
