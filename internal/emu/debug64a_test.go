package emu

import (
	"testing"
	"time"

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
