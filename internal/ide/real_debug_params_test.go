package ide

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"pagezero/internal/toolchain"
)

// The parameters the Variables pane shows, checked against the real compilers:
// a generated C program of about 20 functions with different signatures
// (char, int, long, pointer and struct parameters in different positions, used
// and unused, leaf and calling another function), each called from main with
// known distinct values. VICE stops at every statement of every function, and
// every value the pane shows for a parameter must be the value that was
// passed; a parameter without a row, or one marked not available, is fine.
//
//	PAGEZERO_VICE_TESTS=1 PAGEZERO_C_TOOLS=1 PAGEZERO_OSCAR64=/path/oscar64 \
//	PAGEZERO_LLVM_MOS=/path/mos-c64-clang \
//	go test ./internal/ide -run RealParams -v
//
// Verified with oscar64 1.32.273 (-O0, -O1, -O3) and llvm-mos SDK 23.4.0 (-O0,
// -O2, -O3).

type genParam struct {
	typ  string // u8, u16, u32, ptr, struct
	name string
	size int
	used bool
}

type genFunc struct {
	name     string
	params   []genParam
	nonLeaf  bool // calls helper0 between its statements
	loop     bool // the first used parameter is read in a loop
	first    int  // line of the first statement (1-based, filled by the generator)
	last     int  // line of the last statement
	expected map[string][]byte
}

func p(typ, name string, used bool) genParam {
	size := map[string]int{"u8": 1, "u16": 2, "u32": 4, "ptr": 2, "struct": 3}[typ]
	return genParam{typ: typ, name: name, size: size, used: used}
}

func genFuncs() []*genFunc {
	return []*genFunc{
		{name: "f1", params: []genParam{p("u8", "a", true)}},
		{name: "f2", params: []genParam{p("u8", "a", true), p("u8", "b", true)}},
		{name: "f3", params: []genParam{p("u8", "a", true), p("u16", "b", true)}},
		{name: "f4", params: []genParam{p("u16", "a", true), p("u8", "b", true)}},
		{name: "f5", params: []genParam{p("u16", "a", true)}},
		{name: "f6", params: []genParam{p("u16", "a", true), p("u16", "b", true)}},
		{name: "f7", params: []genParam{p("u32", "a", true)}},
		{name: "f8", params: []genParam{p("u32", "a", true), p("u8", "b", true)}},
		{name: "f9", params: []genParam{p("ptr", "q", true)}},
		{name: "f10", params: []genParam{p("u8", "a", true), p("ptr", "q", true)}},
		{name: "f11", params: []genParam{p("u8", "a", true), p("u8", "b", true), p("u8", "c", true)}},
		{name: "f12", params: []genParam{p("u8", "a", false), p("u8", "b", true)}},
		{name: "f13", params: []genParam{p("u8", "a", true), p("u8", "b", false)}},
		{name: "f14", params: []genParam{p("u8", "a", false)}},
		{name: "f15", params: []genParam{p("u8", "a", false), p("u16", "b", true)}},
		{name: "f16", params: []genParam{p("struct", "s", true)}},
		{name: "f17", params: []genParam{p("u8", "a", true), p("u8", "b", true), p("u8", "c", true), p("u8", "d", true)}},
		{name: "f18", params: []genParam{p("u8", "a", true)}, nonLeaf: true},
		{name: "f19", params: []genParam{p("u16", "a", true), p("u8", "b", true)}, nonLeaf: true},
		{name: "f20", params: []genParam{p("u8", "a", true), p("u16", "b", true)}, loop: true},
		{name: "f21", params: []genParam{p("ptr", "q", true), p("u8", "b", true)}, nonLeaf: true},
		{name: "f22", params: []genParam{p("u16", "a", true), p("u16", "b", false), p("u8", "c", true)}, nonLeaf: true},
	}
}

// genSource writes the program and fills in the lines and expected values of
// the functions.
func genSource(fs []*genFunc, llvm, dynamic bool) string {
	var sb strings.Builder
	line := 1
	w := func(format string, a ...any) {
		fmt.Fprintf(&sb, format, a...)
		sb.WriteByte('\n')
		line++
	}
	if llvm {
		w("#define NOINLINE __attribute__((noinline))")
	} else {
		w("#define NOINLINE __noinline")
	}
	w("volatile unsigned char sink8, sinkz;")
	w("volatile unsigned sink16;")
	w("volatile unsigned long sink32;")
	w("volatile unsigned char *volatile sinkp;")
	w("struct S { unsigned char a; unsigned b; };")
	w("NOINLINE static void helper0(void)")
	w("{")
	w("    sinkz = 0xEE;")
	w("}")
	ctype := map[string]string{"u8": "unsigned char", "u16": "unsigned", "u32": "unsigned long", "ptr": "unsigned char *", "struct": "struct S"}
	for k, f := range fs {
		var ps []string
		for _, pr := range f.params {
			ps = append(ps, ctype[pr.typ]+" "+pr.name)
		}
		w("NOINLINE static void %s(%s)", f.name, strings.Join(ps, ", "))
		w("{")
		f.expected = map[string][]byte{}
		var stmts []string
		for j, pr := range f.params {
			b := make([]byte, pr.size)
			for i := range b {
				b[i] = byte(k*29 + j*7 + i*3 + 0x31)
			}
			f.expected[pr.name] = b
			if !pr.used {
				continue
			}
			switch pr.typ {
			case "u8":
				stmts = append(stmts, fmt.Sprintf("sink8 = %s;", pr.name))
			case "u16":
				stmts = append(stmts, fmt.Sprintf("sink16 = %s;", pr.name))
			case "u32":
				stmts = append(stmts, fmt.Sprintf("sink32 = %s;", pr.name))
			case "ptr":
				stmts = append(stmts, fmt.Sprintf("sinkp = %s;", pr.name))
			case "struct":
				stmts = append(stmts, fmt.Sprintf("sink8 = %s.a;", pr.name), fmt.Sprintf("sink16 = %s.b;", pr.name))
			}
		}
		if f.loop {
			stmts = append(stmts, "{ unsigned char i; for (i = 0; i < 2; i++) sink16 += b; }")
		}
		if f.nonLeaf && len(stmts) > 0 {
			stmts = append(stmts[:1], append([]string{"helper0();"}, stmts[1:]...)...)
		}
		stmts = append(stmts, fmt.Sprintf("sinkz = 0x%02X;", k+1))
		for i, s := range stmts {
			if i == 0 {
				f.first = line
			}
			f.last = line
			w("    %s", s)
		}
		w("}")
	}
	// The arguments are constants, or (dynamic) reads of volatile globals, so
	// that the compiler can not fold them into the callee.
	type argInit struct{ decl, set string }
	var inits []argInit
	var calls []string
	for _, f := range fs {
		var args []string
		for _, pr := range f.params {
			b := f.expected[pr.name]
			var v uint64
			for i := len(b) - 1; i >= 0; i-- {
				v = v<<8 | uint64(b[i])
			}
			g := fmt.Sprintf("in_%s_%s", f.name, pr.name)
			var lit string
			switch pr.typ {
			case "u8":
				lit = fmt.Sprintf("0x%02X", v)
				inits = append(inits, argInit{fmt.Sprintf("volatile unsigned char %s;", g), fmt.Sprintf("%s = %s;", g, lit)})
			case "u16":
				lit = fmt.Sprintf("0x%04X", v)
				inits = append(inits, argInit{fmt.Sprintf("volatile unsigned %s;", g), fmt.Sprintf("%s = %s;", g, lit)})
			case "u32":
				lit = fmt.Sprintf("0x%08XUL", v)
				inits = append(inits, argInit{fmt.Sprintf("volatile unsigned long %s;", g), fmt.Sprintf("%s = %s;", g, lit)})
			case "ptr":
				lit = fmt.Sprintf("(unsigned char *)0x%04X", v)
				inits = append(inits, argInit{fmt.Sprintf("unsigned char *volatile %s;", g), fmt.Sprintf("%s = %s;", g, lit)})
			case "struct":
				inits = append(inits, argInit{fmt.Sprintf("volatile unsigned char %s_a;\nvolatile unsigned %s_b;", g, g),
					fmt.Sprintf("%s_a = 0x%02X; %s_b = 0x%04X;", g, v&0xFF, g, v>>8)})
			}
			switch {
			case pr.typ == "struct" && dynamic:
				calls = append(calls, fmt.Sprintf("s.a = %s_a; s.b = %s_b;", g, g))
				args = append(args, "s")
			case pr.typ == "struct":
				calls = append(calls, fmt.Sprintf("s.a = 0x%02X; s.b = 0x%04X;", v&0xFF, v>>8))
				args = append(args, "s")
			case dynamic:
				args = append(args, g)
			default:
				args = append(args, lit)
			}
		}
		calls = append(calls, fmt.Sprintf("%s(%s);", f.name, strings.Join(args, ", ")))
	}
	if dynamic {
		for _, in := range inits {
			w("%s", in.decl)
		}
	}
	w("int main(void)")
	w("{")
	w("    struct S s;")
	if dynamic {
		for _, in := range inits {
			w("    %s", in.set)
		}
	}
	w("    for (;;) {")
	for _, c := range calls {
		w("        %s", c)
	}
	w("        *(volatile unsigned char *)0xd020 = sinkz;")
	w("    }")
	w("    return 0;")
	w("}")
	return sb.String()
}

type paramCount struct{ shown, unavailable, absent int }

func realParams(t *testing.T, kind toolchain.Kind, compiler, optimize string, dynamic, needShown bool) paramCount {
	fs := genFuncs()
	src := genSource(fs, kind == toolchain.LLVMMOS, dynamic)
	r := newRealDebug(t, map[string]string{"src/main.c": src},
		"[[targets]]\nlanguage = \"c\"\ncompiler = \""+compiler+"\"\noptimize = \""+optimize+"\"\nsources = [\"src/main.c\"]\n",
		cCompilerTweak(t, kind))
	byLine := map[int]*genFunc{}
	hit := map[int]int{}
	for _, f := range fs {
		for ln := f.first; ln <= f.last; ln++ {
			byLine[ln] = f
		}
	}
	for ln := range byLine {
		r.ctl.ToggleBreakpoint("src/main.c", ln)
	}
	if err := r.ctl.Start(Job{Project: r.prj, Target: "main", Debug: true}); err != nil {
		t.Fatal(err)
	}
	var cnt paramCount
	var st Status
	gen := uint64(0)
	entries := map[string]bool{}
	for stops := 0; stops < 300; stops++ {
		st = r.waitStop("a parameter breakpoint", gen)
		s := st.Debug.Stop
		f := byLine[s.Line]
		if f == nil || s.File != "src/main.c" {
			t.Fatalf("stopped at %s:%d", s.File, s.Line)
		}
		hit[s.Line]++
		if s.Line == f.first {
			entries[f.name] = true
		}
		snap := r.ctl.Debug().Fetch(t.Context(), Request{Want: WantRegs | WantVars})
		if len(snap.Errs) != 0 {
			t.Fatalf("%s: reading the variables failed: %v", f.name, snap.Errs)
		}
		seen := map[string]bool{}
		for _, row := range snap.CVars {
			if !row.Local {
				continue
			}
			want, ok := f.expected[row.Name]
			if !ok {
				continue // a local variable, not a parameter
			}
			if row.Func != f.name {
				t.Fatalf("%s line %d: unexpected row %+v", f.name, s.Line, row)
			}
			seen[row.Name] = true
			switch {
			case row.Unavailable:
				cnt.unavailable++
				if len(row.Data) != 0 {
					t.Errorf("%s.%s: marked not available but has data", f.name, row.Name)
				}
			case !bytes.Equal(row.Data, want):
				t.Errorf("%s.%s at line %d (PC %04X, %q): shown % x, passed % x", f.name, row.Name, s.Line, snap.Regs.PC, row.Reg, row.Data, want)
			default:
				cnt.shown++
			}
		}
		for _, pr := range f.params {
			if !seen[pr.name] {
				cnt.absent++
			}
		}
		done := len(entries) == len(fs)
		for ln := range byLine {
			if hit[ln] == 0 {
				if bp, ok := r.ctl.Breakpoints.Get("src/main.c", ln); ok && bp.Resolved {
					done = false
				}
			}
		}
		if done && stops > 2*len(byLine) {
			break
		}
		gen = st.Debug.Gen
		r.ctl.Debug().Continue()
	}
	for _, f := range fs {
		if !entries[f.name] {
			t.Errorf("%s: its first statement was never reached", f.name)
		}
	}
	r.ctl.Stop()
	t.Logf("%s %s dynamic=%v: %d values shown and right, %d marked not available, %d without a row", compiler, optimize, dynamic, cnt.shown, cnt.unavailable, cnt.absent)
	if needShown && cnt.shown == 0 {
		t.Errorf("%s %s: no parameter value was shown at all", compiler, optimize)
	}
	return cnt
}

func TestRealParamsOscar64(t *testing.T) {
	for _, o := range []string{"none", "default", "speed"} {
		for _, dyn := range []bool{false, true} {
			realParams(t, toolchain.Oscar64, "oscar64", o, dyn, o != "speed")
		}
	}
}

func TestRealParamsLLVMMOS(t *testing.T) {
	// Optimized llvm-mos code keeps parameters in registers and describes them
	// with location lists, which are not read: no row there is right.
	for _, o := range []string{"none", "default", "speed"} {
		for _, dyn := range []bool{false, true} {
			realParams(t, toolchain.LLVMMOS, "llvm-mos", o, dyn, o == "none")
		}
	}
}
