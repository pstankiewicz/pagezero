package ide

import (
	"os/exec"
	"strings"
	"testing"

	"pagezero/internal/debugger"
)

// cSource is main.c of the C debugging test: bump is called three times, so
// a breakpoint in it stops three times. After the loop the program spins, so
// the emulator never runs into the BASIC prompt.
const cSource = `unsigned char counter;
int total = 5;

extern void xspin(void);

static void bump(unsigned char n)
{
    counter += n;
    total = total + n;
}

int main(void)
{
    unsigned char i;
    for (i = 0; i < 3; ++i) {
        bump(i + 1);
    }
    xspin();
    return 0;
}
`

const cSpin = `.export _xspin
.segment "CODE"
_xspin:
    inc $d020
    jmp _xspin
`

// TestRealDebugC debugs a C program (cc65 compiler, ca65 for the assembly
// file, ld65) in a real VICE: a breakpoint on a C line stops on that line,
// a step stays on C lines, and the breakpoint is hit again on the
// next pass.
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/ide/ -run RealDebugC -v
func TestRealDebugC(t *testing.T) {
	for _, n := range []string{"cc65", "ca65", "ld65"} {
		if _, err := exec.LookPath(n); err != nil {
			t.Skipf("%s is not on PATH", n)
		}
	}
	r := newRealDebug(t, map[string]string{"src/main.c": cSource, "src/spin.s": cSpin},
		"[[targets]]\nlanguage = \"c\"\ncompiler = \"cc65\"\nsources = [\"src/main.c\", \"src/spin.s\"]\n")
	line := func(text string) int {
		for i, l := range strings.Split(cSource, "\n") {
			if strings.Contains(l, text) {
				return i + 1
			}
		}
		t.Fatalf("no line with %q", text)
		return 0
	}
	hit := line("counter += n;")
	if !r.ctl.ToggleBreakpoint("src/main.c", hit) {
		t.Fatal("breakpoint not set")
	}
	if err := r.ctl.Start(Job{Project: r.prj, Target: "main", Debug: true}); err != nil {
		t.Fatal(err)
	}
	st := r.waitStop("the C breakpoint", 0)
	r.wantStop("breakpoint", st, "src/main.c", hit, debugger.ReasonBreakpoint)
	if st.Result == nil || st.Result.Tool != "cc65" || st.Result.Profile != "debug" {
		t.Fatalf("build: %+v", st.Result)
	}
	if bp, _ := r.ctl.Breakpoints.Get("src/main.c", hit); !bp.Resolved || bp.Err != "" {
		t.Fatalf("breakpoint %+v", bp)
	}
	d := r.ctl.Debug()

	// The debugger steps one instruction; it stays on a line of the C file
	// (the statement or the next one) and still knows the line.
	gen := st.Debug.Gen
	d.StepOver()
	st = r.waitStop("step", gen)
	if s := st.Debug.Stop; !s.HasLine || s.File != "src/main.c" || s.Reason != debugger.ReasonStep || s.Line < hit || s.Line > hit+1 {
		t.Fatalf("step: stopped at %s:%d (has line %v) for %v", s.File, s.Line, s.HasLine, s.Reason)
	}

	gen = st.Debug.Gen
	d.Continue()
	st = r.waitStop("the breakpoint again", gen)
	r.wantStop("second hit", st, "src/main.c", hit, debugger.ReasonBreakpoint)

	if !r.ctl.Stop() {
		t.Fatal("nothing to stop")
	}
}
