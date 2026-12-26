package mcp

import (
	"context"
	"time"

	"pagezero/internal/debugger"
	"pagezero/internal/ide"
)

// The tools that stop the program at hooks of their own (answer_keys, type
// with wait "read" and {stop}) let it go again when they end. Debug.Continue
// works on a goroutine of its own: right after it the session still reports
// the old stop, so a tool that returned then let the next call (pause, for
// one) find the program stopped at a hook that is gone (audit 73, R73-B2).

// hookReleaseWait bounds how long a tool waits for the program to leave its
// hook stops; hookResend is how long one Continue may take before it is sent
// again (a Continue that failed leaves the stop as it was).
const (
	hookReleaseWait = 2 * time.Second
	hookResend      = 500 * time.Millisecond
)

// isHookStop says whether st is a stop at one of the tool's own hook
// breakpoints: a breakpoint stop at one of hooks. The tools refuse to run
// when the agent has a breakpoint at a hook address, so such a stop is
// theirs; a pause or a step that lands there is not.
func isHookStop(st *debugger.Stop, hooks []uint16) bool {
	if st == nil || st.Reason != debugger.ReasonBreakpoint {
		return false
	}
	for _, h := range hooks {
		if st.PC == h {
			return true
		}
	}
	return false
}

// releaseHookStops lets the program go from any stop at one of hooks and
// returns when the session reports it running, stopped elsewhere (that stop
// stays) or ended, or after hookReleaseWait. Call it after the hooks were
// taken out and that change reached the emulator (WaitBreakpointsSynced): a
// stop at a hook that comes after the first Continue is let go as well.
func (s *Server) releaseHookStops(ctx context.Context, d *ide.Debug, hooks ...uint16) {
	var (
		sent   uint64
		sentAt time.Time
	)
	s.wait(ctx, hookReleaseWait, func() bool {
		st := d.Status()
		if !st.Active || st.State == debugger.Exited || !st.Stopped() {
			return true
		}
		if !isHookStop(st.Stop, hooks) {
			return true // stopped for another reason: that stop is the agent's
		}
		if sentAt.IsZero() || st.Stop.Seq != sent || time.Since(sentAt) >= hookResend {
			sent, sentAt = st.Stop.Seq, time.Now()
			d.Continue()
		}
		return false
	})
}

// afterHooks waits until the removal of a tool's hooks reached the emulator
// and then lets the program go from any stop at them. It does not end with
// ctx (the sync waits up to 5 s, the release up to hookReleaseWait), so a
// cancelled call still leaves the program running rather than stopped at a
// breakpoint that is gone.
func (s *Server) afterHooks(ctx context.Context, d *ide.Debug, hooks ...uint16) {
	own := context.WithoutCancel(ctx)
	sctx, cancel := context.WithTimeout(own, 5*time.Second)
	d.WaitBreakpointsSynced(sctx)
	cancel()
	s.releaseHookStops(own, d, hooks...)
}
