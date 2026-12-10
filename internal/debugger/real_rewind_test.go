package debugger

// Reverse debugging against a real VICE (see real_test.go for how to run):
// step forward, back again with the registers and memory as recorded, Step
// Back after a free run, Step Back Over a JSR, and Run Back to a breakpoint.

import (
	"bytes"
	"os"
	"testing"
	"time"
)

func TestRealRewind(t *testing.T) {
	e := startReal(t, Options{Rewind: RewindOptions{Enabled: true, Dir: t.TempDir(), Every: 200 * time.Millisecond}})
	ctx := e.ctx()
	bp, err := e.dbg.AddBreakpoint(ctx, BreakpointSpec{Addr: addrCall})
	e.must(err)
	e.must(e.dbg.Autostart(ctx, e.prg, AutostartOptions{StartAddr: addrStart, HasStartAddr: true}))
	e.stop(addrCall, ReasonBreakpoint)
	e.must(e.dbg.SetPointEnabled(ctx, bp.ID, false))

	type rec struct {
		regs Registers
		zp   []byte
	}
	read := func() rec {
		st, err := e.dbg.WaitStopped(ctx)
		e.must(err)
		v, err := e.dbg.ReadMemory(ctx, BankRAM, 0x0000, 0x400)
		e.must(err)
		return rec{st.Registers, v.Data}
	}
	same := func(what string, got, want rec) {
		t.Helper()
		if !sameRegs(got.regs, want.regs) {
			t.Fatalf("%s: registers %+v, want %+v", what, got.regs, want.regs)
		}
		if !bytes.Equal(got.zp[0x02:0x100], want.zp[0x02:0x100]) || !bytes.Equal(got.zp[0x200:], want.zp[0x200:]) {
			t.Fatalf("%s: memory differs", what)
		}
	}

	// Step forward N, then back N.
	const n = 12
	recs := []rec{read()}
	for i := 0; i < n; i++ {
		e.must(e.dbg.StepInto(ctx))
		if _, err := e.dbg.WaitStopped(ctx); err != nil {
			t.Fatal(err)
		}
		time.Sleep(10 * time.Millisecond)
		recs = append(recs, read())
	}
	for i := n - 1; i >= 0; i-- {
		t0 := time.Now()
		e.must(e.dbg.StepBack(ctx, false))
		st := e.stop(recs[i].regs.PC, ReasonRewind)
		_ = st
		t.Logf("step back to %04x: %v", recs[i].regs.PC, time.Since(t0))
		same("step back", read(), recs[i])
	}

	// Forward again over the JSR, then Step Back Over: at the JSR again.
	e.must(e.dbg.StepOver(ctx))
	e.stop(addrAfter, ReasonStep)
	e.must(e.dbg.StepBackOver(ctx))
	e.stop(addrCall, ReasonRewind)

	// A free run of a while, a pause, then one instruction back: the
	// registers before the last instruction of the history.
	_, err = e.dbg.PrepareHistory(ctx, MinHistory) // as the raster timeline does: the history is resized
	e.must(err)
	e.must(e.dbg.Continue(ctx))
	time.Sleep(700 * time.Millisecond)
	e.must(e.dbg.Pause(ctx))
	here := read()
	h, err := e.dbg.CaptureHistory(ctx, 3)
	e.must(err)
	t0 := time.Now()
	e.must(e.dbg.StepBack(ctx, false))
	t.Logf("step back after a free run: %v, %d points, %d bytes", time.Since(t0), len(e.dbg.Rewind().Entries), e.dbg.Rewind().Bytes)
	back := read()
	last, cpu := h.Entries[len(h.Entries)-1], h.CPU[len(h.CPU)-1]
	if back.regs.PC != last.PC || back.regs.A != cpu.A || back.regs.X != cpu.X || back.regs.SP != cpu.SP {
		t.Fatalf("after a free run: %+v, want the history's %+v (was at %+v)", back.regs, last, here.regs)
	}

	// Run back to the breakpoint in the subroutine: the newest earlier
	// entry into it, with X one less than now... checked against Continue.
	sub, err := e.dbg.AddBreakpoint(ctx, BreakpointSpec{Addr: addrSub})
	e.must(err)
	t0 = time.Now()
	e.must(e.dbg.RunBack(ctx, nil))
	got := e.stop(addrSub, ReasonRewind)
	t.Logf("run back: %v", time.Since(t0))
	// Forward from there the program reaches the subroutine again with X one
	// higher: it really was the previous entry.
	e.must(e.dbg.Continue(ctx))
	next := e.stop(addrSub, ReasonBreakpoint)
	if next.Registers.X == got.Registers.X {
		// VICE fires the breakpoint under the PC at once after a stop it did
		// not make itself (a step, a restore).
		e.must(e.dbg.Continue(ctx))
		next = e.stop(addrSub, ReasonBreakpoint)
	}
	if next.Registers.X != got.Registers.X+1 {
		t.Fatalf("run back stopped at X=%d, the next hit has X=%d", got.Registers.X, next.Registers.X)
	}
	e.must(e.dbg.RemovePoint(ctx, sub.ID))

	// The Rewind list: going to the first point is exact.
	info := e.dbg.Rewind()
	if len(info.Entries) < 3 || info.Bytes <= 0 || info.Bytes > info.Cap {
		t.Fatalf("timeline %+v", info)
	}
	first := info.Entries[0]
	e.must(e.dbg.RewindTo(ctx, first.ID))
	st := e.stop(first.PC, ReasonRewind)
	if !sameRegs(st.Registers, first.Registers) {
		t.Fatalf("rewind to %+v: %+v", first, st.Registers)
	}
	t.Logf("snapshot size %d bytes", first.Size)

	// The files go with the session.
	dir := e.dbg.rw.tl.dir
	e.dbg.Close()
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("rewind folder left behind: %v", err)
	}
}
