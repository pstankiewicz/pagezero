package ide

import (
	"context"
	"os/exec"
	"strings"
	"testing"
	"time"
)

const locals2Source = `volatile unsigned char g;

extern void xspin(void);

int f(int a, unsigned char b, long c)
{
    int x = a + 3;
    register unsigned char rv = b;
    g = rv;
    if (g > 3) {
        int z = x * 2;
        g = (unsigned char)z;
    }
    return x + (int)c;
}

int main(void)
{
    int r = f(1000, 7, 70000L);
    g = r;
    xspin();
    return 0;
}
`

// TestRealCC65LocalsMore covers what the first cc65 test does not: the
// argument passed in registers (a long, pushed by the function itself), the
// last stack argument (its size comes from what the function pops), a stop in
// a nested block (whose own variable is not in the debug file, but whose
// push must not move the other variables) and a register variable (-Or).
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/ide/ -run RealCC65LocalsMore -v
func TestRealCC65LocalsMore(t *testing.T) {
	for _, n := range []string{"cc65", "ca65", "ld65"} {
		if _, err := exec.LookPath(n); err != nil {
			t.Skipf("%s is not on PATH", n)
		}
	}
	for _, opt := range []string{"none", "speed"} {
		t.Run(opt, func(t *testing.T) {
			r := newRealDebug(t, map[string]string{"src/main.c": locals2Source, "src/spin.s": cSpin},
				"[[targets]]\nlanguage = \"c\"\ncompiler = \"cc65\"\noptimize = \""+opt+"\"\nsources = [\"src/main.c\", \"src/spin.s\"]\n")
			line := func(text string) int {
				for i, l := range strings.Split(locals2Source, "\n") {
					if strings.Contains(l, text) {
						return i + 1
					}
				}
				t.Fatalf("no line %q", text)
				return 0
			}
			outer, inner := line("g = rv;"), line("g = (unsigned char)z;")
			r.ctl.ToggleBreakpoint("src/main.c", outer)
			r.ctl.ToggleBreakpoint("src/main.c", inner)
			if err := r.ctl.Start(Job{Project: r.prj, Target: "main", Debug: true}); err != nil {
				t.Fatal(err)
			}
			gen := uint64(0)
			for _, want := range []int{outer, inner} {
				st := r.waitStop("a breakpoint in f", gen)
				if st.Debug.Stop.Line != want {
					t.Fatalf("stopped at line %d, want %d", st.Debug.Stop.Line, want)
				}
				ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
				snap := r.ctl.Debug().Fetch(ctx, Request{Want: WantLocals})
				cancel()
				got := map[string]int{}
				for _, v := range snap.Locals {
					if v.Unavailable {
						continue
					}
					n := 0
					for i := len(v.Data) - 1; i >= 0; i-- {
						n = n<<8 | int(v.Data[i])
					}
					got[v.Name] = n
					if v.Name == "c" && len(v.Data) != 4 {
						t.Errorf("c has %d bytes, want 4", len(v.Data))
					}
					if v.Name == "a" && len(v.Data) != 2 {
						t.Errorf("a has %d bytes, want 2", len(v.Data))
					}
				}
				for name, v := range map[string]int{"a": 1000, "b": 7, "c": 70000, "x": 1003} {
					if g, ok := got[name]; !ok || g != v {
						t.Errorf("line %d: %s = %d (shown %v), want %d (all %+v)", want, name, g, ok, v, snap.Locals)
					}
				}
				if opt == "speed" && want == outer {
					if g, ok := got["rv"]; !ok || g != 7 {
						t.Errorf("register variable rv = %d (shown %v), want 7", g, ok)
					}
				}
				gen = st.Debug.Gen
				r.ctl.Debug().Continue()
			}
			r.ctl.Stop()
		})
	}
}
