package addrref

import (
	"testing"

	"pagezero/internal/machine"
)

// The BASIC memory a POKE can disturb comes from the machine profile; for
// the C64 it is the old fixed $2B-$38 and $0801-$9FFF.
func TestBasicMemoryFromProfile(t *testing.T) {
	for _, c := range []struct {
		m    *machine.Profile
		a    int64
		want bool
	}{
		{&machine.C64, 0x2A, false}, {&machine.C64, 0x2B, true}, {&machine.C64, 0x38, true}, {&machine.C64, 0x39, false},
		{&machine.C64, 0x0800, false}, {&machine.C64, 0x0801, true}, {&machine.C64, 0x9FFF, true}, {&machine.C64, 0xA000, false},
		{nil, 0x0801, true}, {nil, 0xD020, false},
		{&machine.Plus4, 0x1001, true}, {&machine.Plus4, 0xFCFF, true}, {&machine.Plus4, 0x0801, false},
		{&machine.C128, 0x2D, true}, {&machine.C128, 0x3C, true}, {&machine.C128, 0x1C01, true}, {&machine.C128, 0xFF00, false},
	} {
		if got := basicMemory(c.m, c.a); got != c.want {
			id := "nil"
			if c.m != nil {
				id = c.m.ID
			}
			t.Errorf("%s $%04X: %v", id, c.a, got)
		}
	}
	if d := Scan(LangBasic, nil, newText("10 print\n")); d.mach == nil || d.mach.ID != "c64" {
		t.Error("a V2 scan is not on the C64")
	}
}
