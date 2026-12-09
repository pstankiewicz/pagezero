package asm

import (
	"testing"

	"pagezero/internal/m6502"
)

func TestCMOSLines(t *testing.T) {
	rows := []string{
		"  stz $d020",
		"  stz $20,x",
		"  phx",
		"  bra loop",
		"loop lda ($20)",
		"  jmp ($1000,x)",
		"  inc",
		"  bit #$01",
		"  asl $1000,x",
		"  jmp ($1000)",
		"  tsb $20",
		"  ldx #1",
		"  lda $1000,y",
	}
	type want struct {
		low, high, size int
		mode            m6502.Mode
	}
	cases := []want{
		{4, 4, 3, m6502.Absolute}, {4, 4, 2, m6502.ZeroPageX}, {3, 3, 1, m6502.Implied},
		{3, 4, 2, m6502.Relative}, {5, 5, 2, m6502.IndirectZP}, {6, 6, 3, m6502.IndirectAbsX},
		{2, 2, 1, m6502.Accumulator}, {2, 2, 2, m6502.Immediate}, {6, 7, 3, m6502.AbsoluteX},
		{6, 6, 3, m6502.Indirect}, {5, 5, 2, m6502.ZeroPage}, {2, 2, 2, m6502.Immediate}, {4, 5, 3, m6502.AbsoluteY},
	}
	p := ParseRowsCPU(m6502.CMOS65C02, rows)
	for i, w := range cases {
		ln := &p.Lines[i]
		c, ok := LineCyclesCPU(m6502.CMOS65C02, ln, p.Symbols)
		if !ok || c.Low != w.low || c.High != w.high || c.Size != w.size || ln.Mode != w.mode {
			t.Errorf("%q: %+v ok=%v mode=%v, want %+v", rows[i], c, ok, ln.Mode, w)
		}
	}
	// On the NMOS 6502 STZ is no instruction.
	n := ParseRows(rows[:1])
	if _, ok := LineCycles(&n.Lines[0], n.Symbols); ok {
		t.Error("STZ has cycles on the NMOS 6502")
	}
	if _, ok := LookupCPU(m6502.CMOS65C02, "RMB0"); ok {
		t.Error("RMB0 is WDC only")
	}
	if _, ok := LookupCPU(m6502.W65C02, "RMB0"); !ok {
		t.Error("no RMB0 on the W65C02")
	}
	w := ParseRowsCPU(m6502.W65C02, []string{"  bbr3 $20,there", "there rts"})
	if c, ok := LineCyclesCPU(m6502.W65C02, &w.Lines[0], w.Symbols); !ok || c.Size != 3 || c.Low != 5 {
		t.Errorf("BBR3: %+v %v", c, ok)
	}
}
