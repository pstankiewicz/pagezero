package ide

import (
	"context"
	"testing"

	"pagezero/internal/debugger"
)

func TestLiveFetchReadsMemoryOfARunningProgram(t *testing.T) {
	r, fake := startAsmDebug(t)
	defer r.ctl.Shutdown()
	fake.Mem[0x0400] = 0x2A
	d := r.ctl.Debug()
	req := Request{Want: WantRegs | WantStack | WantMemory, MemAddr: 0x0400, MemLen: 16}
	// Without Live nothing is read from a running program.
	if snap := d.Fetch(context.Background(), req); snap.Live || snap.Mem.Data != nil {
		t.Fatalf("a running program was read: %+v", snap)
	}
	before := fake.Count("CallStack")
	req.Live = true
	snap := d.Fetch(context.Background(), req)
	if !snap.Live || len(snap.Mem.Data) != 16 || snap.Mem.Data[0] != 0x2A {
		t.Fatalf("live snapshot %+v", snap)
	}
	if fake.Count("CallStack") != before {
		t.Error("a live read asked for the call stack")
	}
	// Once stopped, the same request is a normal one.
	fake.StopAt(0x0810, debugger.ReasonBreakpoint, "main.asm", 3)
	r.wait("stop", func(st Status) bool { return st.Debug.Stopped() })
	if snap := d.Fetch(context.Background(), req); snap.Live || len(snap.Mem.Data) != 16 {
		t.Fatalf("stopped snapshot %+v", snap)
	}
}

func TestLiveFetchEvaluatesWatchesOfARunningProgram(t *testing.T) {
	r, fake := startAsmDebug(t)
	defer r.ctl.Shutdown()
	fake.Mem[0x0400] = 0x2A
	if err := r.ctl.Watches.Add("b($0400)"); err != nil {
		t.Fatal(err)
	}
	if err := r.ctl.Watches.Add("A"); err != nil {
		t.Fatal(err)
	}
	d := r.ctl.Debug()
	req := Request{Want: WantWatch, Live: true}
	snap := d.Fetch(context.Background(), req)
	if !snap.Live || len(snap.Watches) != 2 {
		t.Fatalf("live snapshot %+v", snap)
	}
	if v := snap.Watches[0]; v.Err != "" || v.Value != "$2A (42)" || v.Changed {
		t.Fatalf("memory watch %+v", v)
	}
	// A register has no value while the program runs.
	if v := snap.Watches[1]; v.Err == "" {
		t.Fatalf("register watch %+v", v)
	}
	// The next read marks what changed since the one before.
	fake.Mem[0x0400] = 0x2B
	snap = d.Fetch(context.Background(), req)
	if v := snap.Watches[0]; v.Value != "$2B (43)" || !v.Changed {
		t.Fatalf("changed watch %+v", v)
	}
	snap = d.Fetch(context.Background(), req)
	if snap.Watches[0].Changed {
		t.Fatal("an unchanged value is marked changed")
	}
}
