package emu

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"pagezero/internal/debugger"
)

// The debugger on a real boot: the local VICE installation's KERNAL and BASIC
// run (skipped without them), the program is autostarted under the debugger
// and stops at a breakpoint inside it.
func TestRealDebugAutostartBreakpointStepContinue(t *testing.T) {
	roms := realROMs(t)
	s, err := NewSession(Config{ROMs: roms}, false)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	d, err := Attach(ctxT(t), s, DebugOptions{Hold: true})
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	waitStop(t, d, debugger.ReasonPause)
	ctx := ctxT(t)

	// LDX #0; loop: INX; STX $2000; JMP loop, behind a SYS stub at $080D.
	a := &asm{}
	a.op(0xA2, 0x00)
	loop := a.pc()
	a.op(0xE8)
	stx := a.pc()
	a.op(0x8E, 0x00, 0x20)
	a.jmp(loop)
	prg := filepath.Join(t.TempDir(), "loop.prg")
	if err := os.WriteFile(prg, a.prg(), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := d.AddBreakpoint(ctx, debugger.BreakpointSpec{Addr: stx}); err != nil {
		t.Fatal(err)
	}
	if err := d.Autostart(ctx, prg, debugger.AutostartOptions{}); err != nil {
		t.Fatal(err)
	}
	st := waitStop(t, d, debugger.ReasonBreakpoint)
	if st.PC != stx || st.Registers.X != 1 {
		t.Fatalf("stop at $%04X X=%d, want $%04X X=1", st.PC, st.Registers.X, stx)
	}
	// It got here after the real KERNAL's boot: about two frames of 19656
	// cycles are not enough for it, and READY. is on the screen.
	if !st.HasCycles || st.Cycles < 500000 {
		t.Fatalf("cycles %d: no real boot", st.Cycles)
	}
	scr, err := d.ReadMemory(ctx, debugger.BankCPU, 0x0400, 1000)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(scr.Data, []byte{18, 5, 1, 4, 25, 46}) { // READY. in screen codes
		t.Fatal("no READY. on the screen")
	}

	// Step over STX, read the register and the memory it wrote.
	if err := d.StepInto(ctx); err != nil {
		t.Fatal(err)
	}
	st = waitStop(t, d, debugger.ReasonStep)
	if st.PC != stx+3 {
		t.Fatalf("step to $%04X, want $%04X", st.PC, stx+3)
	}
	regs, _, err := d.Registers()
	if err != nil || regs.X != 1 {
		t.Fatalf("registers %+v %v", regs, err)
	}
	mem, err := d.ReadMemory(ctx, debugger.BankCPU, 0x2000, 1)
	if err != nil || len(mem.Data) != 1 || mem.Data[0] != 1 {
		t.Fatalf("memory %+v %v", mem, err)
	}

	// Continue: the next pass through the loop stops again with X = 2.
	if err := d.Continue(ctx); err != nil {
		t.Fatal(err)
	}
	st = waitStop(t, d, debugger.ReasonBreakpoint)
	if st.PC != stx || st.Registers.X != 2 {
		t.Fatalf("second stop at $%04X X=%d", st.PC, st.Registers.X)
	}
	if err := d.Stop(); err != nil {
		t.Fatal(err)
	}
}
