package debugger

import (
	"context"
	"testing"
	"time"

	"pagezero/internal/vice"
)

// TestRealTextMonitorCloseAfterStep closes the text monitor connection right
// after a single step, while VICE is still writing the step's stop (the
// disassembly line and the prompt) to it, and checks that the binary monitor
// still answers and that VICE still quits. VICE 3.10 notices a client that
// went away only by reading its connection; when a write to it fails first,
// it leaves the monitor without reading either connection and enters it
// again at every frame, so the binary monitor is never served again (a plain
// close made Stop kill VICE). The race is repeated on the one emulator.
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/debugger/ -run RealTextMonitorClose -v
func TestRealTextMonitorCloseAfterStep(t *testing.T) {
	cfg := realConfig(t)
	cfg.TextMonitor = true
	vs, err := vice.Launch(context.Background(), cfg, vice.Program{})
	if err != nil {
		t.Fatal(err)
	}
	stopped := false
	defer func() {
		if !stopped {
			_ = vs.Stop()
		}
	}()
	c := vs.Client()
	call := func() (context.Context, context.CancelFunc) {
		return context.WithTimeout(context.Background(), 5*time.Second)
	}
	for i := 0; i < 20; i++ {
		ctx, cancel := call()
		// Any command holds the CPU; the text monitor connects while it is held.
		if err := c.Ping(ctx); err != nil {
			cancel()
			t.Fatalf("round %d: ping: %v", i, err)
		}
		tm, err := NewTextMonitor(vs.TextAddr())
		if err != nil {
			cancel()
			t.Fatal(err)
		}
		if _, err := tm.ReadClock(ctx); err != nil {
			cancel()
			t.Fatalf("round %d: clock: %v", i, err)
		}
		// VICE answers the step before it runs the instruction and writes
		// the stop to the text monitor; close at once.
		if err := c.Advance(ctx, false, 1); err != nil {
			cancel()
			t.Fatalf("round %d: step: %v", i, err)
		}
		_ = tm.Close()
		cancel()
		// The binary monitor must still be served.
		ctx, cancel = call()
		err = c.Ping(ctx)
		cancel()
		if err != nil {
			t.Fatalf("round %d: the binary monitor stopped answering after the text monitor was closed: %v", i, err)
		}
	}
	stopped = true
	if err := vs.Stop(); err != nil {
		t.Fatalf("stop: %v", err)
	}
}
