package addrref

import (
	"testing"

	"pagezero/internal/m6502"
)

func TestAsmLineKnowsThe65C02(t *testing.T) {
	if l := parseAsmLine(m6502.CMOS65C02, []byte("  stz $d020")); !l.instr {
		t.Error("STZ is no instruction on the 65C02")
	}
	if l := parseAsmLine(m6502.NMOS6502, []byte("  stz $d020")); l.instr {
		t.Error("STZ is an instruction on the NMOS 6502")
	}
	// A name at column 0 that is an instruction of the CPU is no label.
	if l := parseAsmLine(m6502.CMOS65C02, []byte("phx")); l.label >= 0 {
		t.Error("PHX at column 0 is a label on the 65C02")
	}
	if l := parseAsmLine(m6502.NMOS6502, []byte("phx")); l.label < 0 {
		t.Error("PHX is no label on the NMOS 6502")
	}
}
