package addrref

import (
	"testing"

	"pagezero/internal/machine"
)

// A BASIC V2 document of a VIC-20 project is scanned on the VIC-20: a POKE
// to the VIC's registers does not touch the program's variables, a POKE into
// the program area does.
func TestScanForVIC20(t *testing.T) {
	v := machine.VIC20
	d := ScanFor(LangBasic, nil, &v, newText("10 print\n"))
	if d.mach == nil || d.mach.ID != machine.VIC20ID {
		t.Fatalf("machine = %+v", d.mach)
	}
	if basicMemory(d.mach, 0x900F) {
		t.Error("$900F counted as BASIC memory")
	}
	if !basicMemory(d.mach, 0x1100) {
		t.Error("$1100 not counted as BASIC memory")
	}
	// The default stays the C64's.
	if d := ScanFor(LangBasic, nil, nil, newText("10 print\n")); d.mach.ID != "c64" {
		t.Error("nil machine is not the C64")
	}
}
