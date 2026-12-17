package ide

import (
	"testing"

	"pagezero/internal/debugger"
	"pagezero/internal/ide/idetest"
)

// A refused condition is repaired in the same session: the corrected setting
// clears the old refusal and reaches the debugger.
func TestRefusedBreakpointSettingsCanBeCorrected(t *testing.T) {
	r := newRig(t, map[string]string{"a.bas": "10 print 1\n20 print 2\n30 end\n"}, basicProject)
	fake := idetest.New()
	r.attachFn = func(debugger.Options) (DebugSession, error) { return fake, nil }
	r.startDebug()
	r.wait("debugging", func(st Status) bool { return st.Debug.Active && !st.Busy })

	r.ctl.Breakpoints.Toggle("a.bas", 2)
	r.ctl.Breakpoints.Update("a.bas", 2, func(b *Breakpoint) { b.Condition = "A $$ 1" })
	r.ctl.BreakpointsChanged()
	waitCond(t, "refusal", func() bool { b, _ := r.ctl.Breakpoints.Get("a.bas", 2); return b.Err != "" })

	r.ctl.Breakpoints.Update("a.bas", 2, func(b *Breakpoint) { b.Condition = "A == 2" })
	if b, _ := r.ctl.Breakpoints.Get("a.bas", 2); b.Err != "" {
		t.Fatalf("the old refusal stays after the condition changed: %q", b.Err)
	}
	r.ctl.BreakpointsChanged()
	waitCond(t, "set", func() bool { return hasCall(fake, `AddBreakpoint a.bas:2 basic=true cond="A == 2"`) })
	if b, _ := r.ctl.Breakpoints.Get("a.bas", 2); b.Err != "" {
		t.Fatalf("Err = %q", b.Err)
	}
	r.ctl.Shutdown()
}
