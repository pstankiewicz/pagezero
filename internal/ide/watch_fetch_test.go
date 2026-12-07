package ide

import (
	"context"
	"testing"
	"time"

	"pagezero/internal/debugger"
	"pagezero/internal/debuginfo"
	"pagezero/internal/ide/idetest"
)

func TestFetchWatchesAndMarks(t *testing.T) {
	in := &debuginfo.Info{Variables: []debuginfo.Variable{{Name: "counter", Addr: 0x0900, Size: 1}, {Name: "total", Addr: 0x0901, Size: 2}}}
	fake := idetest.New()
	fake.Mem[0x0900] = 7
	fake.Mem[0x0901], fake.Mem[0x0902] = 0x34, 0x12
	copy(fake.Mem[0x0810:], []byte{0xEA, 'H', 'I', 0xEA})
	var w Watches
	var m DataMarks
	for _, e := range []string{"counter", "total, dec", "b($0900)+1", "nosuch", "counter/0"} {
		if err := w.Add(e); err != nil {
			t.Fatal(err)
		}
	}
	d := newDebug(fake, &Breakpoints{}, in, false, nil)
	d.watches, d.marks = &w, &m
	d.start()
	defer d.Close()
	fake.StopAt(0x0810, debugger.ReasonBreakpoint, "", 0)
	waitCond(t, "stopped", func() bool { return d.Status().Stopped() })
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	snap := d.Fetch(ctx, Request{Want: WantWatch | WantDisasm, DisasmRows: 4})
	want := []string{"$07 (7)", "4660", "$08 (8)", "", ""}
	if len(snap.Watches) != 5 {
		t.Fatalf("%+v", snap.Watches)
	}
	for i, v := range want {
		if snap.Watches[i].Value != v {
			t.Errorf("watch %d = %q, want %q", i, snap.Watches[i].Value, v)
		}
	}
	if snap.Watches[3].ErrKey != "watchx_unknown" || snap.Watches[3].ErrArg != "nosuch" || snap.Watches[4].ErrKey != "watchx_div_zero" {
		t.Errorf("errors: %+v %+v", snap.Watches[3], snap.Watches[4])
	}
	// A new stop with a changed variable marks the row.
	fake.Mem[0x0900] = 9
	fake.StopAt(0x0811, debugger.ReasonStep, "", 0)
	waitCond(t, "second stop", func() bool { s := d.Status(); return s.Stopped() && s.Stop.PC == 0x0811 })
	snap = d.Fetch(ctx, Request{Want: WantWatch})
	if !snap.Watches[0].Changed || snap.Watches[1].Changed {
		t.Errorf("changed flags: %+v", snap.Watches)
	}

	// The disassembly uses the marks, and can start away from PC.
	_ = m.Mark(0x0811, 0x0812, MarkText)
	snap = d.Fetch(ctx, Request{Want: WantDisasm, DisasmRows: 4, DisasmAt: true, DisasmFrom: 0x0810})
	if len(snap.Disasm) != 4 || snap.Disasm[0].Text != "NOP" || snap.Disasm[1].Text != `.text "HI"` || !snap.Disasm[1].Data {
		t.Errorf("disasm: %+v", snap.Disasm)
	}
}
