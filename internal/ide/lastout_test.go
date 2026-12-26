package ide

import (
	"errors"
	"testing"

	"pagezero/internal/debugger"
)

// EmulatorOutput follows the emulator that was started last, also when its
// start failed after the process began (audit 72, R72-P2).
func TestEmulatorOutputOfFailedStart(t *testing.T) {
	r := newRig(t, map[string]string{"a.bas": "10 print 1\n"}, basicProject)
	r.start(true)
	first := <-r.sessions
	r.wait("running", func(st Status) bool { return st.Running })
	first.end(nil, "first emulator\n")
	r.wait("ended", func(st Status) bool { return !st.Running && !st.Busy })

	// attach fails only after the emulator output is set: a failing attach
	// makes the controller stop the session, and the fake's Stop would
	// otherwise win the race and leave the output empty.
	gate := make(chan struct{})
	r.attachFn = func(debugger.Options) (DebugSession, error) {
		<-gate
		return nil, errors.New("attach failed")
	}
	r.startDebug()
	second := <-r.sessions
	second.end(nil, "Cannot initialize SID engine\n")
	close(gate)
	r.wait("failed", func(st Status) bool { return !st.Busy && !st.Running })
	out, ok := r.ctl.EmulatorOutput()
	if !ok || out != "Cannot initialize SID engine\n" {
		t.Fatalf("EmulatorOutput = %q, %v", out, ok)
	}
}
