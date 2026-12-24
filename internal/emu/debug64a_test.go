package emu

import (
	"testing"
	"time"

	"pagezero/internal/c64emu"
	"pagezero/internal/debugger"
	"pagezero/internal/vice/binmon"
)

// R64A-B5: a load watchpoint on the byte right after a three-byte
// instruction stops on the data read of that byte (only one-byte
// instructions and branches make a dummy read there).
func TestBuiltinLoadWatchRightAfterInstruction(t *testing.T) {
	_, d := debugSetup(t, DebugOptions{})
	ctx := ctxT(t)
	// $1000 LDA $1003; $1003 JMP $1000
	if err := d.WriteMemory(ctx, debugger.BankCPU, 0x1000, []byte{0xAD, 0x03, 0x10, 0x4C, 0x00, 0x10}); err != nil {
		t.Fatal(err)
	}
	if _, err := d.AddWatchpoint(ctx, debugger.WatchSpec{Addr: 0x1003, Mode: binmon.OpLoad}); err != nil {
		t.Fatal(err)
	}
	if err := d.Continue(ctx); err != nil {
		t.Fatal(err)
	}
	st := waitStop(t, d, debugger.ReasonWatchpoint)
	if st.Access == nil || st.Access.Addr != 0x1003 || st.Access.PC != 0x1000 {
		t.Fatalf("stop %+v access %+v", st, st.Access)
	}
}

// The opcode fetch of the next instruction is no hit: a watch on the byte
// after a one-byte instruction (its dummy read) does not stop there.
func TestBuiltinLoadWatchSkipsDummyRead(t *testing.T) {
	_, d := debugSetup(t, DebugOptions{})
	ctx := ctxT(t)
	// $1000 INX; $1001 JMP $1000 (INX reads $1001 as a dummy)
	if err := d.WriteMemory(ctx, debugger.BankCPU, 0x1000, []byte{0xE8, 0x4C, 0x00, 0x10}); err != nil {
		t.Fatal(err)
	}
	if _, err := d.AddWatchpoint(ctx, debugger.WatchSpec{Addr: 0x1001, Mode: binmon.OpLoad}); err != nil {
		t.Fatal(err)
	}
	if err := d.Continue(ctx); err != nil {
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond) // a few frames of the loop
	if err := d.Pause(ctx); err != nil {
		t.Fatal(err)
	}
	waitStop(t, d, debugger.ReasonPause)
}

// R64A-B1: a Reset of the session (the panel's Reset, Build and Run) while
// the debugger holds the machine is seen by the debugger: a new stop at the
// reset vector, with the registers of the reset machine.
func TestBuiltinSessionResetRepublishesTheStop(t *testing.T) {
	s, d := debugSetup(t, DebugOptions{})
	ctx := ctxT(t)
	if d.LastStop().PC != 0x1000 {
		t.Fatalf("setup stop at $%04x", d.LastStop().PC)
	}
	s.Reset()
	st := waitStop(t, d, debugger.ReasonOther)
	var pc uint16
	if err := d.call(ctx, func(m *c64emu.Machine) { pc = m.Registers().PC }); err != nil {
		t.Fatal(err)
	}
	if st.PC != pc || st.PC == 0x1000 || d.LastStop().PC != pc {
		t.Fatalf("stop at $%04x, machine at $%04x", st.PC, pc)
	}
	if d.State() != debugger.Stopped || !s.Held() {
		t.Fatalf("state %v, held %v", d.State(), s.Held())
	}
	if regs, _, err := d.Registers(); err != nil || regs.PC != pc {
		t.Fatalf("registers %+v %v", regs, err)
	}
	if st.Cycles > 100 {
		t.Errorf("the stopwatch was not zeroed: %d cycles", st.Cycles)
	}
}

// R64A-B2: Continue in the debugger runs the machine even when the panel's
// pause flag was set: there is one "machine stopped" under a debug session.
func TestBuiltinContinueRunsAPausedMachine(t *testing.T) {
	s, d := debugSetup(t, DebugOptions{})
	ctx := ctxT(t)
	if !s.Held() {
		t.Fatal("the debugger does not hold the machine")
	}
	s.SetPaused(true)
	if err := d.Continue(ctx); err != nil {
		t.Fatal(err)
	}
	f0 := s.Frames()
	waitFor(t, "frames after Continue", 2*time.Second, func() bool { return s.Frames() > f0+2 })
	if d.State() != debugger.Running || s.Paused() || s.Held() {
		t.Fatalf("state %v paused %v held %v", d.State(), s.Paused(), s.Held())
	}
}

// R64A-R5: Reset drops the typed keys still queued.
func TestSessionResetDropsTypedKeys(t *testing.T) {
	s, err := NewSession(Config{ROMs: synthROMs(t)}, true)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for range 10 {
		s.Tap([]int{KeyCode(1, 2)})
	}
	s.Reset()
	n := -1
	done := make(chan struct{})
	s.Do(func(*c64emu.Machine) { n = len(s.taps.queue) + len(s.taps.cur); close(done) })
	<-done
	if n != 0 {
		t.Fatalf("%d typed keys survive the reset", n)
	}
}

// R64A-R2: Run to Raster Line stops at the first instruction start on or
// after the line, also when no instruction starts on the line itself.
func TestLinePassed(t *testing.T) {
	for _, c := range []struct {
		prev, now, target int
		want              bool
	}{
		{99, 100, 100, true},
		{99, 101, 100, true}, // line 100 had no instruction start
		{100, 101, 100, false},
		{100, 100, 100, false},
		{50, 60, 100, false},
		{311, 0, 0, true},
		{310, 1, 0, true},   // wrapped over the target
		{310, 1, 311, true}, // the last line skipped
		{1, 2, 0, false},
	} {
		if got := linePassed(c.prev, c.now, c.target); got != c.want {
			t.Errorf("linePassed(%d, %d, %d) = %v", c.prev, c.now, c.target, got)
		}
	}
}
