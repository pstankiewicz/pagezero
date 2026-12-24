package debugger

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"pagezero/internal/vice"
	"pagezero/internal/vice/binmon"
)

// A breakpoint on a drive loop of 3 cycles (JMP *) must not wedge the binary
// monitor: the session parks the drive's checkpoints at the stop (R66A-R1).
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/debugger/ -run RealDriveTightLoop -v
func TestRealDriveTightLoopBreakpoint(t *testing.T) {
	if os.Getenv("PAGEZERO_VICE_TESTS") != "1" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to run tests against a real VICE")
	}
	cfg := realConfig(t)
	cfg.TextMonitor = true
	cfg.ExtraArgs = []string{"-drive8truedrive", "-drive8type", "1541"}
	vs, err := vice.Launch(context.Background(), cfg, vice.Program{})
	if err != nil {
		t.Fatal(err)
	}
	defer vs.Stop()
	c := vs.Client()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	time.Sleep(2 * time.Second)
	// $0500 JMP $0500
	if err := c.MemorySet(ctx, binmon.MemDrive8, 0, 0x0500, []byte{0x4C, 0x00, 0x05}, false); err != nil {
		t.Fatal(err)
	}
	tm, err := NewTextMonitor(vs.TextAddr())
	if err != nil {
		t.Fatal(err)
	}
	defer tm.Close()
	s, err := Attach(ctx, c, Options{Drive: tm, CallTimeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.AddBreakpoint(ctx, BreakpointSpec{Addr: 0x0500, Space: binmon.MemDrive8}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.RegistersSet(ctx, binmon.MemDrive8, []binmon.RegisterValue{{ID: 3, Value: 0x0500}}); err != nil {
		t.Fatal(err)
	}
	// The RegistersSet halts the computer; that stop may be published at any
	// time, before or during the wait (R67B-R1). Each computer stop is let go
	// again, so the next wait is for a new stop.
	var st *Stop
	for i := 0; i < 20; i++ {
		if st, err = s.WaitStopped(ctx); err != nil {
			t.Fatal(err)
		}
		if st.HasDrive {
			break
		}
		if err := s.Continue(ctx); err != nil && !errors.Is(err, ErrNotStopped) {
			t.Fatal(err)
		}
	}
	if !st.HasDrive || st.Drive.PC != 0x0500 {
		t.Fatalf("stop %+v", st)
	}
	for i := 0; i < 3; i++ {
		rctx, rcancel := context.WithTimeout(ctx, 3*time.Second)
		_, err := s.ReadMemory(rctx, BankCPU, 0x0400, 4)
		rcancel()
		if err != nil {
			t.Fatalf("read %d: %v", i, err)
		}
	}
}

// A step onto a breakpoint, then another step: the second one moves
// (R66A-B1), with breakpoints on both the subroutine and its RTS.
func TestRealStepFromABreakpointMoves(t *testing.T) {
	e := startReal(t, Options{})
	ctx := e.ctx()
	_, err := e.dbg.AddBreakpoint(ctx, BreakpointSpec{Addr: addrSub})
	e.must(err)
	rts, err := e.dbg.AddBreakpoint(ctx, BreakpointSpec{Addr: addrReturn})
	e.must(err)
	e.must(e.dbg.Autostart(ctx, e.prg, AutostartOptions{StartAddr: addrStart, HasStartAddr: true}))
	e.stop(addrSub, ReasonBreakpoint)
	e.must(e.dbg.StepInto(ctx)) // INX onto the breakpoint at the RTS
	e.stop(addrReturn, ReasonStep)
	e.must(e.dbg.StepInto(ctx)) // RTS: must move, not stop again at $081B
	e.stop(addrAfter, ReasonStep)
	for _, p := range e.dbg.Points() {
		if p.ID == rts.ID && p.Hits != 0 {
			t.Fatalf("the RTS breakpoint was hit %d times by steps", p.Hits)
		}
	}
}
