package profiler

import "testing"

func TestC64ROMNames(t *testing.T) {
	r := C64ROMNames()
	if r == nil {
		t.Fatal("no ROM names")
	}
	cases := []struct {
		addr  uint16
		name  string
		start uint16
	}{
		{0xB08B, "PTRGET", 0xB08B},
		{0xB0A0, "PTRGET", 0xB08B}, // the name reader belongs to PTRGET
		{0xB0E7, "ORDVAR", 0xB0E7},
		{0x0073, "CHRGET", 0x0073},
		{0x007C, "CHRGOT", 0x0079}, // past TXTPTR, the operand inside it
	}
	for _, c := range cases {
		name, start, ok := r.ROMRoutine(c.addr)
		if !ok || name != c.name || start != c.start {
			t.Errorf("$%04X: %q $%04X %v, want %q $%04X", c.addr, name, start, ok, c.name, c.start)
		}
	}
	if _, _, ok := r.ROMRoutine(0x1000); ok {
		t.Error("plain RAM has a ROM routine")
	}
	// A profile by address groups the ROM by routine and the rest by page.
	p := &Profile{ByAddress: true, Total: 100, Instrs: []InstrStat{
		{Addr: 0x1003, Cycles: 10, Func: 0x1003}, {Addr: 0x10F0, Cycles: 20, Func: 0x10F0},
		{Addr: 0xB08B, Cycles: 30, Count: 4, Func: 0xB08B}, {Addr: 0xB0A0, Cycles: 40, Func: 0xB0A0},
	}}
	a := Analyze(p, NewInfoSource(nil, nil).WithROM(r))
	if len(a.Hot) != 2 || a.Hot[0].Name != "PTRGET" || a.Hot[0].Cycles != 70 || a.Hot[0].Calls != 4 || a.Hot[1].Name != "$1000" || a.Hot[1].Cycles != 30 {
		t.Errorf("%+v", a.Hot)
	}
	// Without ROM names a VICE profile keeps its function names.
	p = &Profile{Total: 10, Instrs: []InstrStat{{Addr: 0xB0A0, Cycles: 10, Func: 0xB08B}}}
	if a := Analyze(p, NewInfoSource(nil, nil)); a.Hot[0].Name != "$B08B" {
		t.Errorf("%+v", a.Hot)
	}
	if a := Analyze(p, NewInfoSource(nil, nil).WithROM(r)); a.Hot[0].Name != "PTRGET" {
		t.Errorf("%+v", a.Hot)
	}
}
