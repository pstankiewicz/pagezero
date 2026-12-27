package ide

import (
	"context"
	"sync"

	"pagezero/internal/debugger"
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

// wait returns when no sync is outstanding, or when ctx ends. It waits for
// every counted job, also one begun after the caller asked: a run command
// asked for right after a Pause may be sent before it.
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

// pending reports whether a counted job is outstanding.
func (g *syncGate) pending() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.n > 0
}

// doRun is do for a command that runs the program (continue, steps, run to,
// measure): it starts after the breakpoint syncs asked for before it. It is
// counted in d.runs from the caller's goroutine on, so a Pause asked for
// after it is not taken before it (see Pause and Current).
func (d *Debug) doRun(f func(ctx context.Context) error) {
	d.runs.begin()
	d.do(func(ctx context.Context) error {
		defer d.runs.end()
		d.gate.wait(ctx)
		return f(ctx)
	})
}

// RunPending reports whether a command that runs the program (Continue, a
// step, run to) was asked for and has not reached the session yet. Until it
// has, the status still shows the stop it will leave.
func (d *Debug) RunPending() bool { return d.runs.pending() }

// Current reports whether the status is the session's own state: no run
// command is on its way, and the state and the last stop the events brought
// are the session's. Right after Continue or Pause the status can be older
// (the commands and the events travel on goroutines of their own); a caller
// that acts on "stopped" (pause, then read memory) waits for Current first.
func (d *Debug) Current() bool {
	if d.runs.pending() {
		return false
	}
	state, last := d.sess.State(), d.sess.LastStop()
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return true // the session is over: nothing will change
	}
	if d.state != state {
		return false
	}
	if state != debugger.Stopped {
		return true
	}
	if last == nil || d.stop == nil {
		return last == nil && d.stop == nil
	}
	return last.Seq == d.stop.Seq
}

// WaitBreakpointsSynced returns when every breakpoint sync asked for before
// it has reached the session, or when ctx ends.
func (d *Debug) WaitBreakpointsSynced(ctx context.Context) {
	d.gate.wait(ctx)
}
