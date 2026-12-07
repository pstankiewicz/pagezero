package sid

import "testing"

// A taken branch that stays in its page polls the interrupt lines a cycle
// early, so an IRQ that becomes visible in its last cycle is taken only after
// the next instruction. The rows are what x64sc (VICE 3.10, NTSC) gave for the
// IRQ probe of nmi_probe_test.go (TestVICECrossIRQ runs all of them): the
// return address as an offset from the instruction in flight, and the cycles
// from the start of the timer to the first read of the routine.
func TestIRQAfterATakenBranch(t *testing.T) {
	rows := []struct {
		v    probeVariant
		want string
	}{
		{probeVariant{3, 1, "bne", false}, "n=1 ret=+3 cycles=35"},
		{probeVariant{3, 1, "bne2", false}, "n=1 ret=+4 cycles=36"},
		{probeVariant{4, 0, "nop+bne", false}, "n=1 ret=+4 cycles=35"},
		{probeVariant{4, 4, "bne", false}, "n=1 ret=+3 cycles=41"},
		{probeVariant{2, 3, "bne2", false}, "n=1 ret=+4 cycles=40"},
	}
	for _, r := range rows {
		prg, flights := probeProgram([]probeVariant{r.v}, true)
		m := modelProbe(t, prg, 1, false)
		if got := probeText(m[:6], flights[0]); got != r.want {
			t.Errorf("%+v: model %s, VICE %s", r.v, got, r.want)
		}
	}
}
