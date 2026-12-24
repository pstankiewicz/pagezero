package emu

import (
	"os"
	"path/filepath"
	"testing"

	"pagezero/internal/c64emu"
	"pagezero/internal/debugger"
	"pagezero/internal/vice/binmon"
)

// R64A-P2: a breakpoint on a trapped KERNAL entry (the LOAD routine at
// $F4A5) stops before the drive serves the call, and Step Into from there
// stops right after the trap, at the return address (real ROMs from the
// local VICE, skipped without them).
func TestRealDebugBreakpointAndStepAtLoadTrap(t *testing.T) {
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
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "part2.prg"), []byte{0x00, 0xC2, 0x55}, 0o600); err != nil {
		t.Fatal(err)
	}
	// $C000 LDA #1; LDX #8; LDY #1; JSR SETLFS; LDA #5; LDX #<$C030;
	//       LDY #>$C030; JSR SETNAM; LDA #0; JSR LOAD; JMP *
	code := []byte{0xA9, 0x01, 0xA2, 0x08, 0xA0, 0x01, 0x20, 0xBA, 0xFF,
		0xA9, 0x05, 0xA2, 0x30, 0xA0, 0xC0, 0x20, 0xBD, 0xFF, 0xA9, 0x00, 0x20, 0xD5, 0xFF, 0x4C, 0x17, 0xC0}
	const after = 0xC017
	prg := make([]byte, 2+0x35)
	prg[0], prg[1] = 0x00, 0xC0
	copy(prg[2:], code)
	copy(prg[2+0x30:], "PART2")
	main := filepath.Join(dir, "main.prg")
	if err := os.WriteFile(main, prg, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := d.AddBreakpoint(ctx, debugger.BreakpointSpec{Addr: 0xF4A5}); err != nil {
		t.Fatal(err)
	}
	if err := d.Autostart(ctx, main, debugger.AutostartOptions{}); err != nil {
		t.Fatal(err)
	}
	st := waitStop(t, d, debugger.ReasonBreakpoint)
	var loaded byte
	peek := func() {
		if err := d.call(ctx, func(m *c64emu.Machine) { loaded = m.Peek(0xC200) }); err != nil {
			t.Fatal(err)
		}
	}
	peek()
	if st.PC != 0xF4A5 || loaded == 0x55 {
		t.Fatalf("stop at $%04X, loaded %v: the trap ran before the breakpoint", st.PC, loaded == 0x55)
	}
	if err := d.StepInto(ctx); err != nil {
		t.Fatal(err)
	}
	st = waitStop(t, d, debugger.ReasonStep)
	peek()
	if st.PC != after || loaded != 0x55 {
		t.Fatalf("step over the trap stopped at $%04X (want $%04X), loaded %v", st.PC, after, loaded == 0x55)
	}
}

// R64A-R1: a store watchpoint on memory a LOAD of the virtual drive writes
// stops once the LOAD is served (real ROMs, skipped without them).
func TestRealDebugStoreWatchSeesLoad(t *testing.T) {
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
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "part2.prg"), []byte{0x00, 0xC2, 0x55}, 0o600); err != nil {
		t.Fatal(err)
	}
	code := []byte{0xA9, 0x01, 0xA2, 0x08, 0xA0, 0x01, 0x20, 0xBA, 0xFF,
		0xA9, 0x05, 0xA2, 0x30, 0xA0, 0xC0, 0x20, 0xBD, 0xFF, 0xA9, 0x00, 0x20, 0xD5, 0xFF, 0x4C, 0x17, 0xC0}
	prg := make([]byte, 2+0x35)
	prg[0], prg[1] = 0x00, 0xC0
	copy(prg[2:], code)
	copy(prg[2+0x30:], "PART2")
	main := filepath.Join(dir, "main.prg")
	if err := os.WriteFile(main, prg, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := d.AddWatchpoint(ctx, debugger.WatchSpec{Addr: 0xC200, Mode: binmon.OpStore}); err != nil {
		t.Fatal(err)
	}
	if err := d.Autostart(ctx, main, debugger.AutostartOptions{}); err != nil {
		t.Fatal(err)
	}
	st := waitStop(t, d, debugger.ReasonWatchpoint)
	if st.Access == nil || st.Access.Addr != 0xC200 || !st.Access.Write || st.PC != 0xC017 {
		t.Fatalf("stop at $%04X access %+v", st.PC, st.Access)
	}
}
