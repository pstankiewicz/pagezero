package ide

import (
	"os/exec"
	"testing"
	"time"

	"pagezero/internal/coverage"
)

// coverSource: the beq is always taken, so the inc $fb of line 7 never runs.
const coverSource = `* = $0801
        !byte $0b,$08,$0a,$00,$9e,$32,$30,$36,$31,$00,$00,$00
* = $080d
start   lda #0
        beq skip
        nop
        inc $fb
skip    inc $fc
        jmp skip
`

// TestRealCoverage runs a program with a branch that is never taken against a
// real VICE: the lines of the branch must come out as not executed, the rest
// as executed.
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/ide/ -run RealCoverage -v
func TestRealCoverage(t *testing.T) {
	if _, err := exec.LookPath("acme"); err != nil {
		t.Skip("acme is not on PATH")
	}
	r := newRealDebug(t, map[string]string{"main.asm": coverSource},
		"[[targets]]\nassembler = \"acme\"\nsources = [\"main.asm\"]\n")
	r.ctl.ToggleBreakpoint("main.asm", 4)
	if err := r.ctl.Start(Job{Project: r.prj, Target: "main", Debug: true}); err != nil {
		t.Fatal(err)
	}
	r.waitStop("the breakpoint", 0)
	d := r.ctl.Debug()
	if d.Status().Profile.Mode != ProfileCounting {
		t.Skip("this VICE has no profiler")
	}
	r.ctl.ToggleBreakpoint("main.asm", 4)
	time.Sleep(time.Second)
	d.CoverageStart()
	waitCond(t, "coverage to run", func() bool { s := d.Status().Coverage; return s.Mode == CoverageRunning && !s.Busy })
	d.Continue()
	time.Sleep(1500 * time.Millisecond)
	d.CoverageStop()
	waitCond(t, "the result", func() bool { s := d.Status().Coverage; return s.Instrs != nil && !s.Busy })
	c := d.Status().Coverage
	var ran []coverage.Ran
	for _, in := range c.Instrs {
		ran = append(ran, coverage.Ran{Addr: in.Addr, Count: in.Count})
	}
	rep := coverage.Compute(d.Info(), ran, coverage.Options{})
	want := map[int]coverage.State{4: coverage.Executed, 5: coverage.Executed, 6: coverage.Missed, 7: coverage.Missed, 8: coverage.Executed, 9: coverage.Executed}
	for line, w := range want {
		if got := rep.StateOf("main.asm", line); got != w {
			t.Errorf("line %d: state %d, want %d", line, got, w)
		}
	}
}
