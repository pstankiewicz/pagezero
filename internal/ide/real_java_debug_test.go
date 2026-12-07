package ide

import (
	"os"
	"path/filepath"
	"testing"

	"pagezero/internal/debugger"
	"pagezero/internal/settings"
)

// Debugging a KickAssembler and a Prog8 program in a real VICE:
//
//	PAGEZERO_VICE_TESTS=1 PAGEZERO_KICKASS_JAR=/path/KickAss.jar \
//	PAGEZERO_PROG8C=/path/prog8c.jar JAVA_HOME=/path/jdk \
//	go test ./internal/ide/ -run RealDebugJava -v
//
// Verified with KickAssembler 5.25, prog8c 12.3.5 and VICE 3.x (x64sc).

func javaTweak(t *testing.T, env string) func(*settings.Settings) {
	t.Helper()
	jar := os.Getenv(env)
	if jar == "" {
		t.Skipf("set %s to run this test", env)
	}
	return func(s *settings.Settings) {
		if env == "PAGEZERO_KICKASS_JAR" {
			s.Tools.KickAssJar = jar
		} else {
			s.Tools.Prog8c = jar
		}
		if h := os.Getenv("JAVA_HOME"); h != "" {
			s.Tools.Java = filepath.Join(h, "bin", "java")
		}
	}
}

const kickDebugSource = `BasicUpstart2(start)
* = $0810
start:
        ldx #0
loop:
        inx
        stx $d020
        jmp loop
`

func TestRealDebugJavaKick(t *testing.T) {
	r := newRealDebug(t, map[string]string{"main.asm": kickDebugSource},
		"[[targets]]\nassembler = \"kickass\"\nsources = [\"main.asm\"]\n", javaTweak(t, "PAGEZERO_KICKASS_JAR"))
	// Line 6 is "inx", line 7 "stx $d020".
	if !r.ctl.ToggleBreakpoint("main.asm", 6) {
		t.Fatal("breakpoint not set")
	}
	if err := r.ctl.Start(Job{Project: r.prj, Target: "main", Debug: true, Trusted: true}); err != nil {
		t.Fatal(err)
	}
	st := r.waitStop("the breakpoint", 0)
	r.wantStop("breakpoint", st, "main.asm", 6, debugger.ReasonBreakpoint)
	if bp, _ := r.ctl.Breakpoints.Get("main.asm", 6); !bp.Resolved || bp.Err != "" {
		t.Fatalf("breakpoint %+v", bp)
	}
	d := r.ctl.Debug()
	gen := st.Debug.Gen
	d.StepOver()
	st = r.waitStop("step over", gen)
	r.wantStop("step over", st, "main.asm", 7, debugger.ReasonStep)
	gen = st.Debug.Gen
	d.Continue()
	st = r.waitStop("the breakpoint again", gen)
	r.wantStop("second hit", st, "main.asm", 6, debugger.ReasonBreakpoint)
	r.ctl.Stop()
}

const prog8DebugSource = `%zeropage basicsafe

main {
    sub start() {
        ubyte i
        for i in 0 to 255 {
            @($d020) = i
            @($d021) = i
        }
    }
}
`

func TestRealDebugJavaProg8(t *testing.T) {
	r := newRealDebug(t, map[string]string{"src/main.p8": prog8DebugSource},
		"[[targets]]\nlanguage = \"prog8\"\nsources = [\"src/main.p8\"]\n", javaTweak(t, "PAGEZERO_PROG8C"))
	if !r.ctl.ToggleBreakpoint("src/main.p8", 7) {
		t.Fatal("breakpoint not set")
	}
	if err := r.ctl.Start(Job{Project: r.prj, Target: "main", Debug: true}); err != nil {
		t.Fatal(err)
	}
	st := r.waitStop("the breakpoint", 0)
	r.wantStop("breakpoint", st, "src/main.p8", 7, debugger.ReasonBreakpoint)
	d := r.ctl.Debug()
	gen := st.Debug.Gen
	d.StepOver()
	st = r.waitStop("step over", gen)
	r.wantStop("step over", st, "src/main.p8", 8, debugger.ReasonStep)
	gen = st.Debug.Gen
	d.Continue()
	st = r.waitStop("the breakpoint again", gen)
	r.wantStop("second hit", st, "src/main.p8", 7, debugger.ReasonBreakpoint)
	r.ctl.Stop()
}
