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

	r.attachFn = func(debugger.Options) (DebugSession, error) { return nil, errors.New("attach failed") }
	r.startDebug()
	second := <-r.sessions
	second.end(nil, "Cannot initialize SID engine\n")
	r.wait("failed", func(st Status) bool { return !st.Busy && !st.Running })
	out, ok := r.ctl.EmulatorOutput()
	if !ok || out != "Cannot initialize SID engine\n" {
		t.Fatalf("EmulatorOutput = %q, %v", out, ok)
	}
}
