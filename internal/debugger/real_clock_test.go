package debugger

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"pagezero/internal/vice/binmon"
)

// cyclePRG is a program whose cycle counts are known exactly. It switches the
// display off (no badlines steal cycles) and masks interrupts, waits a few
// frames, and then runs
//
//	$081D  ldx #10
//	$081F  dex
//	$0820  bne $081F
//	$0822  jsr $0830
//	$0825  jmp $0822
//	$0830  ldx #5       ; the routine: 2 + 5*5 - 1 = 26 cycles, rts 6 more
//	$0832  dex
//	$0833  bne $0832
//	$0835  rts
//
// From $081D to $0822 the loop takes 2 + 10*5 - 1 = 51 cycles.
var cyclePRG = func() []byte {
	b := []byte{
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
		0xA2, 0x0A, // 081D ldx #10
		0xCA,       // 081F dex
		0xD0, 0xFD, // 0820 bne $081f
		0x20, 0x30, 0x08, // 0822 jsr $0830
		0x4C, 0x22, 0x08, // 0825 jmp $0822
	}
	for len(b) < 2+(0x0830-0x0801) {
		b = append(b, 0xEA)
	}
	return append(b,
		0xA2, 0x05, // 0830 ldx #5
		0xCA,       // 0832 dex
		0xD0, 0xFD, // 0833 bne $0832
		0x60, // 0835 rts
	)
}()

const (
	cycLoop = 0x081D
	cycCall = 0x0822
	cycSub  = 0x0830
	cycRet  = 0x0825
)

// TestRealStopwatch checks the cycle counts of stops against code of known
// length, and that reading the clock does not release the stop.
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/debugger/ -run RealStopwatch -v
func TestRealStopwatch(t *testing.T) {
	addr := freeAddr(t)
	tm, err := NewTextMonitor(addr)
	if err != nil {
		t.Fatal(err)
	}
	e := startReal(t, Options{Clock: tm, History: tm}, "-remotemonitor", "-remotemonitoraddress", "ip4://"+addr)
	e.prg = writePRG(t, cyclePRG)
	ctx := e.ctx()
	a, err := e.dbg.AddBreakpoint(ctx, BreakpointSpec{Addr: cycLoop})
	e.must(err)
	b, err := e.dbg.AddBreakpoint(ctx, BreakpointSpec{Addr: cycCall})
	e.must(err)
	e.must(e.dbg.Autostart(ctx, e.prg, AutostartOptions{StartAddr: addrStart, HasStartAddr: true}))

	first := e.stop(cycLoop, ReasonBreakpoint)
	if !first.HasCycles || first.Cycles == 0 {
		t.Fatalf("no cycles at the first stop: %+v", first)
	}
	// The CPU stays where it is, however often and long we look.
	time.Sleep(300 * time.Millisecond)
	for i := 0; i < 3; i++ {
		raw, err := e.dbg.b.c.Registers(ctx, binmon.MemMain)
		e.must(err)
		regs, err := e.dbg.b.regs.convert(raw)
		e.must(err)
		if regs != first.Registers {
			t.Fatalf("registers moved: %+v, was %+v", regs, first.Registers)
		}
		if _, err := e.dbg.History(ctx, 8); err != nil {
			t.Fatal(err)
		}
	}
	if e.dbg.State() != Stopped {
		t.Fatalf("state %v", e.dbg.State())
	}

	// Single steps: LDX #10 is 2 cycles, DEX 2, BNE taken 3.
	for i, want := range []uint64{2, 2, 3} {
		e.must(e.dbg.StepInto(ctx))
		st, err := e.dbg.WaitStopped(ctx)
		e.must(err)
		if !st.HasSince || st.CyclesSince != want {
			t.Fatalf("step %d: %d cycles, want %d (%+v)", i, st.CyclesSince, want, st)
		}
	}
	// Run to the end of the loop. The 3 steps above took 7 of its 51 cycles.
	e.must(e.dbg.Continue(ctx))
	st := e.stop(cycCall, ReasonBreakpoint)
	t.Logf("loop remainder: %d cycles", st.CyclesSince)
	if st.CyclesSince != 51-7 {
		t.Fatalf("the rest of the loop took %d cycles, want 44", st.CyclesSince)
	}

	// Breakpoint to breakpoint: JSR 6 + the routine 26 + RTS 6 + JMP 3.
	e.must(e.dbg.Continue(ctx))
	st = e.stop(cycCall, ReasonBreakpoint)
	t.Logf("one trip round the call loop: %d cycles", st.CyclesSince)
	if !st.HasSince || st.CyclesSince != 41 {
		t.Fatalf("%d cycles, want 41", st.CyclesSince)
	}

	// The same loop from the first breakpoint, whole: 51 cycles. Restart it
	// by running the program again from its entry.
	e.must(e.dbg.RemovePoint(ctx, b.ID))
	e.must(e.dbg.SetRegister(ctx, "PC", cycLoop))
	e.must(e.dbg.RunTo(ctx, cycCall))
	st = e.stop(cycCall, ReasonRunTo)
	if st.CyclesSince != 51 {
		t.Fatalf("the loop took %d cycles, want 51", st.CyclesSince)
	}
	_ = a

	// Reset: the next stop counts from zero.
	e.must(e.dbg.ResetStopwatch(ctx))
	if s := e.dbg.LastStop(); !s.HasCycles || s.Cycles > 100 {
		t.Fatalf("after the reset: %+v", s)
	}
	e.must(e.dbg.RunTo(ctx, cycRet))
	st = e.stop(cycRet, ReasonRunTo)
	t.Logf("after the reset, JSR + routine + RTS: %d cycles", st.Cycles)
	if st.Cycles != 6+26+6 {
		t.Fatalf("%d cycles since the reset", st.Cycles)
	}
}

func writePRG(t *testing.T, prg []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "cycles.prg")
	if err := os.WriteFile(path, prg, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}
