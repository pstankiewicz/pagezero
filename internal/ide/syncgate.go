package ide

import (
	"context"
	"sync"
)

// syncGate orders breakpoint changes before the commands that run the
// program. Both go out from goroutines of their own (Debug.do), so a
// breakpoint toggled just before Continue could reach VICE after the program
// already ran past it. SyncBreakpoints counts itself in at once, on the
// caller's goroutine; a run command waits until every sync asked for before
// it has reached VICE.
type syncGate struct {
	mu   sync.Mutex
	n    int
	done chan struct{} // closed when n drops to 0
}

// begin counts a sync in; call it before starting the sync.
func (g *syncGate) begin() {
	g.mu.Lock()
	if g.n == 0 {
		g.done = make(chan struct{})
	}
	g.n++
	g.mu.Unlock()
}

// end counts a sync out.
func (g *syncGate) end() {
	g.mu.Lock()
	g.n--
	if g.n == 0 {
		close(g.done)
	}
	g.mu.Unlock()
}

// wait returns when no sync is outstanding, or when ctx ends.
func (g *syncGate) wait(ctx context.Context) {
	g.mu.Lock()
	n, ch := g.n, g.done
	g.mu.Unlock()
	if n == 0 {
		return
	}
	select {
	case <-ch:
	case <-ctx.Done():
	}
}

// doRun is do for a command that runs the program (continue, steps, run to,
// measure): it starts after the breakpoint syncs asked for before it.
func (d *Debug) doRun(f func(ctx context.Context) error) {
	d.do(func(ctx context.Context) error {
		d.gate.wait(ctx)
		return f(ctx)
	})
}

// WaitBreakpointsSynced returns when every breakpoint sync asked for before
// it has reached the session, or when ctx ends.
func (d *Debug) WaitBreakpointsSynced(ctx context.Context) {
	d.gate.wait(ctx)
}
