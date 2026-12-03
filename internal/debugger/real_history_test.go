package debugger

import (
	"testing"
	"time"

	"pagezero/internal/vice/binmon"
)

// TestRealHistory reads the CPU history from a real VICE's text monitor at
// the stops of a known loop (see loopPRG): the instructions before the
// breakpoint at the subroutine are the tail of the previous iteration. It
// checks that the expected PCs come in order, that the registers and the
// stopwatch did not move because of the read (the session checks them too),
// that the CPU stays stopped for as long as we look, and that stepping and
// continuing still work after a read.
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/debugger/ -run RealHistory -v
func TestRealHistory(t *testing.T) {
	addr := freeAddr(t)
	tm, err := NewTextMonitor(addr)
	if err != nil {
		t.Fatal(err)
	}
	e := startReal(t, Options{History: tm}, "-remotemonitor", "-remotemonitoraddress", "ip4://"+addr)
	ctx := e.ctx()
	bp, err := e.dbg.AddBreakpoint(ctx, BreakpointSpec{Addr: addrSub})
	e.must(err)
	e.must(e.dbg.Autostart(ctx, e.prg, AutostartOptions{StartAddr: addrStart, HasStartAddr: true}))
	e.stop(addrSub, ReasonBreakpoint)

	// One iteration of the loop, in execution order, ending at the stop.
	loop := []uint16{addrSub, addrReturn, addrAfter, addrJump, addrCall}
	wantTail := func(h History, first bool) {
		t.Helper()
		es := h.Entries
		if len(es) != 64 {
			t.Fatalf("%d entries", len(es))
		}
		if first {
			// The first stop: the program has only just started.
			want := []uint16{addrStart, addrCall}
			got := []uint16{es[len(es)-2].PC, es[len(es)-1].PC}
			if got[0] != want[0] || got[1] != want[1] {
				t.Fatalf("tail %#04x, want %#04x", got, want)
			}
			return
		}
		for i, pc := range loop {
			if got := es[len(es)-len(loop)+i].PC; got != pc {
				t.Fatalf("entry %d from the end: %#04x, want %#04x", len(loop)-i, got, pc)
			}
		}
	}

	st := e.dbg.LastStop()
	h, err := e.dbg.History(ctx, 64)
	e.must(err)
	wantTail(h, true)
	if h.Seq != st.Seq || h.Cycle == 0 {
		t.Fatalf("%+v", h)
	}
	last := h.Entries[len(h.Entries)-1]
	if last.Text != "JSR $081A" || last.X != 0 || !last.HasCycle || last.Cycle > h.Cycle || h.Cycle-last.Cycle != 6 {
		t.Fatalf("last entry %+v, stopwatch %d", last, h.Cycle)
	}

	// The CPU is where it was, and stays there.
	time.Sleep(300 * time.Millisecond)
	vals, err := e.vice.Client().Registers(ctx, binmon.MemMain)
	e.must(err)
	regs, err := e.dbg.b.regs.convert(vals)
	e.must(err)
	if regs != st.Registers {
		t.Fatalf("registers moved: %+v, was %+v", regs, st.Registers)
	}
	if e.dbg.State() != Stopped {
		t.Fatalf("state %v", e.dbg.State())
	}

	// Many stops in a row, each read right away: the stop banner VICE writes
	// to the text monitor must never be taken for history.
	for i := 0; i < 25; i++ {
		e.must(e.dbg.Continue(ctx))
		st := e.stop(addrSub, ReasonBreakpoint)
		h, err := e.dbg.History(ctx, 64)
		e.must(err)
		wantTail(h, false)
		if h.Seq != st.Seq {
			t.Fatalf("seq %d, stop %d", h.Seq, st.Seq)
		}
		// X counts the calls: the entries carry the registers before each
		// instruction, so the INX of this stop's iteration is the one to come.
		for _, en := range h.Entries[len(h.Entries)-len(loop):] {
			if en.PC == addrAfter && en.X != st.Registers.X {
				t.Fatalf("X at $0812 is %d, X at the stop %d", en.X, st.Registers.X)
			}
		}
	}

	// A short history, and one the history of a pause somewhere in the loop.
	h, err = e.dbg.History(ctx, 3)
	e.must(err)
	if len(h.Entries) != 3 {
		t.Fatalf("%d entries", len(h.Entries))
	}
	e.must(e.dbg.RemovePoint(ctx, bp.ID))
	e.must(e.dbg.Continue(ctx))
	time.Sleep(200 * time.Millisecond)
	// While running nothing is read.
	if _, err := e.dbg.History(ctx, 8); err == nil {
		t.Fatal("history of a running program")
	}
	e.must(e.dbg.Pause(ctx))
	st, err = e.dbg.WaitStopped(ctx)
	e.must(err)
	h, err = e.dbg.History(ctx, 200)
	e.must(err)
	if len(h.Entries) != 200 {
		t.Fatalf("%d entries", len(h.Entries))
	}
	for _, en := range h.Entries {
		switch en.PC {
		case addrCall, addrSub, addrReturn, addrAfter, addrJump:
		default:
			if en.PC < 0xE000 { // the KERNAL's interrupt handler is the only other code
				t.Fatalf("unexpected instruction at %#04x in the history of a pause at %#04x", en.PC, st.PC)
			}
		}
	}

	// The session still works after all that.
	e.must(e.dbg.StepInto(ctx))
	e.must(waitState(e, Stopped))
}

func waitState(e *realEnv, want State) error {
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if e.dbg.State() == want {
			return nil
		}
		time.Sleep(10 * time.Millisecond)
	}
	return ErrNotStopped
}
