package ide

import (
	"context"
	"errors"
	"runtime"
	"sync"
	"testing"
	"time"
)

// doOrdered keeps the order of 100+ calls, ends its goroutine when the queue
// is empty, and a failing call shows its error without stopping later calls.
func TestDoOrdered(t *testing.T) {
	d := &Debug{notify: func() {}}
	base := runtime.NumGoroutine()
	var mu sync.Mutex
	var got []int
	const n = 300
	for i := 0; i < n; i++ {
		d.doOrdered(func(ctx context.Context) error {
			mu.Lock()
			got = append(got, i)
			mu.Unlock()
			return nil
		})
	}
	waitCond(t, "all calls", func() bool { mu.Lock(); defer mu.Unlock(); return len(got) == n })
	mu.Lock()
	for i, v := range got {
		if v != i {
			t.Fatalf("call %d ran as number %d", v, i)
		}
	}
	mu.Unlock()
	waitCond(t, "the worker to end", func() bool {
		d.wmu.Lock()
		defer d.wmu.Unlock()
		return !d.wactive && len(d.wqueue) == 0 && runtime.NumGoroutine() <= base
	})

	// An error surfaces and the next call still runs.
	ran := make(chan struct{})
	d.doOrdered(func(ctx context.Context) error { return errors.New("boom") })
	d.doOrdered(func(ctx context.Context) error { close(ran); return nil })
	select {
	case <-ran:
	case <-time.After(5 * time.Second):
		t.Fatal("the call after a failure did not run")
	}
	waitCond(t, "the error", func() bool { d.mu.Lock(); defer d.mu.Unlock(); return d.err == "boom" })

	// A panic in one call does not stop the queue either.
	ran2 := make(chan struct{})
	d.doOrdered(func(ctx context.Context) error { panic("bad") })
	d.doOrdered(func(ctx context.Context) error { close(ran2); return nil })
	select {
	case <-ran2:
	case <-time.After(5 * time.Second):
		t.Fatal("the call after a panic did not run")
	}
}
