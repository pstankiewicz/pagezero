package debugger

import (
	"testing"
	"time"

	"pagezero/internal/vice/binmon"
)

// quietLoopPRG is the loop of loopPRG behind a prologue that masks
// interrupts and switches the display off, then waits about 16 frames (so
// that no badline of the frame in which the display went off is still to
// come):
//
//	10 SYS2061
//	$080D  sei
//	$080E  lda #$0b
//	$0810  sta $d011
//	$0813  ldy #0
//	$0815  ldx #0
//	$0817  dex
//	$0818  bne $0817
//	$081A  dey
//	$081B  bne $0815
//	$081D  ldx #0
//	$081F  jsr sub          ; returns to $0822
//	$0822  stx $d020
//	$0825  jmp $081f
//	$0828  nop
//	$0829  nop
//	$082A  sub: inx
//	$082B  rts
//
// From then on only the loop runs: no interrupt comes between two of its
// instructions and no VIC-II DMA stretches one, so the history before a stop
// is exactly the loop and the cycles of its instructions are exact.
var quietLoopPRG = []byte{
	0x01, 0x08, // load address
	0x0B, 0x08, 0x0A, 0x00, 0x9E, '2', '0', '6', '1', 0x00, 0x00, 0x00,
	0x78,       // 080D sei
	0xA9, 0x0B, // 080E lda #$0b
	0x8D, 0x11, 0xD0, // 0810 sta $d011
	0xA0, 0x00, // 0813 ldy #0
	0xA2, 0x00, // 0815 ldx #0
	0xCA,       // 0817 dex
	0xD0, 0xFD, // 0818 bne $0817
	0x88,       // 081A dey
	0xD0, 0xF8, // 081B bne $0815
	0xA2, 0x00, // 081D ldx #0
	0x20, 0x2A, 0x08, // 081F jsr $082a
	0x8E, 0x20, 0xD0, // 0822 stx $d020
	0x4C, 0x1F, 0x08, // 0825 jmp $081f
	0xEA, 0xEA, // 0828, 0829 nop nop
	0xE8, // 082A inx
	0x60, // 082B rts
}

const (
	qEntry  = 0x080D
	qStart  = 0x081D
	qCall   = 0x081F
	qAfter  = 0x0822
	qJump   = 0x0825
	qSub    = 0x082A
	qReturn = 0x082B
)

// TestRealHistory reads the CPU history from a real VICE's text monitor at
// the stops of a known loop (see quietLoopPRG): the instructions before the
// breakpoint at the subroutine are the tail of the previous iteration. The
// loop runs with interrupts masked and the display off. With them on (as in
// loopPRG) an interrupt can come between two instructions of the loop, or a
// badline stretch one, and the history then rightly shows that. It checks that the expected PCs come in order, that the registers and the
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
	e.prg = writePRG(t, quietLoopPRG)
	bp, err := e.dbg.AddBreakpoint(ctx, BreakpointSpec{Addr: qSub})
	e.must(err)
	e.must(e.dbg.Autostart(ctx, e.prg, AutostartOptions{StartAddr: qEntry, HasStartAddr: true}))
	e.stop(qSub, ReasonBreakpoint)

	// One iteration of the loop, in execution order, ending at the stop.
	loop := []uint16{qSub, qReturn, qAfter, qJump, qCall}
	wantTail := func(h History, first bool) {
		t.Helper()
		es := h.Entries
		if len(es) != 64 {
			t.Fatalf("%d entries", len(es))
		}
		if first {
			// The first stop: the loop has only just started.
			want := []uint16{qStart, qCall}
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
	if last.Text != "JSR $082A" || last.X != 0 || !last.HasCycle || last.Cycle > h.Cycle || h.Cycle-last.Cycle != 6 {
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
		st := e.stop(qSub, ReasonBreakpoint)
		h, err := e.dbg.History(ctx, 64)
		e.must(err)
		wantTail(h, false)
		if h.Seq != st.Seq {
			t.Fatalf("seq %d, stop %d", h.Seq, st.Seq)
		}
		// X counts the calls: the entries carry the registers before each
		// instruction, so the INX of this stop's iteration is the one to come.
		for _, en := range h.Entries[len(h.Entries)-len(loop):] {
			if en.PC == qAfter && en.X != st.Registers.X {
				t.Fatalf("X at $0822 is %d, X at the stop %d", en.X, st.Registers.X)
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
		case qCall, qSub, qReturn, qAfter, qJump:
		default: // interrupts are masked: nothing else runs
			t.Fatalf("unexpected instruction at %#04x in the history of a pause at %#04x", en.PC, st.PC)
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
