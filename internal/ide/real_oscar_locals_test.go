package ide

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"pagezero/internal/toolchain"
)

// Recursive functions need their locals on oscar64's software stack: rec has
// a small frame addressed from the stack pointer ($23 on the C64), big one so
// large that it keeps a frame pointer ($25). The Locals panel must show, at
// each level of the recursion, the values that level holds.
const oscarStackSource = `volatile unsigned char sink;
int rec(int n, char k)
{
    int loc = n * 3;
    sink = k;
    if (n > 0) loc += rec(n - 1, k + 1);
    sink = (char)loc;
    return loc;
}
char big(char k)
{
    char buf[300];
    int loc = k * 5;
    buf[0] = k;
    buf[299] = k + 1;
    sink = buf[0] + buf[299];
    if (k > 0) loc += big(k - 1);
    sink = (char)loc;
    return buf[299];
}
int main(void)
{
    for (;;) {
        rec(3, 9);
        big(2);
    }
    return 0;
}
`

// TestRealOscar64StackLocals stops in every level of two recursive oscar64
// functions in a real VICE and compares the Locals panel with the values the
// program computes.
//
//	PAGEZERO_VICE_TESTS=1 PAGEZERO_C_TOOLS=1 PAGEZERO_OSCAR64=/path/oscar64 \
//	go test ./internal/ide -run RealOscar64StackLocals -v
func TestRealOscar64StackLocals(t *testing.T) {
	realStackLocals(t, toolchain.Oscar64, "oscar64")
}

// TestRealLLVMMOSStackLocals is the same program with llvm-mos (-O0: the
// locals are slots of its software stack).
//
//	PAGEZERO_VICE_TESTS=1 PAGEZERO_C_TOOLS=1 PAGEZERO_LLVM_MOS=/path/mos-c64-clang \
//	go test ./internal/ide -run RealLLVMMOSStackLocals -v
func TestRealLLVMMOSStackLocals(t *testing.T) {
	realStackLocals(t, toolchain.LLVMMOS, "llvm-mos")
}

func realStackLocals(t *testing.T, kind toolchain.Kind, compiler string) {
	r := newRealDebug(t, map[string]string{"src/main.c": oscarStackSource},
		"[[targets]]\nlanguage = \"c\"\ncompiler = \""+compiler+"\"\noptimize = \"none\"\nsources = [\"src/main.c\"]\n",
		cCompilerTweak(t, kind))
	lineOf := func(after, text string) int {
		seen := after == ""
		for i, l := range strings.Split(oscarStackSource, "\n") {
			if !seen && strings.Contains(l, after) {
				seen = true
			}
			if seen && strings.Contains(l, text) {
				return i + 1
			}
		}
		t.Fatalf("no line %q", text)
		return 0
	}
	recLine := lineOf("int rec", "sink = k;")
	bigLine := lineOf("char big", "sink = buf[0] + buf[299];")
	r.ctl.ToggleBreakpoint("src/main.c", recLine)
	r.ctl.ToggleBreakpoint("src/main.c", bigLine)
	if err := r.ctl.Start(Job{Project: r.prj, Target: "main", Debug: true}); err != nil {
		t.Fatal(err)
	}
	le := func(d []byte) int { // little endian, up to 2 bytes
		v := 0
		for i := min(len(d), 2) - 1; i >= 0; i-- {
			v = v<<8 | int(d[i])
		}
		return v
	}
	want := map[int][]map[string]int{
		recLine: {{"n": 3, "k": 9, "loc": 9}, {"n": 2, "k": 10, "loc": 6}, {"n": 1, "k": 11, "loc": 3}, {"n": 0, "k": 12, "loc": 0}},
		bigLine: {{"k": 2, "loc": 10}, {"k": 1, "loc": 5}, {"k": 0, "loc": 0}},
	}
	next := map[int]int{}
	gen := uint64(0)
	for stops := 0; stops < 7; stops++ {
		st := r.waitStop("a recursion level", gen)
		line := st.Debug.Stop.Line
		exp := want[line]
		if exp == nil {
			t.Fatalf("stopped at line %d", line)
		}
		level := next[line]
		next[line]++
		if level >= len(exp) {
			t.Fatalf("line %d: more stops than levels", line)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		snap := r.ctl.Debug().Fetch(ctx, Request{Want: WantLocals | WantVars})
		cancel()
		got := map[string]int{}
		for _, v := range snap.Locals {
			if !v.Unavailable {
				got[v.Name] = le(v.Data)
			}
		}
		for name, v := range exp[level] {
			if g, ok := got[name]; !ok || g != v {
				t.Errorf("line %d level %d: %s = %v (shown: %v), want %d (all %+v)", line, level, name, g, ok, v, snap.Locals)
			}
		}
		// the Variables pane shows the same values
		for _, row := range snap.CVars {
			if want, ok := exp[level][row.Name]; ok && row.Local && !row.Unavailable && le(row.Data) != want {
				t.Errorf("line %d level %d: variables pane %s = %d, want %d", line, level, row.Name, le(row.Data), want)
			}
		}
		gen = st.Debug.Gen
		r.ctl.Debug().Continue()
	}
	if len(next) != 2 || next[recLine] != 4 || next[bigLine] != 3 {
		t.Errorf("stops per line: %s", fmt.Sprint(next))
	}
	r.ctl.Stop()
}
