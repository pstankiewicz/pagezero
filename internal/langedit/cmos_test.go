package langedit

import (
	"testing"

	"pagezero/internal/machine"
)

const cmosAsm = "* = $0801\n  stz $d020\n  bra done\n  jmp ($1000,x)\ndone rts\n"

// On the X16 (65C02) STZ and BRA are instructions with their own cycles; on
// the C64 they are no instruction.
func TestHoverAndCyclesOf65C02(t *testing.T) {
	b := buf(cmosAsm)
	x := For("asm", Env{Suffix: ".asm", Machine: func() machine.Profile { return machine.X16 }}).(*asmProv)
	md := hoverOf(t, x, b, at(cmosAsm, "stz", 1))
	contains(t, md, "**STZ**", "$9C", "$64")
	tip, ok := x.Cycles(b, 1)
	if !ok || tip.Low != 4 || tip.Size != 3 {
		t.Errorf("STZ abs: %+v %v", tip, ok)
	}
	if tip, ok = x.Cycles(b, 2); !ok || tip.Low != 3 || !tip.Plus {
		t.Errorf("BRA: %+v %v", tip, ok)
	}
	if tip, ok = x.Cycles(b, 3); !ok || tip.Low != 6 || tip.Size != 3 {
		t.Errorf("JMP (abs,X): %+v %v", tip, ok)
	}
	items, _ := x.Complete(b, at(cmosAsm, "stz", 1))
	found := false
	for _, it := range items.Items {
		found = found || it.Label == "stz"
	}
	if !found {
		t.Error("stz is not offered on the X16")
	}

	c := For("asm", Env{Suffix: ".asm"}).(*asmProv)
	if _, ok := c.Cycles(b, 1); ok {
		t.Error("STZ has cycles on the C64")
	}
}
