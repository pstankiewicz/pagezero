package ide

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"pagezero/internal/debugger"
	"pagezero/internal/ide/idetest"
)

// slowContinue is a session whose Continue takes until released (a loaded
// machine: the commands before the resume are slow), and whose Pause stops a
// running program and leaves a stopped one alone, as debugger.Session does.
type slowContinue struct {
	*idetest.Session
	release chan struct{}
	mu      sync.Mutex
	order   []string
}

func (f *slowContinue) log(s string) {
	f.mu.Lock()
	f.order = append(f.order, s)
	f.mu.Unlock()
}

func (f *slowContinue) got() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.order)
}

func (f *slowContinue) Continue(ctx context.Context) error {
	<-f.release
	f.log("continue")
	return f.Session.Continue(ctx)
}

func (f *slowContinue) Pause(context.Context) error {
	if f.Session.State() == debugger.Stopped {
		f.log("pause (stopped)")
		return nil
	}
	f.log("pause")
	f.StopAt(0x0812, debugger.ReasonPause, "", 0)
	return nil
}

// A Pause asked for after a Continue that has not reached the session yet
// comes after it: the program ends stopped. Before, the Pause got there
// first, found the program stopped and did nothing, and the Continue then
// let it run: an MCP client that called resume and pause got "stopped" and
// its read_memory then failed with "no emulator is running".
func TestPauseAfterPendingContinue(t *testing.T) {
	fake := &slowContinue{Session: idetest.New(), release: make(chan struct{})}
	d := newDebug(fake, &Breakpoints{}, nil, false, nil)
	d.start()
	defer d.Close()
	fake.StopAt(0x0810, debugger.ReasonBreakpoint, "", 0)
	waitCond(t, "the stop", func() bool { return d.Status().Stopped() && d.Current() })

	d.Continue()
	if !d.RunPending() || d.Current() {
		t.Fatal("a Continue on its way must make the status not current")
	}
	d.Pause()
	time.Sleep(50 * time.Millisecond)
	if got := fake.got(); len(got) != 0 {
		t.Fatalf("the pause went before the continue: %v", got)
	}
	close(fake.release)
	waitCond(t, "the pause", func() bool { return d.Current() && d.Status().Stopped() })
	if got := fake.got(); !slices.Equal(got, []string{"continue", "pause"}) {
		t.Fatalf("order %v", got)
	}
	if st := d.Status(); st.Stop == nil || st.Stop.PC != 0x0812 {
		t.Fatalf("stop %+v", st.Stop)
	}
}
