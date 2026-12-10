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

// slowSync is a session whose breakpoint changes take until released, and
// which records the order in which changes and run commands reach it.
type slowSync struct {
	*driveFake
	release chan struct{}
	mu      sync.Mutex
	order   []string
}

func (f *slowSync) log(s string) {
	f.mu.Lock()
	f.order = append(f.order, s)
	f.mu.Unlock()
}

func (f *slowSync) got() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.order)
}

func (f *slowSync) AddBreakpoint(ctx context.Context, spec debugger.BreakpointSpec) (debugger.Point, error) {
	<-f.release
	f.log("add")
	return f.driveFake.AddBreakpoint(ctx, spec)
}

func (f *slowSync) RemovePoint(ctx context.Context, id int) error {
	<-f.release
	f.log("remove")
	return f.driveFake.RemovePoint(ctx, id)
}

func (f *slowSync) Continue(ctx context.Context) error {
	f.log("continue")
	return f.driveFake.Continue(ctx)
}

func (f *slowSync) DriveContinue(ctx context.Context) error {
	f.log("drive continue")
	return f.driveFake.DriveContinue(ctx)
}

// A breakpoint toggled just before Continue reaches the session before the
// Continue does, though the change is slow: for the computer and for a drive.
func TestBreakpointSyncBeforeRun(t *testing.T) {
	fake := &slowSync{driveFake: &driveFake{Session: idetest.New()}, release: make(chan struct{})}
	bps := &Breakpoints{}
	d := newDebug(fake, bps, nil, false, nil)
	d.mach.ID = "c64"
	d.start()
	defer d.Close()
	fake.StopAt(0x0810, debugger.ReasonBreakpoint, "", 0)
	waitCond(t, "the stop", func() bool { return d.Status().Stopped() })

	bps.Toggle("main.asm", 3)
	d.SyncBreakpoints()
	d.Continue()
	time.Sleep(50 * time.Millisecond)
	if got := fake.got(); len(got) != 0 {
		t.Fatalf("ran before the breakpoint was in: %v", got)
	}
	close(fake.release)
	waitCond(t, "the continue", func() bool { return len(fake.got()) == 2 })
	if got := fake.got(); !slices.Equal(got, []string{"add", "continue"}) {
		t.Fatalf("order %v", got)
	}

	// The same with a drive as the target and a breakpoint removed.
	fake.StopAt(0x0810, debugger.ReasonBreakpoint, "", 0)
	waitCond(t, "the stop", func() bool { return d.Status().Stopped() })
	done := make(chan error, 1)
	d.SetTarget(8, func(err error) { done <- err })
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	fake.release = make(chan struct{})
	bps.Toggle("main.asm", 3)
	d.SyncBreakpoints()
	d.Continue()
	time.Sleep(50 * time.Millisecond)
	if got := fake.got(); len(got) != 2 {
		t.Fatalf("ran before the breakpoint was out: %v", got)
	}
	close(fake.release)
	waitCond(t, "the drive continue", func() bool { return len(fake.got()) == 4 })
	if got := fake.got()[2:]; !slices.Equal(got, []string{"remove", "drive continue"}) {
		t.Fatalf("order %v", got)
	}
}
