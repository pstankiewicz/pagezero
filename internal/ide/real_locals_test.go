package ide

import (
	"context"
	"os/exec"
	"strings"
	"testing"
	"time"
)

const localsSource = `unsigned char g;

extern void xspin(void);

int f(int a, unsigned char b)
{
    int x = a + 3;
    unsigned char y = b;
    g = y;
    return x;
}

int main(void)
{
    int r = f(1000, 7);
    g = r;
    xspin();
    return 0;
}
`

// TestRealCC65Locals debugs a cc65 function with locals on the C stack in a
// real VICE and reads them in the Locals panel: the frame is found by running
// the function's prologue, and the values are those the program computed.
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/ide/ -run RealCC65Locals -v
func TestRealCC65Locals(t *testing.T) {
	for _, n := range []string{"cc65", "ca65", "ld65"} {
		if _, err := exec.LookPath(n); err != nil {
			t.Skipf("%s is not on PATH", n)
		}
	}
	r := newRealDebug(t, map[string]string{"src/main.c": localsSource, "src/spin.s": cSpin},
		"[[targets]]\nlanguage = \"c\"\ncompiler = \"cc65\"\nsources = [\"src/main.c\", \"src/spin.s\"]\n")
	hit := 0
	for i, l := range strings.Split(localsSource, "\n") {
		if strings.Contains(l, "g = y;") {
			hit = i + 1
		}
	}
	if !r.ctl.ToggleBreakpoint("src/main.c", hit) {
		t.Fatal("breakpoint not set")
	}
	if err := r.ctl.Start(Job{Project: r.prj, Target: "main", Debug: true}); err != nil {
		t.Fatal(err)
	}
	r.waitStop("the breakpoint in f", 0)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	snap := r.ctl.Debug().Fetch(ctx, Request{Want: WantLocals})
	got := map[string]string{}
	for _, v := range snap.Locals {
		if !v.Unavailable {
			got[v.Name] = FormatLocal(v)
		}
	}
	if !strings.HasPrefix(got["x"], "1003") || !strings.HasPrefix(got["y"], "7") {
		t.Fatalf("locals %v (all: %+v)", got, snap.Locals)
	}
	r.ctl.Stop()
}
