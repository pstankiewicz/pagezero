package ui

import (
	"testing"

	"pagezero/internal/m6502"
)

func TestOperandModes(t *testing.T) {
	for _, c := range []struct {
		op    string
		first m6502.Mode
		expr  string
	}{
		{"", m6502.Implied, ""},
		{"  ; only a comment", m6502.Implied, ""},
		{" a", m6502.Accumulator, ""},
		{" #$10 ; x", m6502.Immediate, "$10"},
		{" #';'", m6502.Immediate, "';'"},
		{" tab , x", m6502.ZeroPageX, "tab"},
		{" tab,Y", m6502.ZeroPageY, "tab"},
		{" (ptr),y", m6502.IndirectY, "ptr"},
		{" (ptr,x)", m6502.IndirectX, "ptr"},
		{" (vec)", m6502.Indirect, "vec"},
		{" $d020", m6502.ZeroPage, "$d020"},
	} {
		got, expr := operandModes(c.op)
		if len(got) == 0 || got[0] != c.first || expr != c.expr {
			t.Errorf("%q: %v %q, want %v %q", c.op, got, expr, c.first, c.expr)
		}
	}
	if got, _ := operandModes(" (ptr,x"); got != nil {
		t.Errorf("a broken operand gave %v", got)
	}
}
