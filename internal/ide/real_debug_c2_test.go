package ide

import (
	"context"
	"os"
	"strings"
	"testing"

	"pagezero/internal/debugger"
	"pagezero/internal/settings"
	"pagezero/internal/toolchain"
)

// Debugging a C program built by oscar64 and by llvm-mos in a real VICE:
//
//	PAGEZERO_VICE_TESTS=1 PAGEZERO_C_TOOLS=1 PAGEZERO_OSCAR64=/path/oscar64 \
//	PAGEZERO_LLVM_MOS=/path/mos-c64-clang \
//	go test ./internal/ide/ -run RealDebugC -v
//
// Verified with oscar64 1.32.273, llvm-mos SDK 23.4.0 and VICE 3.x (x64sc).

// cLoopSource never ends and does not use a header, so both compilers take
// it; bump is called on every pass of the loop.
const cLoopSource = `static volatile unsigned char counter;

static void bump(unsigned char n)
{
    counter += n;
}

int main(void)
{
    volatile unsigned char i = 0;
    for (;;) {
        bump(i);
        *(volatile unsigned char *)0xd020 = counter;
        i++;
    }
    return 0;
}
`

func cCompilerTweak(t *testing.T, kind toolchain.Kind) func(*settings.Settings) {
	t.Helper()
	if os.Getenv("PAGEZERO_C_TOOLS") != "1" {
		t.Skip("set PAGEZERO_C_TOOLS=1 to run this test with the real C compilers")
	}
	env, name := "PAGEZERO_OSCAR64", "oscar64"
	if kind == toolchain.LLVMMOS {
		env, name = "PAGEZERO_LLVM_MOS", "mos-c64-clang"
	}
	path, err := settings.Resolve(os.Getenv(env), name)
	if err != nil {
		t.Skipf("%s not found: %v", name, err)
	}
	return func(s *settings.Settings) {
		if kind == toolchain.LLVMMOS {
			s.Tools.LLVMMOS = path
		} else {
			s.Tools.Oscar64 = path
		}
	}
}

// loopVar returns the value of the loop counter of cLoopSource at a stop: the
// parameter n of bump when the stop is in it, else i of main. ok is false when
// the debug information has no row for either.
func loopVar(t *testing.T, r *realDebug, kind toolchain.Kind) (v int, name string, ok bool) {
	t.Helper()
	snap := r.ctl.Debug().Fetch(context.Background(), Request{Want: WantVars})
	if len(snap.Errs) != 0 {
		t.Fatalf("reading the variables failed: %v", snap.Errs)
	}
	for _, row := range snap.CVars {
		if row.Local && (row.Name == "n" || row.Name == "i") && len(row.Data) >= 1 {
			return int(row.Data[0]), row.Name, true
		}
	}
	return 0, "", false
}

// cvarRow returns the row of a variable at the current stop, or nil.
func cvarRow(t *testing.T, r *realDebug, name string) *CVarRow {
	t.Helper()
	snap := r.ctl.Debug().Fetch(context.Background(), Request{Want: WantRegs | WantVars})
	for i := range snap.CVars {
		if snap.CVars[i].Name == name {
			return &snap.CVars[i]
		}
	}
	return nil
}

// realDebugCLoop debugs cLoopSource built at an optimisation level. With
// optimize "none" bump is a function and the steps go into and out of it;
// when optimized the compiler inlines it, so only breakpoints, a step over
// and the variables are checked. needVars says that the locals must show.
func realDebugCLoop(t *testing.T, kind toolchain.Kind, compiler, optimize string, needVars bool) {
	inlined := optimize != "none"
	r := newRealDebug(t, map[string]string{"src/main.c": cLoopSource},
		"[[targets]]\nlanguage = \"c\"\ncompiler = \""+compiler+"\"\noptimize = \""+optimize+"\"\nsources = [\"src/main.c\"]\n",
		cCompilerTweak(t, kind))
	line := func(text string) int {
		for i, l := range strings.Split(cLoopSource, "\n") {
			if strings.Contains(l, text) {
				return i + 1
			}
		}
		t.Fatalf("no line with %q", text)
		return 0
	}
	hit, call, after := line("counter += n;"), line("bump(i);"), line("*(volatile")
	if !r.ctl.ToggleBreakpoint("src/main.c", hit) {
		t.Fatal("breakpoint not set")
	}
	if err := r.ctl.Start(Job{Project: r.prj, Target: "main", Debug: true}); err != nil {
		t.Fatal(err)
	}
	st := r.waitStop("the C breakpoint", 0)
	r.wantStop("breakpoint", st, "src/main.c", hit, debugger.ReasonBreakpoint)
	if st.Result == nil || st.Result.Tool != compiler || st.Result.Profile != "debug" {
		t.Fatalf("build: %+v", st.Result)
	}
	if bp, _ := r.ctl.Breakpoints.Get("src/main.c", hit); !bp.Resolved || bp.Err != "" {
		t.Fatalf("breakpoint %+v", bp)
	}
	d := r.ctl.Debug()

	v1, name, ok := loopVar(t, r, kind)
	if needVars && !ok {
		t.Fatal("no row for the loop counter")
	}
	if inlined {
		// The stop is on the line of the inlined body; a step over moves to
		// another line of main.c, and the breakpoint is hit again with the
		// counter one higher.
		gen := st.Debug.Gen
		d.StepOver()
		st = r.waitStop("step over", gen)
		if s := st.Debug.Stop; !s.HasLine || s.File != "src/main.c" {
			t.Fatalf("step over: stopped at %s:%d (has line %v)", s.File, s.Line, s.HasLine)
		}
		gen = st.Debug.Gen
		d.Continue()
		st = r.waitStop("the breakpoint again", gen)
		r.wantStop("second hit", st, "src/main.c", hit, debugger.ReasonBreakpoint)
		if v2, _, ok := loopVar(t, r, kind); ok && (!needVars || name != "") && v2 != v1+1 {
			t.Errorf("%s: %d at the first hit, %d at the second", name, v1, v2)
		}
		if !r.ctl.Stop() {
			t.Fatal("nothing to stop")
		}
		return
	}

	if kind == toolchain.Oscar64 {
		// oscar64 passes the byte argument in the A register and never writes
		// the zero-page cell its debug file names: at the first instruction of
		// bump the value is A, inside it there is no value (never the cell's).
		row := cvarRow(t, r, "n")
		if row == nil || row.Reg != "A" || row.Unavailable || len(row.Data) != 1 {
			t.Fatalf("n at the entry of bump: %+v", row)
		}
		gen := st.Debug.Gen
		d.StepOver()
		st = r.waitStop("step over in bump", gen)
		row = cvarRow(t, r, "n")
		if row == nil || !row.Unavailable || len(row.Data) != 0 || row.Reg != "" {
			t.Fatalf("n inside bump: %+v", row)
		}
	}

	// Step out of bump: back in main, on the call line (the rest of it) or on
	// the line after it.
	gen := st.Debug.Gen
	d.StepOut()
	st = r.waitStop("step out", gen)
	if s := st.Debug.Stop; !s.HasLine || s.File != "src/main.c" || s.Line < call || s.Line > after {
		t.Fatalf("step out: stopped at %s:%d (has line %v) for %v", s.File, s.Line, s.HasLine, s.Reason)
	}

	// Step over the lines until the loop comes round to the call, then into
	// bump: the stop is on a line of bump, not in the library.
	for n := 0; n < 6; n++ {
		if st.Debug.Stop.Line == call {
			break
		}
		gen = st.Debug.Gen
		d.StepOver()
		st = r.waitStop("step over", gen)
		if s := st.Debug.Stop; !s.HasLine || s.File != "src/main.c" {
			t.Fatalf("step over: stopped at %s:%d (has line %v)", s.File, s.Line, s.HasLine)
		}
	}
	if st.Debug.Stop.Line != call {
		t.Fatalf("the loop never came back to line %d (at %d)", call, st.Debug.Stop.Line)
	}
	gen = st.Debug.Gen
	d.StepInto()
	st = r.waitStop("step into", gen)
	if s := st.Debug.Stop; !s.HasLine || s.File != "src/main.c" || s.Line < hit-2 || s.Line > hit {
		t.Fatalf("step into: stopped at %s:%d for %v, want a line of bump", s.File, s.Line, s.Reason)
	}

	gen = st.Debug.Gen
	d.Continue()
	st = r.waitStop("the breakpoint again", gen)
	r.wantStop("second hit", st, "src/main.c", hit, debugger.ReasonBreakpoint)
	if v2, _, ok := loopVar(t, r, kind); ok && v2 != v1+1 {
		t.Errorf("%s: %d at the first hit, %d at the second hit", name, v1, v2)
	}
	if !r.ctl.Stop() {
		t.Fatal("nothing to stop")
	}
}

func TestRealDebugCOscar64(t *testing.T) {
	realDebugCLoop(t, toolchain.Oscar64, "oscar64", "none", true)
}
func TestRealDebugCLLVMMOS(t *testing.T) {
	realDebugCLoop(t, toolchain.LLVMMOS, "llvm-mos", "none", false)
}

// Optimized builds: "speed" is -O3 for oscar64 and llvm-mos, "default" -O1 and
// -O2. The compilers inline bump into main.
func TestRealDebugCOscar64Optimized(t *testing.T) {
	realDebugCLoop(t, toolchain.Oscar64, "oscar64", "default", false)
	realDebugCLoop(t, toolchain.Oscar64, "oscar64", "speed", false)
}

func TestRealDebugCLLVMMOSOptimized(t *testing.T) {
	realDebugCLoop(t, toolchain.LLVMMOS, "llvm-mos", "default", true)
	realDebugCLoop(t, toolchain.LLVMMOS, "llvm-mos", "speed", true)
}
