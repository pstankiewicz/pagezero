package ui

import (
	"runtime"
	"testing"
	"time"
)

// A window's test cleanup ends every background worker it started (the
// emulator watchers of a debug session, the Tools checks waiting for a frame),
// so later tests, the allocation ones above all, run without goroutines of
// earlier tests (audit 52 carry-over).
func TestRigCleanupLeavesNoGoroutines(t *testing.T) {
	time.Sleep(50 * time.Millisecond)
	before := runtime.NumGoroutine()
	t.Run("rig", func(t *testing.T) {
		r := newDebugRig(t)
		r.startDebugging()
		r.stopAt(1)
		s := r.s
		s.xtInit()
		// More results than the channel holds, and nobody draining it.
		for i := 0; i < cap(s.xt.ch)+4; i++ {
			go s.xtPost(func() {})
		}
		time.Sleep(20 * time.Millisecond)
		if runtime.NumGoroutine() <= before {
			t.Fatalf("the rig started no goroutines (%d), the test checks nothing", before)
		}
	})
	var now int
	for i := 0; i < 100; i++ {
		if now = runtime.NumGoroutine(); now <= before {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	buf := make([]byte, 1<<20)
	t.Fatalf("%d goroutines before the rig, %d after its cleanup:\n%s", before, now, buf[:runtime.Stack(buf, true)])
}
