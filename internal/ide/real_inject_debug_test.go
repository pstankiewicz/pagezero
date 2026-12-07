package ide

import (
	"os/exec"
	"testing"
	"time"

	"pagezero/internal/debugger"
)

// injectSource has its SYS target as the first instruction right after the
// BASIC stub, and a subroutine further on in the same page.
const injectSource = `* = $0801
        !byte $0b,$08,$0a,$00,$9e,$32,$30,$36,$31,$00,$00,$00
* = $080d
start   lda #$05
        jsr sub
loop    jmp loop
sub     sta $d020
        rts
`

// A debug session injects its PRG (vice.Config.InjectPRG): the breakpoints
// set before the autostart still stop at the very first instruction (the
// SYS target at $080D) and in the code that follows the BASIC stub, and the
// start does not wait for the emulated drive.
func TestRealDebugInjectedBreakpoints(t *testing.T) {
	if _, err := exec.LookPath("acme"); err != nil {
		t.Skip("acme is not on PATH")
	}
	r := newRealDebug(t, map[string]string{"main.asm": injectSource},
		"[[targets]]\nassembler = \"acme\"\nsources = [\"main.asm\"]\n")
	// Line 4 is "start lda #$05" ($080D), line 7 "sub sta $d020" ($0815).
	for _, line := range []int{4, 7} {
		if !r.ctl.ToggleBreakpoint("main.asm", line) {
			t.Fatalf("breakpoint %d not set", line)
		}
	}
	begin := time.Now()
	if err := r.ctl.Start(Job{Project: r.prj, Target: "main", Debug: true}); err != nil {
		t.Fatal(err)
	}
	st := r.waitStop("the entry", 0)
	r.wantStop("entry", st, "main.asm", 4, debugger.ReasonBreakpoint)
	if st.Debug.Stop.PC != 0x080D {
		t.Fatalf("stopped at %#04x, want $080D", st.Debug.Stop.PC)
	}
	// Generous for a slow machine, but far below a drive load of the PRG.
	if d := time.Since(begin); d > 15*time.Second {
		t.Errorf("the first stop took %v", d)
	}
	gen := st.Debug.Gen
	r.ctl.Debug().Continue()
	st = r.waitStop("the subroutine", gen)
	r.wantStop("subroutine", st, "main.asm", 7, debugger.ReasonBreakpoint)
	if st.Debug.Stop.PC != 0x0815 {
		t.Fatalf("stopped at %#04x, want $0815", st.Debug.Stop.PC)
	}
}
