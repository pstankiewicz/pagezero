package mcassist

import (
	"testing"

	"pagezero/internal/m6502"
)

// On the 65C02 BRA is a branch with a range of 127 bytes; STZ is an
// instruction of 3 bytes, so the distance is counted right.
func TestAsm65C02(t *testing.T) {
	src := "  bra far\n" + pad(50) + "far: rts\n"
	if got := codesOf(Asm([]byte(src), AsmOptions{Dialect: ACME}), CodeBranchRange); len(got) != 0 {
		t.Errorf("BRA on the NMOS 6502: %v", got)
	}
	cmos := codesOf(Asm([]byte(src), AsmOptions{Dialect: ACME, CPU: m6502.CMOS65C02}), CodeBranchRange)
	if len(cmos) != 1 || cmos[0] != 1 {
		t.Errorf("BRA on the 65C02: %v", cmos)
	}
	stz := func(n int) string {
		s := "  bra far\n"
		for range n {
			s += "  stz $d020\n"
		}
		return s + "far: rts\n"
	}
	if got := codesOf(Asm([]byte(stz(42)), AsmOptions{Dialect: ACME, CPU: m6502.CMOS65C02}), CodeBranchRange); len(got) != 0 {
		t.Errorf("42 STZ: %v", got)
	}
	if got := codesOf(Asm([]byte(stz(43)), AsmOptions{Dialect: ACME, CPU: m6502.CMOS65C02}), CodeBranchRange); len(got) != 1 {
		t.Errorf("43 STZ: %v", got)
	}
}
